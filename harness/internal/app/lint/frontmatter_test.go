package lint

import (
	"reflect"
	"testing"
)

func TestFrontmatter(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    map[string]string
		ok      bool
	}{
		{"keys", "---\nname: s\ndescription: Use when x.\n---\n# s\n", map[string]string{"name": "s", "description": "Use when x."}, true},
		{"empty value", "---\nname: s\ndescription:\n---\n", map[string]string{"name": "s", "description": ""}, true},
		{"colon in value", "---\ndescription: writes `feat(x)`: more\n---\n", map[string]string{"description": "writes `feat(x)`: more"}, true},
		{"double quotes", "---\ndescription: \"Prevent: x\"\n---\n", map[string]string{"description": "Prevent: x"}, true},
		{"single quotes", "---\ndescription: 'x'\n---\n", map[string]string{"description": "x"}, true},
		{"empty quotes", "---\ndescription: \"\"\n---\n", map[string]string{"description": ""}, true},
		{"nested keys are not top level", "---\nhooks:\n  name: z\n---\n", map[string]string{"hooks": ""}, true},
		{"no block", "# s\n", nil, false},
		{"unclosed block", "---\nname: s\n", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := frontmatter(c.content)
			if ok != c.ok || !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %v, %v; want %v, %v", got, ok, c.want, c.ok)
			}
		})
	}
}
