package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/trembon/switch-library-manager/backend/db"
	"github.com/trembon/switch-library-manager/backend/process"
	"github.com/trembon/switch-library-manager/backend/settings"
)

var errCompareLibraryNotLoaded = errors.New("the library is not loaded yet; wait for the library scan to finish, then compare again")

// CompareFolder scans folder without changing the library snapshot and lists
// its base games as new or already in the library. It is read-only: no file
// is moved, renamed or deleted. On success the folder is remembered in
// paths.last_compare_folder.
func (a *App) CompareFolder(folder string) (FolderComparisonData, error) {
	a.state.mu.Lock()
	defer a.state.mu.Unlock()

	folder = strings.TrimSpace(folder)
	if folder == "" {
		return FolderComparisonData{}, errors.New("choose a folder to compare")
	}
	if !filepath.IsAbs(folder) {
		return FolderComparisonData{}, fmt.Errorf("folder %q is not a full path; choose it with Browse", folder)
	}
	folder = filepath.Clean(folder)
	info, err := os.Stat(folder)
	if err != nil {
		return FolderComparisonData{}, fmt.Errorf("open folder %q: %w", folder, err)
	}
	if !info.IsDir() {
		return FolderComparisonData{}, fmt.Errorf("%q is not a folder", folder)
	}
	if a.state.switchDB == nil || a.state.localDB == nil || a.localDbManager == nil {
		return FolderComparisonData{}, errCompareLibraryNotLoaded
	}

	settingsObj, err := settings.ReadSettings(a.baseFolder)
	if err != nil {
		return FolderComparisonData{}, fmt.Errorf("load settings: %w", err)
	}
	libraryFolders := append([]string{settingsObj.Paths.LibraryFolder}, settingsObj.Paths.ScanFolders...)
	overlaps, err := process.FolderOverlaps(folder, libraryFolders)
	if err != nil {
		// The warning is advisory; the read-only comparison can still run.
		a.sugarLogger.Warnf("Unable to check whether %q overlaps the library folders: %v", folder, err)
		overlaps = []process.FolderOverlap{}
	}

	scanned, err := a.localDbManager.ScanFoldersTransient([]string{folder}, progressReporter{app: a}, settingsObj.Scan.Recursive)
	if err != nil {
		return FolderComparisonData{}, fmt.Errorf("scan %q: %w", folder, err)
	}
	comparison := process.CompareFolderToLibrary(scanned, a.state.localDB, a.state.switchDB, process.FolderCompareOptions{
		AllowUnicode:       settingsObj.Organization.AllowUnicodeFileNames,
		TitleNameOverrides: settingsObj.TitleNameOverrides,
	})

	if settingsObj.Paths.LastCompareFolder != folder {
		updated := normalizeSettings(*settingsObj)
		updated.Paths.LastCompareFolder = folder
		if err := settings.SaveSettingsWithError(&updated, a.baseFolder); err != nil {
			// The comparison is still valid; only the pre-fill is lost.
			a.sugarLogger.Warnf("Unable to remember compare folder %q: %v", folder, err)
		}
	}

	return folderComparisonData(folder, scanned.NumFiles, comparison, overlaps, a.state.switchDB), nil
}

func folderComparisonData(folder string, numFiles int, comparison process.FolderComparison, overlaps []process.FolderOverlap, titles *db.SwitchTitlesDB) FolderComparisonData {
	data := FolderComparisonData{
		Folder:   folder,
		NumFiles: numFiles,
		Rows:     make([]FolderComparisonRow, 0, len(comparison.Rows)),
		Summary: FolderComparisonSummary{
			BaseGames:            comparison.Summary.BaseGames,
			New:                  comparison.Summary.New,
			InLibrary:            comparison.Summary.InLibrary,
			IgnoredUpdatesAndDLC: comparison.Summary.IgnoredUpdatesAndDLC,
			Skipped:              comparison.Summary.Skipped,
		},
		Overlaps: make([]FolderOverlap, 0, len(overlaps)),
	}
	for _, row := range comparison.Rows {
		item := FolderComparisonRow{
			Status:       string(row.Status),
			Name:         row.Name,
			TitleId:      row.TitleID,
			Format:       row.Format,
			FileSize:     row.Size,
			Path:         row.Path,
			LibraryPath:  row.LibraryPath,
			MultiContent: row.MultiContent,
			IsSplit:      row.IsSplit,
		}
		if titles != nil {
			if title := titles.TitlesMap[strings.TrimSuffix(row.TitleID, "000")]; title != nil {
				item.Icon = title.Attributes.IconUrl
				item.Region = title.Attributes.Region
			}
		}
		data.Rows = append(data.Rows, item)
	}
	for _, overlap := range overlaps {
		data.Overlaps = append(data.Overlaps, FolderOverlap{Kind: string(overlap.Kind), LibraryFolder: overlap.LibraryFolder})
	}
	return data
}
