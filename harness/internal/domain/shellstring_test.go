package domain

import (
	"strings"
	"testing"
)

func TestRunsShellString(t *testing.T) {
	tests := []struct {
		command string
		want    bool
	}{
		// refused
		{"bash -c ls", true},
		{"sh -c ls", true},
		{"zsh -c ls", true},
		{"dash -c ls", true},
		{"ksh -c ls", true},
		{"fish -c ls", true},
		{"/bin/bash -c ls", true},
		{"/usr/bin/env bash -c ls", true},
		{"eval ls", true},
		{"eval", true},
		{"bash -lc ls", true},
		{"bash -ec ls", true},
		{"bash -ic ls", true},
		{"bash -e -c ls", true},
		{"bash -x -e -c ls", true},
		{"bash -o pipefail -c ls", true},
		{"bash +o history -c ls", true},
		{"bash --norc -c ls", true},
		{"bash --rcfile f -c ls", true},
		{"bash -O extglob -c ls", true},
		{"env FOO=1 bash -c ls", true},
		{"env -i bash -c ls", true},
		{"env -u HOME bash -c ls", true},
		{"env -C /tmp bash -c ls", true},
		{"FOO=1 bash -c ls", true},
		{"sudo sh -c ls", true},
		{"sudo -u x bash -c ls", true},
		{"sudo -E -u x -g y sh -c ls", true},
		{"time bash -c ls", true},
		{"time -p bash -c ls", true},
		{"command bash -c ls", true},
		{"command -p bash -c ls", true},
		{"exec bash -c ls", true},
		{"nohup bash -c ls", true},
		{"nice -n 5 bash -c ls", true},
		{"nice bash -c ls", true},
		{"sudo env FOO=1 time bash -c ls", true},
		// allowed
		{"bash script.sh", false},
		{"bash ./script.sh -c", false},
		{"bash -e script.sh -c x", false},
		{"bash --version", false},
		{"bash --help", false},
		{"bash", false},
		{"sh", false},
		{"bash -l", false},
		{"bash -x script.sh", false},
		{"bash +x", false},
		{"bash +c", false},
		{"bash -o pipefail script.sh", false},
		{"bash -o c script.sh", false},
		{"bash --rcfile c script.sh", false},
		{"bash -- -c", false},
		{"docker exec x sh -c ls", false},
		{"kubectl exec p -- sh -c ls", false},
		{"ssh host ls", false},
		{"ssh host bash -c ls", false},
		{"find . -exec sh -c ls {}", true},
		{"xargs bash -c ls", true},
		{"ls -la", false},
		{"echo bash -c x", false},
		{"git commit -m x", false},
		{"bashful -c x", false},
		{"mybash -c x", false},
		{"evaluate x", false},
		{"cat eval", false},
		{"sudo", false},
		{"sudo -u", false},
		{"env", false},
		{"env FOO=1", false},
		{"time", false},
		{"sudo ls -c", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			inv := Invocation{Words: strings.Fields(tt.command)}
			if got := RunsShellString(inv); got != tt.want {
				t.Errorf("RunsShellString(%q) = %v, want %v", tt.command, got, tt.want)
			}
		})
	}
}

func TestUnwrapIsLeftAlone(t *testing.T) {
	// The shell rule peels more wrappers than Unwrap; Unwrap must not learn docker or ssh.
	inv := Invocation{Words: []string{"docker", "exec", "x", "sh", "-c", "ls"}}.Unwrap()
	if inv.Name() != "docker" {
		t.Errorf("Unwrap = %v", inv.Words)
	}
}

