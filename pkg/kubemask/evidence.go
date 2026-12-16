package kubemask

import (
	"cmp"

	"github.com/wonderg/kubemask/internal/kube"
)

// Templates summarizes matching workload templates and their desired replica counts.
type Templates struct {
	Status          string `json:"status"`
	Examined        int    `json:"examined"`
	Matching        int    `json:"matching"`
	Deployments     int    `json:"deployments"`
	StatefulSets    int    `json:"statefulSets"`
	DaemonSets      int    `json:"daemonSets"`
	DaemonDesired   *int   `json:"daemonDesired,omitempty"`
	ScaledToZero    int    `json:"scaledToZero"`
	DesiredReplicas int    `json:"knownDesiredReplicas"`
	UnknownReplicas int    `json:"unknownReplicas"`
	AllScaledToZero bool   `json:"allScaledToZero"`
}

// Slices summarizes the observed EndpointSlices for a Service.
type Slices struct {
	Status          string `json:"status"`
	PublishNotReady bool   `json:"publishNotReadyAddresses"`
	Count           int    `json:"slices"`
	IPv4            int    `json:"ipv4Slices"`
	IPv6            int    `json:"ipv6Slices"`
	Ready           int    `json:"ready"`
	Unready         int    `json:"unready"`
	Unknown         int    `json:"unknown"`
	Serving         int    `json:"serving"`
	Terminating     int    `json:"terminating"`
	SelectedTargets int    `json:"distinctSelectedPodUIDs"`
}

// NamedPort reports resolution of a named target port by Service port index.
type NamedPort struct {
	Protocol   string `json:"protocol"`
	Index      int    `json:"servicePortIndex"`
	Resolved   int    `json:"resolvedPods"`
	Missing    int    `json:"missingPods"`
	Unknown    int    `json:"unknownPods"`
	SlicePorts int    `json:"matchingSlicePorts"`
}

func controller(o kube.Object) string {
	for _, ref := range o.Metadata.Owners {
		if ref.Controller {
			return ref.UID
		}
	}
	return ""
}
func (t *Templates) observe(o kube.Object, svc resource) {
	t.Status = "observed"
	t.Examined++
	if !matches(svc.fields, o.Spec.Template.Metadata.Labels) {
		return
	}
	t.Matching++
	switch o.Kind {
	case "Deployment":
		t.Deployments++
	case "StatefulSet":
		t.StatefulSets++
	case "DaemonSet":
		t.DaemonSets++
		if o.Status.Desired != nil {
			total := *o.Status.Desired
			if t.DaemonDesired != nil {
				total += *t.DaemonDesired
			}
			t.DaemonDesired = &total
		}
		return
	}
	if o.Spec.Replicas == nil {
		t.UnknownReplicas++
		return
	}
	t.DesiredReplicas += *o.Spec.Replicas
	if *o.Spec.Replicas == 0 {
		t.ScaledToZero++
	}
}

func (s *Selection) observe(p kube.Object) {
	if p.Metadata.DeletionTimestamp != "" || p.Status.Phase == "Succeeded" || p.Status.Phase == "Failed" {
		s.Inactive++
		return
	}
	for _, cond := range p.Status.Conditions {
		if cond.Type == "Ready" {
			switch cond.Status {
			case "True":
				s.Ready++
			case "False":
				s.Unready++
			default:
				s.Unknown++
			}
			return
		}
	}
	s.Unknown++
}

func (e *Slices) observe(o kube.Object, selected map[string]bool) {
	e.Count++
	switch o.AddressType {
	case "IPv4":
		e.IPv4++
	case "IPv6":
		e.IPv6++
	}
	for _, end := range o.Endpoints {
		c := end.Conditions
		switch {
		case c.Ready == nil:
			e.Unknown++
		case *c.Ready:
			e.Ready++
		default:
			e.Unready++
		}
		if c.Serving != nil && *c.Serving {
			e.Serving++
		}
		if c.Terminating != nil && *c.Terminating {
			e.Terminating++
		}
		if end.Target.Kind == "Pod" && selected[end.Target.UID] {
			e.SelectedTargets++
			delete(selected, end.Target.UID)
		}
	}
	switch {
	case e.Ready > 0:
		e.Status = "ready_observed"
	case e.Unknown > 0:
		e.Status = "unknown"
	case e.Unready > 0:
		e.Status = "all_unready"
	default:
		e.Status = "empty"
	}
}

func protocol(p kube.Port) string { return cmp.Or(p.Protocol, "TCP") }

func containerPort(containers []kube.Container, init bool, name, proto string) int {
	for _, container := range containers {
		if init && container.Restart != "Always" {
			continue
		}
		for _, port := range container.Ports {
			if port.Name == name && protocol(port) == proto {
				return port.ContainerPort
			}
		}
	}
	return 0
}

func (s *snapshot) evidence(r *Report, a analysis) {
	svc := s.objects["Service/"+a.svc.id()]
	r.Templates.Status = "not_supplied"
	r.EndpointSlices.Status = "not_supplied"
	r.EndpointSlices.PublishNotReady = svc.Spec.Publish
	selected := map[string]bool{}
	for _, pod := range a.matching {
		p := s.objects["Pod/"+pod.id()]
		r.Selection.observe(p)
		if p.Metadata.UID != "" {
			selected[p.Metadata.UID] = true
		}
	}
	var slices []kube.Object
	for _, o := range s.objects {
		if o.Metadata.Namespace != a.svc.ns {
			continue
		}
		switch o.Kind {
		case "Deployment", "StatefulSet", "DaemonSet":
			r.Templates.observe(o, a.svc)
		case "EndpointSlice":
			if o.Metadata.Labels["kubernetes.io/service-name"] == a.svc.name {
				r.EndpointSlices.observe(o, selected)
				slices = append(slices, o)
			}
		}
	}
	t := &r.Templates
	t.AllScaledToZero = t.Matching > 0 && t.Matching == t.ScaledToZero
	for i, sp := range svc.Spec.Ports {
		name, ok := sp.Target.(string)
		if !ok || name == "" {
			continue
		}
		result := NamedPort{Index: i, Protocol: protocol(sp)}
		numbers := map[int]bool{}
		for _, pod := range a.matching {
			spec := s.objects["Pod/"+pod.id()].Spec
			if len(spec.Containers) == 0 {
				result.Unknown++
				continue
			}
			number := containerPort(spec.Containers, false, name, protocol(sp))
			if number == 0 {
				number = containerPort(spec.Init, true, name, protocol(sp))
			}
			if number > 0 {
				result.Resolved++
				numbers[number] = true
			} else {
				result.Missing++
			}
		}
		for _, o := range slices {
			for _, p := range o.Ports {
				if p.Name == sp.Name && protocol(p) == protocol(sp) && p.Number != nil && numbers[*p.Number] {
					result.SlicePorts++
				}
			}
		}
		r.NamedPorts = append(r.NamedPorts, result)
	}
}
