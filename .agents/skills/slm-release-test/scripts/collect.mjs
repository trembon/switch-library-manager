import {spawnSync} from 'node:child_process';
import {existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, writeFileSync} from 'node:fs';
import path from 'node:path';

const root = process.cwd();
const src = path.join(root, 'src');
const node = process.execPath;
const runner = 'scripts/test.mjs';
if (!existsSync(path.join(src, runner)) || !existsSync('docs/testing.md')) {
    throw new Error('Run this command from the Switch Library Manager repository root.');
}
if (process.versions.node.split('.')[0] !== '24') throw new Error('Release validation requires Node.js 24.');

const git = (...args) => {
    const result = spawnSync('git', args, {cwd: root, encoding: 'utf8'});
    if (result.status !== 0) throw new Error(`git ${args.join(' ')} failed: ${result.error ?? result.stderr}`);
    return result.stdout.trimEnd();
};
const commit = git('rev-parse', 'HEAD');
const startedAt = new Date().toISOString();
const artifacts = path.join(src, 'build', 'test-results', 'release');
mkdirSync(artifacts, {recursive: true});
const folder = mkdtempSync(path.join(artifacts, `${startedAt.replace(/[:.]/g, '-')}-${commit.slice(0, 7)}-`));
const logs = path.join(folder, 'logs');
mkdirSync(logs);
const temp = path.join(folder, '_tmp');
mkdirSync(temp);
const report = {
    commit, startedAt,
    branch: git('rev-parse', '--abbrev-ref', 'HEAD'),
    worktree: git('status', '--short'),
    platform: `${process.platform}/${process.arch}`,
    node: process.version,
    suites: [],
};
console.log(`Release evidence directory: ${folder}`);

const goFlags = spawnSync('go', ['env', 'GOFLAGS'], {cwd: src, encoding: 'utf8'}).stdout?.trim() ?? '';
const goVerbose = {GOFLAGS: `${goFlags} -json -count=1`.trim()};
const python = process.env.SLM_TEST_PYTHON || 'python';

function execute(name, command, args, {cwd = src, env = {}} = {}) {
    const evidence = `logs/${name}.log`;
    const display = [command === node ? 'node' : command, ...args].map(arg => /\s/.test(arg) ? JSON.stringify(arg) : arg).join(' ');
    console.log(`> ${display}`);
    const childEnv = {...process.env, TEMP: temp, TMP: temp, TMPDIR: temp, GOTMPDIR: temp, NO_COLOR: '1', ...env};
    delete childEnv.SLM_UPDATE_UI_FIXTURES;
    const result = spawnSync(command, args, {cwd, env: childEnv, encoding: 'utf8', maxBuffer: 32 * 1024 * 1024});
    const output = `${result.stdout ?? ''}\n${result.stderr ?? ''}`;
    const status = result.status === 0 ? 'passed' : result.error?.code === 'ENOENT' ? 'blocked' : 'failed';
    const outcome = result.error?.message ?? (result.signal ? `Signal ${result.signal}` : `Exit code ${result.status}`);
    const flags = env.GOFLAGS ? `GOFLAGS: ${env.GOFLAGS}\n` : '';
    writeFileSync(path.join(folder, evidence), `Working directory: ${cwd}\nCommand: ${display}\n${flags}${outcome}\n\n${output}`);
    console.log(`  ${status} (${outcome})`);
    return {command: display, status, outcome, evidence, output};
}

function addSuite(id, title, result, cases = [], detail = '') {
    const {output, ...evidence} = result;
    report.suites.push({id, title, ...evidence, cases, detail});
}

function readableTestName(name) {
    return name.replace(/^Test(?=[A-Z])|^test_/, '')
        .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
        .replace(/([A-Z])([A-Z][a-z])/g, '$1 $2')
        .replace(/[\s_]+/g, ' ').trim();
}

function goCases(output) {
    const cases = new Map();
    for (const line of output.split(/\r?\n/)) {
        if (!line.startsWith('{')) continue;
        let event;
        try { event = JSON.parse(line); } catch { continue; }
        if (!event.Test || !['run', 'pass', 'fail', 'skip'].includes(event.Action)) continue;
        const id = `${event.Package}/${event.Test}`;
        const status = {run: 'unverified', pass: 'passed', fail: 'failed', skip: 'skipped'}[event.Action];
        cases.set(id, {id, title: readableTestName(event.Test), status});
    }
    return [...cases.values()];
}

function runBackend() {
    const backend = execute('backend', node, [runner, 'backend'], {env: goVerbose});
    addSuite('backend', 'Go formatting, backend and crypto tests, and Go vet', backend, goCases(backend.output));
    if (backend.status === 'passed') return;
    for (const [id, title, args] of [
        ['go-tests', 'Go tests across the application', ['test', './...']],
        ['crypto', 'Go tests for the crypto package', ['test', './backend/switchfs/_crypto']],
        ['vet', 'Go static analysis', ['vet', './...', './backend/switchfs/_crypto']],
    ]) {
        const invocation = `> go ${args.join(' ')}`;
        if (backend.output.split(/\r?\n/).includes(invocation)) continue;
        const result = execute(id, 'go', args, {env: goVerbose});
        addSuite(id, title, result, goCases(result.output));
    }
}

