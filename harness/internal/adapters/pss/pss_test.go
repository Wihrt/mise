package pss

import (
	"strings"
	"testing"
)

const podTemplate = `spec: {securityContext: {runAsNonRoot: true, seccompProfile: {type: RuntimeDefault}}, containers: [{name: app, image: "r/app:1", securityContext: {%s capabilities: {drop: [ALL]}}}]}`

func deployment(name, sec string) string {
	return "kind: Deployment\nmetadata: {name: " + name + "}\nspec: {template: {" +
		strings.Replace(podTemplate, "%s", sec, 1) + "}}\n"
}

const compliantSec = "allowPrivilegeEscalation: false,"

func TestDenyMissingAllowPrivilegeEscalation(t *testing.T) {
	got, err := Evaluate([]byte(deployment("web", "")), "restricted")
	if err != nil || len(got) != 1 {
		t.Fatalf("got %v, %v", got, err)
	}
	if got[0].Kind != "Deployment" || got[0].Name != "web" || !strings.Contains(got[0].Detail, "allowPrivilegeEscalation") {
		t.Errorf("denial = %+v", got[0])
	}
}

func TestDenyMissingSeccomp(t *testing.T) {
	doc := "kind: Pod\nmetadata: {name: p}\nspec: {securityContext: {runAsNonRoot: true}, containers: [{name: a, image: i, securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: [ALL]}}}]}\n"
	got, err := Evaluate([]byte(doc), "restricted")
	if err != nil || len(got) != 1 || got[0].Kind != "Pod" || !strings.Contains(got[0].Detail, "seccomp") {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestAllowCompliantDeployment(t *testing.T) {
	got, err := Evaluate([]byte(deployment("ok", compliantSec)), "restricted")
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestBaselineAllowsWhatRestrictedDenies(t *testing.T) {
	got, err := Evaluate([]byte(deployment("web", "")), "baseline")
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestPodBearingKindsAreEvaluated(t *testing.T) {
	for _, kind := range []string{"StatefulSet", "DaemonSet", "ReplicaSet", "Job"} {
		doc := strings.Replace(deployment("w", ""), "Deployment", kind, 1)
		got, err := Evaluate([]byte(doc), "restricted")
		if err != nil || len(got) != 1 || got[0].Kind != kind {
			t.Errorf("%s: got %v, %v", kind, got, err)
		}
	}
}

func TestCronJobPodEvaluated(t *testing.T) {
	pod := strings.Replace(podTemplate, "%s", "", 1)
	doc := "kind: CronJob\nmetadata: {name: c}\nspec: {jobTemplate: {spec: {template: {" + pod + "}}}}\n"
	got, err := Evaluate([]byte(doc), "restricted")
	if err != nil || len(got) != 1 || got[0].Kind != "CronJob" || got[0].Name != "c" {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestMultiDocumentJudgesEach(t *testing.T) {
	got, err := Evaluate([]byte(deployment("web", "")+"---\n"+deployment("ok", compliantSec)+"---\n"+deployment("db", "")), "restricted")
	if err != nil || len(got) != 2 || got[0].Name != "web" || got[1].Name != "db" {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestNonPodObjectsAndEmptyDocsIgnored(t *testing.T) {
	doc := "---\nkind: Service\nmetadata: {name: s}\nspec: {ports: [{port: 80}]}\n---\n\n---\n# comment\n"
	got, err := Evaluate([]byte(doc), "restricted")
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestUnreadableYAMLIsError(t *testing.T) {
	if _, err := Evaluate([]byte("kind: [unclosed"), "restricted"); err == nil {
		t.Error("no error")
	}
}

func TestUnreadablePodSpecIsError(t *testing.T) {
	for _, doc := range []string{
		"kind: Pod\nspec: {containers: oops}\n",
		"kind: Deployment\nspec: {template: oops}\n",
		"kind: CronJob\nspec: {jobTemplate: oops}\n",
	} {
		if _, err := Evaluate([]byte(doc), "restricted"); err == nil {
			t.Errorf("no error for %q", doc)
		}
	}
}

func TestUnknownLevelIsError(t *testing.T) {
	if _, err := Evaluate(nil, "strict"); err == nil {
		t.Error("no error")
	}
}

func TestLevelsAreKnown(t *testing.T) {
	for _, l := range []string{"privileged", "baseline", "restricted"} {
		if _, err := Evaluate(nil, l); err != nil {
			t.Errorf("%s: %v", l, err)
		}
	}
}
