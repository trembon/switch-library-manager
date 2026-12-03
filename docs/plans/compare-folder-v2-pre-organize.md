# Plan: Compare Folder v2 – Pre-organize

Builds on `docs/plans/compare-folder.md` (v1, done: transient scan, `process.CompareFolderToLibrary`,
`App.CompareFolder`, Compare tab). Fork only.

## Goal

From the Compare tab, the user can **pre-organize** the compared folder **in place**: files are renamed and
moved into the same structure the library uses (same templates and settings), so a later "Import" is a simple,
safe step. Nothing ever leaves the compare folder. Nothing is deleted except (optionally) empty folders.

## Library layout this assumes (owner's target settings, already supported by upstream code)

```json
"organization": {
  "create_folder_per_game": true,
  "folder_name_template": "{TITLE_NAME} [{TITLE_ID}]",
  "rename_files": true,
  "file_name_template": "{TITLE_NAME} ({DLC_NAME}) [{TITLE_ID}][v{VERSION}]",
  "updates_folder": "Updates",
  "dlc_folder": "Updates"
},
"scan": { "recursive": true }
```

Result: `Game [BASEID]/Game [BASEID][v0].nsp` and `Game [BASEID]/Updates/Game [UPDID][v327680].nsp` (DLC in the same
`Updates` folder). Confirmed to work with Ryubing. Base files get `[v0]`: accepted, because the existing naming has no
toggle for the version on base files (only `include_base_type` for `{TYPE}`). Pre-organize must not add naming options
of its own; it uses exactly the library's organization settings.

## Decisions (agreed with the owner)

| Topic | Decision |
|---|---|
| Templates/settings | Exactly the library's `organization` settings. |
| Scope | Whole compare folder, but only by the classification below. |
| Games already in library | Base file is a duplicate: **left untouched**. |
| Updates/DLC for games whose base is in the library | **Organized**, but into a clearly separate top-level folder `_Updates only/` inside the compare folder. Also applies to updates/DLC of case B (base in folder and in library). Confirmed. |
| Updates/DLC with no base anywhere | Follow `process_when_missing_base_game`; when on, into `_No base game/`. Confirmed. |
| Delete empty folders afterwards | Optional checkbox in the confirmation, **off by default**. |
| Old updates / duplicates | Never deleted. `delete_old_update_files` is ignored for pre-organize. |

## Classification (per title in the transient scan, keyed by base title ID)

| Case | In compare folder | In library | Action |
|---|---|---|---|
| A New game | base (+ maybe updates/DLC) | base absent | Organize base, updates, DLC in place under the compare folder root. |
| B Game in library | base (+ maybe updates/DLC) | base present | Base untouched. Its updates/DLC are handled like case C. |
| C Updates/DLC only, owned game | updates/DLC, no base | base present | Organize into `<compare>/_Updates only/<game folder>/Updates/...`. |
| D Updates/DLC only, no base anywhere | updates/DLC, no base | base absent | Follow library setting `process_when_missing_base_game`. Off (default): untouched. On: organize into `<compare>/_No base game/<game folder>/...` (confirmed by owner). |
| Duplicates within the folder | `Skipped` with `REASON_DUPLICATE` | - | Untouched, counted in the preview. |
| Old updates within the folder | `Skipped` with `REASON_OLD_UPDATE` | - | Untouched, counted in the preview. |
| Unrecognized/unsupported | `Skipped` | - | Untouched, counted. |

