package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trembon/switch-library-manager/backend/db"
	"github.com/trembon/switch-library-manager/backend/process"
	"github.com/trembon/switch-library-manager/backend/settings"
	"go.uber.org/zap"
)

type compareFixture struct {
	base      string
	library   string
	downloads string
	app       *App
}

func newCompareFixture(t *testing.T) compareFixture {
	t.Helper()
	base := t.TempDir()
	fixture := compareFixture{base: base, library: filepath.Join(base, "library"), downloads: filepath.Join(base, "downloads")}
	files := map[string][]string{
		fixture.library: {
			"Owned Game [0100000000010000][v0].nsp",
			"Partial Update [0100000000020800][v65536].nsp",
		},
		fixture.downloads: {
			"Owned Copy [0100000000010000][v0].xci",
			"Partial Base [0100000000020000][v0].nsp",
			"Brand New [0100000000030000][v0].nsz",
			"Some DLC [0100000000041001][v0].nsp",
			"notes.txt",
		},
	}
	for folder, names := range files {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			if err := os.WriteFile(filepath.Join(folder, name), []byte("synthetic"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := settings.SaveSettingsWithError(&settings.AppSettings{
		Paths:              settings.PathSettings{LibraryFolder: fixture.library, ScanFolders: []string{}},
		Scan:               settings.ScanSettings{Recursive: true, IgnoreFileTypes: []string{}},
		TitleNameOverrides: map[string]string{"0100000000030000": "Custom New Name"},
	}, base); err != nil {
		t.Fatal(err)
	}
	manager, err := db.NewLocalSwitchDBManager(base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(manager.Close)
	fixture.app = &App{
		baseFolder:     base,
		localDbManager: manager,
		sugarLogger:    zap.NewNop().Sugar(),
		state: State{switchDB: &db.SwitchTitlesDB{TitlesMap: map[string]*db.SwitchTitle{
			"0100000000010": {Attributes: db.TitleAttributes{Id: "0100000000010000", Name: "Owned Catalog", IconUrl: "https://example.invalid/owned.png", Region: "EU"}},
		}}},
	}
	return fixture
}

func (f compareFixture) loadLibrary(t *testing.T) LocalLibraryData {
	t.Helper()
	library, err := f.app.RescanLibrary(false)
	if err != nil {
		t.Fatal(err)
	}
	return library
}

func TestCompareFolderListsBaseGamesWithoutChangingLibrary(t *testing.T) {
	fixture := newCompareFixture(t)
	before := fixture.loadLibrary(t)

	got, err := fixture.app.CompareFolder("  " + fixture.downloads + string(filepath.Separator) + "  ")
	if err != nil {
		t.Fatal(err)
	}
	if got.Folder != fixture.downloads || got.NumFiles != 5 || len(got.Overlaps) != 0 {
		t.Fatalf("comparison header: folder=%q files=%d overlaps=%#v", got.Folder, got.NumFiles, got.Overlaps)
	}
	wantSummary := FolderComparisonSummary{BaseGames: 3, New: 2, InLibrary: 1, IgnoredUpdatesAndDLC: 1, Skipped: 1}
	if got.Summary != wantSummary {
		t.Fatalf("summary = %#v, want %#v", got.Summary, wantSummary)
	}
	rows := map[string]FolderComparisonRow{}
	for _, row := range got.Rows {
		rows[row.TitleId] = row
	}
	owned := rows["0100000000010000"]
	if owned.Status != "in_library" || owned.Name != "Owned Catalog" || owned.Format != "xci" || owned.FileSize != int64(len("synthetic")) ||
		owned.Icon == "" || owned.Region != "EU" || owned.LibraryPath != filepath.Join(fixture.library, "Owned Game [0100000000010000][v0].nsp") {
		t.Fatalf("owned row = %#v", owned)
	}
	// The library has only an update for this game.
	if partial := rows["0100000000020000"]; partial.Status != "new" || partial.LibraryPath != "" {
		t.Fatalf("partial row = %#v", partial)
	}
	if brandNew := rows["0100000000030000"]; brandNew.Status != "new" || brandNew.Name != "Custom New Name" || brandNew.Format != "nsz" {
		t.Fatalf("new row = %#v", brandNew)
	}

	stored, err := settings.ReadSettings(fixture.base)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Paths.LastCompareFolder != fixture.downloads {
		t.Fatalf("last_compare_folder = %q, want %q", stored.Paths.LastCompareFolder, fixture.downloads)
	}

	// Neither the loaded library nor its stored snapshot gained the compared files.
	if fixture.app.state.localDB.TitlesMap["0100000000030"] != nil {
		t.Fatal("compare scan replaced the loaded library")
	}
	after, err := fixture.app.UpdateLocalLibrary(false)
	if err != nil {
		t.Fatal(err)
	}
	if after.NumFiles != before.NumFiles || len(after.LibraryData) != len(before.LibraryData) {
		t.Fatalf("library snapshot changed: before files=%d rows=%d, after files=%d rows=%d",
			before.NumFiles, len(before.LibraryData), after.NumFiles, len(after.LibraryData))
	}
}

func TestCompareFolderWarnsWhenFolderOverlapsLibrary(t *testing.T) {
	fixture := newCompareFixture(t)
	fixture.loadLibrary(t)

	got, err := fixture.app.CompareFolder(fixture.library)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Overlaps) != 1 || got.Overlaps[0].Kind != "same" || got.Overlaps[0].LibraryFolder != fixture.library {
		t.Fatalf("overlaps = %#v", got.Overlaps)
	}
	if got.Summary.BaseGames != 1 || got.Summary.InLibrary != 1 {
		t.Fatalf("library compared with itself: %#v", got.Summary)
	}

	got, err = fixture.app.CompareFolder(fixture.base)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Overlaps) != 1 || got.Overlaps[0].Kind != "contains" {
		t.Fatalf("parent folder overlaps = %#v", got.Overlaps)
	}
}

func TestCompareFolderRejectsBadFoldersAndUnloadedLibrary(t *testing.T) {
	fixture := newCompareFixture(t)
	notAFolder := filepath.Join(fixture.downloads, "notes.txt")
	for name, folder := range map[string]string{
		"empty":        "   ",
		"relative":     "downloads",
		"missing":      filepath.Join(fixture.base, "missing"),
		"not a folder": notAFolder,
	} {
		if _, err := fixture.app.CompareFolder(folder); err == nil {
			t.Fatalf("%s: CompareFolder(%q) succeeded", name, folder)
		}
	}

	// The folder is valid, but no library scan has run yet.
	_, err := fixture.app.CompareFolder(fixture.downloads)
	if err == nil || !strings.Contains(err.Error(), "library is not loaded") {
		t.Fatalf("unloaded library: err = %v", err)
	}
	stored, err := settings.ReadSettings(fixture.base)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Paths.LastCompareFolder != "" {
		t.Fatalf("failed compare remembered %q", stored.Paths.LastCompareFolder)
	}
	if !applicationMutexAvailable(fixture.app) {
		t.Fatal("CompareFolder left the state mutex locked")
	}
}

func TestFolderComparisonJSONContract(t *testing.T) {
	data, err := json.Marshal(FolderComparisonData{
		Folder: "/downloads",
		Rows: []FolderComparisonRow{{
			Status: "in_library", Name: "Game", TitleId: "0100000000010000", Format: "nsp", FileSize: 9,
			Path: "/downloads/game.nsp", LibraryPath: "/library/game.nsp", MultiContent: true,
		}},
		Summary:  FolderComparisonSummary{BaseGames: 1, InLibrary: 1, IgnoredUpdatesAndDLC: 2, Skipped: 3},
		Overlaps: []FolderOverlap{{Kind: "inside", LibraryFolder: "/library"}},
		NumFiles: 6,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"folder":"/downloads","rows":[{"status":"in_library","name":"Game","titleId":"0100000000010000","icon":"","region":"","format":"nsp","file_size":9,"path":"/downloads/game.nsp","library_path":"/library/game.nsp","multi_content":true,"is_split":false}],"summary":{"base_games":1,"new":0,"in_library":1,"ignored_updates_dlc":2,"skipped":3},"overlaps":[{"kind":"inside","library_folder":"/library"}],"num_files":6}`
	if string(data) != want {
		t.Fatalf("JSON = %s\nwant   %s", data, want)
	}

	empty, err := json.Marshal(folderComparisonData("/empty", 0, process.FolderComparison{}, nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(empty), `"rows":[]`) || !strings.Contains(string(empty), `"overlaps":[]`) {
		t.Fatalf("empty comparison must send empty lists, got %s", empty)
	}
}
