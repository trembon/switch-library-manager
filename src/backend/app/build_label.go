package app

import "github.com/trembon/switch-library-manager/backend/settings"

// buildLabel identifies the exact build, such as a branch and commit. It is
// empty unless the build sets it:
//
//	wails build -ldflags "-X github.com/trembon/switch-library-manager/backend/app.buildLabel=<label>"
//
// It is kept apart from settings.SLM_VERSION, which the update check compares
// with the published version.
var buildLabel string

func windowTitle() string {
	return windowTitleFor(settings.SLM_VERSION, buildLabel)
}

func windowTitleFor(version, label string) string {
	if label == "" {
		return "Switch Library Manager (" + version + ")"
	}
	return "Switch Library Manager (" + version + " · " + label + ")"
}
