package domain

import (
	"strings"
	"testing"
)

func TestUnwrapTable(t *testing.T) {
	tests := []struct {
		command string
		want    string
	}{
		{"nohup git commit -m x", "git commit -m x"},
		{"/usr/bin/git commit", "/usr/bin/git commit"},
		{"/usr/bin/nohup /usr/bin/git commit", "/usr/bin/git commit"},
		{"rtk git commit", "git commit"},
		{"mise exec -- git commit", "git commit"},
		{"mise x -- git commit", "git commit"},
		{"mise exec node@24 -- git commit", "git commit"},
		{"mise exec git commit", "git commit"},
		{"mise run lint", "mise run lint"},
		{"mise", "mise"},
		{"mise exec", "mise exec"},
		{"mise x", "mise x"},
		{"mise exec --", ""},
		{"timeout 60 git push --force", "git push --force"},
		{"timeout -s KILL -k 5 60 git push", "git push"},
		{"timeout --signal=KILL 60 git push", "git push"},
		{"nice -n 5 git push", "git push"},
		{"nice git push", "git push"},
		{"xargs -n 1 git push", "git push"},
		{"xargs git push", "git push"},
		{"sudo -u x -g y git push", "git push"},
		{"sudo -- git push", "git push"},
		{"env -i -u HOME -C /tmp A=b git push", "git push"},
		{"doas -u x git push", "git push"},
		{"time -p git push", "git push"},
		{"command -p git push", "git push"},
		{"exec git push", "git push"},
		{"A=1 B=2 nohup sudo env C=3 git push", "git push"},
		{"rtk bypass git push --force", "git push --force"},
		{"rtk proxy git commit -m x", "git commit -m x"},
		{"rtk proxy", ""},
		{"rtk", ""},
		{`\git commit`, "git commit"},
		{`/usr/bin/\git commit`, `/usr/bin/\git commit`},
		{"mise exec node@20 git commit", "git commit"},
		{"mise exec -C d node@20 python@3 git commit -m x", "git commit -m x"},
		{"mise exec node@20", "mise exec node@20"},
		{"mise x git commit", "git commit"},
		{"setsid git push", "git push"},
		{"setsid -f git push", "git push"},
		{"flock /tmp/l git push", "git push"},
		{"flock -w 5 /tmp/l git push", "git push"},
		{"flock -E 3 /tmp/l -- git push", "git push"},
		{"ionice -c 3 -n 7 git push", "git push"},
		{"ionice git push", "git push"},
		{"stdbuf -oL -eL git push", "git push"},
		{"stdbuf -o L git push", "git push"},
		{"taskset 0x3 git push", "git push"},
		{"taskset -c 0,1 git push", "git push"},
		{"taskset --cpu-list 0 git push", "git push"},
		{"chrt 10 git push", "git push"},
		{"chrt -f 10 git push", "git push"},
		{"builtin cd x", "cd x"},
		{"flock -c x /tmp/l", "sh -c x"},
		{"flock -w 5 -c x /tmp/l", "sh -c x"},
		{"flock --command x /tmp/l", "sh -c x"},
		{"flock --command=x /tmp/l", "sh -c x"},
		{"flock /tmp/l ls", "ls"},
		{"flock -c", ""},
		{"flock --command", ""},
		{"sudo -Hu postgres bash -c x", "bash -c x"},
		{"sudo -nu x bash -c x", "bash -c x"},
		{"sudo -nHu x ls", "ls"},
		{"sudo -uroot ls", "ls"},
		{"sudo -uroot -- ls", "ls"},
		{"sudo -Hg staff ls", "ls"},
		{"sudo -iu postgres psql -c x", "sh -c psql -c x"},
		{"sudo -iu postgres", "sh -s"},
		{"sudo -su x ls -l", "sh -c ls -l"},
		{"sudo -Hs ls", "sh -c ls"},
		{"sudo -Hi", "sh -s"},
		{"sudo -H ls", "ls"},
		{"sudo -Hx ls", "ls"},
		{"sudo -s", "sh -s"},
		{"sudo -i", "sh -s"},
		{"sudo --shell", "sh -s"},
		{"sudo --login", "sh -s"},
		{"sudo -s ls -l", "sh -c ls -l"},
		{"sudo -u x -s ls a", "sh -c ls a"},
		{"sudo -u x -i ls", "sh -c ls"},
		{"sudo -u -s ls", "ls"},
		{"sudo ls -s", "ls -s"},
		{"sudo -- ls", "ls"},
		{"sudo -E ls", "ls"},
		{"env -S bash -c x", "bash -c x"},
		{"env --split-string=bash -c x", "bash -c x"},
		{"env -Sbash -c x", "bash -c x"},
		{"env -i -u HOME -S A=b bash x", "bash x"},
		{"env A=b -S bash", "bash"},
		{"env -S", ""},
		{"env ls -S", "ls -S"},
		{"timeout -- 5 bash -c x", "bash -c x"},
		{"rtk proxy -- sh -c x", "sh -c x"},
		{"uv run -- env FOO=1 -- bash -c x", "uv run -- env FOO=1 -- bash -c x"},
		{"env FOO=1 -- bash -c x", "bash -c x"},
		{"exec -a name bash -c x", "bash -c x"},
		{"xargs -J % -S 100 -R 5 ls", "ls"},
		{"timeout", ""},
		{"timeout 60", ""},
		{"sudo -u", ""},
		{"docker exec x git push", "docker exec x git push"},
		{"ssh host git push", "ssh host git push"},
		{"git -C d push", "git -C d push"},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			got := strings.Join(Invocation{Words: strings.Fields(tt.command)}.Unwrap().Words, " ")
			if got != tt.want {
				t.Errorf("Unwrap(%q) = %q, want %q", tt.command, got, tt.want)
			}
		})
	}
	if Name := (Invocation{Words: []string{"/usr/bin/git", "x"}}).Name(); Name != "git" {
		t.Errorf("Name = %q", Name)
	}
	in := Invocation{Words: []string{"nohup", "git"}, Scope: "1.2", Stdin: true}.Unwrap()
	if in.Scope != "1.2" || !in.Stdin {
		t.Errorf("Unwrap drops the scope or the input: %+v", in)
	}
}
