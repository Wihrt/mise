package domain

import (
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
