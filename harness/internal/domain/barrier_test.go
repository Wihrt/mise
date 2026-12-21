package domain

import (
	"maps"
	"slices"
	"testing"
)

func TestComputeOpensTheWorkRepositoryForWriting(t *testing.T) {
	s := Compute(Policy{Write: []string{"~/.cache/x"}}, Facts{Home: "/h", WorkRoot: "/h/proj/wt", GitCommonDir: "/h/proj/.git"})
	want := []string{"/h/.cache/x", "/h/proj/wt", "/h/proj/.git"}
	if !slices.Equal(s.AllowWrite, want) {
		t.Errorf("AllowWrite = %v, want %v", s.AllowWrite, want)
	}
	if slices.Contains(s.AllowWrite, "/h") || slices.Contains(s.AllowWrite, "/h/proj") {
		t.Errorf("AllowWrite %v opens more than the work repository", s.AllowWrite)
	}
}

func TestComputeDeniesWritingTheHooksAndConfigOfTheCommonGitDir(t *testing.T) {
	s := Compute(Policy{}, Facts{Home: "/h", WorkRoot: "/h/proj/wt", GitCommonDir: "/h/proj/.git"})
	if want := []string{"/h/proj/.git/hooks", "/h/proj/.git/config"}; !slices.Equal(s.DenyWrite, want) {
		t.Errorf("DenyWrite = %v, want %v", s.DenyWrite, want)
	}
	if got := Compute(Policy{}, Facts{Home: "/h"}).DenyWrite; len(got) != 0 {
		t.Errorf("DenyWrite = %v without a git common dir", got)
	}
}

func TestExpandedEnvExpandsALeadingTilde(t *testing.T) {
	got := Policy{Env: map[string]string{"A": "~/x", "B": "~", "C": "/abs/~/y", "D": "plain"}}.ExpandedEnv("/h")
	want := map[string]string{"A": "/h/x", "B": "/h", "C": "/abs/~/y", "D": "plain"}
	if !maps.Equal(got, want) {
		t.Errorf("ExpandedEnv = %v, want %v", got, want)
	}
}

func TestComputeKeepsAWorkRepositoryUnderTheHomeReadable(t *testing.T) {
	s := Compute(Policy{Read: []string{"~/.gitconfig", "/etc/ssl"}}, Facts{Home: "/h", WorkRoot: "/h/.config/mise", GitCommonDir: "/h/.config/mise/.git"})
	if !slices.Equal(s.DenyRead, []string{"/h"}) {
		t.Errorf("DenyRead = %v, want the home", s.DenyRead)
	}
	want := []string{"/h/.gitconfig", "/etc/ssl", "/h/.config/mise", "/h/.config/mise/.git"}
	if !slices.Equal(s.AllowRead, want) {
		t.Errorf("AllowRead = %v, want %v", s.AllowRead, want)
	}
}

func TestComputeCarriesHostsAndDockerFromThePolicy(t *testing.T) {
	s := Compute(Policy{Hosts: []string{"a.example"}, Docker: true}, Facts{Home: "/h"})
	if !slices.Equal(s.AllowedDomains, []string{"a.example"}) || !s.AllowAllUnixSockets {
		t.Errorf("Compute = %+v, want the hosts and the unix sockets", s)
	}
	if Compute(Policy{}, Facts{Home: "/h"}).AllowAllUnixSockets {
		t.Error("sockets opened without docker")
	}
}

func TestWeaknesses(t *testing.T) {
	cases := []struct {
		name string
		p    Policy
		want []string
	}{
		{"conforming", Policy{Hosts: []string{"github.com"}, Read: []string{"~/.config/mise", "/etc/ssl"}, Write: []string{"~/.cache/x", "/tmp"}}, nil},
		{"no host", Policy{}, []string{"network.hosts is empty"}},
		{"wildcard", Policy{Hosts: []string{"a.com", "*"}}, []string{`network.hosts opens every host: "*"`}},
		{"home read by tilde", Policy{Hosts: []string{"a"}, Read: []string{"~"}}, []string{"filesystem.read opens the home: ~"}},
		{"home read by path", Policy{Hosts: []string{"a"}, Read: []string{"/h"}}, []string{"filesystem.read opens the home: /h"}},
		{"root read", Policy{Hosts: []string{"a"}, Read: []string{"/"}}, []string{"filesystem.read opens a parent of the home: /"}},
		{"parent read", Policy{Hosts: []string{"a"}, Read: []string{"/h/.."}}, []string{"filesystem.read opens a parent of the home: /h/.."}},
		{"root write", Policy{Hosts: []string{"a"}, Write: []string{"/"}}, []string{"filesystem.write opens a parent of the home: /"}},
		{"sibling of the home", Policy{Hosts: []string{"a"}, Read: []string{"/hx"}, Write: []string{"/hx"}}, nil},
		{"home write", Policy{Hosts: []string{"a"}, Write: []string{"~"}}, []string{"filesystem.write opens the home: ~"}},
		{"mise write", Policy{Hosts: []string{"a"}, Write: []string{"~/.config/mise"}}, []string{"filesystem.write opens a mise directory: ~/.config/mise"}},
		{"mise parent write", Policy{Hosts: []string{"a"}, Write: []string{"~/.local/share"}}, []string{"filesystem.write opens a mise directory: ~/.local/share"}},
		{"mise child write", Policy{Hosts: []string{"a"}, Write: []string{"~/.local/state/mise/x"}}, []string{"filesystem.write opens a mise directory: ~/.local/state/mise/x"}},
		{"home write with slash", Policy{Hosts: []string{"a"}, Write: []string{"~/"}}, []string{"filesystem.write opens the home: ~/"}},
		{"home read with slash", Policy{Hosts: []string{"a"}, Read: []string{"/h/"}}, []string{"filesystem.read opens the home: /h/"}},
		{"home write absolute with slash", Policy{Hosts: []string{"a"}, Write: []string{"/h/"}}, []string{"filesystem.write opens the home: /h/"}},
		{"mise parent write with slash", Policy{Hosts: []string{"a"}, Write: []string{"~/.config/"}}, []string{"filesystem.write opens a mise directory: ~/.config/"}},
		{"mise grandparent write with slash", Policy{Hosts: []string{"a"}, Write: []string{"~/.local/"}}, []string{"filesystem.write opens a mise directory: ~/.local/"}},
		{"similar name write", Policy{Hosts: []string{"a"}, Write: []string{"~/.config/mise2", "~/.local/share/miser"}}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.p.Weaknesses("/h"); !slices.Equal(got, c.want) {
				t.Errorf("Weaknesses = %v, want %v", got, c.want)
			}
		})
	}
}

