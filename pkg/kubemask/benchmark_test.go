package kubemask

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"testing"

	"github.com/wonderg/kubemask/internal/kube"
)

func benchmarkSample(b *testing.B) []byte {
	b.Helper()
	data, err := os.ReadFile("../../examples/input.yaml")
	if err != nil {
		b.Fatal(err)
	}
	return data
}

// Use the same projected List shape as live collection, without kubectl or
// network latency. Every fourth Pod matches the Service and is ready.
func benchmarkNamespace() []kube.Object {
	svc := kube.Object{APIVersion: "v1", Kind: "Service", Metadata: kube.Metadata{Namespace: "lab", Name: "checkout"}, Spec: kube.Spec{Selector: map[string]any{"app": "checkout", "tier": "api"}, Ports: []kube.Port{{Name: "web", Target: "http", Protocol: "TCP"}}}}
	objects := []kube.Object{svc}
	ready := true
	for i := range 512 {
		pod := kube.Object{
			APIVersion: "v1", Kind: "Pod",
			Metadata: kube.Metadata{Namespace: "lab", Name: fmt.Sprintf("pod-%d", i), UID: fmt.Sprintf("uid-%d", i), Labels: map[string]string{"app": "checkout", "tier": "worker", "zone": fmt.Sprintf("zone-%d", i%3)}},
			Spec:     kube.Spec{Containers: []kube.Container{{Ports: []kube.Port{{Name: "http", ContainerPort: 8080, Protocol: "TCP"}}}}},
			Status:   kube.Status{Phase: "Running", Conditions: []kube.Condition{{Type: "Ready", Status: "True"}}},
		}
		if i%4 == 0 {
			pod.Metadata.Labels["tier"] = "api"
			pod.Status.Regular = []kube.ContainerStatus{{Ready: &ready}}
		}
		objects = append(objects, pod)
	}
	return objects
}

func BenchmarkInspectSmall(b *testing.B) {
	data := benchmarkSample(b)
	b.ReportAllocs()
	for b.Loop() {
		report, err := Inspect(bytes.NewReader(data), "")
		if err != nil || report.Selection.Status != "zero_matches" {
			b.Fatalf("unexpected selection: %v", err)
		}
	}
}

func BenchmarkInspectNamespace(b *testing.B) {
	objects := benchmarkNamespace()
	b.ReportAllocs()
	for b.Loop() {
		input, err := kube.Project(objects)
		if err != nil {
			b.Fatal(err)
		}
		report, err := Inspect(input, "lab/checkout")
		if err != nil || report.Selection.Ready != 128 || report.Selection.PodsExamined != 512 {
			b.Fatalf("unexpected selection: %v", err)
		}
	}
}

func BenchmarkDiagnoseNamespace(b *testing.B) {
	objects := benchmarkNamespace()
	b.ReportAllocs()
	for b.Loop() {
		input, err := kube.Project(objects)
		if err != nil {
			b.Fatal(err)
		}
		report, err := Diagnose(input, "lab/checkout")
		if err != nil || report.Diagnosis == nil || report.Diagnosis.Regular.Ready != 128 {
			b.Fatalf("unexpected diagnosis: %v", err)
		}
	}
}

func BenchmarkReproduceSmall(b *testing.B) {
	data := benchmarkSample(b)
	b.ReportAllocs()
	for b.Loop() {
		_, err := ReproduceWith(bytes.NewReader(data), Options{}, Changes{})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCompactSmall(b *testing.B) {
	x, err := ReproduceWith(bytes.NewReader(benchmarkSample(b)), Options{}, Changes{})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := x.Compact(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkDiagnoseNamespaceViaReader measures the cost of parsing the same
// JSON as file input. Hide the concrete reader so this stays a useful control
// even when the collector can reuse its objects.
func BenchmarkDiagnoseNamespaceViaReader(b *testing.B) {
	objects := benchmarkNamespace()
	b.ReportAllocs()
	for b.Loop() {
		input, err := kube.Project(objects)
		if err != nil {
			b.Fatal(err)
		}
		report, err := Diagnose(struct{ io.Reader }{input}, "lab/checkout")
		if err != nil || report.Diagnosis == nil || report.Diagnosis.Regular.Ready != 128 {
			b.Fatalf("unexpected diagnosis: %v", err)
		}
	}
}
