// Package pss judges Kubernetes manifests against the Pod Security Standards with the
// official admission library.
package pss

import (
	"encoding/json"
	"fmt"
	"regexp"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/pod-security-admission/api"
	"k8s.io/pod-security-admission/policy"
	"sigs.k8s.io/yaml"
)

// Denial is one object the chosen level refuses.
type Denial struct {
	Kind, Name, Detail string
}

var separator = regexp.MustCompile(`(?m)^---[ \t]*$`)

// probe reads what every document is sorted by.
type probe struct {
	Kind     string            `json:"kind"`
	Metadata metav1.ObjectMeta `json:"metadata"`
	Spec     json.RawMessage   `json:"spec"`
}

type templated struct {
	Template corev1.PodTemplateSpec `json:"template"`
}

type cronJob struct {
	JobTemplate struct {
		Spec templated `json:"spec"`
	} `json:"jobTemplate"`
}

// podOf extracts the pod of a pod-bearing object; ok is false for any other kind.
func podOf(p probe) (meta metav1.ObjectMeta, spec corev1.PodSpec, ok bool, err error) {
	switch p.Kind {
	case "Pod":
		err = json.Unmarshal(p.Spec, &spec)
		return p.Metadata, spec, true, err
	case "Deployment", "StatefulSet", "DaemonSet", "ReplicaSet", "Job":
		var t templated
		err = json.Unmarshal(p.Spec, &t)
		return t.Template.ObjectMeta, t.Template.Spec, true, err
	case "CronJob":
		var c cronJob
		err = json.Unmarshal(p.Spec, &c)
		t := c.JobTemplate.Spec.Template
		return t.ObjectMeta, t.Spec, true, err
	}
	return meta, spec, false, nil
}

// Evaluate judges every pod of the multi-document manifests against the level and returns the
// objects it refuses.
func Evaluate(manifests []byte, level string) ([]Denial, error) {
	lvl := api.Level(level)
	if lvl != api.LevelBaseline && lvl != api.LevelRestricted && lvl != api.LevelPrivileged {
		return nil, fmt.Errorf("unknown level %q", level)
	}
	evaluator, err := policy.NewEvaluator(policy.DefaultChecks(), nil)
	if err != nil {
		return nil, err
	}
	lv := api.LevelVersion{Level: lvl, Version: api.LatestVersion()}
	var denials []Denial
	for _, doc := range separator.Split(string(manifests), -1) {
		var p probe
		if err := yaml.Unmarshal([]byte(doc), &p); err != nil {
			return nil, fmt.Errorf("read manifest: %w", err)
		}
		meta, spec, ok, err := podOf(p)
		if err != nil {
			return nil, fmt.Errorf("read %s/%s: %w", p.Kind, p.Metadata.Name, err)
		}
		if !ok {
			continue
		}
		res := policy.AggregateCheckResults(evaluator.EvaluatePod(lv, &meta, &spec))
		if !res.Allowed {
			denials = append(denials, Denial{Kind: p.Kind, Name: p.Metadata.Name, Detail: res.ForbiddenDetail()})
		}
	}
	return denials, nil
}