func TestComputeCleansTheExpandedPaths(t *testing.T) {
	s := Compute(Policy{Read: []string{"~"}, Write: []string{"~/x/"}}, Facts{Home: "/h", WorkRoot: "/w", GitCommonDir: "/g"})
	if want := []string{"/h", "/w", "/g"}; !slices.Equal(s.AllowRead, want) {
		t.Errorf("AllowRead = %v, want %v", s.AllowRead, want)
	}
	if want := []string{"/h/x", "/w", "/g"}; !slices.Equal(s.AllowWrite, want) {
		t.Errorf("AllowWrite = %v, want %v", s.AllowWrite, want)
	}
}

func TestComputeOpensTheTempDirForWritingWhenGiven(t *testing.T) {
	s := Compute(Policy{}, Facts{Home: "/h", WorkRoot: "/w", GitCommonDir: "/g", TmpDir: "/tmp/b"})
	if !slices.Contains(s.AllowWrite, "/tmp/b") {
		t.Errorf("AllowWrite = %v, want the temp dir", s.AllowWrite)
	}
}

func listing(m map[string][]string) func(string) []string {
	return func(dir string) []string { return m[dir] }
}

func TestReopenAroundSplitsTheReadPathsLeadingToAWritePath(t *testing.T) {
	kids := listing(map[string][]string{"/h/cfg": {"other", "repo"}, "/h/cfg/repo": {".git", "a.txt", "wt"}})
	got := ReopenAround([]string{"/h/cfg", "/etc"}, []string{"/h/cfg/repo/wt", "/h/cfg/repo/.git"}, kids)
	want := []string{"/h/cfg/other", "/h/cfg/repo/.git", "/h/cfg/repo/a.txt", "/h/cfg/repo/wt", "/etc"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestReopenAroundKeepsAReadPathEqualToTheWorkRootWhole(t *testing.T) {
	kids := listing(map[string][]string{"/h/mise": {".git", "x"}})
	got := ReopenAround([]string{"/h/mise"}, []string{"/h/mise", "/h/mise/.git"}, kids)
	if !slices.Equal(got, []string{"/h/mise"}) {
		t.Errorf("got %v, want the path whole", got)
	}
}

func TestReopenAroundKeepsAReadPathInsideAWritePathAndOneHoldingNoWritePath(t *testing.T) {
	kids := listing(map[string][]string{"/w/sub": {"x"}, "/a": {"y"}})
	got := ReopenAround([]string{"/w/sub", "/a"}, []string{"/w", "/b/c"}, kids)
	if !slices.Equal(got, []string{"/w/sub", "/a"}) {
		t.Errorf("got %v", got)
	}
}

func TestMaskExcludesListsTheAbsentMasksAnchoredAtTheRoot(t *testing.T) {
	got := MaskExcludes("sub/", func(n string) bool { return n != ".bashrc" && n != ".vscode" })
	if !slices.Equal(got, []string{"/sub/.bashrc", "/sub/.vscode"}) {
		t.Errorf("got %v", got)
	}
	all := MaskExcludes("", func(string) bool { return false })
	want := []string{"/.bash_profile", "/.bashrc", "/.gitconfig", "/.gitmodules", "/.idea", "/.mcp.json", "/.profile", "/.ripgreprc", "/.vscode", "/.zprofile", "/.zshrc"}
	if !slices.Equal(all, want) {
		t.Errorf("masks of srt 0.0.84 = %v, want %v", all, want)
	}
}

func TestComputeHidesTheSessionSocketDirectoryOnlyWithDocker(t *testing.T) {
	s := Compute(Policy{Docker: true}, Facts{Home: "/h", SessionDir: "/run/user/1000"})
	if !slices.Equal(s.DenyRead, []string{"/h", "/run/user/1000"}) {
		t.Errorf("DenyRead = %v, want the home and /run/user/1000", s.DenyRead)
	}
	if s := Compute(Policy{}, Facts{Home: "/h", SessionDir: "/run/user/1000"}); !slices.Equal(s.DenyRead, []string{"/h"}) {
		t.Errorf("DenyRead without docker = %v, want the home only", s.DenyRead)
	}
}

func TestComputeHidesNothingWithoutASessionDirectory(t *testing.T) {
	if s := Compute(Policy{Docker: true}, Facts{Home: "/h"}); !slices.Equal(s.DenyRead, []string{"/h"}) {
		t.Errorf("DenyRead = %v, want the home only", s.DenyRead)
	}
}

func TestWritePathsExpandsTheHomeAndCleans(t *testing.T) {
	got := Policy{Write: []string{"~/.cache/x/", "/srv/w"}}.WritePaths("/h")
	if !slices.Equal(got, []string{"/h/.cache/x", "/srv/w"}) {
		t.Errorf("WritePaths = %v", got)
	}
}
