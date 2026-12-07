package acceptance

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	out, err := exec.CommandContext(context.Background(), "git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// archiveEntries returns the names of the entries of a .tar.gz archive.
func archiveEntries(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path) //nolint:gosec // path built by the test
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var names []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return names
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, strings.TrimPrefix(h.Name, "./"))
	}
}

func TestREL001_BuildProducesArchivesAndChecksums(t *testing.T) {
	root := repoRoot(t)
	dist := filepath.Join(root, "dist")
	_ = os.RemoveAll(dist)
	t.Cleanup(func() { _ = os.RemoveAll(dist) })
	if err := os.MkdirAll(dist, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "stray.txt"), []byte("stray"), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(context.Background(), "mise", "run", "build:release", "v9.9.9")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("mise run build:release v9.9.9: %v\n%s", err, out)
	}

	archives := []string{
		"harness_9.9.9_linux_amd64.tar.gz",
		"harness_9.9.9_linux_arm64.tar.gz",
		"harness_9.9.9_darwin_amd64.tar.gz",
		"harness_9.9.9_darwin_arm64.tar.gz",
	}
	entries, err := os.ReadDir(dist)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	want := append(slices.Clone(archives), "checksums.txt")
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("dist/ = %v, want exactly %v", got, want)
	}

	sum := exec.CommandContext(context.Background(), "sha256sum", "-c", "checksums.txt")
	sum.Dir = dist
	if out, err := sum.CombinedOutput(); err != nil {
		t.Fatalf("sha256sum -c checksums.txt: %v\n%s", err, out)
	} else {
		for _, a := range archives {
			if !strings.Contains(string(out), a+": OK") {
				t.Errorf("sha256sum did not report %s OK:\n%s", a, out)
			}
		}
	}

	for _, a := range archives {
		if names := archiveEntries(t, filepath.Join(dist, a)); !slices.Equal(names, []string{"harness"}) {
			t.Errorf("%s contains %v, want only harness", a, names)
		}
	}

	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skipf("running the linux/amd64 binary needs a linux/amd64 machine, this one is %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	extract := t.TempDir()
	tarCmd := exec.CommandContext(context.Background(), "tar", "-xzf", filepath.Join(dist, archives[0]), "-C", extract) //nolint:gosec // paths built by the test
	if out, err := tarCmd.CombinedOutput(); err != nil {
		t.Fatalf("tar -xzf: %v\n%s", err, out)
	}
	out, err := exec.CommandContext(context.Background(), filepath.Join(extract, "harness"), "version").Output() //nolint:gosec // binary extracted by the test
	if err != nil {
		t.Fatalf("harness version: %v", err)
	}
	if !strings.Contains(string(out), "v9.9.9") {
		t.Errorf("harness version = %q, want v9.9.9", out)
	}
}

func TestREL002_UnversionedBinaryReportsDev(t *testing.T) {
	out, err := exec.CommandContext(context.Background(), harness, "version").Output()
	if err != nil {
		t.Fatalf("harness version: %v", err)
	}
	if strings.TrimSpace(string(out)) != "dev" {
		t.Errorf("harness version = %q, want dev", out)
	}
}
