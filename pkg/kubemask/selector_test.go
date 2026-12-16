package kubemask

import (
	"strings"
	"testing"
)

func TestSelectorSemantics(t *testing.T) {
	exact := map[string]string{"app": "checkout", "team.example.com/key": ""}
	if !matches(exact, map[string]string{"app": "checkout", "team.example.com/key": "", "extra": "ok"}) {
		t.Fatal("extra labels should not break a match")
	}
	for _, other := range []map[string]string{
		{"app": "checkout"}, {"app": "Checkout", "team.example.com/key": ""}, {"app": "checkout", "team.example.com/key": "other"},
	} {
		if matches(exact, other) {
			t.Fatal("invalid selector match")
		}
	}
	if matches(nil, exact) {
		t.Fatal("empty selector")
	}
}

func TestValidNamesAndKeys(t *testing.T) {
	for _, key := range []string{"a", "9", "x-k8s.io/Pod_ID.1", strings.Repeat("a", 63)} {
		if !validLabelKey(key) {
			t.Errorf("valid key rejected: %q", key)
		}
	}
	for _, key := range []string{"", "/name", "a/", "a/b/c", "Bad.io/name", "a../name", "a_x/key", "-service", "x.", strings.Repeat("k", 64), strings.Repeat("a", 254) + "/name"} {
		if validLabelKey(key) {
			t.Errorf("bad key accepted: %q", key)
		}
	}
	if !validDNSLabel("api-2") || validDNSLabel("api.foo") || validDNSLabel(strings.Repeat("a", 64)) || !validSubdomain("api.foo") {
		t.Fatal("name checks")
	}
}

func TestStrictYAMLBoundaries(t *testing.T) {
	in := sample(t)
	for _, value := range []string{"!!str worker", "!custom worker", "&id worker", "[worker]", "{role: worker}", "true", "0x20", "off"} {
		bad := strings.Replace(in, "release: payments-v2", "release: "+value, 1)
		if _, err := Reproduce(strings.NewReader(bad), Options{}); err == nil {
			t.Errorf("accepted %q", value)
		}
	}
	for _, value := range []string{`"on"`, `'true'`, `"123"`} {
		good := strings.Replace(in, "release: payments-v2", "release: "+value, 1)
		if _, err := Reproduce(strings.NewReader(good), Options{}); err != nil {
			t.Errorf("%q: %v", value, err)
		}
	}
}
