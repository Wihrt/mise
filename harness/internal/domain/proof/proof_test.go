package proof

import (
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	headSHA  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	otherSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func valid() Proof {
	return Proof{SHA: headSHA, CleanBefore: true, CleanAfter: true, MutationBase: "main"}
}

func TestJudge(t *testing.T) {
	tests := []struct {
		name  string
		edit  func(*Proof)
		clean bool
		want  string
		reply []string
	}{
		{"valid", func(*Proof) {}, true, "", nil},
		{"other sha", func(p *Proof) { p.SHA = otherSHA }, true, "", []string{"STALE proof for bbbbbbb, HEAD is aaaaaaa"}},
		{"dirty before", func(p *Proof) { p.CleanBefore = false }, true, "", []string{"DIRTY"}},
		{"dirty after", func(p *Proof) { p.CleanAfter = false }, true, "", []string{"DIRTY"}},
		{"dirty now", func(*Proof) {}, false, "", []string{"DIRTY"}},
		{"failed", func(p *Proof) { p.ExitCode = 3 }, true, "", []string{"CHECK FAILED exit=3"}},
		{"other base", func(*Proof) {}, true, "dev", []string{"BASE main, want dev"}},
		{"same base", func(*Proof) {}, true, "main", nil},
		{"base not judged", func(p *Proof) { p.MutationBase = "x" }, true, "", nil},
		{"all reasons", func(p *Proof) { p.SHA, p.CleanBefore, p.ExitCode = otherSHA, false, 1 }, false, "dev", []string{
			"STALE proof for bbbbbbb, HEAD is aaaaaaa", "DIRTY", "CHECK FAILED exit=1", "BASE main, want dev"}},
	}
	for _, tt := range tests {
		p := valid()
		tt.edit(&p)
		v := Judge(p, headSHA, tt.clean, tt.want)
		if !slices.Equal(v.Reasons, tt.reply) || v.Pass() != (tt.reply == nil) {
			t.Errorf("%s: reasons %v, pass %v; want %v", tt.name, v.Reasons, v.Pass(), tt.reply)
		}
	}
}

func TestEncodeThenParse(t *testing.T) {
	p := valid()
	p.LastLine, p.StartedAt = "done", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	text := Encode(p)
	if !strings.Contains(text, `"last_line": "done"`) || !strings.Contains(text, `"sha": "`+headSHA+`"`) {
		t.Fatalf("encode: %q", text)
	}
	got, err := Parse(text)
	if err != nil || got != p {
		t.Errorf("parse: %+v, %v; want %+v", got, err, p)
	}
}

func TestParseRejectsInvalidJSON(t *testing.T) {
	if _, err := Parse("{not json"); err == nil {
		t.Error("invalid JSON must be an error")
	}
}

func TestShort(t *testing.T) {
	for in, want := range map[string]string{"": "", "abc": "abc", "abcdef": "abcdef", "abcdefg": "abcdefg", "abcdefgh": "abcdefg"} {
		if got := Short(in); got != want {
			t.Errorf("Short(%q) = %q, want %q", in, got, want)
		}
	}
}
