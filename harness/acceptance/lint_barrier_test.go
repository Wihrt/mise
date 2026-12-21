package acceptance

import (
	"path/filepath"
	"strings"
	"testing"
)

// [OCB-002]
func TestOCB002_WeakenedPolicyIsRefused(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	env := []string{"HOME=" + home}
	policy := func(hosts, write string) string {
		return "[network]\nhosts = [" + hosts + "]\n\n[filesystem]\nread = [\"~/.config/mise\"]\nwrite = [" + write + "]\n\n[sockets]\ndocker = false\n"
	}
	const okHosts = `"github.com"`
	const okWrite = `"~/.cache/opencode"`

	conforming := filepath.Join(home, "ok.toml")
	write(t, conforming, policy(okHosts, okWrite))
	if code, out := run(t, home, env, harness, "lint", "barrier", "--policy", conforming); code != 0 {
		t.Fatalf("conforming policy: exit %d, want 0:\n%s", code, out)
	}

	weakened := []struct{ name, hosts, write, named string }{
		{"home-writable", okHosts, okWrite + `, "~"`, "~"},
		{"mise-writable", okHosts, okWrite + `, "~/.config/mise"`, "~/.config/mise"},
		{"wildcard-host", okHosts + `, "*"`, okWrite, "*"},
	}
	for _, w := range weakened {
		t.Run(w.name, func(t *testing.T) {
			p := filepath.Join(home, w.name+".toml")
			write(t, p, policy(w.hosts, w.write))
			code, out := run(t, home, env, harness, "lint", "barrier", "--policy", p)
			if code == 0 {
				t.Errorf("exit 0, want a failure:\n%s", out)
			}
			if !strings.Contains(out, w.named) {
				t.Errorf("output does not name %q:\n%s", w.named, out)
			}
		})
	}
}