func TestRunsShellStringOfALocalProgram(t *testing.T) {
	tests := []struct {
		command string
		stdin   bool
		want    bool
	}{
		{"timeout 5 bash -c x", false, true},
		{"timeout -s KILL 5 bash -c x", false, true},
		{"timeout --signal=KILL 5 sh -c x", false, true},
		{"mise exec -- bash -c x", false, true},
		{"mise x node@24 -- bash -c x", false, true},
		{"mise exec bash -c x", false, true}, // no "--": a local program with a shell among its words
		{"uv run bash -c x", false, true},
		{"uv run --with x sh -c y", false, true},
		{"find . -exec sh -c x {} ;", false, true},
		{"xargs -I{} bash -c x", false, true},
		{"xargs -n 1 sh -c x", false, true},
		{"/usr/bin/env bash -c x", false, true},
		{"/usr/local/bin/uv run /bin/bash -c x", false, true},
		{"nohup sh -c x", false, true},
		{"$SHELL -c x", false, true},
		{"${SHELL} -c x", false, true},
		{"env FOO=1 $SHELL -s", false, true},
		{"uv run $SHELL -c x", false, true},
		{`\bash -c x`, false, true},
		{`\sh -s`, false, true},
		{"rtk bash -c x", false, true},
		{"rtk proxy bash -c x", false, true},
		{"bash -s", false, true},
		{"sh -s -- a b", false, true},
		{"bash -xs", false, true},
		{"uv run bash -s", false, true},
		{"bash", true, true},
		{"sh", true, true},
		{"bash -l", true, true},
		{"/bin/bash --norc", true, true},
		{"bash -x -e", true, true},
		{"bash script.sh", true, false},
		{"bash -e script.sh", true, false},
		{"bash ./a.sh arg -c", true, false},
		{"bash --version", true, false},
		{"bash -- script.sh", true, false},
		{"bash", false, false},
		{"shfmt -ln bash -s -w x.sh", false, false},
		{"shfmt -ln posix -s -w x.sh", false, false},
		{"shellcheck -s bash x.sh", false, false},
		{"docker-compose exec app sh -c ls", false, false},
		{"podman-compose run app bash -c ls", false, false},
		{"oc exec p -- sh -c ls", false, false},
		{"lxc exec c -- bash -c ls", false, false},
		{"limactl shell vm bash -c ls", false, false},
		{"minikube ssh bash -c ls", false, false},
		{"colima ssh bash -c ls", false, false},
		{"devcontainer exec --workspace-folder . bash -c ls", false, false},
		{"sh -n x.sh", false, false},
		{"bash -n", true, false},
		{"bash -nc 'x'", false, false},
		{"bash -n -c x", false, false},
		{"sh -n", true, false},
		{"bash -c x", false, true},
		{"uv run -- bash -c x", false, true},
		{"uv run --isolated -- bash -c x", false, true},
		{"uv run -q bash -c x", false, true},
		{"uv run --no-sync bash -c x", false, true},
		{"npm exec -- bash -c x", false, true},
		{"runuser -u x -- bash -c x", false, true},
		{"npx -y bash -c x", false, true},
		{"npx --yes bash -c x", false, true},
		{"watch -n1 bash -c x", false, true},
		{"watch -d bash -c x", false, true},
		{"watch -n1 -- bash -c x", false, true},
		{"watch -n 1 bash -c x", false, true},
		{"parallel -j4 sh -c x", false, true},
		{"parallel -j 4 sh -c x", false, true},
		{"parallel --will-cite sh -c x", false, true},
		{"find . -exec env bash -c x ;", false, true},
		{"find . -exec env FOO=1 sh -c x ;", false, true},
		{"find . -exec nice sh -c x ;", false, true},
		{"find . -exec timeout 5 sh -c x ;", false, true},
		{"find . -exec sudo bash -c x ;", false, true},
		{"tmux new-session -d bash -c x", false, true},
		{"screen -dm bash -c x", false, true},
		{"unshare -r bash -c x", false, true},
		{"nsenter -t 1 -m bash -c x", false, true},
		{"strace -f bash -c x", false, true},
		{"bash -ou pipefail -c x", false, true},
		{"bash -eou pipefail -c x", false, true},
		{"bash -ox pipefail -c x", false, true},
		{"bash -Ou extglob -c x", false, true},
		{"bash -oo pipefail errexit -c x", false, true},
		{"bash -oO pipefail extglob -c x", false, true},
		{"bash -OO extglob nullglob -c x", false, true},
		{"bash +ou pipefail -c x", false, true},
		{"su -c x", false, true},
		{"su - user -c x", false, true},
		{"su -s /bin/bash -c x", false, true},
		{"su --command x", false, true},
		{"su --command=x user", false, true},
		{"script -c x", false, true},
		{"script -qc x /dev/null", false, true},
		{"script --command x", false, true},
		{"uv run env sh -c x", false, true},
		{"uv run timeout 5 bash -s", false, true},
		{"git bisect run env bash -c x", false, true},
		{"uv tool run bash -c x", false, true},
		{"direnv exec . bash -c x", false, true},
		{"chroot /r bash -c x", false, true},
		{"uv run eval x", false, true},
		{"find . -name sh -exec echo {} ;", false, false},
		{"find . -name *.sh -exec shfmt -ln bash -s -d {} +", false, false},
		{"npx shfmt -ln bash -s x.sh", false, false},
		{"npx prettier --parser bash -s", false, false},
		{"find . -exec bash {} ;", false, false},
		{"shellcheck -s bash x.sh", false, false},
		{"git log --grep=bash -c", false, false},
		{"su user", false, false},
		{"su - user", false, false},
		{"su -", false, false},
		{"script out.log", false, false},
		{"script -a out.log", false, false},
		{"bash -ou pipefail script.sh", false, false},
		{"bash -oo pipefail errexit script.sh", false, false},
		{"bash -OO extglob nullglob script.sh", false, false},
		{"uv run pytest -k bash -c", false, false},
		{"uv run shfmt -ln bash -s", false, false},
		{"watch -n 1 echo bash -c", false, false},
		{"parallel -j4 echo sh -c x", false, false},
		{"tmux new-session -d echo bash -c x", false, false},
		{"strace -f ls bash -c", false, false},
		{"unshare -r ls sh -c x", false, false},
		{"git commit -m bash -c", false, false},
		{"bash -euo pipefail -c x", false, true},
		{"bash -eo pipefail -c x", false, true},
		{"bash -o pipefail -c x", false, true},
		{"bash +o posix -c x", false, true},
		{"bash -O extglob -c x", false, true},
		{"bash -euO extglob -s", false, true},
		{"bash -euxo pipefail script.sh", false, false},
		{"bash -euxo pipefail script.sh -c", false, false},
		{"bash -euo pipefail", true, true},
		{"find . -name *.sh -exec shfmt -ln bash -s -d {} +", false, false},
		{"find . -exec bash -c x {} ;", false, true},
		{"find . -execdir sh -s {} ;", false, true},
		{"find . -ok bash -c x ;", false, true},
		{"find . -name bash -c", false, false},
		{"npx shfmt -ln bash -s -w x.sh", false, false},
		{"uv run shfmt -ln sh -s", false, false},
		{"uv run --with x sh -c y", false, true},
		{"watch -n 1 bash -c x", false, true},
		{"git bisect run sh -c x", false, true},
		{"git commit --author bash -s", false, false},
		{"git bisect run sh -c x", false, true},
		{"watch bash -c x", false, true},
		{"parallel sh -c x", false, true},
		{"entr bash -c x", false, true},
		{"npx bash -c x", false, true},
		{"find . -execdir bash -s {} ;", false, true},
		{"tmux new-session bash -c x", false, true},
		{"make bash -c x", false, true},
		{"cat bash -c", false, false},
		{"ls -c bash -s", false, false},
		{"python bash -c x", false, false},
		{"cat", true, false},
		{"grep bash", true, false},
		{"docker exec x sh -c ls", false, false},
		{"docker run --rm img sh -c ls", false, false},
		{"podman exec x bash -c ls", false, false},
		{"nerdctl run img sh -c ls", false, false},
		{"kubectl exec p -- sh -c ls", false, false},
		{"/usr/bin/ssh host bash -c ls", false, false},
		{"sudo docker exec x sh -c ls", false, false},
		{"echo bash -c x", false, false},
		{"printf %s sh -c", false, false},
		{"grep -r bash -c", false, false},
		{"rg sh -c src", false, false},
		{"man bash -c", false, false},
		{"ls bashrc", false, false},
		{"mise run lint", false, false},
		{"mise exec -- ls", false, false},
		{"find . -name bash", false, false},
		{"uv run pytest", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			inv := Invocation{Words: strings.Fields(tt.command), Stdin: tt.stdin}
			if got := RunsShellString(inv); got != tt.want {
				t.Errorf("RunsShellString(%q, stdin=%v) = %v, want %v", tt.command, tt.stdin, got, tt.want)
			}
		})
	}
}

