package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const bareDeployment = "{apiVersion: apps/v1, kind: Deployment, metadata: {name: web}, spec: {template: {spec: {containers: [{name: app, image: x}]}}}}\n"

func runPss(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := runK8s(append([]string{"pss"}, args...), strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestRunK8sUsageErrors(t *testing.T) {
	for _, args := range [][]string{nil, {"other"}} {
		var out, errOut bytes.Buffer
		if code := runK8s(args, strings.NewReader(""), &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "usage") {
			t.Errorf("%v: code = %d, stderr = %q", args, code, errOut.String())
		}
	}
	if code, _, _ := runPss(t, "", "--nope"); code != 2 {
		t.Errorf("bad flag: code = %d, want 2", code)
	}
	if code, _, _ := runPss(t, "", "a", "b"); code != 2 {
		t.Errorf("two files: code = %d, want 2", code)
	}
}

func TestRunK8sUnknownLevelAndMissingFile(t *testing.T) {
	if code, out, _ := runPss(t, bareDeployment, "--level", "nope"); code != 2 || !strings.HasPrefix(out, "ERROR ") {
		t.Errorf("unknown level: code = %d, out = %q", code, out)
	}
	if code, out, _ := runPss(t, "", filepath.Join(t.TempDir(), "absent.yaml")); code != 2 || !strings.HasPrefix(out, "ERROR ") {
		t.Errorf("missing file: code = %d, out = %q", code, out)
	}
}

func TestRunK8sDenyFromStdin(t *testing.T) {
	code, out, _ := runPss(t, bareDeployment)
	if code != 1 || !strings.HasPrefix(out, "DENY Deployment/web: ") {
		t.Errorf("code = %d, out = %q", code, out)
	}
}

func TestRunK8sFileAndAllow(t *testing.T) {
	file := filepath.Join(t.TempDir(), "m.yaml")
	if err := os.WriteFile(file, []byte(bareDeployment), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := runPss(t, "", file); code != 1 || !strings.Contains(out, "DENY Deployment/web") {
		t.Errorf("file: code = %d, out = %q", code, out)
	}
	if code, out, _ := runPss(t, bareDeployment, "--level", "privileged"); code != 0 || out != "PASS\n" {
		t.Errorf("privileged: code = %d, out = %q", code, out)
	}
}
