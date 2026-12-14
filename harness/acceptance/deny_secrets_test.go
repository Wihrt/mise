package acceptance

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// ruleCovers reports whether a Claude Code permission rule of the given tool
// covers path: "Tool" alone covers everything, "Tool(pattern)" covers the
// paths its glob matches ("**" crosses directories, "*" does not).
func ruleCovers(rule, tool, path string) bool {
	if rule == tool {
		return true
	}
	if !strings.HasPrefix(rule, tool+"(") || !strings.HasSuffix(rule, ")") {
		return false
	}
	pattern := strings.TrimSuffix(strings.TrimPrefix(rule, tool+"("), ")")
	var re strings.Builder
	re.WriteString("^")
	for i := 0; i < len(pattern); i++ {
		switch {
		case strings.HasPrefix(pattern[i:], "**"):
			re.WriteString(".*")
			i++
		case pattern[i] == '*':
			re.WriteString("[^/]*")
		default:
			re.WriteString(regexp.QuoteMeta(string(pattern[i])))
		}
	}
	re.WriteString("$")
	return regexp.MustCompile(re.String()).MatchString(path)
}

// [PRM-001]
func TestPRM001_SecretFilesAreDeniedForReadAndEdit(t *testing.T) {
	var settings struct {
		Permissions struct {
			Allow []string `json:"allow"`
			Deny  []string `json:"deny"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(read(t, "../../claude/settings.json")), &settings); err != nil {
		t.Fatal(err)
	}
	paths := []string{"~/.ssh/", "~/.aws/", "~/.config/fnox/age.txt", "~/.config/fnox/bw_session"}
	for _, path := range paths {
		for _, tool := range []string{"Read", "Edit"} {
			covered := false
			for _, rule := range settings.Permissions.Deny {
				if ruleCovers(rule, tool, path) {
					covered = true
					break
				}
			}
			if !covered {
				t.Errorf("no permissions.deny rule %s covers %s", tool, path)
			}
		}
		for _, rule := range settings.Permissions.Allow {
			for _, tool := range []string{"Read", "Edit", "Write"} {
				if ruleCovers(rule, tool, path) {
					t.Errorf("permissions.allow rule %q covers %s", rule, path)
				}
			}
		}
	}
}
