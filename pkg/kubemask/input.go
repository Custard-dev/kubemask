// Package kubemask builds fictional Kubernetes examples of a Service
// selector mismatch. Only explicitly generated fields enter an example.
package kubemask

import (
	"bytes"
	"errors"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
	"k8s.io/apimachinery/pkg/api/validate/content"
	"k8s.io/apimachinery/pkg/labels"
)

const maxInput = 4 << 20
const maxObjects = 1024
const maxLabels = 128

var (
	errInput    = errors.New("invalid or ambiguous YAML: use rendered manifests with plain string fields, unique keys and no aliases")
	errIdentity = errors.New("Services and Pods need a valid name and explicit namespace")
	errLabels   = errors.New("invalid Kubernetes labels or selector: quote boolean and numeric strings")
	errSelector = errors.New("expected a Service with a nonempty selector, excluding ExternalName")
)

type resource struct {
	name, ns string
	fields   labels.Set
}

func (r resource) id() string { return r.ns + "/" + r.name }

type snapshot struct {
	services, pods map[string]resource
}

// Inspect nodes before decoding maps. Duplicate keys, merges and implicit
// scalar conversions must not silently change a selection decision.
func checkNode(n *yaml.Node, depth int) error {
	if depth > 64 || n.Anchor != "" || n.Kind == yaml.AliasNode || n.Style&yaml.TaggedStyle != 0 {
		return errInput
	}
	if n.Kind == yaml.MappingNode {
		seen := make(map[string]bool, len(n.Content)/2)
		for i := 0; i < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind != yaml.ScalarNode || k.Tag != "!!str" || seen[k.Value] {
				return errInput
			}
			seen[k.Value] = true
		}
	}
	for _, c := range n.Content {
		if err := checkNode(c, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func field(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

func stringValue(n *yaml.Node) (string, bool) {
	if n == nil || n.Kind != yaml.ScalarNode || n.Tag != "!!str" {
		return "", false
	}
	// Kubernetes YAML readers may interpret YAML 1.1 booleans differently.
	if n.Style == 0 {
		switch strings.ToLower(n.Value) {
		case "y", "n", "yes", "no", "on", "off":
			return "", false
		}
	}
	return n.Value, true
}

func readLabels(n *yaml.Node) (labels.Set, error) {
	values := labels.Set{}
	if n == nil {
		return values, nil
	}
	if n.Kind != yaml.MappingNode || len(n.Content) > 2*maxLabels {
		return nil, errLabels
	}
	for i := 0; i < len(n.Content); i += 2 {
		key, kok := stringValue(n.Content[i])
		value, vok := stringValue(n.Content[i+1])
		if !kok || !vok || len(content.IsLabelKey(key)) > 0 || len(content.IsLabelValue(value)) > 0 {
			return nil, errLabels
		}
		values[key] = value
	}
	return values, nil
}

func (s *snapshot) add(n *yaml.Node) error {
	kind, ok := stringValue(field(n, "kind"))
	version, vok := stringValue(field(n, "apiVersion"))
	if !ok || !vok || kind == "" || version == "" {
		return errInput
	}
	if kind == "List" || kind == "PodList" || kind == "ServiceList" {
		return errors.New("use separate YAML documents instead of a List")
	}
	if kind != "Service" && kind != "Pod" {
		return nil
	}
	if version != "v1" {
		return errInput
	}
	meta := field(n, "metadata")
	name, _ := stringValue(field(meta, "name"))
	ns, _ := stringValue(field(meta, "namespace"))
	if len(content.IsDNS1123Label(ns)) > 0 || len(content.IsDNS1123Subdomain(name)) > 0 {
		return errIdentity
	}
	r := resource{name: name, ns: ns}
	target := s.pods
	values := field(meta, "labels")
	if kind == "Service" {
		if len(content.IsDNS1123Label(name)) != 0 {
			return errIdentity
		}
		target = s.services
		spec := field(n, "spec")
		values = field(spec, "selector")
		if node := field(spec, "type"); node != nil {
			switch typ, _ := stringValue(node); typ {
			case "ClusterIP", "LoadBalancer", "NodePort":
			case "ExternalName":
				values = nil
			default:
				return errInput
			}
		}
	}
	var err error
	if r.fields, err = readLabels(values); err != nil {
		return err
	}
	if _, exists := target[r.id()]; exists {
		return errors.New("duplicate resource identity in input")
	}
	target[r.id()] = r
	return nil
}

func readSnapshot(input io.Reader) (*snapshot, error) {
	data, err := io.ReadAll(io.LimitReader(input, maxInput+1))
	if err != nil {
		return nil, errors.New("unable to read input")
	}
	if len(data) > maxInput {
		return nil, errors.New("manifest exceeds 4 MiB")
	}
	s := &snapshot{services: map[string]resource{}, pods: map[string]resource{}}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	for i := 0; ; i++ {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if err == io.EOF {
			return s, nil
		}
		if err != nil || len(doc.Content) != 1 || i >= maxObjects {
			return nil, errInput
		}
		root := doc.Content[0]
		if root.Tag == "!!null" && root.Value == "" {
			continue
		}
		if err := checkNode(root, 0); err != nil {
			return nil, err
		}
		if err := s.add(root); err != nil {
			return nil, err
		}
	}
}

// Options disambiguates a snapshot with multiple Services or candidate
// Pods. Both names use namespace/name and are optional for a unique match.
type Options struct {
	Service string
	Pod     string
}

type difference struct {
	service, pod resource
	key          string
}

func differentKey(svc, pod resource) string {
	var different string
	for k, v := range svc.fields {
		actual, found := pod.fields[k]
		if !found {
			return ""
		}
		if actual != v {
			if different != "" {
				return ""
			}
			different = k
		}
	}
	return different
}

func (s *snapshot) selectPair(o Options) (difference, error) {
	svc, ok := s.services[o.Service]
	if o.Service == "" && len(s.services) == 1 {
		for _, svc = range s.services {
			ok = true
		}
	}
	if !ok {
		return difference{}, errors.New("select one Service with --service namespace/name")
	}
	if len(svc.fields) == 0 {
		return difference{}, errSelector
	}
	selector := labels.SelectorFromSet(svc.fields)
	var result difference
	count := 0
	for id, pod := range s.pods {
		if pod.ns != svc.ns {
			continue
		}
		// Even when a specific Pod is named, any matching Pod in the
		// namespace disproves the zero-match condition.
		if selector.Matches(pod.fields) {
			return difference{}, errors.New("Service already matches a supplied Pod in its namespace")
		}
		if o.Pod != "" && id != o.Pod {
			continue
		}
		if k := differentKey(svc, pod); k != "" {
			result = difference{svc, pod, k}
			count++
		}
	}
	if count == 0 {
		return difference{}, errors.New("need a Pod in the same namespace with all selector keys and exactly one differing value")
	}
	if count > 1 {
		return difference{}, errors.New("multiple candidate Pods: select one with --pod namespace/name")
	}
	return result, nil
}
