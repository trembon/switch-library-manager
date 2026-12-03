import {existsSync, readFileSync, realpathSync, statSync, writeFileSync} from 'node:fs';
import path from 'node:path';

if (process.argv.length !== 3) throw new Error('Usage: node report.mjs <run-directory>');
const directory = realpathSync(process.argv[2]);
const readJson = name => JSON.parse(readFileSync(path.join(directory, name), 'utf8'));
const run = readJson('run.json');
const review = readJson('review.json');

const escaped = value => String(value ?? '').replace(/[&<>"']/g, character => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
})[character]);
const statuses = new Set(['passed', 'failed', 'skipped', 'blocked', 'unverified', 'flaky']);
const badge = status => {
    if (!statuses.has(status)) throw new Error(`Unknown status: ${status}`);
    return `<span class="status ${status}">${status}</span>`;
};

function artifactUrl(filename) {
    const target = realpathSync(path.resolve(directory, filename));
    const relative = path.relative(directory, target);
    if (!relative || relative.startsWith(`..${path.sep}`) || relative === '..' || path.isAbsolute(relative) || !statSync(target).isFile()) {
        throw new Error(`Evidence must be a file inside the run folder: ${filename}`);
    }
    return relative.split(path.sep).map(encodeURIComponent).join('/');
}

function evidenceLink(filename, label = filename) {
    const href = /^https:\/\//.test(filename) ? new URL(filename).href : artifactUrl(filename);
    return `<a href="${escaped(href)}">${escaped(label)}</a>`;
}

const reviewed = new Set(review.reviewedScreenshots);
const screenshots = new Set(run.screenshots);
for (const filename of reviewed) {
    if (!screenshots.has(filename)) throw new Error(`Reviewed screenshot is missing from this run: ${filename}`);
}
if (reviewed.size !== screenshots.size && !review.screenshotNotes?.trim()) {
    throw new Error('Explain which captures could not be inspected in screenshotNotes.');
}

function findingCard(finding) {
    for (const field of ['title', 'type', 'area', 'impact', 'fix']) {
        if (!finding[field]?.trim()) throw new Error(`Finding is missing ${field}: ${finding.title ?? ''}`);
    }
    if (!finding.evidence?.length || !finding.steps?.length || finding.steps.some(step => !step.trim())) {
        throw new Error(`Finding needs reproduction steps and evidence: ${finding.title}`);
    }
    return `<article class="card">
        <p class="context">${escaped(finding.type)} · ${escaped(finding.area)}</p>
        <h3>${escaped(finding.title)}</h3>
        <ol>${finding.steps.map(step => `<li>${escaped(step)}</li>`).join('')}</ol>
        <p>${escaped(finding.impact)}</p>
        <p><strong>Suggested fix</strong> ${escaped(finding.fix)}</p>
        <p class="links">${finding.evidence.map(filename => evidenceLink(filename, screenshots.has(filename) ? screenshotLabel(filename) : path.basename(filename))).join(' ')}</p>
    </article>`;
}

function suiteStatus(suite) {
    const status = review.suiteNotes?.[suite.id]?.status;
    if (status && (status !== 'blocked' || !['failed', 'blocked'].includes(suite.status))) {
        throw new Error(`Invalid status override for ${suite.id}: ${status}`);
    }
    return status ?? suite.status;
}

function suiteRow(suite) {
    const note = review.suiteNotes?.[suite.id];
    const skipped = suite.cases.filter(test => test.status === 'skipped').length;
    const skippedNote = skipped ? ` ${skipped} recorded ${skipped === 1 ? 'case was' : 'cases were'} skipped.` : '';
    return `<tr>
        <th scope="row">${escaped(suite.title)}</th>
        <td>${badge(suiteStatus(suite))}</td>
        <td>${escaped([suite.detail, skippedNote.trim(), note?.detail].filter(Boolean).join(' '))}<br>
            <code>${escaped(suite.command)}</code><br>
            ${escaped(suite.outcome)} · ${evidenceLink(suite.evidence, 'Command log')}</td>
    </tr>`;
}

