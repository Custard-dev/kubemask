package kube

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCollect(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
[ "$1" = --context=lab ] && [ "$2" = --namespace=sample ] && [ "$4" = get ] || exit 1
case "$5" in
 service)
 [ "$8" = cart ] || exit 1
 echo '{"kind":"Service","apiVersion":"v1","metadata":{"namespace":"sample","name":"cart"},"spec":{"selector":{"key":"val"}}}'
 ;;
 pods)
 case "$MODE" in
 denied) echo private-marker >&2; exit 1;;
 partial) echo '{"kind":"List","metadata":{"continue":"private-marker"},"items":[]}';exit;;
 esac
 echo '{"kind":"List","items":[{"kind":"Pod","apiVersion":"v1","metadata":{"namespace":"sample","name":"one","annotations":{"demo":"private-marker"}},"spec":{"containers":[{"image":"private-marker"}]}}]}'
 ;;
 deployments.apps|daemonsets.apps|statefulsets.apps|replicasets.apps|endpointslices.discovery.k8s.io)
 [ "$MODE" != optional ] || exit 1
 echo '{"kind":"List","items":[]}' ;;
 *) exit 1;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	for _, mode := range []string{"ok", "denied", "partial", "optional"} {
		t.Setenv("MODE", mode)
		r, err := Collect(t.Context(), "lab", "sample/cart", CollectOptions{Workloads: true, Endpoints: true})
		if mode == "denied" || mode == "partial" {
			if err == nil || strings.Contains(err.Error(), "private-marker") {
				t.Fatal(err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(r.Input)
		if strings.Contains(string(data), "private-marker") {
			t.Fatal("unrelated field retained")
		}
		if mode == "optional" && (r.Templates != "unavailable" || r.Slices != "unavailable") {
			t.Fatal(r)
		}
		if mode == "ok" && (r.Templates != "observed" || r.Slices != "no_slices") {
			t.Fatal(r)
		}
	}
}
