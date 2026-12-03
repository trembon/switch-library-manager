# Plan: Compare Folder (v1)

Fork: https://github.com/jiM3op/switch-library-manager (fork only, no upstream PR planned)
Origin of the idea: the "Check Folder vs Library" screen of the owner's C# console app
(`/Users/cook/SwitchLibraryManager/SwitchLibraryManager/UI/Screens/CheckFolderScreen.cs`).

## Goal

The user picks any folder (e.g. a download folder). The app scans it and lists the
**base games** found there, each marked **New** (not in the library) or **In library**.
Read-only: nothing is moved, copied, renamed or deleted.

## Decisions (agreed)

| Topic | Decision |
|---|---|
| Scope | Base games only. Updates and DLC come in a later version. |
| Actions | None in v1 (read-only). "Import selected" is a later feature. |
| Compare against | The full local library as the Library tab sees it: `paths.library_folder` plus `paths.scan_folders`. |
| Folder overlap | Warn if the chosen folder is inside, equal to, or contains the library folder or a scan folder. |
| Remember folder | Yes, new setting (documented in `docs/settings.md`). |
| Console mode | Not in v1. |
| Export (CSV/XLSX) | Not in v1. |

## Comparison rules

- Match by base title ID (lowercase, same normalization as the rest of the app; see AGENTS.md "Data Invariants").
- A library title only counts as present when the base exists (`SwitchGameFiles.BaseExist == true`).
  A game the library only has an update or DLC for is **New**.
- Multi-content files in the compare folder: if one file contains a base game, that base game counts.
- Files in the compare folder that only hold updates/DLC are not listed, but counted in the summary
  ("N updates/DLC ignored"). Skipped/unreadable files are also counted.
- The library must be loaded before comparing; otherwise return a clear error the UI can show.

## Key technical finding (read before step 1)

`db.LocalSwitchDBManager.CreateLocalSwitchFilesDB` (src/backend/db/localSwitchFilesDB.go) **persists its
result as the library snapshot** (`DB_TABLE_LOCAL_LIBRARY`: "files", "skipped", "titles") and, when
`ignoreCache` is false, may even *return the cached library snapshot instead of scanning*.
Calling it for the compare folder would overwrite or confuse the library cache.

The per-file metadata cache (`DB_TABLE_FILE_SCAN_METADATA`, used by `getGameMetadata` / `acceptReadMetadata`)
is keyed per file and is safe to reuse, so repeated compare scans stay fast.

## Steps (one commit each, branch `feature/compare-folder`)

### 0. Git setup
- `git remote rename origin upstream` (trembon) and `git remote add origin https://github.com/jiM3op/switch-library-manager.git`
- `git fetch --all`, then `git switch -c feature/compare-folder` from current `master`.
- Check `git status` first (AGENTS.md rule). Untracked `build/` is gitignored and contains a helper script `build/build-mac.command`.

### 1. Scanner refactor (`src/backend/db`)
- Split `CreateLocalSwitchFilesDB` into a scan part and a persist-snapshot part.
- New exported method, e.g. `ScanFoldersTransient(folders, progress, recursive) (*LocalSwitchFilesDB, error)`:
  always scans, reuses the per-file metadata cache, never reads or writes `DB_TABLE_LOCAL_LIBRARY`.
- Existing behaviour of `CreateLocalSwitchFilesDB` must stay identical.
- Tests: transient scan leaves the stored snapshot unchanged; existing db tests still pass.

### 2. Comparison logic (`src/backend/process`)
- Pure function, e.g. `CompareFolderToLibrary(folder, library *db.LocalSwitchFilesDB, titles *db.SwitchTitlesDB, opts) FolderComparison`.
- Row: status (`new` / `in_library`), title ID, name (title DB name, respecting `title_name_overrides`), format/extension, size, full path, split/multi-content flags if cheap.
- Summary: total base games, new count, in-library count, ignored update/DLC count, skipped count, overlap warning.
- Overlap detection as a separate small, tested helper (path containment, case handling per platform).
- Tests with synthetic data: new, in library, update/DLC-only in library -> new, multi-content, empty folder, overlap cases.

### 3. Setting
- Add `paths.last_compare_folder` (string, default "") to `PathSettings` in src/backend/settings/settings.go.
- Check whether `SETTINGS_SCHEMA_VERSION` / migration needs a bump for an optional field (likely not); follow the existing pattern.
- Update `docs/settings.md` and settings tests.

### 4. GUI binding (`src/backend/app`)
- `func (a *App) CompareFolder(path string) (FolderComparisonData, error)`: lock `a.state.mu`, require `switchDB` and `localDB`,
  run the transient scan with `progressReporter{app: a}`, compare, save `last_compare_folder`, return DTO.
- Reuse existing `SelectFolder()` and `ShowInFolder(path)` bindings.
- DTOs in `models.go` style; tests in `app` package.
- Run `wails generate module` from `src` afterwards.

### 5. Frontend (`src/frontend`)
- New nav tab "Compare" in index.html (next to Organize/Issues), lazy-rendered like the other tabs.
- Folder field (prefilled from setting) + Browse (SelectFolder) + Scan button; progress via existing `updateProgress`.
- Summary line, overlap warning, filter All / New / In library.
- Tabulator table: Status, Name, Title ID, Format, Size, Path; right-click "Show in folder" via existing row context menu.
- Loading / empty / error / "library not loaded" states.
- Update fixtures (`SLM_UPDATE_UI_FIXTURES=1 go test ./backend/app -run '^TestFrontendFixtureContracts$'`), add a headless UI test (light + dark, both window sizes).

### 6. Docs
- README "Features": add a "Compare folder" bullet.

### 7. Verify
- From `src`: `npm test`, `npm run test:coverage` (90% core gate), `npm run test:race`.
- `wails build`, then manual check against a real download folder by the owner (read-only feature, safe).
- Report which tests used synthetic fixtures vs filename fallback vs real files.

## Later versions (not now)
- Updates and DLC statuses (newer update in folder, DLC not in library).
- Actions: import selected into library.
- Export CSV/XLSX, console flag.
