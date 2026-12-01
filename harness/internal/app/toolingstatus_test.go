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
	tests := []struct {
		name string
		cwd  string
		code int
		want string
	}{
		{"failing repository shows the audit", "/r/sub", 1, "OK a\nMISSING b: x\nFAIL\n"},
		{"audit error shows the error", "/r", 2, "OK a\nMISSING b: x\nFAIL\n"},
		{"passing repository shows one line", "/r", 0, "tooling: PASS\n"},
		{"outside a repository nothing", "/nowhere", 1, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reporter := &fakeReporter{code: tt.code, text: "OK a\nMISSING b: x\nFAIL\n"}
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
