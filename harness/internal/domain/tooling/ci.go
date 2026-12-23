package tooling

import (
	"path"
	"strings"
)

// CIFiles are the tracked CI files of the root: the workflows of .github/workflows and .gitlab-ci.yml.
func CIFiles(tracked []string) []string {
	var files []string
	for _, file := range tracked {
		ext := path.Ext(file)
		if file == ".gitlab-ci.yml" || (path.Dir(file) == ".github/workflows" && (ext == ".yml" || ext == ".yaml")) {
			files = append(files, file)
		}
	}
	return files
}

// RunsQualityGate tells whether a line of one of the commands is `mise run quality-gate`, with or without arguments.
func RunsQualityGate(commands []string) bool {
	for _, command := range commands {
		for line := range strings.SplitSeq(command, "\n") {
			words := strings.Fields(line)
			if len(words) >= 3 && words[0] == "mise" && words[1] == "run" && words[2] == "quality-gate" {
				return true
			}
		}
	}
	return false
}

// CILine judges the CI: a step must run `mise run quality-gate`, unless [exceptions.ci] says why not.
func CILine(d Declaration, commands []string) Line {
	if reason, ok := d.Exceptions[CI][CheckException]; ok {
		return Line{Kind: Accepted, Requirement: CI, Detail: reason}
	}
	if !RunsQualityGate(commands) {
		return Line{Kind: Missing, Requirement: CI, Detail: "no CI step runs mise run quality-gate"}
	}
	return Line{Kind: OK, Requirement: CI}
}
