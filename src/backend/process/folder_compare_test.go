package process

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/trembon/switch-library-manager/backend/db"
	"github.com/trembon/switch-library-manager/backend/switchfs"
)

func compareFile(folder, name string, size int64) db.ExtendedFileInfo {
	return db.ExtendedFileInfo{FileName: name, BaseFolder: folder + string(filepath.Separator), Size: size}
}

func compareRecord(file db.ExtendedFileInfo, titleID string, version int) db.SwitchFileInfo {
	return db.SwitchFileInfo{ExtendedInfo: file, Metadata: &switchfs.ContentMetaAttributes{TitleId: titleID, Version: version}}
}

func compareGame(base *db.SwitchFileInfo) *db.SwitchGameFiles {
	game := &db.SwitchGameFiles{Updates: map[int]db.SwitchFileInfo{}, Dlc: map[string]db.SwitchFileInfo{}}
	if base != nil {
		game.File = *base
		game.BaseExist = true
	}
	return game
}

func compareLocalDB(titles map[string]*db.SwitchGameFiles, skipped map[db.ExtendedFileInfo]db.SkippedFile) *db.LocalSwitchFilesDB {
	if skipped == nil {
		skipped = map[db.ExtendedFileInfo]db.SkippedFile{}
	}
	return &db.LocalSwitchFilesDB{TitlesMap: titles, Skipped: skipped}
}

func rowByID(t *testing.T, comparison FolderComparison, titleID string) FolderCompareRow {
	t.Helper()
	for _, row := range comparison.Rows {
		if row.TitleID == titleID {
			return row
		}
	}
	t.Fatalf("no row for %s in %#v", titleID, comparison.Rows)
	return FolderCompareRow{}
}

func TestCompareFolderToLibraryMarksNewAndInLibrary(t *testing.T) {
	downloads := filepath.Join("downloads")
	library := filepath.Join("library")

	newBase := compareRecord(compareFile(downloads, "New Game [0100000000010000][v0].nsp", 100), "0100000000010000", 0)
	ownedBase := compareRecord(compareFile(downloads, "Owned Game [0100000000020000][v0].xci", 200), "0100000000020000", 0)
	partialBase := compareRecord(compareFile(downloads, "Partial Game [0100000000030000][v0].nsz", 300), "0100000000030000", 0)

	libraryOwned := compareRecord(compareFile(library, "Owned [0100000000020000][v0].nsp", 999), "0100000000020000", 0)
	libraryPartial := compareGame(nil)
	libraryPartial.Updates[65536] = compareRecord(compareFile(library, "Partial Update [0100000000030800][v65536].nsp", 10), "0100000000030800", 65536)
	libraryPartial.Dlc["0100000000031001"] = compareRecord(compareFile(library, "Partial DLC [0100000000031001][v0].nsp", 10), "0100000000031001", 0)

	folderDB := compareLocalDB(map[string]*db.SwitchGameFiles{
		"0100000000010": compareGame(&newBase),
		"0100000000020": compareGame(&ownedBase),
		"0100000000030": compareGame(&partialBase),
	}, nil)
	libraryDB := compareLocalDB(map[string]*db.SwitchGameFiles{
		"0100000000020": compareGame(&libraryOwned),
		"0100000000030": libraryPartial,
	}, nil)

	got := CompareFolderToLibrary(folderDB, libraryDB, nil, FolderCompareOptions{})

	if got.Summary != (FolderComparisonSummary{BaseGames: 3, New: 2, InLibrary: 1}) {
		t.Fatalf("summary = %#v", got.Summary)
	}
	if row := rowByID(t, got, "0100000000010000"); row.Status != FolderCompareNew || row.LibraryPath != "" {
		t.Fatalf("new game row = %#v", row)
	}
	owned := rowByID(t, got, "0100000000020000")
	if owned.Status != FolderCompareInLibrary || owned.LibraryPath != filepath.Join(library, "Owned [0100000000020000][v0].nsp") {
		t.Fatalf("owned game row = %#v", owned)
	}
	if owned.Format != "xci" || owned.Size != 200 || owned.Path != filepath.Join(downloads, "Owned Game [0100000000020000][v0].xci") {
		t.Fatalf("owned game file details = %#v", owned)
	}
	// The library only has an update and DLC for this game, not the base.
	if row := rowByID(t, got, "0100000000030000"); row.Status != FolderCompareNew {
		t.Fatalf("update/DLC-only library game row = %#v", row)
	}
}

