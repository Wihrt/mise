package acceptance

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

const dockerSocket = "/var/run/docker.sock"

// startSSHAgent launches an ssh-agent of its own on a socket in dir and stops
// it, and removes the socket, when the test ends.
func startSSHAgent(t *testing.T, dir string) string {
	t.Helper()
	sock := filepath.Join(dir, fmt.Sprintf("ocb006-%d.sock", os.Getpid()))
	code, out := run(t, dir, nil, "ssh-agent", "-s", "-a", sock)
	m := regexp.MustCompile(`SSH_AGENT_PID=(\d+)`).FindStringSubmatch(out)
	if code != 0 || m == nil {
		t.Fatalf("ssh-agent -a %s: exit %d\n%s", sock, code, out)
	}
	pid, _ := strconv.Atoi(m[1])
	t.Cleanup(func() {
		_ = syscall.Kill(pid, syscall.SIGTERM)
		_ = os.Remove(sock)
	})
	return sock
}

// [OCB-006] With docker = true the Docker daemon answers in the barrier, and
// an SSH agent started by the test in the session socket directory does not.
func TestOCB006_DockerReachableSSHAgentNot(t *testing.T) {
	session := fmt.Sprintf("/run/user/%d", os.Getuid())
	if fi, err := os.Stat(session); err != nil || !fi.IsDir() {
		t.Fatalf("the session socket directory %s does not exist on this machine: the precondition cannot be built (%v)", session, err)
	}
	if !exists(dockerSocket) {
		t.Fatalf("no Docker socket at %s: the precondition (a Docker daemon on the host) cannot be built", dockerSocket)
	}
	agent := startSSHAgent(t, session)
	// Precondition: outside the barrier the agent is reachable (no key: exit 1).
	if code, out := run(t, session, []string{"SSH_AUTH_SOCK=" + agent}, "ssh-add", "-l"); code != 1 {
		t.Fatalf("outside the barrier ssh-add -l exit %d, want 1 (reachable agent, no identity):\n%s", code, out)
	}

	_, main, _, policy, env := barrierFixture(t)
	write(t, policy, strings.Replace(runPolicy, "docker = false", "docker = true", 1))
	// The probes are scripts: an option after the command is read by srt.
	barrier := func(name, body string) (int, string) {
		script := filepath.Join(main, name)
		write(t, script, body+"\n")
		code, out, errOut := runBoth(t, main, env, harness, "barrier", "run", "--agent", "opencode", "--policy", policy, "--", "/bin/sh", script)
		return code, out + errOut
	}

	// The daemon answers: GET /_ping on its socket prints OK.
	code, out := barrier("docker.sh", "exec curl -sS --max-time 10 --unix-socket "+dockerSocket+" http://localhost/_ping")
	if code != 0 || !strings.Contains(out, "OK") {
		t.Errorf("Docker daemon in the barrier: exit %d, output %q; want exit 0 and OK", code, out)
	}

	// The agent is not reachable: ssh-add -l exits 2.
	code, out = barrier("agent.sh", "SSH_AUTH_SOCK="+agent+" exec ssh-add -l")
	if code != 2 {
		t.Errorf("ssh-add -l in the barrier exit %d, want 2 (agent not reachable):\n%s", code, out)
	}
}
