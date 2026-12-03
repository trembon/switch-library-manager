package app

import "testing"

func TestWindowTitleForAddsBuildLabelOnlyWhenSet(t *testing.T) {
	if got, want := windowTitleFor("2.2.0", ""), "Switch Library Manager (2.2.0)"; got != want {
		t.Fatalf("without label: got %q, want %q", got, want)
	}
	if got, want := windowTitleFor("2.2.0", "feature/compare-folder@70fc92a"), "Switch Library Manager (2.2.0 · feature/compare-folder@70fc92a)"; got != want {
		t.Fatalf("with label: got %q, want %q", got, want)
	}
}
