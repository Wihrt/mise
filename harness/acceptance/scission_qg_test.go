package acceptance

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// [FAB-013]
func TestFAB013_MovedValidationOnlyExistsInQg(t *testing.T) {
	dir := gitRepo(t, files{
		"docs/superpowers/specs/x-design.md": crtSpec("ABC-001"),
		"TESTS.md":                           crtRegistryHead,
	})

	code, out, errOut := runBoth(t, dir, nil, harness, "criteria", "--repo", ".")
	if code == 0 {
		t.Errorf("harness criteria: exit 0, want a refusal\n%s%s", out, errOut)
	}
	if !strings.Contains(errOut, "usage:") {
		t.Errorf("harness criteria: no usage text on stderr:\n%s", errOut)
	}
	if naming(out+errOut, "ABC-001") {
		t.Errorf("harness criteria rendered a verdict:\n%s%s", out, errOut)
	}

	code, out, errOut = runBoth(t, dir, nil, qg, "criteria", "--repo", ".")
	crtWantExit(t, code, 1, out+errOut)
	if !naming(out, "ABC-001") {
		t.Errorf("qg criteria: no line names ABC-001:\n%s%s", out, errOut)
	}
}

// [FAB-014]
func TestFAB014_EachBinaryOfTheReleaseReportsItsVersion(t *testing.T) {
	const version = "9.8.7"
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	rel := filepath.Join(t.TempDir(), "release")
	if code, out := run(t, root, nil, "mise", "run", "build:release", "v"+version, rel); code != 0 {
		t.Fatalf("mise run build:release: exit %d\n%s", code, out)
	}
	for _, name := range []string{"harness", "qg"} {
		archive := filepath.Join(rel, name+"_"+version+"_"+runtime.GOOS+"_"+runtime.GOARCH+".tar.gz")
		if !exists(archive) {
			t.Errorf("no archive %s", archive)
			continue
		}
		dest := t.TempDir()
		if code, out := run(t, dest, nil, "tar", "-xzf", archive, "-C", dest); code != 0 {
			t.Fatalf("tar %s: exit %d\n%s", archive, code, out)
		}
		code, out := run(t, dest, nil, filepath.Join(dest, name), "version")
		if code != 0 || !strings.Contains(out, version) {
			t.Errorf("%s version: exit %d, output %q, want the release version %s", name, code, out, version)
		}
	}
}
