package policyfile

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestReadParsesEverySection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.toml")
	content := "[network]\nhosts = [\"a.example\"]\n[filesystem]\nread = [\"~/r\"]\nwrite = [\"~/w\"]\n[sockets]\ndocker = true\n[env]\nGOCACHE = \"~/c\"\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.Hosts, []string{"a.example"}) || !slices.Equal(p.Read, []string{"~/r"}) || !slices.Equal(p.Write, []string{"~/w"}) || !p.Docker || p.Env["GOCACHE"] != "~/c" {
		t.Errorf("Read = %+v", p)
	}
}

func TestReadFailsOnAMissingOrBrokenFile(t *testing.T) {
	dir := t.TempDir()
	if _, err := Read(filepath.Join(dir, "missing.toml")); err == nil {
		t.Error("a missing policy was read")
	}
	broken := filepath.Join(dir, "b.toml")
	if err := os.WriteFile(broken, []byte("[network\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(broken); err == nil {
		t.Error("a broken policy was read")
	}
}
