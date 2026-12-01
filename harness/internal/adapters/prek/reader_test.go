package prek

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/tooling"
)

const yamlConfig = "repos:\n" +
	"  - repo: builtin\n" +
	"    hooks:\n" +
	"      - id: trailing-whitespace\n" +
	"  - repo: https://github.com/renovatebot/pre-commit-hooks\n" +
	"    rev: 45.5.0\n" +
	"    hooks:\n" +
	"      - id: renovate-config-validator\n" +
	"  - repo: local\n" +
	"    hooks:\n" +
	"      - id: mise-lint\n" +
	"        name: mise lint\n" +
	"        entry: mise run lint\n" +
	"        language: system\n" +
	"      - id: second\n" +
	"        entry: ./x.sh\n"

const tomlConfig = `[[repos]]
repo = "builtin"
hooks = [{ id = "trailing-whitespace" }]

[[repos]]
repo = "local"

[[repos.hooks]]
id = "mise-lint"
entry = "mise run lint"
`

var (
	yamlHooks = []tooling.Hook{
		{Repo: "builtin", ID: "trailing-whitespace"},
		{Repo: "https://github.com/renovatebot/pre-commit-hooks", ID: "renovate-config-validator"},
		{Repo: "local", ID: "mise-lint", Entry: "mise run lint"},
		{Repo: "local", ID: "second", Entry: "./x.sh"},
	}
	tomlHooks = []tooling.Hook{
		{Repo: "builtin", ID: "trailing-whitespace"},
		{Repo: "local", ID: "mise-lint", Entry: "mise run lint"},
	}
)

func TestDecode(t *testing.T) {
	tests := []struct {
		name, file, data string
		want             []tooling.Hook
		err              bool
	}{
		{"yaml", ".pre-commit-config.yaml", yamlConfig, yamlHooks, false},
		{"yml", ".pre-commit-config.yml", yamlConfig, yamlHooks, false},
		{"toml", "prek.toml", tomlConfig, tomlHooks, false},
		{"yaml without repos", ".pre-commit-config.yaml", "exclude: x\n", nil, false},
		{"toml without repos", "prek.toml", "exclude = 'x'\n", nil, false},
		{"invalid yaml", ".pre-commit-config.yaml", "repos: [\n", nil, true},
		{"yaml of the wrong shape", ".pre-commit-config.yaml", "repos: 3\n", nil, true},
		{"invalid toml", "prek.toml", "repos = [", nil, true},
		{"toml is not read as yaml", "prek.toml", yamlConfig, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Decode(tt.file, []byte(tt.data))
			if (err != nil) != tt.err {
				t.Fatalf("err = %v, want error: %v", err, tt.err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("hooks = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func put(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRead(t *testing.T) {
	all := []string{"prek.toml", ".pre-commit-config.yaml", ".pre-commit-config.yml"}
	t.Run("none", func(t *testing.T) {
		hooks, err := New().Read(t.TempDir(), all)
		if hooks != nil || err != nil {
			t.Errorf("Read = %v, %v", hooks, err)
		}
	})
	t.Run("no file asked for", func(t *testing.T) {
		dir := t.TempDir()
		put(t, dir, "prek.toml", tomlConfig)
		if hooks, err := New().Read(dir, nil); hooks != nil || err != nil {
			t.Errorf("Read = %v, %v", hooks, err)
		}
	})
	t.Run("yaml", func(t *testing.T) {
		dir := t.TempDir()
		put(t, dir, ".pre-commit-config.yaml", yamlConfig)
		if hooks, err := New().Read(dir, all); !reflect.DeepEqual(hooks, yamlHooks) || err != nil {
			t.Errorf("Read = %v, %v", hooks, err)
		}
	})
	t.Run("yml", func(t *testing.T) {
		dir := t.TempDir()
		put(t, dir, ".pre-commit-config.yml", yamlConfig)
		if hooks, err := New().Read(dir, all); !reflect.DeepEqual(hooks, yamlHooks) || err != nil {
			t.Errorf("Read = %v, %v", hooks, err)
		}
	})
	t.Run("toml", func(t *testing.T) {
		dir := t.TempDir()
		put(t, dir, "prek.toml", tomlConfig)
		if hooks, err := New().Read(dir, all); !reflect.DeepEqual(hooks, tomlHooks) || err != nil {
			t.Errorf("Read = %v, %v", hooks, err)
		}
	})
	t.Run("the first file given that exists wins", func(t *testing.T) {
		dir := t.TempDir()
		put(t, dir, ".pre-commit-config.yaml", yamlConfig)
		put(t, dir, "prek.toml", tomlConfig)
		if hooks, _ := New().Read(dir, all); !reflect.DeepEqual(hooks, tomlHooks) {
			t.Errorf("Read = %v", hooks)
		}
		if hooks, _ := New().Read(dir, []string{".pre-commit-config.yaml", "prek.toml"}); !reflect.DeepEqual(hooks, yamlHooks) {
			t.Errorf("the order given is the order read: %v", hooks)
		}
		if hooks, _ := New().Read(dir, []string{"gone.toml", ".pre-commit-config.yaml"}); !reflect.DeepEqual(hooks, yamlHooks) {
			t.Errorf("a file that is gone is skipped: %v", hooks)
		}
	})
	t.Run("an unreadable file is an error naming it", func(t *testing.T) {
		dir := t.TempDir()
		put(t, dir, ".pre-commit-config.yaml", "repos: [\n")
		_, err := New().Read(dir, all)
		if err == nil || !strings.Contains(err.Error(), ".pre-commit-config.yaml") {
			t.Errorf("Read = %v", err)
		}
	})
	t.Run("a folder with the name of a config is an error", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "prek.toml"), 0o750); err != nil {
			t.Fatal(err)
		}
		if _, err := New().Read(dir, all); err == nil {
			t.Error("want an error")
		}
	})
}