"In library" uses the same rule as v1 (`BaseExist` in the library's `TitlesMap`). The folder name `_Updates only`
starts with an underscore so it sorts first and is obvious at a glance; make it a constant, not a setting.

## How it reuses Organize (key design)

`process.BuildOrganizationPlan(root, localDB, titlesDB, options, overrides)` plans moves for every title in `localDB`:
files **inside `root`** are organized in place; files **outside `root`** are moved into `root` only when
`options.MoveScanFilesToLibrary` is true ("importing"). `ExecuteOrganizationPlan` re-checks every source
(same file, size, mtime) before moving and never overwrites.

Pre-organize therefore builds up to three plans from **filtered copies** of the transient scan DB, then merges them:

1. **Plan A** – root = compare folder; DB = case A titles only; options = library options with
   `MoveScanFilesToLibrary=false`, `DeleteOldUpdateFiles=false`.
2. **Plan C** – root = `<compare>/_Updates only`; DB = case C titles plus case B titles with the base removed
   (copy of `SwitchGameFiles` with `BaseExist=false`, base `File` cleared); options = same, but
   `MoveScanFilesToLibrary=true` (so files elsewhere in the compare folder are "imported" into that subfolder) and
   `ProcessWhenMissingBaseGame=true`.
3. **Plan D** – only if the library setting `process_when_missing_base_game` is on; like plan C with root
   `<compare>/_No base game`.

Then merge moves and conflicts and re-validate the merged plan (`validateOrganizationPlan` is in the same package)
so two plans can never target the same destination. Never mutate the transient scan DB in place; build filtered copies.

Guards (return clear errors the UI can show):
- Block if `process.FolderOverlaps` reports any overlap with library/scan folders (v1 only warns; an action must refuse).
- Block if `updates_folder` or `dlc_folder` is an **absolute** path (Organize would move files there, i.e. out of the
  compare folder). Relative folders are checked by the existing "escapes the root" validation.
- Block if `process.IsOptionsValid` fails, same message as Organize.
- If the library's organize options do nothing (`rename_files` and `create_folder_per_game` both off), say so instead
  of producing an empty plan.

## Steps (one commit each, on a new branch `feature/pre-organize`)

### 0. Checkpoint v1 and branch
- v1 (Compare Folder, read-only) is tested and working. Check `git status` is clean (commit this plan file and the
  pending `.gitignore` change first), then merge `feature/compare-folder` into `master` and push `master` to `origin`
  (the fork, never `upstream`).
- Create `feature/pre-organize` from the updated `master` and push it to `origin`.

### 1. Plan builder (`src/backend/process`)
- `BuildPreOrganizePlan(compareRoot string, scanned, library *db.LocalSwitchFilesDB, titles *db.SwitchTitlesDB,
  options settings.OrganizeOptions, overrides map[string]string) (PreOrganizePlan, error)`.
- `PreOrganizePlan` = merged `OrganizationPlan` + per-move category (`new_game`, `updates_only`, `no_base`) +
  untouched counts (in library, duplicates in folder, old updates, no base (setting off), unrecognized).
- A stable fingerprint of the plan (hash of sorted source→destination pairs) for step 3.
- Tests (synthetic temp dirs, AGENTS.md rules): cases A–D, B with updates, split files, multi-content file
  containing base+update, old-style nested subfolders, name collisions across plans, absolute updates folder rejected,
  overlap rejected, nothing outside the compare folder ever targeted.

### 2. Executor + move log (`src/backend/process`)
- Reuse `ExecuteOrganizationPlan(plan, scanned, compareRoot, opts, progress)` with `opts.DeleteEmptyFolders` from the
  checkbox. Make sure empty-folder cleanup never goes above the compare folder.
- Write a move log (`source -> destination`, one per line, timestamped) to the app data folder next to `slm.log`,
  e.g. `pre-organize-YYYYMMDD-HHMMSS.log`. This is the basis for a later "undo".
- Metadata cache keys include the path (`db/localSwitchFilesDB.go`, `fileKey`), so moved files are re-parsed on the
  next scan. Acceptable for v2; note it, don't optimize yet.

### 3. GUI bindings (`src/backend/app`)
- `PreviewPreOrganize(folder string) (PreOrganizePreview, error)`: fresh transient scan + plan; returns moves grouped by
  category (relative paths for display), conflicts, untouched counts, and the fingerprint.
- `PreOrganize(folder string, fingerprint string, deleteEmptyFolders bool) (PreOrganizeResult, error)`: rebuilds the
  plan from a fresh scan, **refuses if the fingerprint differs** from the preview ("the folder changed since the
  preview"), executes, writes the log, then re-runs the comparison and returns the new compare data + log path.
- Hold `a.state.mu` like Organize; require library + title DB loaded. Do not touch `a.state.localDB` (the library).
- `wails generate module` afterwards.

### 4. Frontend (`src/frontend`)
- Compare tab: "Pre-organize…" button, enabled only with a current scan result and no overlap.
- Preview dialog/panel: sections "New games" and "Updates only" (and "No base game" if applicable) listing
  `old → new` relative paths; "Left untouched" counts; conflicts listed and blocking; checkbox
  "Delete empty folders afterwards" (off); buttons Cancel / Pre-organize.
- Confirmation text must say files in the compare folder will be renamed/moved and that nothing is deleted.
- Progress via `updateProgress`; afterwards show result summary + log path and the refreshed comparison.
- Update fixtures (`TestFrontendFixtureContracts`), headless UI test incl. blocked (overlap/conflict) states.

### 5. Docs
- README feature list; a short "Pre-organize" section in docs (what moves where, `_Updates only`, nothing deleted).

### 6. Verify
- `npm test`, `npm run test:coverage`, `npm run test:race`, `wails build`.
- Owner test on a **copy** of a real download folder first.

## Later (not in v2)
- Import from the compare folder into the library (same planner with root = library folder,
  `MoveScanFilesToLibrary=true`, selected titles only, copy by default).
- Undo from the move log.
- Statuses for newer updates / new or outdated DLC in the compare table.
