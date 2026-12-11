package acceptance

import (
	"path/filepath"
	"strings"
	"testing"
)

// deployment renders a Deployment as one flow-style YAML document (no indentation).
func deployment(name, containerSecurity string) string {
	return `{apiVersion: apps/v1, kind: Deployment, metadata: {name: ` + name + `},` +
		` spec: {selector: {matchLabels: {app: ` + name + `}},` +
		` template: {metadata: {labels: {app: ` + name + `}},` +
		` spec: {securityContext: {runAsNonRoot: true, seccompProfile: {type: RuntimeDefault}},` +
		` containers: [{name: app, image: "registry.example/app:1",` +
		` securityContext: {` + containerSecurity + `capabilities: {drop: [ALL]}}}]}}}}` + "\n"
}

var (
	pssOK  = deployment("ok", "allowPrivilegeEscalation: false, ")
	pssWeb = deployment("web", "")
)

func pss(t *testing.T, manifests string) (int, string) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "manifests.yaml")
	write(t, file, manifests)
	return run(t, dir, nil, harness, "k8s", "pss", "--level", "restricted", file)
}

// [CAT-015]
func TestCAT015_RestrictedLevelIsJudgedByKubernetes(t *testing.T) {
	code, out := pss(t, pssWeb+"---\n"+pssOK)
	if code != 1 {
		t.Errorf("exit code = %d, want 1:\n%s", code, out)
	}
	if !hasLine(out, "DENY", "Deployment/web", "allowPrivilegeEscalation") {
		t.Errorf("no DENY line names Deployment/web and allowPrivilegeEscalation:\n%s", out)
	}
	for _, l := range lines(out) {
		if strings.HasPrefix(l, "DENY") && strings.Contains(l, "Deployment/ok") {
			t.Errorf("DENY line names Deployment/ok: %s", l)
		}
	}

	code, out = pss(t, pssOK)
	if code != 0 {
		t.Errorf("compliant Deployment: exit code = %d, want 0:\n%s", code, out)
	}
}
