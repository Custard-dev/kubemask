package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	module   = "github.com/example/unit"
	revision = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	treeID   = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func testPin() pin {
	return pin{Version: "v1.0.0", Commit: revision, Sum: "sum", ModSum: "mod"}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestPolicyFromCheckout(t *testing.T) {
	// Exercise go mod edit and the on-disk policy without fetching any modules.
	t.Chdir(t.TempDir())
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	must(t, os.Mkdir("scripts", 0o700))
	for path, content := range map[string]string{
		"go.mod":               "module example.com/fixture\n\ngo 1.24.0\n\nrequire " + module + " v1.0.0 // indirect\n",
		"go.sum":               module + " v1.0.0 sum\n" + module + " v1.0.0/go.mod mod\n",
		"scripts/sources.json": `{"` + module + `":{"version":"v1.0.0","commit":"` + revision + `"}}`,
	} {
		must(t, os.WriteFile(path, []byte(content), 0o600))
	}
	pins, toolchain, err := policy()
	must(t, err)
	if len(pins) != 1 || pins[module] != testPin() || toolchain != "go1.24.0" {
		t.Fatalf("unexpected pins or toolchain: %v %s", pins, toolchain)
	}
	must(t, os.Mkdir("vendor", 0o700))
	if err := run([]string{"verify-dist", "dist", "1.0.0"}); err == nil || !strings.Contains(err.Error(), "vendored code") {
		t.Fatalf("expected vendor rejection before inspecting binaries, got %v", err)
	}
}

func TestPolicy(t *testing.T) {
	const sums = module + " v1.0.0 sum\n" + module + " v1.0.0/go.mod mod\n"
	for _, tc := range []struct {
		name   string
		mutate func(*manifest, *pin, *string)
	}{
		{"valid", nil},
		{"replace", func(m *manifest, _ *pin, _ *string) { m.Replace = []json.RawMessage{nil} }},
		{"exclude", func(m *manifest, _ *pin, _ *string) { m.Exclude = []json.RawMessage{nil} }},
		{"unlisted", func(m *manifest, _ *pin, _ *string) { m.Require = nil }},
		{"version", func(_ *manifest, p *pin, _ *string) { p.Version = "v1.0.1" }},
		{"commit", func(_ *manifest, p *pin, _ *string) { p.Commit = "invalid" }},
		{"duplicate checksum", func(_ *manifest, _ *pin, s *string) { *s += sums }},
		{"missing go.mod checksum", func(_ *manifest, _ *pin, s *string) { *s = module + " v1.0.0 sum\n" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := manifest{Require: []struct{ Path, Version string }{{module, "v1.0.0"}}}
			p := pin{Version: "v1.0.0", Commit: revision}
			s := sums
			if tc.mutate != nil {
				tc.mutate(&m, &p, &s)
			}
			pins := map[string]pin{module: p}
			err := checkPolicy(m, pins, s)
			if tc.mutate == nil {
				must(t, err)
				if pins[module] != testPin() {
					t.Fatalf("incorrect checksums: %+v", pins)
				}
			} else if err == nil {
				t.Fatal("invalid source policy accepted")
			}
		})
	}
}

func TestSignedTree(t *testing.T) {
	const base = "repos/example/unit/git/"
	const ref = "ref/tags/v1.0.0"
	const commit = "commits/" + revision
	const tree = "trees/" + treeID + "?recursive=1"
	const normal = `{"object":{"type":"commit","sha":"` + revision + `"}}`
	const signed = `{"sha":"` + revision + `","verification":{"verified":true,"reason":"valid"},"tree":{"sha":"` + treeID + `"}}`
	const complete = `{"sha":"` + treeID + `","truncated":false,"tree":[{"path":"unit.go","sha":"blob","type":"blob","mode":"100644"},{"path":"link","sha":"bad","type":"blob","mode":"120000"}]}`
	for _, tc := range []struct{ name, endpoint, data, failure string }{
		{"lightweight", ref, normal, ""},
		{"annotated", ref, `{"object":{"type":"tag","sha":"` + treeID + `"}}`, ""},
		{"tag moved", ref, strings.Replace(normal, revision, treeID, 1), "tag moved"},
		{"unsigned", commit, strings.Replace(signed, "true", "false", 1), "signature"},
		{"invalid reason", commit, strings.Replace(signed, "valid", "unsigned", 1), "signature"},
		{"truncated", tree, strings.Replace(complete, "false", "true", 1), "incomplete"},
		{"missing evidence", tree, strings.Replace(complete, "false", "null", 1), "incomplete"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			replies := map[string]string{ref: normal, "tags/" + treeID: normal, commit: signed, tree: complete}
			replies[tc.endpoint] = tc.data
			files, err := signedTree(module, testPin(), func(path string, dst any) error {
				response, ok := replies[strings.TrimPrefix(path, base)]
				if !strings.HasPrefix(path, base) || !ok {
					return fmt.Errorf("unexpected GitHub request %s", path)
				}
				return json.Unmarshal([]byte(response), dst)
			})
			if tc.failure != "" {
				if err == nil || !strings.Contains(err.Error(), tc.failure) {
					t.Fatalf("expected %s, got %v", tc.failure, err)
				}
				return
			}
			must(t, err)
			if len(files) != 1 || files["unit.go"] != "blob" {
				t.Fatalf("unexpected files: %v", files)
			}
		})
	}
}

func TestModuleFiles(t *testing.T) {
	dir := t.TempDir()
	d := download{Path: module, Version: "v1.0.0", Sum: "sum", GoModSum: "mod", Zip: filepath.Join(dir, "module.zip"), GoMod: filepath.Join(dir, "go.mod")}
	// git hash-object --stdin for the four bytes "test".
	const blob = "30d74d258442c7c65512eafab474568dd706c430"
	for _, tc := range []struct{ name, files, source, mod, sum string }{
		{"valid", "go.mod unit.go", blob, "test", "sum"},
		{"tampered source", "go.mod unit.go", revision, "test", "sum"},
		{"tampered go.mod", "go.mod unit.go", blob, "edit", "sum"},
		{"duplicate", "go.mod unit.go unit.go", blob, "test", "sum"},
		{"unexpected", "go.mod unit.go other.go", blob, "test", "sum"},
		{"missing go.mod", "unit.go", blob, "test", "sum"},
		{"missing source", "go.mod", blob, "test", "sum"},
		{"checksum", "go.mod unit.go", blob, "test", "bad"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			z := zip.NewWriter(&buf)
			for _, name := range strings.Fields(tc.files) {
				f, err := z.Create(module + "@v1.0.0/" + name)
				must(t, err)
				_, err = f.Write([]byte("test"))
				must(t, err)
			}
			must(t, z.Close())
			must(t, os.WriteFile(d.Zip, buf.Bytes(), 0o600))
			must(t, os.WriteFile(d.GoMod, []byte(tc.mod), 0o600))
			d.Sum = tc.sum
			count, err := checkFiles(module, testPin(), d, map[string]string{"go.mod": blob, "unit.go": tc.source})
			if tc.name == "valid" {
				must(t, err)
				if count != 2 {
					t.Fatalf("verified %d files", count)
				}
			} else if err == nil {
				t.Fatal("invalid module accepted")
			}
		})
	}
}
