package app

type Pair struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type LocalLibraryData struct {
	LibraryData []LibraryTemplateData `json:"library_data"`
	Issues      []Pair                `json:"issues"`
	NumFiles    int                   `json:"num_files"`
}

type OrganizationResult struct {
	Status        string           `json:"status"`
	ConflictCount int              `json:"conflict_count"`
	Library       LocalLibraryData `json:"library"`
}

type SwitchTitle struct {
	Name        string `json:"name"`
	TitleId     string `json:"titleId"`
	Icon        string `json:"icon"`
	Region      string `json:"region"`
	ReleaseDate string `json:"release_date"`
	TitleMetadata
}

// TitleMetadata is optional catalog information shown in extra table columns.
// List values are sent as received; the frontend joins them for display.
type TitleMetadata struct {
	Publisher     string   `json:"publisher"`
	Genres        []string `json:"genres"`
	Languages     []string `json:"languages"`
	Players       int      `json:"players"`
	AgeRating     int      `json:"age_rating"`
	RatingContent []string `json:"rating_content"`
}

type LibraryTemplateData struct {
	Id      int    `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Dlc     string `json:"dlc"`
	TitleId string `json:"titleId"`
	Path    string `json:"path"`
	Icon    string `json:"icon"`
	Update  int    `json:"update"`
	Region  string `json:"region"`
	Type    string `json:"type"`
	// UpdateID is the title ID of the installed update, empty without one.
	UpdateID string `json:"update_id"`
	// FileSize is the base file's size in bytes; zero when it is unknown,
	// such as for split files.
	FileSize    int64  `json:"file_size"`
	ReleaseDate string `json:"release_date"`
	TitleMetadata
}

type ProgressUpdate struct {
	Curr    int    `json:"curr"`
	Total   int    `json:"total"`
	Message string `json:"message"`
}

type OrganizationPreview struct {
	RootFolder string                     `json:"root_folder"`
	Entries    []OrganizationPreviewEntry `json:"entries"`
}

type OrganizationPreviewEntry struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
}

// FolderComparisonData is the Compare tab's result for one folder.
type FolderComparisonData struct {
	Folder   string                  `json:"folder"`
	Rows     []FolderComparisonRow   `json:"rows"`
	Summary  FolderComparisonSummary `json:"summary"`
	Overlaps []FolderOverlap         `json:"overlaps"`
	// NumFiles is the number of files found in the folder.
	NumFiles int `json:"num_files"`
}

// FolderComparisonRow is one base game found in the compared folder.
type FolderComparisonRow struct {
	// Status is "new" or "in_library".
	Status  string `json:"status"`
	Name    string `json:"name"`
	TitleId string `json:"titleId"`
	Icon    string `json:"icon"`
	Region  string `json:"region"`
	// Format is nsp, nsz, xci or xcz, or empty when unknown.
	Format string `json:"format"`
	// FileSize is in bytes; zero when unknown, such as for split files.
	FileSize int64  `json:"file_size"`
	Path     string `json:"path"`
	// LibraryPath is the library's copy, set only for "in_library" rows.
	LibraryPath  string `json:"library_path"`
	MultiContent bool   `json:"multi_content"`
	IsSplit      bool   `json:"is_split"`
}

// FolderComparisonSummary counts every file in the folder once.
type FolderComparisonSummary struct {
	BaseGames            int `json:"base_games"`
	New                  int `json:"new"`
	InLibrary            int `json:"in_library"`
	IgnoredUpdatesAndDLC int `json:"ignored_updates_dlc"`
	Skipped              int `json:"skipped"`
}

// FolderOverlap is a library or scan folder that overlaps the compared
// folder. Kind is "same", "inside" (the compared folder is inside it) or
// "contains" (it is inside the compared folder).
type FolderOverlap struct {
	Kind          string `json:"kind"`
	LibraryFolder string `json:"library_folder"`
}