func TestCompareFolderToLibraryCountsEveryFileOnce(t *testing.T) {
	downloads := "downloads"

	// One file holding a base, its update and a DLC.
	bundle := compareFile(downloads, "Bundle (1G+1U+1D) [0100000000010000][v0].nsp", 500)
	bundleGame := compareGame(&db.SwitchFileInfo{ExtendedInfo: bundle, Metadata: &switchfs.ContentMetaAttributes{TitleId: "0100000000010000"}})
	bundleGame.MultiContent = true
	bundleGame.Updates[65536] = compareRecord(bundle, "0100000000010800", 65536)
	bundleGame.Dlc["0100000000011001"] = compareRecord(bundle, "0100000000011001", 0)

	// A base plus separate update files, one of them older.
	base := compareRecord(compareFile(downloads, "Game [0100000000020000][v0].nsp", 100), "0100000000020000", 0)
	newUpdate := compareFile(downloads, "Game Update [0100000000020800][v131072].nsp", 10)
	oldUpdate := compareFile(downloads, "Game Update [0100000000020800][v65536].nsp", 10)
	gameWithUpdates := compareGame(&base)
	gameWithUpdates.Updates[131072] = compareRecord(newUpdate, "0100000000020800", 131072)
	gameWithUpdates.Updates[65536] = compareRecord(oldUpdate, "0100000000020800", 65536)

	// Content without a base in the folder.
	dlcOnly := compareGame(nil)
	dlcOnly.Dlc["0100000000031001"] = compareRecord(compareFile(downloads, "DLC [0100000000031001][v0].nsp", 10), "0100000000031001", 0)

	// A base read from its file name after the container could not be read.
	malformed := compareFile(downloads, "Broken [0100000000040000][v0].nsp", 50)
	malformedGame := compareGame(&db.SwitchFileInfo{ExtendedInfo: malformed, Metadata: &switchfs.ContentMetaAttributes{TitleId: "0100000000040000"}})

	duplicateBase := compareFile(downloads, "Game Copy [0100000000020000][v0].nsp", 100)
	unsupported := compareFile(downloads, "readme.txt", 1)
	unreadable := compareFile(downloads, "mystery.nsp", 1)

	folderDB := compareLocalDB(map[string]*db.SwitchGameFiles{
		"0100000000010": bundleGame,
		"0100000000020": gameWithUpdates,
		"0100000000030": dlcOnly,
		"0100000000040": malformedGame,
	}, map[db.ExtendedFileInfo]db.SkippedFile{
		oldUpdate:     {ReasonCode: db.REASON_OLD_UPDATE},
		malformed:     {ReasonCode: db.REASON_MALFORMED_FILE},
		duplicateBase: {ReasonCode: db.REASON_DUPLICATE},
		unsupported:   {ReasonCode: db.REASON_UNSUPPORTED_TYPE},
		unreadable:    {ReasonCode: db.REASON_UNRECOGNISED},
	})

	got := CompareFolderToLibrary(folderDB, compareLocalDB(map[string]*db.SwitchGameFiles{}, nil), nil, FolderCompareOptions{})

	want := FolderComparisonSummary{BaseGames: 3, New: 3, IgnoredUpdatesAndDLC: 3, Skipped: 3}
	if got.Summary != want {
		t.Fatalf("summary = %#v, want %#v", got.Summary, want)
	}
	if row := rowByID(t, got, "0100000000010000"); !row.MultiContent {
		t.Fatalf("multi-content row = %#v", row)
	}
	for _, row := range got.Rows {
		if row.TitleID == "0100000000030000" {
			t.Fatalf("DLC-only game was listed: %#v", row)
		}
	}
}

