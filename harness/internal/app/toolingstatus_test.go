package app

import (
	"strings"
	"testing"
)

type fakeReporter struct {
	code int
	text string
	got  string
}

func (f *fakeReporter) Text(repo string) (int, string) {
	f.got = repo
	return f.code, f.text
}

func TestToolingStatus(t *testing.T) {
	const sentence = "Until the audit passes, only chore(tooling) and docs commits pass; " +
		"a repository without stack.toml starts with the repo-init skill.\n"
	tests := []struct {
		name string
		cwd  string
		code int
		text string
		want string
	}{
		{"failing repository shows the missing lines only", "/r/sub", 1, "OK a\nMISSING b: x\nOK c\nMISSING d\nFAIL\n",
			"tooling: FAIL\nMISSING b: x\nMISSING d\n" + sentence},
		{"audit error shows the error line", "/r", 2, "ERROR: boom\nFAIL\n", "tooling: FAIL\nERROR: boom\n" + sentence},
		{"a line that only contains MISSING is not one", "/r", 1, "OK MISSING x\nXMISSING y\nMISSING z\nFAIL\n", "tooling: FAIL\nMISSING z\n" + sentence},
		{"passing repository shows one line", "/r", 0, "OK a\nPASS\n", "tooling: PASS\n"},
		{"outside a repository nothing", "/nowhere", 1, "MISSING x\nFAIL\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reporter := &fakeReporter{code: tt.code, text: tt.text}
			var out strings.Builder
			NewToolingStatus(fakeToplevel{"/r": "/r", "/r/sub": "/r"}, reporter, &out).Run(tt.cwd)
			if out.String() != tt.want {
				t.Errorf("output %q, want %q", out.String(), tt.want)
			}
			if tt.want != "" && reporter.got != "/r" {
				t.Errorf("the audit judged %q, want the top level /r", reporter.got)
			}
			if tt.want == "" && reporter.got != "" {
				t.Errorf("the audit ran outside a repository")
			}
		})
	}
}
