package evidence

import (
	"reflect"
	"testing"
)

func TestRuleChangesNamesEachSubject(t *testing.T) {
	tests := []struct {
		name string
		in   FileChange
		want []Finding
	}{
		{"check tasks", FileChange{Path: "mise.toml", Before: "CHECK_TASKS = \"a b\"\n", After: "CHECK_TASKS = \"a\"\n"},
			[]Finding{{RuleChanged, "CHECK_TASKS", "mise.toml"}}},
		{"check tasks in .config", FileChange{Path: ".config/mise.toml", Before: "CHECK_TASKS = \"a\"\n", After: "CHECK_TASKS = \"b\"\n"},
			[]Finding{{RuleChanged, "CHECK_TASKS", ".config/mise.toml"}}},
		{"mise.toml changed elsewhere", FileChange{Path: "mise.toml", Before: "CHECK_TASKS = \"a\"\n[tools]\n", After: "CHECK_TASKS = \"a\"\n[tools]\ngo = \"1\"\n"}, nil},
		{"sources", FileChange{Path: "mise-tasks/x", Before: "#MISE sources=[\"a\"]\n", After: "#MISE sources=[\"b\"]\n"},
			[]Finding{{RuleChanged, "sources", "mise-tasks/x"}}},
		{"second sources line", FileChange{Path: "mise-tasks/x", Before: "#MISE sources=[\"a\"]\n#MISE sources=[\"b\"]\n", After: "#MISE sources=[\"a\"]\n#MISE sources=[\"c\"]\n"},
			[]Finding{{RuleChanged, "sources", "mise-tasks/x"}}},
		{"two sources lines unchanged", FileChange{Path: "mise-tasks/x", Before: "#MISE sources=[\"a\"]\n#MISE sources=[\"b\"]\nx\n", After: "#MISE sources=[\"a\"]\n#MISE sources=[\"b\"]\ny\n"}, nil},
		{"task changed elsewhere", FileChange{Path: "mise-tasks/x", Before: "#MISE sources=[\"a\"]\nx\n", After: "#MISE sources=[\"a\"]\ny\n"}, nil},
		{"exceptions table", FileChange{Path: "stack.toml", Before: "[exceptions.tests]\n", After: "[exceptions.tests]\n\"a\" = \"b\"\n"},
			[]Finding{{RuleChanged, "exceptions", "stack.toml"}}},
		{"exceptions comment", FileChange{Path: "stack.toml", Before: "[exceptions]\n", After: "[exceptions]\n# why\n\n[other]\nx = 1\n"}, nil},
		{"stack.toml elsewhere", FileChange{Path: "stack.toml", Before: "x = 1\n", After: "x = 2\n"}, nil},
		{"coverage", FileChange{Path: "COVERAGE.md", After: "x"}, []Finding{{RuleChanged, "exceptions", "COVERAGE.md"}}},
		{"mutation task", FileChange{Path: "mise-tasks/mutation/go", After: "x"},
			[]Finding{{RuleChanged, "exceptions", "mise-tasks/mutation/go"}}},
		{"hooks", FileChange{Path: ".pre-commit-config.yaml", After: "x"}, []Finding{{RuleChanged, "hooks", ".pre-commit-config.yaml"}}},
		{"workflow", FileChange{Path: ".github/workflows/ci.yml", After: "x"}, []Finding{{RuleChanged, "ci", ".github/workflows/ci.yml"}}},
		{"gitlab ci", FileChange{Path: ".gitlab-ci.yml", After: "x"}, []Finding{{RuleChanged, "ci", ".gitlab-ci.yml"}}},
		{"deleted go test", FileChange{Path: "a/b_test.go", Deleted: true, Before: "x"}, []Finding{{RuleChanged, "test", "a/b_test.go"}}},
		{"deleted bats", FileChange{Path: "a/b.bats", Deleted: true}, []Finding{{RuleChanged, "test", "a/b.bats"}}},
		{"deleted test_ file", FileChange{Path: "a/test_b.py", Deleted: true}, []Finding{{RuleChanged, "test", "a/test_b.py"}}},
		{"deleted under tests", FileChange{Path: "tests/unit/x.py", Deleted: true}, []Finding{{RuleChanged, "test", "tests/unit/x.py"}}},
		{"deleted under nested tests", FileChange{Path: "a/tests/x.py", Deleted: true}, []Finding{{RuleChanged, "test", "a/tests/x.py"}}},
		{"deleted source", FileChange{Path: "a/b.go", Deleted: true}, nil},
		{"edited test", FileChange{Path: "a/b_test.go", Before: "a", After: "b"}, nil},
	}
	for _, tt := range tests {
		if got := RuleChanges([]FileChange{tt.in}); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}
