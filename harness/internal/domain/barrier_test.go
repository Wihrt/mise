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
