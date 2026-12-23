package rules

import (
	"encoding/json"
	"reflect"
	"testing"
)

// The domain knows no TOML library: JSON documents, decoded by the same signature, stand for the TOML ones.
func TestCompareMise(t *testing.T) {
	tool := func(kind, name, detail string) []Change {
		return []Change{{Kind: kind, Subject: name, Detail: detail + " in mise.toml"}}
	}
	ruleFile := []Change{{Kind: ControlFile, Subject: "mise.toml"}}
	one := func(v string) string { return `{"tools":{"go":` + v + `}}` }
	cases := map[string]struct {
		before, after string
		want          []Change
	}{
		"patch raised":              {one(`"1.27.4"`), one(`"1.27.5"`), tool(ToolRaised, "go", "1.27.4 -> 1.27.5")},
		"numbers, not strings":      {one(`"1.9.0"`), one(`"1.10.0"`), tool(ToolRaised, "go", "1.9.0 -> 1.10.0")},
		"lowered":                   {one(`"1.10.0"`), one(`"1.9.0"`), tool(ToolChanged, "go", "1.10.0 -> 1.9.0")},
		"same number written apart": {one(`"1.0"`), one(`"1.00"`), tool(ToolChanged, "go", "1.0 -> 1.00")},
		"latest":                    {one(`"1.2"`), one(`"latest"`), tool(ToolChanged, "go", "1.2 -> latest")},
		"from latest":               {one(`"latest"`), one(`"1.2"`), tool(ToolChanged, "go", "latest -> 1.2")},
		"prerelease":                {one(`"1.2.0"`), one(`"1.3.0-rc1"`), tool(ToolChanged, "go", "1.2.0 -> 1.3.0-rc1")},
		"one more segment":          {one(`"1.2"`), one(`"1.3.0"`), tool(ToolChanged, "go", "1.2 -> 1.3.0")},
		"list":                      {one(`"1.2"`), one(`["1.3"]`), tool(ToolChanged, "go", "1.2 -> [1.3]")},
		"removed":                   {one(`"1.2"`), `{"tools":{}}`, tool(ToolChanged, "go", "1.2 -> (none)")},
		"added":                     {`{}`, one(`"1.2"`), tool(ToolChanged, "go", "(none) -> 1.2")},
		"string to table":           {one(`"1.2"`), one(`{"version":"1.3"}`), tool(ToolRaised, "go", "1.2 -> map[version:1.3]")},
		"table, version raised": {one(`{"version":"1.2","os":["linux"]}`), one(`{"version":"1.3","os":["linux"]}`),
			tool(ToolRaised, "go", "map[os:[linux] version:1.2] -> map[os:[linux] version:1.3]")},
		"table, other attribute": {one(`{"version":"1.2","os":"linux"}`), one(`{"version":"1.3","os":"macos"}`),
			tool(ToolChanged, "go", "map[os:linux version:1.2] -> map[os:macos version:1.3]")},
		"table gains an attribute": {one(`"1.2"`), one(`{"version":"1.3","postinstall":"x"}`),
			tool(ToolChanged, "go", "1.2 -> map[postinstall:x version:1.3]")},
		"two tools, sorted": {`{"tools":{"b":"1","a":"1"}}`, `{"tools":{"b":"2","a":"2"}}`,
			append(tool(ToolRaised, "a", "1 -> 2"), tool(ToolRaised, "b", "1 -> 2")...)},
		"env changed":             {`{"env":{"A":"1"}}`, `{"env":{"A":"2"}}`, ruleFile},
		"env changed with a tool": {`{"env":{"A":"1"},"tools":{"go":"1"}}`, `{"env":{"A":"2"},"tools":{"go":"2"}}`, ruleFile},
		"layout only":             {one(`"1.2"`), "\n" + one(`"1.2"`), nil},
		"unreadable before":       {`{`, one(`"1.2"`), ruleFile},
		"unreadable after":        {one(`"1.2"`), `{`, ruleFile},
	}
	for name, c := range cases {
		if got := CompareMise(json.Unmarshal, "mise.toml", c.before, c.after); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func TestToolTableChanged(t *testing.T) {
	const tool = `{"tool":{"ruff":{"line-length":100}}}`
	const none = `{}`
	cases := map[string]struct {
		before, after string
		want          bool
	}{
		"dependency added":    {`{"tool":{"a":1},"project":{}}`, `{"tool":{"a":1},"project":{"name":"x"}}`, false},
		"setting changed":     {tool, `{"tool":{"ruff":{"line-length":200}}}`, true},
		"added file, [tool]":  {none, tool, true},
		"added file, no tool": {none, `{"project":{}}`, false},
		"deleted file":        {tool, none, true},
		"unreadable before":   {`{`, none, true},
		"unreadable after":    {none, `{`, true},
	}
	for name, c := range cases {
		if got := ToolTableChanged(json.Unmarshal, c.before, c.after); got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}
