package domain

import "testing"

func TestProblemString(t *testing.T) {
	cases := []struct {
		name string
		p    Problem
		want string
	}{
		{"without position", Problem{File: "a.md", Text: "broken link: x"}, "lint:claude: a.md: broken link: x"},
		{"with position", Problem{File: "a.md", Line: 3, Col: 7, Text: "U+200B"}, "lint:claude: a.md:3:7: U+200B"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.p.String("claude"); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
