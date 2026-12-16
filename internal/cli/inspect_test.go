package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/wonderg/kubemask/pkg/kubemask"
)

func TestInspectCommand(t *testing.T) {
	out, diag, err := execute(environment{}, "", "inspect", sample, "--output", "json", "--fail-on-zero")
	if err == nil || !json.Valid([]byte(out)) || !strings.Contains(out, "zero_matches") {
		t.Fatal(err, out)
	}
	checkPrivate(t, out+diag+err.Error())
	out, _, err = execute(environment{}, "", "inspect", "--file", sample)
	if err != nil || !strings.Contains(out, "not_supplied") {
		t.Fatal(err, out)
	}
	checkPrivate(t, out)
	for _, args := range [][]string{{"--context", "bad", sample}, {"--live", sample}, {"--live"}, {"--live", "--context", "test", "--service", "-bad/ns"}, {"--workloads", sample}, {"--output", "xml", sample}, {"--pod", "lab/demo", sample}, {"--send", sample}} {
		if _, _, err := execute(environment{}, "", append([]string{"inspect"}, args...)...); err == nil {
			t.Fatal(args)
		}
	}
}

func TestInspectGolden(t *testing.T) {
	for _, format := range []string{"text", "json"} {
		out, diag, err := execute(environment{}, "", "inspect", "../../examples/list.yaml", "-o", format)
		if err != nil || diag != "" {
			t.Fatal(err, diag)
		}
		for _, marker := range []string{"checkout", "basket", "batch", "backends", "worker", "lab/"} {
			if strings.Contains(out, marker) {
				t.Fatalf("identifier %q leaked in %s", marker, format)
			}
		}
		if format == "json" {
			var pretty bytes.Buffer
			if err := json.Indent(&pretty, []byte(out), "", "  "); err != nil {
				t.Fatal(err)
			}
			out = pretty.String()
		}
		want, err := os.ReadFile("testdata/inspect." + format)
		if err != nil || out != string(want) {
			t.Fatalf("%s report changed: %v\n%s", format, err, out)
		}
	}
}

func TestRepeatEvidence(t *testing.T) {
	for _, change := range []bool{false, true} {
		calls := 0
		r, err := collectReports(t.Context(), time.Millisecond, func() (kubemask.Report, error) {
			calls++
			r := kubemask.Report{}
			if change && calls == 2 {
				r.Selection.Matched = 1
			}
			return r, nil
		})
		if err != nil || calls != 2 || len(r.CollectedAt) != 2 || (r.Comparison == "changed") != change || (r.Selection.Matched == 1) != change {
			t.Fatal(err, r)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := collectReports(ctx, time.Minute, func() (kubemask.Report, error) { return kubemask.Report{}, nil }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"inspect", sample, "--repeat-after", "1s"}, {"inspect", "--live", "--repeat-after", "2m"}, {"inspect", "--live", "--repeat-after", "0s"}} {
		if _, _, err := execute(environment{}, "", args...); err == nil {
			t.Fatal(args)
		}
	}
}
