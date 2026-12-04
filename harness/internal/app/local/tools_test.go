package local

import (
	"bytes"
	"strings"
	"testing"
)

func TestToolsUnionOverRoots(t *testing.T) {
	has := func(rel string) bool {
		return map[string]bool{"svc/go.mod": true, "svc/cmd": true, "Dockerfile": true}[rel]
	}
	named := func(dir, name string) bool { return dir == "api" && name == "Chart.yaml" }
	got := strings.Join(Tools(has, named, []string{"svc", "api"}, nil, ""), ",")
	if got != "go,docker,helm" {
		t.Errorf("Tools = %q, want go,docker,helm", got)
	}
}

func TestToolsCommand(t *testing.T) {
	tests := map[string]struct {
		files files
		want  string
		code  int
		err   string
	}{
		"detected":     {files{"/r": "", "/r/go.mod": "", "/r/internal": "", "/r/Dockerfile": "", "/r/charts/app/Chart.yaml": ""}, "go\ndocker\nhelm\n", 0, ""},
		"missing root": {files{"/r": "", "/r/mise.toml": "monorepo_root = true\n[monorepo]\nconfig_roots = [\"x\"]\n"}, "", 2, "config_roots entry x"},
	}
	for name, tc := range tests {
		var out bytes.Buffer
		code, err := New("/l", remote{}, tc.files, &out).Tools("/r")
		if code != tc.code || out.String() != tc.want || (err == nil) != (tc.err == "") || (err != nil && !strings.Contains(err.Error(), tc.err)) {
			t.Errorf("%s: code %d, out %q, err %v", name, code, out.String(), err)
		}
	}
}

func catalogFiles(skills []string, table string) files {
	f := files{"/r/claude/skills": "", "/r/claude/skills/repo-stack/SKILL.md": "# x\n\n## Detect\n" + table + "\n## Tooling\n| `stack-py-app` |\n"}
	for _, s := range skills {
		f["/r/claude/skills/"+s+"/SKILL.md"] = ""
	}
	return f
}

func TestCatalogCommand(t *testing.T) {
	all := []string{"stack-go-app", "stack-py-app", "docker-build-strategies", "helm-chart-authoring"}
	table := "| a | `stack-go-app` |\ntext `stack-py-app`\n"
	tests := map[string]struct {
		files files
		code  int
		last  string
		has   string
	}{
		"ok":            {catalogFiles(all, "| a | `stack-go-app` |\n| b | `stack-py-app` |\n"), 0, "PASS", "go kind=stack skill=stack-go-app needs=unit,architecture,acceptance,mutation diagram=yes"},
		"missing skill": {catalogFiles(all[1:], "| a | `stack-go-app` |\n| b | `stack-py-app` |\n"), 1, "FAIL", "FAIL go: skill stack-go-app has no SKILL.md"},
		"no table row":  {catalogFiles(all, table), 1, "FAIL", "FAIL python: no row naming stack-py-app"},
		"no skills dir": {files{}, 2, "", ""},
	}
	for name, tc := range tests {
		var out bytes.Buffer
		code, _ := New("/l", remote{}, tc.files, &out).Catalog("/r")
		ls := strings.Split(strings.TrimSpace(out.String()), "\n")
		if code != tc.code || ls[len(ls)-1] != tc.last || !strings.Contains(out.String(), tc.has) {
			t.Errorf("%s: code %d, out %q", name, code, out.String())
		}
	}
	var out bytes.Buffer
	_, _ = New("/l", remote{}, catalogFiles(all, "| a | `stack-go-app` |\n| b | `stack-py-app` |\n"), &out).Catalog("/r")
	if !strings.Contains(out.String(), "docker kind=transverse skill=docker-build-strategies needs=vuln,secrets,acceptance diagram=no\n") {
		t.Errorf("out %q", out.String())
	}
}
