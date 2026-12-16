package kube

import (
	"strings"
	"testing"
)

func TestEventScope(t *testing.T) {
	svc := Object{Kind: "Service", Metadata: Metadata{Namespace: "lab", Name: "app", UID: "one"}}
	svc.Spec.Selector = map[string]any{"role": ""}
	pod := Object{Kind: "Pod", Metadata: Metadata{Namespace: "lab", Name: "web", UID: "two"}}
	event := `{"kind":"Event","apiVersion":"events.k8s.io/v1","metadata":{"namespace":"lab"},"type":"Warning","reason":"FailedScheduling","note":"private","regarding":{"kind":"Pod","namespace":"lab","name":"web","uid":"two"}}`
	summary := func(item string) *EventSummary {
		return summarizeEvents([]byte(`{"kind":"List","items":[`+item+`]}`), svc, []Object{pod})
	}
	if got := summary(event); got.Status != "no_warnings" {
		t.Fatal(got)
	}
	pod.Metadata.Labels = map[string]string{"role": ""}
	if got := summary(event); got.Warnings != 1 || got.Reasons["FailedScheduling"] != 1 {
		t.Fatal(got)
	}
	for _, bad := range []string{"{", strings.Replace(event, "events.k8s.io/v1", "bogus", 1), strings.Replace(event, `"type":"Warning",`, "", 1)} {
		if got := summary(event + "," + bad); got.Status != "unavailable" || got.Warnings != 0 {
			t.Fatal(got)
		}
	}
	for _, reason := range []string{"FailedMount", "FailedAttachVolume", "FailedCreate", "BackOff", "Unhealthy", "ImagePullBackOff", "ErrImagePull"} {
		if got := summary(strings.Replace(event, "FailedScheduling", reason, 1)); got.Reasons[reason] != 1 {
			t.Fatal(got)
		}
	}
	svc.Spec.Type = "ExternalName"
	if got := summary(event); got.Status != "no_warnings" {
		t.Fatal(got)
	}
	svc.Spec.Type = ""
	svc.Spec.Selector = nil
	if got := summary(event); got.Status != "no_warnings" {
		t.Fatal(got)
	}
}
