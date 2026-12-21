package acceptance

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func networkPolicy(hosts, read, write []string) string {
	quote := func(l []string) string {
		q := make([]string, len(l))
		for i, s := range l {
			q[i] = `"` + s + `"`
		}
		return "[" + strings.Join(q, ", ") + "]"
	}
	return "[network]\nhosts = " + quote(hosts) + "\n\n[filesystem]\nread = " + quote(read) +
		"\nwrite = " + quote(write) + "\n\n[sockets]\ndocker = false\n"
}

// [OCB-004]
func TestOCB004_NetworkIsLimitedToTheHostList(t *testing.T) {
	_, main, _, policy, env := barrierFixture(t)
	write(t, policy, networkPolicy([]string{"api.github.com"}, nil, nil))

	script := filepath.Join(main, "net.sh")
	write(t, script, strings.Join([]string{
		"echo allowed=$(curl -s -o /dev/null -m 30 -w '%{http_code}' https://api.github.com)",
		"echo refused=$(curl -s -o /dev/null -m 30 -w '%{http_code}' https://example.com)",
		"exit 0",
		"",
	}, "\n"))

	code, out := run(t, main, env, harness, "barrier", "run", "--agent", "opencode", "--policy", policy, "--", "/bin/sh", script)
	if code != 0 {
		t.Fatalf("barrier run exit %d, want 0:\n%s", code, out)
	}
	if got := fieldOf(out, "allowed="); !isHTTPStatus(got) {
		t.Errorf("api.github.com: HTTP status %q, want a status from the host:\n%s", got, out)
	}
	if got := fieldOf(out, "refused="); isHTTPStatus(got) {
		t.Errorf("example.com: HTTP status %q, want a refusal by the barrier:\n%s", got, out)
	}
}

// [OCB-005]
func TestOCB005_MiseToolsRunByTheirShimsThroughTheBarrierNetwork(t *testing.T) {
	realHome, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	dataDir := os.Getenv("MISE_DATA_DIR")
	if dataDir == "" {
		dataDir = filepath.Join(realHome, ".local", "share", "mise")
	}
	miseBin, err := exec.LookPath("mise")
	if err != nil {
		t.Fatalf("mise not on PATH: %v", err)
	}
	miseDir := filepath.Dir(miseBin)
	shims := filepath.Join(dataDir, "shims")

	home, main, _, policy, env := barrierFixture(t)
	miseConf := filepath.Join(home, ".config", "mise")
	cache := filepath.Join(home, ".cache", "mise")
	state := filepath.Join(home, ".local", "state", "mise")
	mkdir(t, cache)
	mkdir(t, state)
	write(t, filepath.Join(miseConf, "config.toml"), "[tools]\njq = \"1.8.2\"\n")
	write(t, filepath.Join(miseConf, "config.local.toml"),
		"[env]\nHTTPS_PROXY = \"http://127.0.0.1:9\"\nhttps_proxy = \"http://127.0.0.1:9\"\nHTTP_PROXY = \"http://127.0.0.1:9\"\nhttp_proxy = \"http://127.0.0.1:9\"\n")
	write(t, policy, networkPolicy([]string{"api.github.com"},
		[]string{miseConf, dataDir, miseDir, shims}, []string{cache, state}))

	script := filepath.Join(main, "mise.sh")
	write(t, script, strings.Join([]string{
		"PATH=" + shims + ":" + miseDir + ":$PATH; export PATH",
		"echo jqpath=$(command -v jq)",
		"jq --version >/dev/null 2>&1; echo shim=$?",
		"echo viamise=$(mise exec -- curl -s -o /dev/null -m 30 -w '%{http_code}' https://api.github.com)",
		"echo x > " + filepath.Join(miseConf, "written.toml") + " 2>/dev/null; echo write=$?",
		"exit 0",
		"",
	}, "\n"))

	env = append(env,
		"MISE_DATA_DIR="+dataDir,
		"MISE_CACHE_DIR="+cache,
		"MISE_STATE_DIR="+state,
		"MISE_TRUSTED_CONFIG_PATHS="+miseConf,
	)
	code, out, errOut := runBoth(t, main, env, harness, "barrier", "run", "--agent", "opencode", "--policy", policy, "--", "/bin/sh", script)
	if code != 0 {
		t.Fatalf("barrier run exit %d, want 0:\n%s\n%s", code, out, errOut)
	}
	if got := fieldOf(out, "jqpath="); got != filepath.Join(shims, "jq") {
		t.Errorf("jq resolves to %q, want the mise shim %q:\n%s", got, filepath.Join(shims, "jq"), out)
	}
	if got := fieldOf(out, "shim="); got != "0" {
		t.Errorf("jq by its shim: exit %q, want 0:\n%s", got, out)
	}
	if got := fieldOf(out, "viamise="); !isHTTPStatus(got) {
		t.Errorf("mise exec curl on the allowed host: HTTP status %q, want a status from the host:\n%s", got, out)
	}
	if got := fieldOf(out, "write="); got == "0" || got == "" || exists(filepath.Join(miseConf, "written.toml")) {
		t.Errorf("write in the mise configuration: exit %q, file exists %v, want a failure:\n%s",
			got, exists(filepath.Join(miseConf, "written.toml")), out)
	}
}

func fieldOf(out, key string) string {
	for _, l := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), key); ok {
			return v
		}
	}
	return ""
}

func isHTTPStatus(s string) bool {
	return len(s) == 3 && s != "000" && strings.Trim(s, "0123456789") == ""
}
