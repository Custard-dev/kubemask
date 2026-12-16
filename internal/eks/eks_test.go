package eks

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClassificationAndOutputLimits(t *testing.T) {
	for s, want := range map[string]string{
		"ExpiredToken": "expired", "InvalidClientTokenId": "invalid_token", "AccessDeniedException": "denied", "read timed out": "timeout", "No credentials": "authentication_failed", "private-error": "unavailable", "UnauthorizedException": "authentication_failed",
	} {
		if got := failure(s); got != want {
			t.Fatal(s, got)
		}
	}
	b := bounded{remaining: 2}
	if n, err := b.Write([]byte("ok")); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if _, err := b.Write([]byte("extra")); err == nil {
		t.Fatal("exceeded limit")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, status := command(ctx, "sh", "-c", "exit 0"); status != "timeout" {
		t.Fatal(status)
	}
	if Inspect(t.Context(), Options{}, "x", nil) != nil {
		t.Fatal("implicit EKS access")
	}
	if got := (resource{Status: "private"}).summary().Status; got != "unknown" {
		t.Fatal(got)
	}
}

func TestBoundedReads(t *testing.T) {
	dir := t.TempDir()
	trace := filepath.Join(dir, "calls")
	t.Setenv("TRACE", trace)
	t.Setenv("PATH", dir)
	for k, s := range map[string]string{
		"kubectl": `#!/bin/sh
echo "k $*" >> "$TRACE"
if [ "$MODE" = denied ];then echo Forbidden >&2;exit 1;fi
if [ "$MODE" = unmapped ];then echo '{"kind":"Node","metadata":{"name":"n1"}}';exit;fi
echo '{"kind":"Node","metadata":{"name":"'${5}'","labels":{"eks.amazonaws.com/nodegroup":"group-'${5}'"}}}'`,
		"aws": `#!/bin/sh
echo "aws $*" >> "$TRACE"
case "$*" in
 *list-addons*) echo '{"addons":["vpc-cni"],"nextToken":"page"}';;
 *describe-nodegroup*) echo 'AccessDeniedException private-data' >&2;exit 1;;
 *) exit 5;;
esac`,
	} {
		if err := os.WriteFile(filepath.Join(dir, k), []byte(s), 0700); err != nil {
			t.Fatal(err)
		}
	}
	o := Options{Enabled: true, Profile: "demo", Region: "us-east-1", Cluster: "lab", NodeGroups: true}
	t.Setenv("MODE", "ok")
	if got, status := o.addons(t.Context()); status != "limited" || got != nil {
		t.Fatal(status, got)
	}
	if g := o.groups(t.Context(), "lab", nil); g.Status != "no_assigned_nodes" {
		t.Fatal(g)
	}
	g := o.groups(t.Context(), "lab", []string{"n1", "n2", "n3", "n4", "n5", "n6", "n7"})
	if g.Status != "limited" || g.LinkedNodes != 6 || len(g.Groups) != 4 || g.Groups[0].Status != "denied" {
		t.Fatal(g)
	}
	data, err := json.Marshal(g)
	if err != nil || strings.Contains(string(data), "private") || strings.Contains(string(data), "group-") {
		t.Fatal(string(data))
	}
	b, err := os.ReadFile(trace)
	if err != nil || strings.Count(string(b), " get node ") != 6 || strings.Count(string(b), "list-addons") != 2 || strings.Count(string(b), "describe-nodegroup") != 4 {
		t.Fatal(err, string(b))
	}
	for _, status := range []string{"denied", "unmapped"} {
		t.Setenv("MODE", status)
		if g := o.groups(t.Context(), "lab", []string{"n1"}); g.Status != status || len(g.Groups) != 0 {
			t.Fatal(g)
		}
	}
}
