---
name: slm-release-test
description: Run the Switch Library Manager pre-release checks, review headless Chromium screenshots for usability, and deliver an HTML report with suggested fixes. Use for release-candidate validation or a report-only full test run in this repository.
---

# Switch Library Manager release test

## Collect evidence

1. Read the repository's `AGENTS.md` and `docs/testing.md`. Identify the candidate commit and record existing changes. Use synthetic fixtures, temporary directories, and the simulated Wails bridge. Keep application code, test expectations, screenshot baselines, and release state untouched.
2. With Go 1.27, Node 24, Python, the locked npm dependencies, and Playwright Chromium available, run `node .agents/skills/slm-release-test/scripts/collect.mjs` from the repository root. Follow the validation guide for missing tooling, Linux WebKit flags, and CGO. Set `SLM_TEST_PYTHON=python3` if Python is installed under that command. On Windows, set `PLAYWRIGHT_BROWSERS_PATH` to an existing Playwright cache if the sandbox redirects `LOCALAPPDATA`. Use command approval for loopback or browser startup restrictions. Stop only test processes you started. Keep each attempt in its own run folder. The collector can finish with exit code 1 and still produce a complete evidence bundle if a check fails or is blocked.
3. Use the printed run folder under `src/build/test-results/release/`. The collector records the Go formatting check, backend and explicit crypto tests, Go vet, JavaScript unit tests, 90% core coverage, the Go race detector, the mocked Python publishing tests, and unfiltered Chromium results. It saves logs and structured test evidence. Check each outcome and diagnose failures using the logs, traces, and test source. An unavailable runtime, compiler, or dependency is an environment blocker. An assertion failure needs investigation before it can be attributed to the application.
4. Check existing GitHub Actions evidence for the candidate SHA using `build-master.yml` or `verify-pr.yml`. Confirm that the Linux job tested that exact checkout and completed its `Build app` step, which includes Xvfb startup. A pull request's head SHA alone does not identify the checkout used by its tests. For a dirty candidate, state that commit-based CI covers the committed state. Record unavailable CI evidence as unverified. Query existing runs only. If local race tests are blocked, same-checkout CI race evidence can supplement the local record.

## Review and report

- Inspect the PNGs listed in `run.json`, including failure captures where available. Review every available theme and window-size combination for readability, clipping, navigation clarity, focus visibility, and action discoverability. Compare questionable captures to another state or trace to distinguish a transient capture from a stable UI issue. Call out missing captures and areas outside the screenshot review.
- Write `review.json` in the run folder using the contract below. Record observed behavior, user impact, reproduction steps, the suggested fix, and evidence for each finding. Include release-relevant test, harness, environment, and UI/UX findings. Describe every test in plain English. The report starts with readable names derived from test output. Review those names against the test source and supply descriptions for unclear cases, including parameterized subtests whose intent depends on the parent. Use suite and case IDs from `run.json`.
- Render and validate the report with `node .agents/skills/slm-release-test/scripts/report.mjs <run-directory>`. Open or verify the rendered page using headless Chromium. Check the finding links, image rendering, scenario inventory, raw evidence, and pass, fail, skipped, blocked, or unverified statuses. Link `index.html` in the final response and summarize the findings and outstanding checks. The review uses filename-only fallback, synthetic parser and filesystem data, and simulated GUI/native calls. Record any other fixtures actually used and the boundary of real encrypted files and native integration verification.

### Review input

`review.json` accepts these fields. Paths are relative to the run folder. Evidence may also be a link to the matching GitHub Actions run.

- `linux` has `status` (`passed`, `failed`, or `unverified`), `detail`, and an optional `evidence` link.
- `reviewedScreenshots` lists the paths of screenshots actually inspected. `screenshotNotes` describes missing views or incomplete inspection.
- `findings` contains entries with `title`, `type`, `area`, `steps` (a list), `impact`, `fix`, and `evidence` (a list of paths or links). Use an empty list if there are no findings.
- `suiteNotes` maps suite IDs to optional `status` and `detail`. Use `blocked` for confirmed environment problems and retain the original command result in the report.
- `descriptions` maps suite IDs to objects keyed by case ID for plain-English descriptions that improve the default wording.
