package kube

import "encoding/json"

// EventSummary counts retained Warning records, including aggregated series once.
// Raw references and free-form text must never reach the report.
type EventSummary struct {
	Status   string         `json:"status"`
	Warnings int            `json:"warnings"`
	Reasons  map[string]int `json:"reasons,omitempty"`
}

type eventTarget struct {
	Namespace string `json:"namespace"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	UID       string `json:"uid"`
}

func eventTargets(service Object, objects []Object) map[eventTarget]bool {
	targets := map[eventTarget]bool{}
	add := func(o Object) {
		m := o.Metadata
		if m.UID != "" && m.Name != "" {
			targets[eventTarget{m.Namespace, o.Kind, m.Name, m.UID}] = true
		}
	}
	add(service)
	if len(service.Spec.Selector) == 0 || service.Spec.Type == "ExternalName" {
		return targets
	}
	for _, o := range objects {
		var labels map[string]string
		switch o.Kind {
		case "Pod":
			labels = o.Metadata.Labels
		case "Deployment", "StatefulSet", "DaemonSet", "ReplicaSet":
			labels = o.Spec.Template.Metadata.Labels
		default:
			continue
		}
		if selected(service.Spec.Selector, labels) {
			add(o)
		}
	}
	return targets
}

func selected(selector map[string]any, labels map[string]string) bool {
	for key, want := range selector {
		if got, ok := labels[key]; !ok || got != want {
			return false
		}
	}
	return true
}

// Reasons are supplied by arbitrary emitters and can contain identifiers.
// Never infer causes from a message or include an unrecognized reason.
func warningReason(reason string) string {
	switch reason {
	case "FailedScheduling", "FailedMount", "FailedAttachVolume", "FailedCreate", "FailedCreatePodSandBox",
		"Unhealthy", "BackOff", "Failed", "ErrImagePull", "ImagePullBackOff", "FailedToRetrieveImagePullSecret",
		"FailedBinding", "FailedSync", "FailedUpdate", "FailedDelete", "Evicted", "Preempting", "FailedKillPod":
		return reason
	default:
		return "Other"
	}
}

// Decode only fields needed for attribution. kubectl can resolve Events
// through the core v1 API or events.k8s.io/v1.
func summarizeEvents(data []byte, service Object, objects []Object) *EventSummary {
	var list struct {
		Kind     string `json:"kind"`
		Metadata struct {
			Continue string `json:"continue"`
		} `json:"metadata"`
		Items []struct {
			Kind       string `json:"kind"`
			APIVersion string `json:"apiVersion"`
			Metadata   struct {
				Namespace string `json:"namespace"`
			} `json:"metadata"`
			Type      string      `json:"type"`
			Reason    string      `json:"reason"`
			Involved  eventTarget `json:"involvedObject"`
			Regarding eventTarget `json:"regarding"`
		} `json:"items"`
	}
	unavailable := &EventSummary{Status: "unavailable"}
	if json.Unmarshal(data, &list) != nil || list.Kind != "List" || list.Items == nil || list.Metadata.Continue != "" {
		return unavailable
	}
	targets := eventTargets(service, objects)
	summary := &EventSummary{Status: "no_warnings", Reasons: map[string]int{}}
	for _, e := range list.Items {
		if e.Kind != "Event" || e.Type == "" || e.Metadata.Namespace != service.Metadata.Namespace {
			return unavailable
		}
		var target eventTarget
		switch e.APIVersion {
		case "v1":
			target = e.Involved
		case "events.k8s.io/v1":
			target = e.Regarding
		default:
			return unavailable
		}
		if e.Type != "Warning" || !targets[target] {
			continue
		}
		summary.Status = "observed"
		summary.Warnings++
		summary.Reasons[warningReason(e.Reason)]++
	}
	return summary
}
