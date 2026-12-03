package process

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/trembon/switch-library-manager/backend/db"
)

// FolderCompareStatus says whether a base game found in a compare folder is
// already in the library.
type FolderCompareStatus string

const (
	FolderCompareNew       FolderCompareStatus = "new"
	FolderCompareInLibrary FolderCompareStatus = "in_library"
)

// FolderCompareOptions holds the naming settings used for the rows.
type FolderCompareOptions struct {
	AllowUnicode       bool
	TitleNameOverrides map[string]string
}

// FolderCompareRow is one base game found in the compare folder.
type FolderCompareRow struct {
	Status FolderCompareStatus
	// TitleID is the lowercase base title ID (ending in 000).
	TitleID string
	Name    string
	// Format is the container type in lowercase (nsp, nsz, xci, xcz), or
	// empty when it cannot be told from the name.
	Format string
	// Size is the file size in bytes, or 0 for split files, whose parts are
	// not summed.
	Size         int64
	Path         string
	MultiContent bool
	IsSplit      bool
	// LibraryPath is the library's base file for this game, set only when
	// Status is FolderCompareInLibrary.
	LibraryPath string
}

// FolderComparisonSummary counts every physical file in the compare folder
// exactly once: as a listed base game, as an ignored update/DLC file, or as
// skipped.
type FolderComparisonSummary struct {
	BaseGames int
	New       int
	InLibrary int
	// IgnoredUpdatesAndDLC counts files that hold only updates or DLC.
	IgnoredUpdatesAndDLC int
	// Skipped counts unsupported, unreadable, unrecognised and duplicate files.
	Skipped int
}

// FolderComparison is the result of comparing a scanned folder with the
// library. Rows are sorted by name, then title ID.
type FolderComparison struct {
	Rows    []FolderCompareRow
	Summary FolderComparisonSummary
}

// CompareFolderToLibrary lists the base games found in folder and marks each
// as new or already in library. A library title counts as present only when
// its base exists; a game the library has only updates or DLC for is new.
// It reads only the given models and never touches the file system.
func CompareFolderToLibrary(folder, library *db.LocalSwitchFilesDB, titles *db.SwitchTitlesDB, options FolderCompareOptions) FolderComparison {
	result := FolderComparison{Rows: []FolderCompareRow{}}
	if folder == nil {
		return result
	}

	listed := map[db.ExtendedFileInfo]struct{}{}
	contentOnly := map[db.ExtendedFileInfo]struct{}{}

	for prefix, game := range folder.TitlesMap {
		if game == nil {
			continue
		}
		for _, update := range game.Updates {
			contentOnly[update.ExtendedInfo] = struct{}{}
		}
		for _, dlc := range game.Dlc {
			contentOnly[dlc.ExtendedInfo] = struct{}{}
		}
		if !game.BaseExist {
			continue
		}
		listed[game.File.ExtendedInfo] = struct{}{}
		result.Rows = append(result.Rows, compareRow(prefix, game, library, titles, options))
	}

	// A file that holds a base game is listed, even if it also holds updates
	// or DLC, so it is not counted again as ignored.
	for file := range listed {
		delete(contentOnly, file)
	}
	result.Summary.IgnoredUpdatesAndDLC = len(contentOnly)
	for file := range folder.Skipped {
		_, isListed := listed[file]
		_, isContent := contentOnly[file]
		if !isListed && !isContent {
			result.Summary.Skipped++
		}
	}

	for _, row := range result.Rows {
		if row.Status == FolderCompareInLibrary {
			result.Summary.InLibrary++
		} else {
			result.Summary.New++
		}
	}
	result.Summary.BaseGames = len(result.Rows)

	sort.SliceStable(result.Rows, func(i, j int) bool {
		left, right := strings.ToLower(result.Rows[i].Name), strings.ToLower(result.Rows[j].Name)
		if left != right {
			return left < right
		}
		return result.Rows[i].TitleID < result.Rows[j].TitleID
	})
	return result
}

