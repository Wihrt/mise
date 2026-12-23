package rules

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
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
		"string to table":           {one(`"1.2"`), one(`{"version":"1.3"}`), ruleFile},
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

// The decoded documents do not keep the order, which mise follows: the text is compared too. The JSON documents below
// are on several lines, as the TOML ones are.
func TestCompareMiseKeepsTheOrder(t *testing.T) {
	doc := func(lines ...string) string { return "{\n" + strings.Join(lines, "\n") + "\n}" }
	ruleFile := []Change{{Kind: ControlFile, Subject: "mise.toml"}}
	raisedGo := []Change{{Kind: ToolRaised, Subject: "go", Detail: "1.2 -> 1.3 in mise.toml"}}
	const env, a, b = `"env": {`, `"A": "1",`, `"B": "2"`
	const goOld, goNew = `"tools": {"go": "1.2"}`, `"tools": {"go": "1.3"}`
	cases := map[string]struct {
		before, after string
		want          []Change
	}{
		"two lines swapped":       {doc(env, a, b, `}`), doc(env, b+",", `"A": "1"`, `}`), ruleFile},
		"swapped with a raise":    {doc(env, a, b, `},`, goOld), doc(env, b+",", `"A": "1"`, `},`, goNew), ruleFile},
		"swapped on one line":     {doc(`"env": {"A": "1", "B": "2"}`), doc(`"env": {"B": "2", "A": "1"}`), ruleFile},
		"two tools swapped":       {doc(`"tools": {`, `"a": "1",`, `"b": "1"`, `}`), doc(`"tools": {`, `"b": "1",`, `"a": "1"`, `}`), ruleFile},
		"inline tools swapped":    {doc(`"tools": {"a": "1", "go": "1.2"}`), doc(`"tools": {"go": "1.3", "a": "1"}`), ruleFile},
		"inline tools raised":     {doc(`"tools": {"a": "1", "go": "1.2"}`), doc(`"tools": {"a": "1", "go": "1.3"}`), raisedGo},
		"blank and comment lines": {doc(env, a, b, `}`), doc("", env, "  # note", a, "\t", b, `}`), nil},
		"not a version":           {doc(env, `"A": "x"`, `},`, goOld), doc(env, `"A":  "x"`, `},`, goNew), ruleFile},
		"tools not a table":       {`{}`, `{"tools":"go"}`, ruleFile},
		"tools no longer a table": {`{"tools":["go"]}`, `{}`, ruleFile},
		"tool removed and moved": {doc(`"env": {"A": "1", "B": "2"},`, goOld), doc(`"env": {"B": "2", "A": "1"}`),
			[]Change{{Kind: ToolChanged, Subject: "go", Detail: "1.2 -> (none) in mise.toml"}}},
	}
	for name, c := range cases {
		// JSON has no comment: the decoder drops those lines, as the TOML one does.
		if got := CompareMise(decodeCommented, "mise.toml", c.before, c.after); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func decodeCommented(data []byte, v any) error {
	return json.Unmarshal(regexp.MustCompile(`(?m)^\s*#.*$`).ReplaceAll(data, nil), v)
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
