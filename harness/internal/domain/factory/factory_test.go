package factory

import "testing"

func TestBranch(t *testing.T) {
	for spec, want := range map[string]string{
		"docs/superpowers/specs/2026-12-21-poc-fabro-design.md": "factory/poc-fabro",
		"essai.md":                       "factory/essai",
		"specs/2026-12-21-essai.md":      "factory/essai",
		"specs/essai-design.md":          "factory/essai",
		"specs/12-21-essai-design.md":    "factory/12-21-essai",
		"specs/2026-12-21-a-design-b.md": "factory/a-design-b",
	} {
		if got := Branch(spec); got != want {
			t.Errorf("Branch(%q) = %q, want %q", spec, got, want)
		}
	}
}

func TestDelivered(t *testing.T) {
	if got := Delivered("", "feat(a): x", "a"); got != "" {
		t.Errorf("delivered = %q", got)
	}
	if got := Delivered(" M f", "feat(a): x", "a"); got != "the working tree is not clean" {
		t.Errorf("status = %q", got)
	}
	if got := Delivered("", "test(a): acceptance", "a"); got != "the last commit is the acceptance commit" {
		t.Errorf("acceptance = %q", got)
	}
	if got := Delivered("", "test(a): acceptance", "b"); got != "" {
		t.Errorf("other slug = %q", got)
	}
}

func TestReview(t *testing.T) {
	if got := Review("t", "t", ""); got != "" {
		t.Errorf("clean = %q", got)
	}
	if got := Review("u", "t", ""); got != "the tree of HEAD changed" {
		t.Errorf("tree = %q", got)
	}
	if got := Review("t", "t", " M a"); got != "the working tree is not clean" {
		t.Errorf("status = %q", got)
	}
}
