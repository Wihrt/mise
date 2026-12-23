package rules

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// Unmarshal decodes a TOML document; the use case plugs the library in, the domain knows the standard one only.
type Unmarshal func(data []byte, v any) error

// CompareMise judges a modified mise configuration: each tool on its own when [tools] alone differs, else the file.
func CompareMise(decode Unmarshal, file, before, after string) []Change {
	old, errBefore := document(decode, before)
	updated, errAfter := document(decode, after)
	oldTools, _ := old["tools"].(map[string]any)
	newTools, _ := updated["tools"].(map[string]any)
	delete(old, "tools")
	delete(updated, "tools")
	if errBefore != nil || errAfter != nil || !reflect.DeepEqual(old, updated) {
		return []Change{{Kind: ControlFile, Subject: file}}
	}
	all := maps.Clone(oldTools)
	if all == nil {
		all = map[string]any{}
	}
	maps.Copy(all, newTools)
	var changes []Change
	for _, name := range slices.Sorted(maps.Keys(all)) {
		if c, changed := compareTool(name, oldTools[name], newTools[name]); changed {
			c.Detail += " in " + file
			changes = append(changes, c)
		}
	}
	return changes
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
