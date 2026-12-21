package acceptance

import (
	"path/filepath"
	"strings"
	"testing"
)

// [OCB-024]
func TestOCB024_PolicyOpeningAParentOfTheHomeIsRefused(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home", "user")
	mkdir(t, home)
	env := []string{"HOME=" + home}
	policy := func(read, write string) string {
		return "[network]\nhosts = [\"github.com\"]\n\n[filesystem]\nread = [" + read + "]\nwrite = [" + write + "]\n\n[sockets]\ndocker = false\n"
	}
	const okRead, okWrite = `"~/.config/mise"`, `"~/.cache/opencode"`

	ok := filepath.Join(home, "ok.toml")
	write(t, ok, policy(okRead, okWrite))
	if code, out := run(t, home, env, harness, "lint", "barrier", "--policy", ok); code != 0 {
		t.Fatalf("conforming policy: exit %d, want 0:\n%s", code, out)
	}

	parents := []struct{ label, path string }{{"root", "/"}, {"home", filepath.Join(root, "home")}}
	for _, pp := range parents {
		parent := pp.path
		q := `"` + parent + `"`
		cases := []struct{ name, read, write string }{
			{"read", okRead + ", " + q, okWrite},
			{"write", okRead, okWrite + ", " + q},
		}
		for _, c := range cases {
			t.Run(c.name+"-"+pp.label, func(t *testing.T) {
				p := filepath.Join(home, c.name+pp.label+".toml")
				write(t, p, policy(c.read, c.write))
				code, out := run(t, home, env, harness, "lint", "barrier", "--policy", p)
				if code == 0 {
					t.Errorf("exit 0, want a failure:\n%s", out)
				}
				if !strings.Contains(out, parent) {
					t.Errorf("output does not name %q:\n%s", parent, out)
				}
			})
		}
	}
}
