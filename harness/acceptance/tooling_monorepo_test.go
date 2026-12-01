package acceptance

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestOUT010_MonorepoIsJudgedFolderByFolder(t *testing.T) {
	dir := monorepoTooled(t, []string{"billing", "orders"}, map[string]string{"orders": "mutation"})
	for _, d := range []string{dir, filepath.Join(dir, "orders")} {
		_, out, errOut := runBoth(t, d, []string{"MISE_TRUSTED_CONFIG_PATHS=" + dir, "MISE_YES=1"}, "mise", "tasks", "ls")
		t.Logf("mise tasks ls in %s:\n%s%s", d, out, errOut)
	}

	code, out := tooling(t, dir)

	var untooled int
	for _, l := range lines(out) {
		if !strings.HasPrefix(l, "MISSING") {
			continue
		}
		if strings.Contains(l, "orders") {
			untooled++
		}
		if strings.Contains(l, "billing") {
			t.Errorf("MISSING line carries the other service: %q", l)
		}
	}
	if untooled == 0 {
		t.Errorf("no MISSING line carries the folder orders:\n%s", out)
	}
	ends(t, code, out, 1, "FAIL")
}

func TestOUT012_AFolderOutsideConfigRootsIsReported(t *testing.T) {
	dir := monorepoTooled(t, []string{"billing", "orders"}, nil)
	mutate(t, dir, func(dir string) {
		write(t, filepath.Join(dir, "extra", "stack.toml"), "[project]\nlanguages = []\nlayout = \"single\"\npackages = []\n")
	})

	code, out := tooling(t, dir)

	found := false
	for _, l := range lines(out) {
		found = found || (strings.HasPrefix(l, "MISSING") && strings.Contains(l, "extra") && strings.Contains(l, "config_roots"))
	}
	if !found {
		t.Errorf("no MISSING line carries the folder extra and config_roots:\n%s", out)
	}
	ends(t, code, out, 1, "FAIL")
}
