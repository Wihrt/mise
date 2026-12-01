package domain

import (
	"strings"
	"testing"
)

func TestToolingOrDocs(t *testing.T) {
	tests := []struct {
		message string
		want    bool
	}{
		{"chore(tooling): add prek", true},
		{"chore(tooling)!: rework the socle", true},
		{"docs: explain", true},
		{"docs(adr): record", true},
		{"docs(adr)!: record", true},
		{"docs!: breaking text", true},
		{"docs: first line\n\nchore: body is not read", true},
		{"chore(tooling): x\n\nfeat: body", true},
		{"feat: x", false},
		{"fix(tooling): x", false},
		{"chore: x", false},
		{"chore(tooling-extra): x", false},
		{"chore(tool): x", false},
		{"chore(tooling,deps): x", false},
		{"chore (tooling): x", false},
		{"documentation: x", false},
		{"doc: x", false},
		{"docsx: x", false},
		{"docs(): x", false},
		{"docs(a b): x", false},
		{"docs(a(b)): x", false},
		{"Docs: x", false},
		{"CHORE(tooling): x", false},
		{" docs: x", false},
		{"docs:x", false},
		{"docs: ", false},
		{"docs:", false},
		{"feat: x\ndocs: y", false},
		{"\ndocs: x", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(strings.ReplaceAll(tt.message, "\n", `\n`), func(t *testing.T) {
			if got := ToolingOrDocs(tt.message); got != tt.want {
				t.Errorf("ToolingOrDocs(%q) = %v, want %v", tt.message, got, tt.want)
			}
		})
	}
}

func TestCommitMessage(t *testing.T) {
	tests := []struct {
		name  string
		words []string
		want  string
		found bool
	}{
		{"-m separate", []string{"git", "commit", "-m", "feat: x"}, "feat: x", true},
		{"-m attached", []string{"git", "commit", "-mfeat: x"}, "feat: x", true},
		{"-am separate", []string{"git", "commit", "-am", "feat: x"}, "feat: x", true},
		{"-am attached", []string{"git", "commit", "-amfeat: x"}, "feat: x", true},
		{"-vm", []string{"git", "commit", "-vm", "feat: x"}, "feat: x", true},
		{"--message", []string{"git", "commit", "--message", "feat: x"}, "feat: x", true},
		{"--message=", []string{"git", "commit", "--message=feat: x"}, "feat: x", true},
		{"first of several", []string{"git", "commit", "-m", "chore(tooling): a", "-m", "second paragraph"}, "chore(tooling): a", true},
		{"option before", []string{"git", "-C", "dir", "commit", "--no-verify", "-m", "x"}, "x", true},
		{"-m after other flags", []string{"git", "commit", "-a", "--amend", "-m", "x"}, "x", true},
		{"-m before a trailing option", []string{"git", "commit", "-m", "x", "--no-edit"}, "x", true},
		{"empty attached value is the next word", []string{"git", "commit", "-m", ""}, "", true},
		{"no message", []string{"git", "commit"}, "", false},
		{"amend alone", []string{"git", "commit", "--amend", "--no-edit"}, "", false},
		{"-F file", []string{"git", "commit", "-F", "msg.txt"}, "", false},
		{"-F with an m in its value", []string{"git", "commit", "-F", "m"}, "", false},
		{"-C stops the cluster", []string{"git", "commit", "-Cm", "x"}, "", false},
		{"-c stops the cluster", []string{"git", "commit", "-cm"}, "", false},
		{"-t stops the cluster", []string{"git", "commit", "-tm", "x"}, "", false},
		{"-S stops the cluster", []string{"git", "commit", "-Sm"}, "", false},
		{"-u stops the cluster", []string{"git", "commit", "-um"}, "", false},
		{"a long option is not -m", []string{"git", "commit", "--amend", "--author", "m"}, "", false},
		{"-m without a value", []string{"git", "commit", "-m"}, "", false},
		{"--message without a value", []string{"git", "commit", "--message"}, "", false},
		{"a flag after -F is not read as the message", []string{"git", "commit", "-F", "f", "-q"}, "", false},
		{"no arguments", []string{"git"}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, found := CommitMessage(Invocation{Words: tt.words})
			if got != tt.want || found != tt.found {
				t.Errorf("CommitMessage = %q, %v; want %q, %v", got, found, tt.want, tt.found)
			}
		})
	}
}
