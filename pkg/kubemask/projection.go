package kubemask

import "github.com/wonderg/kubemask/internal/kube"

// Only kube.Project can supply this representation, never a file or stdin.
// Its typed objects have no YAML tags, aliases, duplicate keys or nested
// Lists. If any invariant is uncertain, use the normal parser on the
// original bytes for exactly the same validation and diagnostics.
func projectedSnapshot(items []kube.Object) *snapshot {
	if len(items) == 0 || len(items) > maxObjects {
		return nil
	}
	s := &snapshot{services: map[string]resource{}, pods: map[string]resource{}, objects: make(map[string]kube.Object, len(items)), count: len(items)}
	for i := range items {
		o := &items[i]
		m := o.Metadata
		if o.APIVersion == "" || versions[o.Kind] != o.APIVersion || !validDNSLabel(m.Namespace) || !validSubdomain(m.Name) || !scalarFields(o) {
			return nil
		}
		r := resource{name: m.Name, ns: m.Namespace}
		id := o.Kind + "/" + r.id()
		if _, ok := s.objects[id]; ok {
			return nil
		}
		switch o.Kind {
		case "Service":
			if !validDNSLabel(m.Name) || (o.Spec.Type != "" && !validServiceType(o.Spec.Type)) || len(o.Spec.Selector) > maxLabels {
				return nil
			}
			for _, p := range o.Spec.Ports {
				if !validProtocol(p.Protocol) {
					return nil
				}
			}
			r.fields = make(map[string]string, len(o.Spec.Selector))
			for key, raw := range o.Spec.Selector {
				value, ok := raw.(string)
				if !ok || !validLabel(key, value) {
					return nil
				}
				r.fields[key] = value
			}
			if o.Spec.Type == "ExternalName" {
				r.fields = nil
			}
			s.services[r.id()] = r
		case "Pod":
			if !validProjectionLabels(m.Labels) {
				return nil
			}
			r.fields = m.Labels
			s.pods[r.id()] = r
		case "Deployment", "StatefulSet", "DaemonSet":
			if !validProjectionLabels(o.Spec.Template.Metadata.Labels) {
				return nil
			}
		}
		s.objects[id] = *o
	}
	return s
}

func validProjectionLabels(labels map[string]string) bool {
	if len(labels) > maxLabels {
		return false
	}
	for k, v := range labels {
		if !validLabel(k, v) {
			return false
		}
	}
	return true
}

// The only dynamically typed fields are selectors and port targets.
// Nested data here must go through the ordinary depth check.
func scalarFields(o *kube.Object) bool {
	if o.Kind != "Service" && len(o.Spec.Selector) != 0 {
		return false
	}
	if !scalarPorts(o.Spec.Ports) || !scalarPorts(o.Ports) {
		return false
	}
	for _, containers := range [][]kube.Container{o.Spec.Containers, o.Spec.Init} {
		for _, c := range containers {
			if !scalarPorts(c.Ports) {
				return false
			}
		}
	}
	return true
}

func scalarPorts(ports []kube.Port) bool {
	for _, port := range ports {
		switch port.Target.(type) {
		case nil, string, float64:
		default:
			return false
		}
	}
	return true
}
