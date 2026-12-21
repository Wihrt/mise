package lint

import (
	"slices"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

func TestBarrierNamesTheFileOfEachWeakness(t *testing.T) {
	got := Barrier("p.toml", domain.Policy{Write: []string{"~"}}, "/h")
	want := []domain.Problem{
		{File: "p.toml", Text: "network.hosts is empty"},
		{File: "p.toml", Text: "filesystem.write opens the home: ~"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Barrier = %v, want %v", got, want)
	}
	if got := Barrier("p.toml", domain.Policy{Hosts: []string{"a"}}, "/h"); len(got) != 0 {
		t.Errorf("Barrier of a conforming policy = %v, want none", got)
	}
}
