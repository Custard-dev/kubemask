// Package kubemask builds fictional Kubernetes examples of a Service
// selector mismatch. Only explicitly generated fields enter an example.
package kubemask

import (
	"errors"
	"io"
	"strings"

	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
	yamltoken "github.com/goccy/go-yaml/token"
)

const maxInput = 4 << 20
const maxObjects = 1024
const maxLabels = 128

var (
	errInput    = errors.New("invalid or ambiguous YAML: use rendered manifests with plain string fields, unique keys and no aliases")
	errIdentity = errors.New("each Service and Pod needs a valid name and explicit namespace")
	errLabels   = errors.New("invalid Kubernetes labels or selector: quote boolean and numeric strings")
	errSelector = errors.New("expected a Service with a nonempty selector, excluding ExternalName")
)

type resource struct {
	name, ns string
	fields   map[string]string
}

func (r resource) id() string { return r.ns + "/" + r.name }

type snapshot struct {
	services, pods map[string]resource
}

// Only accept a tree of plain YAML values. Reject explicit tags and
// references before looking up any fields, including in unused resources.
func checkNode(n ast.Node, depth int) error {
	if depth > 64 {
		return errInput
	}
	switch node := n.(type) {
	case *ast.AnchorNode, *ast.AliasNode, *ast.TagNode, *ast.DirectiveNode, *ast.MergeKeyNode:
		return errInput
	case *ast.MappingNode:
		seen := make(map[string]bool, len(node.Values))
		for _, item := range node.Values {
			key, ok := item.Key.(*ast.StringNode)
			if !ok || seen[key.Value] {
				return errInput
			}
			seen[key.Value] = true
			if err := checkNode(item.Value, depth+1); err != nil {
				return err
			}
		}
	case *ast.SequenceNode:
		for _, child := range node.Values {
			if err := checkNode(child, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func field(n ast.Node, key string) ast.Node {
	if m, ok := n.(*ast.MappingNode); ok {
		for _, item := range m.Values {
			if k, ok := item.Key.(*ast.StringNode); ok && k.Value == key {
				return item.Value
			}
		}
	}
	return nil
}

func stringValue(n ast.Node) (string, bool) {
	s, ok := n.(*ast.StringNode)
	if !ok {
		return "", false
	}
	if s.Token.Type == yamltoken.StringType {
		// Avoid YAML 1.1 boolean coercion in other readers.
		switch strings.ToLower(s.Value) {
		case "y", "n", "yes", "no", "on", "off":
			return "", false
		}
	}
	return s.Value, true
}

func readLabels(n ast.Node) (map[string]string, error) {
	values := map[string]string{}
	if n == nil {
		return values, nil
	}
	m, ok := n.(*ast.MappingNode)
	if !ok || len(m.Values) > maxLabels {
		return nil, errLabels
	}
	for _, item := range m.Values {
		key, kok := stringValue(item.Key)
		value, vok := stringValue(item.Value)
		if !kok || !vok || !validLabelKey(key) || (value != "" && !validLabelPart(value)) {
			return nil, errLabels
		}
		values[key] = value
	}
	return values, nil
}

func (s *snapshot) add(n ast.Node) error {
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
	if !validDNSLabel(ns) || !validSubdomain(name) {
		return errIdentity
	}
	r := resource{name: name, ns: ns}
	target := s.pods
	values := field(meta, "labels")
	if kind == "Service" {
		if !validDNSLabel(name) {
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
	file, err := parser.ParseBytes(data, 0)
	if err != nil || len(file.Docs) > maxObjects {
		return nil, errInput
	}
	for _, doc := range file.Docs {
		if doc.Body == nil {
			continue
		}
		if err := checkNode(doc.Body, 0); err != nil {
			return nil, err
		}
		if err := s.add(doc.Body); err != nil {
			return nil, err
		}
	}
	return s, nil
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

	var result difference
	count := 0
	for id, pod := range s.pods {
		if pod.ns != svc.ns {
			continue
		}
		// Even when a specific Pod is named, any matching Pod in the
		// namespace disproves the zero-match condition.
		if matches(svc.fields, pod.fields) {
			return difference{}, errors.New("the Service already matches a supplied Pod in its namespace")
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