function runUnit() {
    const nodeOptions = [process.env.NODE_OPTIONS, '--test-reporter=tap'].filter(Boolean).join(' ');
    const result = execute('unit', node, [runner, 'unit'], {env: {NODE_OPTIONS: nodeOptions}});
    const cases = [...result.output.matchAll(/^(not ok|ok) (\d+) - (.+)$/gm)].map(([, outcome, id, label]) => {
        const [title, directive] = label.trim().split(/ # (?=SKIP\b|TODO\b)/i, 2);
        return {id, title, status: directive ? 'skipped' : outcome === 'ok' ? 'passed' : 'failed'};
    });
    addSuite('unit', 'JavaScript unit tests', result, cases);
}

function runPython() {
    const result = execute('publishing', python, ['-B', '-m', 'unittest', 'discover', '-s', '.github/scripts', '-p', 'test_*.py', '-v'], {cwd: root});
    // The test runner writes statuses to stderr. Mock publishing output can be interleaved.
    const cases = [...result.output.matchAll(/^(test_\w+) \(([^)]+)\) \.\.\. (ok|FAIL|ERROR|skipped[^\r\n]*|expected failure|unexpected success)/gm)]
        .map(([, method, id, outcome]) => ({
            id, title: readableTestName(method),
            status: outcome === 'ok' ? 'passed' : /^(skipped|expected failure)/.test(outcome) ? 'skipped' : 'failed',
        }));
    addSuite('publishing', 'Mocked title-data publishing tests', result, cases);
}

function playwrightCases(suites) {
    return suites.flatMap(suite => [
        ...(suite.specs ?? []).flatMap(spec => spec.tests.map(test => ({
            id: [spec.file, spec.line, test.projectName, spec.title].filter(Boolean).join(' / '),
            title: spec.title,
            status: {expected: 'passed', unexpected: 'failed', flaky: 'flaky', skipped: 'skipped'}[test.status] ?? 'unverified',
        }))),
        ...playwrightCases(suite.suites ?? []),
    ]);
}

function runBrowser() {
    const playwrightJson = path.join(folder, 'playwright.json');
    const result = execute('ui', node, [runner, 'ui', '--output', path.join(folder, 'ui'), '--reporter=list,html,json'], {
        env: {
            CI: '1',
            PLAYWRIGHT_HTML_OPEN: 'never',
            PLAYWRIGHT_HTML_OUTPUT_DIR: path.join(folder, 'playwright-report'),
            PLAYWRIGHT_JSON_OUTPUT_FILE: playwrightJson,
        },
    });
    let playwright;
    if (existsSync(playwrightJson)) {
        try {
            playwright = JSON.parse(readFileSync(playwrightJson, 'utf8'));
        } catch (error) {
            result.status = 'failed';
            addSuite('ui', 'Full Playwright suite in headless Chromium', result, [], `Could not read the structured results: ${error.message}`);
            return;
        }
    }
    if (!playwright && result.status === 'passed') result.status = 'failed';
    const stats = playwright?.stats;
    const detail = stats ? `${stats.expected} passed, ${stats.unexpected} unexpected, ${stats.skipped} skipped, ${stats.flaky} flaky.` : 'No structured results were produced.';
    addSuite('ui', 'Full Playwright suite in headless Chromium', result, playwrightCases(playwright?.suites ?? []), detail);
}

function artifactsFrom(directory) {
    if (!existsSync(directory)) return [];
    return readdirSync(directory, {withFileTypes: true})
        .filter(entry => entry.name !== 'attachments')
        .flatMap(entry => {
            const filename = path.join(directory, entry.name);
            return entry.isDirectory() ? artifactsFrom(filename) : [path.relative(folder, filename).split(path.sep).join('/')];
        });
}

const goVersion = execute('go-version', 'go', ['version']);
report.go = goVersion.output.trim();
const goEnvironment = execute('go-environment', 'go', ['env', 'GOFLAGS', 'CGO_ENABLED', 'CC']);
report.goEnvironment = goEnvironment.evidence;
runBackend();
runUnit();
const coverage = execute('coverage', node, [runner, 'coverage']);
const total = coverage.output.match(/^total:\s+\(statements\)\s+([\d.]+)%$/m)?.[1];
addSuite('coverage', 'Core statement coverage (90% minimum)', coverage, [], total ? `${total}% aggregate core statement coverage.` : '');
const race = execute('race', node, [runner, 'race'], {env: goVerbose});
if (race.output.includes('Race tests require CGO_ENABLED=1')) race.status = 'blocked';
addSuite('race', 'Go race detector', race, goCases(race.output));
runPython();
runBrowser();

const files = artifactsFrom(path.join(folder, 'ui'));
report.screenshots = files.filter(filename => filename.endsWith('.png'));
report.traces = files.filter(filename => filename.endsWith('.zip'));
report.finishedAt = new Date().toISOString();
report.finalWorktree = git('status', '--short');
writeFileSync(path.join(folder, 'run.json'), `${JSON.stringify(report, null, 2)}\n`);
console.log(`Collected evidence: ${path.join(folder, 'run.json')}`);
if (report.suites.some(suite => suite.status !== 'passed') || report.worktree !== report.finalWorktree) process.exitCode = 1;
