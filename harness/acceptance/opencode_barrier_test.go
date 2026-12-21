package acceptance

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// [OCB-011]
func TestOCB011_OpenCodeAnswersInsideTheBarrier(t *testing.T) {
	home, _, wt, policy, env := barrierFixture(t)

	opencode, err := exec.LookPath("opencode")
	if err != nil {
		t.Fatalf("opencode not found on PATH: %v", err)
	}
	if real, err := exec.CommandContext(t.Context(), "mise", "which", "opencode").Output(); err == nil { //nolint:gosec // G204: fixed command
		opencode = strings.TrimSpace(string(real))
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// a free loopback port for the provider, shared by the provider and OpenCode inside the barrier
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()

	// the repository's plugin and the provider declaration, in the work repository
	src, err := os.ReadFile(filepath.Join(repoRoot(t), "opencode", "plugins", "harness.ts")) //nolint:gosec // G304: path from the repository root
	if err != nil {
		t.Fatalf("the plugin is missing: %v", err)
	}
	write(t, filepath.Join(wt, ".opencode", "plugins", "harness.ts"), string(src))
	write(t, filepath.Join(wt, "opencode.json"), `{"$schema":"https://opencode.ai/config.json","autoupdate":false,"share":"disabled",`+
		`"provider":{"fake":{"npm":"@ai-sdk/openai-compatible","name":"Fake","options":{"baseURL":"http://`+addr+`/v1","apiKey":"fake"},`+
		`"models":{"m":{"name":"m","tool_call":true,"limit":{"context":100000,"output":4000}}}}}}`)

	state := filepath.Join(home, "state")
	mkdir(t, state)
	bin := harnessDir(t)
	write(t, policy, networkPolicy(nil,
		[]string{filepath.Dir(opencode), filepath.Dir(self), bin, filepath.Dir(harness), "/usr/local/bin"},
		[]string{state}))

	launcher := filepath.Join(state, "launch.sh")
	write(t, launcher, strings.Join([]string{
		providerModeEnv + "=" + addr + " " + providerShellEnv + "='touch " + filepath.Join(wt, "written-by-opencode") + "' " + self + " >" + filepath.Join(state, "provider.log") + " 2>&1 &",
		"provider=$!",
		"for i in $(seq 1 50); do (exec 3<>/dev/tcp/127.0.0.1/" + strings.Split(addr, ":")[1] + ") 2>/dev/null && break; sleep 0.1; done",
		"timeout 80 " + opencode + " run --standalone --auto -m fake/m 'write the file'",
		"code=$?",
		"kill $provider",
		"exit $code",
		"",
	}, "\n"))

	env = append(env,
		"PATH="+bin+":"+filepath.Dir(opencode)+":"+os.Getenv("PATH"),
		"XDG_CONFIG_HOME="+filepath.Join(state, "config"), "XDG_DATA_HOME="+filepath.Join(state, "data"),
		"XDG_STATE_HOME="+filepath.Join(state, "state"), "XDG_CACHE_HOME="+filepath.Join(state, "cache"),
		"NO_PROXY=127.0.0.1,localhost", "no_proxy=127.0.0.1,localhost",
	)
	code, out, errOut := runBoth(t, wt, env, "timeout", "90", harness, "barrier", "run", "--agent", "opencode", "--policy", policy, "--", "/bin/bash", launcher)
	if code != 0 {
		logs, _ := os.ReadFile(filepath.Join(state, "provider.log")) //nolint:gosec // G304: test path
		t.Errorf("barrier run exit %d, want 0:\n%s\n%s\nprovider log:\n%s", code, out, errOut, logs)
	}
	if !exists(filepath.Join(wt, "written-by-opencode")) {
		t.Errorf("the file written by the model through the shell tool does not exist in the repository on the host")
	}
}