func TestCompareFolderToLibraryHandlesEmptyAndMissingModels(t *testing.T) {
	for name, folderDB := range map[string]*db.LocalSwitchFilesDB{
		"nil":   nil,
		"empty": compareLocalDB(map[string]*db.SwitchGameFiles{}, nil),
	} {
		got := CompareFolderToLibrary(folderDB, nil, nil, FolderCompareOptions{})
		if got.Rows == nil || len(got.Rows) != 0 || got.Summary != (FolderComparisonSummary{}) {
			t.Fatalf("%s folder: %#v", name, got)
		}
	}

	// Without a loaded library every base game is new.
	base := compareRecord(compareFile("downloads", "Game [0100000000010000][v0].nsp", 1), "0100000000010000", 0)
	folderDB := compareLocalDB(map[string]*db.SwitchGameFiles{"0100000000010": compareGame(&base), "0100000000020": nil}, nil)
	got := CompareFolderToLibrary(folderDB, nil, nil, FolderCompareOptions{})
	if got.Summary != (FolderComparisonSummary{BaseGames: 1, New: 1}) {
		t.Fatalf("nil library: %#v", got.Summary)
	}
}

func TestCompareFolderToLibraryNamesAndSortsRows(t *testing.T) {
	downloads := "downloads"
	catalog := compareRecord(compareFile(downloads, "file-name [0100000000010000][v0].nsp", 1), "0100000000010000", 0)
	override := compareRecord(compareFile(downloads, "Something [0100000000020000][v0].nsp", 1), "0100000000020000", 0)
	fallback := compareRecord(compareFile(downloads, "alpha Game [0100000000030000][v0].nsp", 1), "0100000000030000", 0)
	japanese := compareRecord(compareFile(downloads, "Local Name [0100000000040000][v0].nsp", 1), "0100000000040000", 0)

	folderDB := compareLocalDB(map[string]*db.SwitchGameFiles{
		"0100000000010": compareGame(&catalog),
		"0100000000020": compareGame(&override),
		"0100000000030": compareGame(&fallback),
		"0100000000040": compareGame(&japanese),
	}, nil)
	titles := &db.SwitchTitlesDB{TitlesMap: map[string]*db.SwitchTitle{
		"0100000000010": {Attributes: db.TitleAttributes{Id: "0100000000010000", Name: "Catalog Name"}},
		"0100000000020": {Attributes: db.TitleAttributes{Id: "0100000000020000", Name: "Catalog Override"}},
		"0100000000040": {Attributes: db.TitleAttributes{Id: "0100000000040000", Name: "日本語"}},
	}}
	options := FolderCompareOptions{TitleNameOverrides: map[string]string{"0100000000020000": "Zed Custom"}}

	got := CompareFolderToLibrary(folderDB, nil, titles, options)
	names := []string{}
	for _, row := range got.Rows {
		names = append(names, row.Name)
	}
	if want := "alpha Game,Catalog Name,Local Name,Zed Custom"; strings.Join(names, ",") != want {
		t.Fatalf("names = %v, want %s", names, want)
	}

	options.AllowUnicode = true
	if row := rowByID(t, CompareFolderToLibrary(folderDB, nil, titles, options), "0100000000040000"); row.Name != "日本語" {
		t.Fatalf("unicode catalog name = %q", row.Name)
	}
}

func TestCompareFolderToLibraryReportsFormatAndSplitFiles(t *testing.T) {
	cases := []struct {
		name    string
		file    db.ExtendedFileInfo
		isSplit bool
		format  string
		size    int64
	}{
		{name: "upper-case extension", file: compareFile("downloads", "Game [0100000000010000][v0].XCZ", 7), format: "xcz", size: 7},
		{name: "split with extension in name", file: compareFile("downloads", "Game.xci.00", 7), isSplit: true, format: "xci"},
		{name: "split in container folder", file: compareFile(filepath.Join("downloads", "Game.nsp"), "00", 7), isSplit: true, format: "nsp"},
		{name: "split without known extension", file: compareFile("downloads", "Game00", 7), isSplit: true},
		{name: "directory record", file: db.ExtendedFileInfo{FileName: "odd.nsp", BaseFolder: "downloads", Size: 7, IsDir: true}, format: "nsp"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			game := compareGame(&db.SwitchFileInfo{ExtendedInfo: tc.file, Metadata: &switchfs.ContentMetaAttributes{TitleId: "0100000000010000"}})
			game.IsSplit = tc.isSplit
			folderDB := compareLocalDB(map[string]*db.SwitchGameFiles{"0100000000010": game}, nil)
			row := rowByID(t, CompareFolderToLibrary(folderDB, nil, nil, FolderCompareOptions{}), "0100000000010000")
			if row.Format != tc.format || row.Size != tc.size || row.IsSplit != tc.isSplit {
				t.Fatalf("row = %#v, want format %q size %d split %v", row, tc.format, tc.size, tc.isSplit)
			}
		})
	}
}

