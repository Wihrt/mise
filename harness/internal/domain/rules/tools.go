package rules

import (
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Unmarshal decodes a TOML document; the use case plugs the library in, the domain knows the standard one only.
type Unmarshal func(data []byte, v any) error

// CompareMise judges a modified mise configuration: each tool on its own when [tools] alone differs, else the file.
// mise follows the order of the file, which the decoded documents lose: a change that needs no approval also keeps the
// text, versions apart.
func CompareMise(decode Unmarshal, file, before, after string) []Change {
	whole := []Change{{Kind: ControlFile, Subject: file}}
	old, oldTools, readBefore := miseDocument(decode, before)
	updated, newTools, readAfter := miseDocument(decode, after)
	if !readBefore || !readAfter || !reflect.DeepEqual(old, updated) {
		return whole
	}
	changes := compareTools(file, oldTools, newTools)
	if !slices.ContainsFunc(changes, Change.NeedsApproval) && !slices.Equal(skeleton(before), skeleton(after)) {
		return whole
	}
	return changes
}

// miseDocument reads a mise configuration, its tools apart; false when it cannot be read or tools is not a table.
func miseDocument(decode Unmarshal, text string) (rest, tools map[string]any, read bool) {
	rest, err := document(decode, text)
	declared, present := rest["tools"]
	tools, isTable := declared.(map[string]any)
	delete(rest, "tools")
	return rest, tools, err == nil && (isTable || !present)
}

// compareTools gives one change per tool whose declaration differs, by name.
func compareTools(file string, before, after map[string]any) []Change {
	all := map[string]any{}
	maps.Copy(all, before)
	maps.Copy(all, after)
	var changes []Change
	for _, name := range slices.Sorted(maps.Keys(all)) {
		if c, changed := compareTool(name, before[name], after[name]); changed {
			c.Detail += " in " + file
			changes = append(changes, c)
		}
	}
	return changes
}

// quotedVersion is a version made of numbers, as a TOML string.
var quotedVersion = regexp.MustCompile(`["'][0-9]+(\.[0-9]+)*["']`)

// skeleton is the text without its blank lines, its comment lines and the value of its versions.
func skeleton(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if content := strings.TrimSpace(line); content != "" && !strings.HasPrefix(content, "#") {
			lines = append(lines, quotedVersion.ReplaceAllLiteralString(line, `"0"`))
		}
	}
	return lines
}

// ToolTableChanged tells whether the [tool] table of a pyproject.toml differs; an unreadable side counts as changed.
func ToolTableChanged(decode Unmarshal, before, after string) bool {
	old, errBefore := document(decode, before)
	updated, errAfter := document(decode, after)
	return errBefore != nil || errAfter != nil || !reflect.DeepEqual(old["tool"], updated["tool"])
}

func document(decode Unmarshal, text string) (map[string]any, error) {
	doc := map[string]any{}
	err := decode([]byte(text), &doc)
	return doc, err
}

// compareTool compares the two declarations of a tool, nil when it is not declared.
func compareTool(name string, before, after any) (Change, bool) {
	if reflect.DeepEqual(before, after) {
		return Change{}, false
	}
	kind := ToolChanged
	if raised(before, after) {
		kind = ToolRaised
	}
	return Change{Kind: kind, Subject: name, Detail: show(before) + " -> " + show(after)}, true
}

func show(declaration any) string {
	if declaration == nil {
		return "(none)"
	}
	return fmt.Sprint(declaration)
}

// raised holds when the version goes up and no other attribute of the tool differs.
func raised(before, after any) bool {
	oldVersion, oldRest := split(before)
	newVersion, newRest := split(after)
	oldNumbers, newNumbers := numbers(oldVersion), numbers(newVersion)
	// A version that is not numeric has no segment: it compares as greater than no version of the same length.
	return len(oldNumbers) == len(newNumbers) && slices.Compare(newNumbers, oldNumbers) > 0 && maps.EqualFunc(oldRest, newRest, equal)
}

func equal(a, b any) bool { return reflect.DeepEqual(a, b) }

// split reads the two forms of a declaration: the version alone, or a table holding it among other attributes.
func split(declaration any) (version string, rest map[string]any) {
	table, isTable := declaration.(map[string]any)
	if !isTable {
		version, _ = declaration.(string)
		return version, nil
	}
	rest = maps.Clone(table)
	delete(rest, "version")
	version, _ = table["version"].(string)
	return version, rest
}

// numbers are the segments of a version made of numbers separated by dots, none for any other version.
func numbers(version string) []uint64 {
	var out []uint64
	for _, segment := range strings.Split(version, ".") {
		n, err := strconv.ParseUint(segment, 10, 64)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}
