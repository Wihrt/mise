package tooling

import (
	"reflect"
	"testing"
)

func TestCIFiles(t *testing.T) {
	tracked := []string{
		".github/workflows/ci.yml", ".github/workflows/release.yaml", ".github/workflows/notes.md",
		".github/workflows/sub/x.yml", ".github/ci.yml", "svc/.gitlab-ci.yml", ".gitlab-ci.yml", "ci.yml",
	}
	want := []string{".github/workflows/ci.yml", ".github/workflows/release.yaml", ".gitlab-ci.yml"}
	if got := CIFiles(tracked); !reflect.DeepEqual(got, want) {
		t.Errorf("CIFiles = %v, want %v", got, want)
	}
}

func TestRunsCheck(t *testing.T) {
	tests := []struct {
		name     string
		commands []string
		want     bool
	}{
		{"plain", []string{"mise run check"}, true},
		{"with arguments", []string{"mise run check --force"}, true},
		{"a line of a block", []string{"echo a\n  mise run check\necho b"}, true},
		{"among commands", []string{"mise run lint", "mise run check"}, true},
		{"another task", []string{"mise run lint", "mise run test"}, false},
		{"a task named after check", []string{"mise run check:fast"}, false},
		{"another command", []string{"mise exec check", "echo mise run check"}, false},
		{"not run", []string{"mise x check"}, false},
		{"too short", []string{"mise run"}, false},
		{"none", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := RunsCheck(tt.commands); got != tt.want {
				t.Errorf("RunsCheck(%q) = %v, want %v", tt.commands, got, tt.want)
			}
		})
	}
}

func TestCILine(t *testing.T) {
	excepted := Declaration{Exceptions: map[string]map[Need]string{CI: {CheckException: "included pipeline"}}}
	tests := []struct {
		name     string
		d        Declaration
		commands []string
		want     Line
	}{
		{"runs check", Declaration{}, []string{"mise run check"}, Line{OK, "ci", ""}},
		{"does not", Declaration{}, []string{"mise run lint"}, Line{Missing, "ci", "no CI step runs mise run check"}},
		{"no CI", Declaration{}, nil, Line{Missing, "ci", "no CI step runs mise run check"}},
		{"excepted", excepted, nil, Line{Accepted, "ci", "included pipeline"}},
		{"excepted though it runs check", excepted, []string{"mise run check"}, Line{Accepted, "ci", "included pipeline"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CILine(tt.d, tt.commands); got != tt.want {
				t.Errorf("CILine = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCIFilesOfARealRepository(t *testing.T) {
	tracked := []string{".github/workflows/ci.yml", ".github/workflows/README.md", ".github/dependabot.yml", ".gitlab-ci.yml", "go.mod"}
	want := []string{".github/workflows/ci.yml", ".gitlab-ci.yml"}
	if got := CIFiles(tracked); !reflect.DeepEqual(got, want) {
		t.Errorf("CIFiles = %v, want %v", got, want)
	}
}