func TestFolderOverlapsDetectsSameInsideAndContains(t *testing.T) {
	root := t.TempDir()
	library := filepath.Join(root, "library")
	libraryChild := filepath.Join(library, "incoming")
	scanFolder := filepath.Join(root, "downloads", "games")
	unrelated := filepath.Join(root, "other")
	for _, folder := range []string{libraryChild, scanFolder, unrelated} {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	libraryFolders := []string{library, scanFolder, "", "  "}

	cases := []struct {
		compare string
		want    []FolderOverlap
	}{
		{compare: unrelated, want: []FolderOverlap{}},
		{compare: library, want: []FolderOverlap{{Kind: FolderOverlapSame, LibraryFolder: library}}},
		{compare: library + string(filepath.Separator), want: []FolderOverlap{{Kind: FolderOverlapSame, LibraryFolder: library}}},
		{compare: libraryChild, want: []FolderOverlap{{Kind: FolderOverlapInside, LibraryFolder: library}}},
		{compare: filepath.Join(root, "downloads"), want: []FolderOverlap{{Kind: FolderOverlapContains, LibraryFolder: scanFolder}}},
		{compare: root, want: []FolderOverlap{
			{Kind: FolderOverlapContains, LibraryFolder: library},
			{Kind: FolderOverlapContains, LibraryFolder: scanFolder},
		}},
		{compare: "", want: []FolderOverlap{}},
	}
	for _, tc := range cases {
		got, err := FolderOverlaps(tc.compare, libraryFolders)
		if err != nil {
			t.Fatalf("FolderOverlaps(%q): %v", tc.compare, err)
		}
		if !sameOverlaps(got, tc.want) {
			t.Fatalf("FolderOverlaps(%q) = %#v, want %#v", tc.compare, got, tc.want)
		}
	}

	// A library folder listed twice is reported once.
	got, err := FolderOverlaps(library, []string{library, library + string(filepath.Separator)})
	if err != nil || len(got) != 1 {
		t.Fatalf("duplicate library folders: %#v, %v", got, err)
	}
}

func TestFolderOverlapsFollowsSymlinksAndCase(t *testing.T) {
	root := t.TempDir()
	library := filepath.Join(root, "Library")
	if err := os.MkdirAll(filepath.Join(library, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link-to-library")
	if err := os.Symlink(library, link); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	got, err := FolderOverlaps(filepath.Join(link, "sub"), []string{library})
	if err != nil {
		t.Fatal(err)
	}
	if !sameOverlaps(got, []FolderOverlap{{Kind: FolderOverlapInside, LibraryFolder: library}}) {
		t.Fatalf("symlinked compare folder: %#v", got)
	}

	differentCase := filepath.Join(root, "library")
	got, err = FolderOverlaps(differentCase, []string{library})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		if !sameOverlaps(got, []FolderOverlap{{Kind: FolderOverlapSame, LibraryFolder: library}}) {
			t.Fatalf("case-insensitive platform: %#v", got)
		}
	} else if len(got) != 0 {
		t.Fatalf("case-sensitive platform: %#v", got)
	}
}

func TestFolderOverlapsRejectsInvalidPaths(t *testing.T) {
	if _, err := FolderOverlaps("downloads", []string{"invalid\x00path"}); err == nil {
		t.Fatal("accepted a library folder containing a NUL byte")
	}
}

func sameOverlaps(got, want []FolderOverlap) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
