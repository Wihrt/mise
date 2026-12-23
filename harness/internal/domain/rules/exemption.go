package rules

import (
	"path"
	"regexp"
	"slices"
)

// exemptions are the comments that make a tool of the repositories skip a line or a file.
var exemptions = []struct {
	marker string
	re     *regexp.Regexp
}{
	{"//nolint", regexp.MustCompile(`(?i)//\s*nolint`)},
	{"//go:build", regexp.MustCompile(`(?i)//\s*go\s*:\s*build`)},
	{"// +build", regexp.MustCompile(`(?i)//\s*\+build`)},
	{"#nosec", regexp.MustCompile(`(?i)#\s*nosec`)},
	{"//gosec:disable", regexp.MustCompile(`(?i)//\s*gosec\s*:\s*disable`)},
	{"//lint:ignore", regexp.MustCompile(`(?i)//\s*lint\s*:\s*ignore`)},
	{"//lint:file-ignore", regexp.MustCompile(`(?i)//\s*lint\s*:\s*file-ignore`)},
	{"//revive:disable", regexp.MustCompile(`(?i)//\s*revive\s*:\s*disable`)},
	{"# noqa", regexp.MustCompile(`(?i)#\s*((ruff|flake8)\s*:\s*)?noqa`)},
	{"# type: ignore", regexp.MustCompile(`(?i)#\s*type\s*:\s*ignore`)},
	// coverage.py reads the colon as optional.
	{"# pragma: no cover", regexp.MustCompile(`(?i)#\s*pragma\s*:?\s*no\s*cover`)},
	{"# pragma: no branch", regexp.MustCompile(`(?i)#\s*pragma\s*:?\s*no\s*branch`)},
	{"# pragma: no mutate", regexp.MustCompile(`(?i)#\s*pragma\s*:?\s*no\s*mutate`)},
	{"# pyright: ignore", regexp.MustCompile(`(?i)#\s*pyright\s*:\s*ignore`)},
	{"# mypy: ignore-errors", regexp.MustCompile(`(?i)#\s*mypy\s*:\s*ignore-errors`)},
	{"gitleaks:allow", regexp.MustCompile(`(?i)gitleaks\s*:\s*allow`)},
}

// exemptible are the extensions of the files whose lines are read for exemptions.
var exemptible = []string{".go", ".py", ".pyi"}

// Exemptible tells whether the lines of a file can carry an exemption.
func Exemptible(file string) bool { return slices.Contains(exemptible, path.Ext(file)) }

// Exemption gives the first exemption a line of the file carries.
func Exemption(file, line string) (marker string, ok bool) {
	if !Exemptible(file) {
		return "", false
	}
	for _, e := range exemptions {
		if e.re.MatchString(line) {
			return e.marker, true
		}
	}
	return "", false
}
