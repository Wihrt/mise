package opencode

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

func TestRead(t *testing.T) {
	patch := `"*** Begin Patch\n*** Add File: a.txt\n+x\n*** Update File: /abs/b.txt\n@@\n*** Move to: c/d.txt\n*** Delete File: e.txt\n*** End Patch"`
	tests := []struct {
		name, in string
		want     []domain.Request
	}{
		{"shell", `{"tool":"shell","cwd":"/w","input":{"command":"ls"}}`, []domain.Request{{Tool: "Bash", Command: "ls", Cwd: "/w"}}},
		{"shell absolute workdir", `{"tool":"shell","cwd":"/w","input":{"command":"ls","workdir":"/other"}}`, []domain.Request{{Tool: "Bash", Command: "ls", Cwd: "/other"}}},
		{"shell relative workdir", `{"tool":"shell","cwd":"/w","input":{"command":"ls","workdir":"sub"}}`, []domain.Request{{Tool: "Bash", Command: "ls", Cwd: "/w/sub"}}},
		{"write relative", `{"tool":"write","cwd":"/w","input":{"path":"n.txt","content":"x"}}`, []domain.Request{{Tool: "Write", Path: "/w/n.txt", Cwd: "/w"}}},
		{"edit absolute", `{"tool":"edit","cwd":"/w","input":{"path":"/o/n.txt"}}`, []domain.Request{{Tool: "Edit", Path: "/o/n.txt", Cwd: "/w"}}},
		{"patch", `{"tool":"patch","cwd":"/w","input":{"patchText":` + patch + `}}`, []domain.Request{
			{Tool: "Edit", Path: "/w/a.txt", Cwd: "/w"}, {Tool: "Edit", Path: "/abs/b.txt", Cwd: "/w"},
			{Tool: "Edit", Path: "/w/c/d.txt", Cwd: "/w"}, {Tool: "Edit", Path: "/w/e.txt", Cwd: "/w"}}},
		{"marker with leading spaces", `{"tool":"patch","cwd":"/w","input":{"patchText":"   *** Update File: /m/n.txt"}}`, []domain.Request{{Tool: "Edit", Path: "/m/n.txt", Cwd: "/w"}}},
		{"marker with leading tab", `{"tool":"patch","cwd":"/w","input":{"patchText":"\t*** Delete File: /m/n.txt"}}`, []domain.Request{{Tool: "Edit", Path: "/m/n.txt", Cwd: "/w"}}},
		{"path with surrounding spaces", `{"tool":"patch","cwd":"/w","input":{"patchText":"*** Add File:   /m/n.txt  \n*** Move to:  /m/o.txt  "}}`, []domain.Request{{Tool: "Edit", Path: "/m/n.txt", Cwd: "/w"}, {Tool: "Edit", Path: "/m/o.txt", Cwd: "/w"}}},
		{"move marker with leading spaces is not read", `{"tool":"patch","cwd":"/w","input":{"patchText":"  *** Move to: /m/o.txt"}}`, nil},
		{"unknown tool", `{"tool":"read","cwd":"/w","input":{"path":"a"}}`, nil},
		{"shell without command", `{"tool":"shell","cwd":"/w","input":{}}`, nil},
		{"write without path", `{"tool":"write","cwd":"/w","input":{}}`, nil},
		{"patch without text", `{"tool":"patch","cwd":"/w","input":{}}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Read(strings.NewReader(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("request %d = %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
	if _, err := Read(strings.NewReader("nope")); err == nil || !strings.Contains(err.Error(), "decode guard input") {
		t.Errorf("invalid input: err = %v", err)
	}
}

func TestWrite(t *testing.T) {
	tests := []struct {
		d    domain.Decision
		want string
	}{
		{domain.Allowed(), `{"decision":"allow"}`},
		{domain.Decision{Verdict: domain.Hint, Reason: "use rg"}, `{"decision":"allow"}`},
		{domain.Denied("no"), `{"decision":"deny","reason":"no"}`},
		{domain.Decision{Verdict: domain.Ask, Reason: "sure?"}, `{"decision":"ask","reason":"sure?"}`},
	}
	for _, tt := range tests {
		var b bytes.Buffer
		if err := Write(&b, tt.d); err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(b.String()); got != tt.want {
			t.Errorf("Write(%+v) = %s, want %s", tt.d, got, tt.want)
		}
	}
}
