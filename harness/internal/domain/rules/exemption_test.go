package rules

import "testing"

func TestExemption(t *testing.T) {
	cases := []struct{ path, line, marker string }{
		{"a.go", "\tx() //nolint:errcheck // why", "//nolint"},
		{"a_test.go", "// NOLINT", "//nolint"},
		{"a.go", "//go:build ignore", "//go:build"},
		{"a.go", "// +build ignore", "// +build"},
		{"a.go", "x() // #nosec G204", "#nosec"},
		{"a.go", "//lint:ignore SA1019 old", "//lint:ignore"},
		{"a.go", "//lint:file-ignore U1000 generated", "//lint:file-ignore"},
		{"a.go", "//revive:disable:exported", "//revive:disable"},
		{"a.go", "x() //gosec:disable G101", "//gosec:disable"},
		{"a.go", `k := "x" // gitleaks:allow`, "gitleaks:allow"},
		{"a.py", "import os  # noqa: F401", "# noqa"},
		{"a.py", "#NoQA", "# noqa"},
		{"a.py", "# ruff: noqa", "# noqa"},
		{"a.py", "# flake8 : noqa", "# noqa"},
		{"a.pyi", "x: int  #type:ignore[misc]", "# type: ignore"},
		{"a.py", "if x:  # pragma: no cover", "# pragma: no cover"},
		{"a.py", "if x:  #  PRAGMA no  branch", "# pragma: no branch"},
		{"a.py", "x = 1  # pragma:no mutate", "# pragma: no mutate"},
		{"a.py", "x  # pyright: ignore[reportAny]", "# pyright: ignore"},
		{"a.py", "# mypy: ignore-errors", "# mypy: ignore-errors"},
		{"a.py", "k = 'x'  # gitleaks : allow", "gitleaks:allow"},
		{"d/a.py", "x = 1  # a comment about lint", ""},
		{"a.go", "// no lint directive here", ""},
		{"README.md", "//nolint # noqa", ""},
		{"a.gox", "//nolint", ""},
	}
	for _, c := range cases {
		marker, ok := Exemption(c.path, c.line)
		if marker != c.marker || ok != (c.marker != "") {
			t.Errorf("Exemption(%q, %q) = %q, %v, want %q", c.path, c.line, marker, ok, c.marker)
		}
	}
}