func TestOptionNames(t *testing.T) {
	for arg, want := range map[string]int{
		"-o": 1, "+o": 1, "-O": 1, "+O": 1, "-ou": 1, "-eou": 1, "-ox": 1, "-Ou": 1, "-oo": 2, "-oO": 2, "-OO": 2, "-euxo": 1,
		"-x": 0, "-eux": 0, "-c": 0, "-": 0, "--": 0, "--rcfile": 0, "--noprofile": 0, "": 0,
	} {
		if got := optionNames(arg); got != want {
			t.Errorf("optionNames(%q) = %d, want %d", arg, got, want)
		}
	}
}

func TestReadsAStringSkipsTheNamesOfTheOptions(t *testing.T) {
	tests := []struct {
		args []string
		fed  bool
		want bool
	}{
		{[]string{"--rcfile", "f", "-c", "x"}, false, true},
		{[]string{"--rcfile", "-c", "script.sh"}, false, false}, // -c is the file name of --rcfile; script.sh is the script
		{[]string{"--init-file", "f", "script.sh", "-c"}, false, false},
		{[]string{"--rcfile", "f"}, true, true},
		{[]string{"-o", "-c", "script.sh"}, false, false}, // `-c` names the option, the script follows
		{[]string{"-oo", "a", "b", "-c", "x"}, false, true},
		{[]string{"-oo", "a", "b", "script.sh", "-c"}, false, false},
		{[]string{"-O", "a", "-O", "b", "-s"}, false, true},
		{[]string{"-o", "a", "-o", "b", "script.sh"}, false, false},
		{[]string{"-x", "-c", "x"}, false, true},
		{[]string{"-ou"}, true, true},
	}
	for _, tt := range tests {
		if got := readsAString(tt.args, tt.fed); got != tt.want {
			t.Errorf("readsAString(%q, %v) = %v, want %v", tt.args, tt.fed, got, tt.want)
		}
	}
}
