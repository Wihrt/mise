package shell

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProgramsHas(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "semble"), []byte("#!/bin/sh\n"), 0o755); err != nil { //nolint:gosec // G306: a fake executable
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	programs := NewPrograms()
	if !programs.Has("semble") {
		t.Error("Has(semble) = false with semble on the PATH, want true")
	}
	if programs.Has("absent-program") {
		t.Error("Has(absent-program) = true with no such program on the PATH, want false")
	}
}
