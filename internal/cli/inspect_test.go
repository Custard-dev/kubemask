package cli

import (
	"encoding/json"
	"strings"
	"testing"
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