func compareRow(prefix string, game *db.SwitchGameFiles, library *db.LocalSwitchFilesDB, titles *db.SwitchTitlesDB, options FolderCompareOptions) FolderCompareRow {
	baseID := strings.ToLower(prefix) + "000"
	var remote *db.SwitchTitle
	if titles != nil {
		remote = titles.TitlesMap[strings.ToLower(prefix)]
	}
	file := game.File.ExtendedInfo
	row := FolderCompareRow{
		Status:       FolderCompareNew,
		TitleID:      baseID,
		Name:         db.GameName(baseID, db.ResolveGameTitleName(remote, game, options.AllowUnicode), options.TitleNameOverrides),
		Format:       containerFormat(file, game.IsSplit),
		Path:         filepath.Join(file.BaseFolder, file.FileName),
		MultiContent: game.MultiContent,
		IsSplit:      game.IsSplit,
	}
	if !game.IsSplit && !file.IsDir && file.Size > 0 {
		row.Size = file.Size
	}
	if libraryGame := libraryBase(library, prefix); libraryGame != nil {
		row.Status = FolderCompareInLibrary
		row.LibraryPath = filepath.Join(libraryGame.File.ExtendedInfo.BaseFolder, libraryGame.File.ExtendedInfo.FileName)
	}
	return row
}

// libraryBase returns the library's record for prefix when it has a base game.
func libraryBase(library *db.LocalSwitchFilesDB, prefix string) *db.SwitchGameFiles {
	if library == nil {
		return nil
	}
	game := library.TitlesMap[strings.ToLower(prefix)]
	if game == nil || !game.BaseExist {
		return nil
	}
	return game
}

var containerFormats = map[string]struct{}{"nsp": {}, "nsz": {}, "xci": {}, "xcz": {}}

// containerFormat names the container type from the file name. A split
// file's first part ends in 00, as in "Game.nsp.00" or "Game.nsp/00", so the
// name before the part number, then the enclosing folder, is checked.
func containerFormat(file db.ExtendedFileInfo, isSplit bool) string {
	candidates := []string{file.FileName}
	if isSplit {
		candidates = []string{
			strings.TrimSuffix(strings.TrimSuffix(file.FileName, "00"), "."),
			filepath.Base(filepath.Clean(file.BaseFolder)),
		}
	}
	for _, name := range candidates {
		format := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
		if _, ok := containerFormats[format]; ok {
			return format
		}
	}
	return ""
}

// FolderOverlapKind describes how a compare folder overlaps a library folder.
type FolderOverlapKind string

const (
	// FolderOverlapSame means the compare folder is the library folder.
	FolderOverlapSame FolderOverlapKind = "same"
	// FolderOverlapInside means the compare folder is inside a library folder.
	FolderOverlapInside FolderOverlapKind = "inside"
	// FolderOverlapContains means a library folder is inside the compare folder.
	FolderOverlapContains FolderOverlapKind = "contains"
)

// FolderOverlap is one library folder that overlaps the compare folder.
type FolderOverlap struct {
	Kind          FolderOverlapKind
	LibraryFolder string
}

// FolderOverlaps reports the library folders (the library folder and scan
// folders) that are equal to, contain, or lie inside the compare folder.
// Paths are compared after making them absolute and, where the volume is
// usually case-insensitive (macOS, Windows), case-folded; symbolic links are
// resolved. Empty library folders are ignored.
func FolderOverlaps(compareFolder string, libraryFolders []string) ([]FolderOverlap, error) {
	overlaps := []FolderOverlap{}
	if strings.TrimSpace(compareFolder) == "" {
		return overlaps, nil
	}
	seen := map[string]struct{}{}
	for _, libraryFolder := range libraryFolders {
		if strings.TrimSpace(libraryFolder) == "" {
			continue
		}
		key, err := organizationPathKey(libraryFolder)
		if err != nil {
			return nil, fmt.Errorf("resolve library folder %q: %w", libraryFolder, err)
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}

		inside, err := organizationPathWithin(libraryFolder, compareFolder)
		if err != nil {
			return nil, err
		}
		contains, err := organizationPathWithin(compareFolder, libraryFolder)
		if err != nil {
			return nil, err
		}
		switch {
		case inside && contains:
			overlaps = append(overlaps, FolderOverlap{Kind: FolderOverlapSame, LibraryFolder: libraryFolder})
		case inside:
			overlaps = append(overlaps, FolderOverlap{Kind: FolderOverlapInside, LibraryFolder: libraryFolder})
		case contains:
			overlaps = append(overlaps, FolderOverlap{Kind: FolderOverlapContains, LibraryFolder: libraryFolder})
		}
	}
	return overlaps, nil
}