function caseTable(suite) {
    const descriptions = review.descriptions?.[suite.id] ?? {};
    const rows = suite.cases.map(test => `<tr data-case>
        <td>${escaped(descriptions[test.id] ?? plainTitle(suite, test.title))}</td><td>${badge(test.status)}</td>
        <td>${evidenceLink(suite.evidence, 'Log')} <small>${escaped(test.id)}</small></td>
    </tr>`).join('');
    return `<details${suite.id === 'ui' ? ' open' : ''}>
        <summary>${escaped(suite.title)} · ${suite.cases.length} cases</summary>
        <div class="table-scroll"><table><thead><tr><th>What the test checks</th><th>Result</th><th>Raw evidence</th></tr></thead><tbody>${rows}</tbody></table></div>
    </details>`;
}

function plainTitle(suite, title) {
    if (!['backend', 'go-tests', 'crypto', 'race', 'publishing'].includes(suite.id)) return title;
    const acronyms = {csv: 'CSV', dlc: 'DLC', id: 'ID', ids: 'IDs', url: 'URL', urls: 'URLs', utf8: 'UTF-8', nsp: 'NSP', xci: 'XCI', xlsx: 'XLSX', cnmt: 'CNMT', nca: 'NCA', nacp: 'NACP', json: 'JSON', gui: 'GUI', db: 'database', aes: 'AES', xts: 'XTS', ecb: 'ECB', ctr: 'CTR', pfs0: 'PFS0', hfs0: 'HFS0', romfs: 'RomFS', etag: 'ETag', windows: 'Windows', linux: 'Linux', macos: 'macOS', unicode: 'Unicode', excel: 'Excel', nintendo: 'Nintendo', gob: 'Go binary data'};
    const [parent, ...scenario] = title.replace(/\bI Ds\b/g, 'IDs').replace(/\bUR Ls\b/g, 'URLs').replace(/\bE Tag\b/g, 'ETag').split('/');
    const sentence = parent.toLowerCase().replace(/\b[a-z][a-z0-9]*\b/g, word => acronyms[word] ?? word);
    const label = sentence[0].toUpperCase() + sentence.slice(1);
    return scenario.length ? `${label} (${scenario.join('/')})` : label;
}

function screenshotLabel(filename) {
    const [testFolder, imageFile] = filename.split('/').slice(-2);
    const state = imageFile.replace(/\.png$/, '').replaceAll('-', ' ');
    artifactUrl(filename);
    const image = readFileSync(path.join(directory, filename));
    if (image.length < 24 || image.subarray(12, 16).toString('ascii') !== 'IHDR') {
        throw new Error(`Invalid PNG header: ${filename}`);
    }
    const theme = testFolder.match(/layout-(light|dark)-/)?.[1];
    const size = `${image.readUInt32BE(16)} × ${image.readUInt32BE(20)}`;
    return `${state} · ${theme ?? testFolder} · ${size}`;
}

function screenshotCard(filename) {
    const url = artifactUrl(filename);
    const label = screenshotLabel(filename);
    return `<figure>
        <a href="${url}"><img src="${url}" loading="lazy" alt="${escaped(label)}"></a>
        <figcaption>${escaped(label)}${reviewed.has(filename) ? '' : ' · unreviewed'}</figcaption>
    </figure>`;
}

const findings = review.findings.map(findingCard).join('');
const linux = review.linux;
if (!linux?.detail?.trim() || !['passed', 'failed', 'unverified'].includes(linux.status)) {
    throw new Error('Review must record the Linux build and startup result.');
}
if (linux.status !== 'unverified' && !linux.evidence) throw new Error('A verified Linux outcome requires CI evidence.');

const browserLinks = ['playwright-report/index.html', 'playwright.json'].filter(filename => existsSync(path.join(directory, filename)));
const evidence = ['run.json', 'review.json', run.goEnvironment, ...browserLinks, ...run.traces];
const statusSummary = run.suites.map(suiteStatus).concat(linux.status);
const incompleteCases = run.suites.some(suite => suite.cases.some(test => test.status !== 'passed'));
const completion = statusSummary.includes('failed') ? 'One or more checks failed.' :
    statusSummary.every(status => status === 'passed') && !incompleteCases ? 'All reported checks passed.' : 'Some checks remain unverified.';
