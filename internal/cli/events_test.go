package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wonderg/kubemask/internal/kube"
)

const eventKubectl = `#!/bin/sh
[ "$1" = --context=lab ] && [ "$2" = --namespace=sample ] && [ "$4" = get ] && [ "$6" = --output=json ] && [ "$7" = --chunk-size=250 ] || exit 1
case "$5" in
 service)
 echo '{"apiVersion":"v1","kind":"Service","metadata":{"name":"cart","namespace":"sample","uid":"private-svc"},"spec":{"selector":{"app":"store"}}}' ;;
 pods)
 echo '{"kind":"List","items":[
 {"kind":"Pod","apiVersion":"v1","metadata":{"name":"target","namespace":"sample","uid":"private-pod","labels":{"app":"store"}}},
 {"kind":"Pod","apiVersion":"v1","metadata":{"name":"other","namespace":"sample","uid":"private-other","labels":{"app":"demo"}}}]}' ;;
 replicasets.apps)
 echo '{"kind":"List","items":[{"kind":"ReplicaSet","apiVersion":"apps/v1","metadata":{"name":"ctrl","namespace":"sample","uid":"private-rs"},"spec":{"template":{"metadata":{"labels":{"app":"store"}}}}}]}' ;;
 deployments.apps|daemonsets.apps|statefulsets.apps)
 echo '{"kind":"List","items":[]}' ;;
 events)
 [ "$8" = --field-selector=type=Warning ] || exit 1
 echo read >> "$TRACE"
 case "$MODE" in
 denied) echo private-marker >&2; exit 1;;
 empty) echo '{"kind":"List","items":[]}';exit;;
 partial) echo '{"kind":"List","metadata":{"continue":"private-marker"},"items":[]}';exit;;
 invalid) echo '{"kind":"List","items":[{"kind":"Event","apiVersion":"v1","metadata":{"namespace":"elsewhere"}}]}';exit;;
 esac
 echo '{"kind":"List","items":[
 {"kind":"Event","apiVersion":"v1","metadata":{"namespace":"sample","name":"private-event"},"type":"Warning","reason":"Unhealthy","message":"private-message","count":20,"involvedObject":{"namespace":"sample","kind":"Pod","name":"target","uid":"private-pod"}},
 {"kind":"Event","apiVersion":"v1","metadata":{"namespace":"sample"},"type":"Warning","reason":"private-reason","involvedObject":{"namespace":"sample","kind":"Service","name":"cart","uid":"private-svc"}},
 {"kind":"Event","apiVersion":"v1","metadata":{"namespace":"sample"},"type":"Warning","reason":"FailedCreate","involvedObject":{"namespace":"sample","kind":"ReplicaSet","name":"ctrl","uid":"private-rs"}},
 {"kind":"Event","apiVersion":"v1","metadata":{"namespace":"sample"},"type":"Warning","reason":"FailedMount","involvedObject":{"namespace":"sample","kind":"Pod","name":"target","uid":"private-old"}},
 {"kind":"Event","apiVersion":"v1","metadata":{"namespace":"sample"},"type":"Warning","reason":"BackOff","involvedObject":{"namespace":"sample","kind":"Pod","name":"other","uid":"private-other"}},
 {"kind":"Event","apiVersion":"v1","metadata":{"namespace":"sample"},"type":"Warning","reason":"BackOff","involvedObject":{"namespace":"sample","kind":"Pod","name":"target"}},
 {"kind":"Event","apiVersion":"v1","metadata":{"namespace":"sample"},"type":"Normal","reason":"BackOff","involvedObject":{"namespace":"sample","kind":"Pod","name":"target","uid":"private-pod"}},
 {"kind":"Event","apiVersion":"v1","metadata":{"namespace":"sample"},"type":"Warning","reason":"BackOff","involvedObject":{"namespace":"elsewhere","kind":"Pod","name":"target","uid":"private-pod"}}]}' ;;
 *) exit 1;;
esac
`

func TestLiveEvents(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(eventKubectl), 0700); err != nil {
		t.Fatal(err)
	}
	trace := filepath.Join(dir, "trace")
	t.Setenv("TRACE", trace)
	t.Setenv("PATH", dir)
	t.Setenv("MODE", "ok")
	run := func(extra ...string) string {
		t.Helper()
		args := []string{"inspect", "--live", "--context", "lab", "--service", "sample/cart"}
		out, diag, err := execute(environment{}, "", append(args, extra...)...)
		if err != nil || diag != "" || strings.Contains(out, "private") {
			t.Fatal(err, diag, out)
		}
		return out
	}
	if out := run("-o", "json"); strings.Contains(out, "\"events\"") {
		t.Fatal(out)
	}
	if _, _, err := execute(environment{}, "", "inspect", sample, "--events"); err == nil || !strings.Contains(err.Error(), "require --live") {
		t.Fatal(err)
	}
	if _, err := os.Stat(trace); !os.IsNotExist(err) {
		t.Fatal("unexpected event request")
	}
	out := run("--events")
	if !strings.Contains(out, "2 warning records") || !strings.Contains(out, "Unhealthy=1") || strings.Contains(out, "FailedCreate") {
		t.Fatal(out)
	}
	for _, mode := range []string{"ok", "denied", "partial", "invalid", "empty"} {
		t.Setenv("MODE", mode)
		out = run("--events", "--workloads", "-o", "json")
		var report struct {
			Events struct {
				Status   string
				Warnings int
				Reasons  map[string]int
			}
		}
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatal(err)
		}
		e := report.Events
		switch mode {
		case "ok":
			if e.Status != "observed" || e.Warnings != 3 || len(e.Reasons) != 3 || e.Reasons["Unhealthy"] != 1 || e.Reasons["Other"] != 1 || e.Reasons["FailedCreate"] != 1 {
				t.Fatal(out)
			}
		case "empty":
			if e.Status != "no_warnings" || e.Warnings != 0 {
				t.Fatal(out)
			}
		default:
			if e.Status != "unavailable" || e.Warnings != 0 || len(e.Reasons) != 0 {
				t.Fatal(out)
			}
		}
	}
	if b, err := os.ReadFile(trace); err != nil || string(b) != strings.Repeat("read\n", 6) {
		t.Fatal(err, string(b))
	}
}

func TestEventComparison(t *testing.T) {
	calls := 0
	report, err := collectReports(t.Context(), time.Millisecond, func() (inspection, error) {
		calls++
		e := &kube.EventSummary{Status: "observed", Warnings: 1, Reasons: map[string]int{"BackOff": 1}}
		if calls == 1 {
			e.Reasons = map[string]int{"Unhealthy": 1}
		}
		return inspection{Events: e}, nil
	})
	if err != nil || report.Comparison != "changed" {
		t.Fatal(err, report)
	}
	var out strings.Builder
	if err := printReport(&out, report); err != nil || !strings.Contains(out.String(), "1 warning record  BackOff=1") || strings.Contains(out.String(), "Unhealthy") {
		t.Fatal(err, out.String())
	}
}
