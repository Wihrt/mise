package github

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// fakeGh puts a gh that prints the content of its answer file on the PATH.
func fakeGh(t *testing.T, answer string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "answer"), []byte(answer), 0o600); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\ncat \"$(dirname \"$0\")/answer\"\n"
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: a test executable
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestWasHeadAnswersTheHighestNumberWithItsMergeDate(t *testing.T) {
	fakeGh(t, `[{"number":3,"state":"MERGED","mergedAt":"2026-12-01T10:00:00Z","baseRefName":"main"},`+
		`{"number":7,"state":"OPEN","mergedAt":null,"baseRefName":"main"},`+
		`{"number":9,"state":"MERGED","mergedAt":"2026-12-01T11:00:00Z","baseRefName":"main","isCrossRepository":true},`+
		`{"number":5,"state":"MERGED","mergedAt":"2026-12-01T09:00:00Z","baseRefName":"main"}`+
		`]`)
	got, found, err := NewForge(t.TempDir(), domain.Timing{}).WasHead("feat/a")
	if err != nil || !found {
		t.Fatalf("found %v, err %v", found, err)
	}
	if got.Number != 7 || !got.Open || !got.MergedAt.IsZero() {
		t.Errorf("got #%d merged %v, want #7 not merged", got.Number, got.MergedAt)
	}
}

func TestWasHeadReadsTheMergeDate(t *testing.T) {
	fakeGh(t, `[{"number":3,"state":"MERGED","mergedAt":"2026-12-01T10:00:00Z"}]`)
	got, _, err := NewForge(t.TempDir(), domain.Timing{}).WasHead("feat/a")
	if err != nil {
		t.Fatal(err)
	}
	if got.Open {
		t.Error("a merged request is not open")
	}
	if want := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC); !got.MergedAt.Equal(want) {
		t.Errorf("MergedAt = %v, want %v", got.MergedAt, want)
	}
}

func TestWasHeadFindsNothingWhenOnlyForksMatch(t *testing.T) {
	fakeGh(t, `[{"number":3,"state":"MERGED","isCrossRepository":true}]`)
	if _, found, err := NewForge(t.TempDir(), domain.Timing{}).WasHead("feat/a"); err != nil || found {
		t.Errorf("found %v, err %v", found, err)
	}
}

func TestDefaultIsWhatGhSays(t *testing.T) {
	fakeGh(t, "trunk\n")
	got, err := NewForge(t.TempDir(), domain.Timing{}).Default()
	if err != nil || got != "trunk" {
		t.Errorf("got %q, %v", got, err)
	}
}