const html = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Switch Library Manager release test report</title>
<style>
    :root{font:16px/1.5 system-ui,sans-serif;color:#17233a;background:#f5f7fb}*{box-sizing:border-box}
    body{margin:0}main{max-width:1180px;margin:auto;padding:2rem clamp(1rem,4vw,3rem) 4rem}
    h1{line-height:1.15;font-size:clamp(2rem,4vw,3rem);margin:.35rem 0}h2{margin:2.4rem 0 .75rem}h3{margin:0}
    p{margin:.65rem 0}a{color:#1447a6}nav,.links{display:flex;flex-wrap:wrap;gap:.45rem 1rem}
    header{border-bottom:1px solid #cbd5e1;padding-bottom:1.25rem}.context,small,figcaption{color:#475569}
    .card,figure,details{background:#fff;border:1px solid #cbd5e1;border-radius:.65rem;padding:1rem;margin:0 0 .75rem}
    .card ol{padding-left:1.4rem}.status{border-radius:1rem;padding:.14rem .5rem;white-space:nowrap;font-size:.86rem;background:#e2e8f0}
    .passed{background:#dcfce7;color:#14532d}.failed{background:#fee2e2;color:#991b1b}.blocked,.flaky{background:#ffedd5;color:#7c2d12}
    .table-scroll{overflow:auto}table{border-collapse:collapse;width:100%;margin:.5rem 0}th,td{text-align:left;vertical-align:top;padding:.55rem .65rem;border-bottom:1px solid #cbd5e1}
    thead th{background:#e2e8f0}code,small{overflow-wrap:anywhere}summary{cursor:pointer;font-weight:650}
    .gallery{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,21rem),1fr));gap:1rem}
    figure{margin:0}img{display:block;width:100%;height:auto;border:1px solid #cbd5e1}figcaption{margin-top:.55rem}
</style></head>
<body><main><header>
    <h1>Switch Library Manager release test report</h1>
    <p>${escaped(completion)} · ${review.findings.length} findings</p>
    <p><strong>Candidate</strong> ${escaped(run.branch)} · <code>${escaped(run.commit)}</code></p>
    <p><strong>Run</strong> ${escaped(run.startedAt)} · ${escaped(run.platform)} · Node ${escaped(run.node)} · ${escaped(run.go)}</p>
    <p><strong>Worktree before and after</strong> ${run.worktree === run.finalWorktree ? 'Same Git status at both checks.' : 'Git status changed during the run.'}</p>
    ${run.worktree || run.finalWorktree ? `<details><summary>Git status</summary><pre>${escaped(run.worktree)}\n\n${escaped(run.finalWorktree)}</pre></details>` : ''}
    <nav aria-label="Report sections"><a href="#findings">Findings</a><a href="#checks">Checks</a><a href="#cases">Test cases</a><a href="#screenshots">Screenshots</a><a href="#evidence">Evidence</a></nav>
</header>
<section id="findings"><h2>Findings and suggested fixes</h2>${findings || '<p>No findings recorded.</p>'}</section>
<section id="checks"><h2>Check results</h2><div class="table-scroll"><table>
    <thead><tr><th>Check</th><th>Result</th><th>Observed evidence</th></tr></thead>
    <tbody>${run.suites.map(suiteRow).join('')}<tr><th scope="row">Linux packaged build and startup</th><td>${badge(linux.status)}</td><td>${escaped(linux.detail)} ${linux.evidence ? evidenceLink(linux.evidence, 'CI evidence') : ''}</td></tr></tbody>
</table></div>
<p>Go uses temporary databases and files, synthetic parser fixtures, and filename-based fallback data. Chromium serves the real frontend with a simulated Wails bridge. The Python publishing tests mock GitHub. Real encrypted images, native dialogs, and native browser-to-Go integration are outside these checks.</p></section>
<section id="cases"><h2>Test cases</h2>${run.suites.filter(suite => suite.cases.length).map(caseTable).join('') || '<p>No case-level results were available.</p>'}</section>
<section id="screenshots"><h2>Chromium screenshots</h2><p>${reviewed.size} of ${screenshots.size} captures reviewed. ${escaped(review.screenshotNotes)}</p>
    <div class="gallery">${[...screenshots].sort().map(screenshotCard).join('')}</div></section>
<section id="evidence"><h2>Raw evidence</h2><p class="links">${evidence.map(filename => evidenceLink(filename)).join(' ')}</p></section>
</main></body></html>\n`;

const index = path.join(directory, 'index.html');
writeFileSync(index, html);
console.log(`Report ready: ${index}`);
