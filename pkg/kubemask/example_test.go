package kubemask

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

func sample(t *testing.T) string {
	t.Helper()
	buf, err := os.ReadFile("../../examples/input.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return string(buf)
}

func TestRoundTrip(t *testing.T) {
	data := sample(t) + "\n---\napiVersion: v1\nkind: Secret\nmetadata: {name: hidden}\nstringData: {x: synthetic-private-marker}\n"
	x, err := Reproduce(strings.NewReader(data), Options{})
	if err != nil {
		t.Fatal(err)
	}
	public, err := json.Marshal(x)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"checkout", "storefront", "basket", "worker", "tier", "sandbox", "demo-team", "registry.", "demo-customer", "EXAMPLE_CUSTOMER", "8443", "9443", "synthetic-private-marker", "hidden", "Fictional input", "region"} {
		if strings.Contains(string(public)+x.Explanation(), marker) {
			t.Errorf("original marker %q present", marker)
		}
	}
	want := "Service checkout in storefront selects no supplied Pods. Pod basket-worker has tier=worker, but the selector requires tier=api. The control changes only this Pod label."
	if got := x.Decode(x.Explanation()); got != want {
		t.Fatalf("decoded %q", got)
	}
	if !strings.Contains(x.Mismatch, "example.invalid/placeholder:v1") {
		t.Fatal("missing placeholder")
	}
	bad, good := strings.Split(x.Mismatch, "\n"), strings.Split(x.Control, "\n")
	if len(bad) != len(good) {
		t.Fatal("different sizes")
	}
	changes := 0
	for i, line := range bad {
		if good[i] != line {
			changes++
		}
	}
	if changes != 1 {
		t.Errorf("%d lines changed", changes)
	}
	other, err := Reproduce(strings.NewReader(data), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if other.Decode(x.Explanation()) != x.Explanation() {
		t.Fatal("mapping shared across invocations")
	}
}

func TestDecodeIsSinglePassAndTokenBounded(t *testing.T) {
	decode := decoder(map[string]string{"key-1": "key-2", "key-2": "a.b/key"})
	if got := decode("key-1=key-2. key-11 _key-1 not-key-1 key-1-extra ékey-1"); got != "key-2=a.b/key. key-11 _key-1 not-key-1 key-1-extra ékey-1" {
		t.Fatal(got)
	}
}

func TestSelectionBoundaries(t *testing.T) {
	data := sample(t)
	change := func(old, newValue string) string { return strings.Replace(data, old, newValue, 1) }
	for _, tc := range []struct {
		name, in string
		opts     Options
	}{
		{"matching", change("tier: worker", "tier: api"), Options{}},
		{"another match even with explicit pod", change("namespace: sandbox", "namespace: storefront"), Options{Pod: "storefront/basket-worker"}},
		{"two differences", change("app: basket", "app: fruit"), Options{}},
		{"key missing", change("tier: worker", "layer: worker"), Options{}},
		{"missing is not empty", strings.ReplaceAll(change("tier: worker", "layer: worker"), "tier: api", "tier: \"\""), Options{}},
		{"namespace mismatch", change("namespace: storefront", "namespace: other"), Options{Pod: "storefront/basket-worker"}},
		{"namespace absent", change("namespace: storefront", ""), Options{}},
		{"no selector", change("selector:", "somethingElse:"), Options{}},
		{"empty selector", change("selector:\n    app: basket\n    tier: api", "selector: {}"), Options{}},
		{"external name", change("selector:", "type: ExternalName\n  selector:"), Options{}},
		{"ambiguous", change("namespace: sandbox", "namespace: storefront") + "\n---\n" + strings.Replace(strings.Split(data, "---")[1], "basket-worker", "candidate", 1), Options{}},
		{"duplicate identity", data + "\n---\n" + data, Options{}},
		{"duplicate YAML key", change("tier: worker", "tier: worker\n    tier: other"), Options{}},
		{"anchor", change("tier: worker", "tier: &id worker"), Options{}},
		{"boolean", change("tier: worker", "tier: on"), Options{}},
		{"number", change("tier: worker", "tier: 123"), Options{}},
		{"invalid value", change("tier: worker", "tier: private /data"), Options{}},
		{"invalid service", data, Options{Service: "wrong/name"}},
		{"bad yaml", "private-marker: [", Options{}},
		{"unrendered", change("tier: worker", "tier: {{.Values.tier}}"), Options{}},
		{"too large", strings.Repeat("x", maxInput+1), Options{}},
		{"too many documents", strings.Repeat("---\n", maxObjects+2), Options{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x, err := Reproduce(strings.NewReader(tc.in), tc.opts)
			if err == nil || x.Mismatch != "" || x.Control != "" {
				t.Fatal("expected rejection")
			}
			for _, s := range []string{"storefront", "basket", "private-marker", "/data"} {
				if strings.Contains(err.Error(), s) {
					t.Fatalf("private value in error: %v", err)
				}
			}
		})
	}
}

func TestExplicitCandidateAndEmptyString(t *testing.T) {
	data := sample(t)
	extra := strings.Replace(strings.Split(data, "---")[1], "basket-worker", "another", 1)
	data = strings.Replace(data+"\n---\n"+extra, "tier: worker", `tier: ""`, 1)
	if _, err := Reproduce(strings.NewReader(data), Options{}); err == nil {
		t.Fatal("ambiguous Pods")
	}
	x, err := Reproduce(strings.NewReader(data), Options{Service: "storefront/checkout", Pod: "storefront/basket-worker"})
	if err != nil || !strings.Contains(x.Decode(x.Explanation()), `tier="",`) {
		t.Fatal(err)
	}
}

func TestVerifiedRejectsAlteredExample(t *testing.T) {
	svc := resource{"demo", "ns", map[string]string{"k": "first"}}
	pod := resource{"example", "ns", map[string]string{"k": "second"}}
	data, err := render(svc, pod)
	if err != nil || !verified(data, svc, pod, "k") {
		t.Fatal("valid example rejected")
	}
	for _, replacement := range []string{"first", "other"} {
		if verified(strings.ReplaceAll(data, "second", replacement), svc, pod, "k") {
			t.Fatal("incorrect snapshot accepted")
		}
	}
}

func FuzzReproduce(f *testing.F) {
	f.Add("v1", "a", "b")
	f.Add("v2", "worker", "worker")
	f.Fuzz(func(t *testing.T, version, expected, actual string) {
		if len(version)+len(expected)+len(actual) > 256 {
			return
		}
		src := fmt.Sprintf("apiVersion: %q\nkind: Service\nmetadata: {name: demo, namespace: lab}\nspec: {selector: {k: %q}}\n---\napiVersion: v1\nkind: Pod\nmetadata: {name: trial, namespace: lab, labels: {k: %q}}", version, expected, actual)
		x, err := Reproduce(strings.NewReader(src), Options{})
		if err == nil && (x.Mismatch == x.Control || x.Control == "") {
			t.Fatal("invalid pair")
		}
	})
}
