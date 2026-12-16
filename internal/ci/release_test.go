package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
)

func TestCheckBinary(t *testing.T) {
	const toolchain = "go1.27.5"
	pins := map[string]pin{module: testPin(), windowsOnly: testPin()}
	for _, tc := range []struct {
		name   string
		mutate func(*debug.BuildInfo)
	}{
		{"valid", nil},
		{"entry point", func(b *debug.BuildInfo) { b.Path = "unexpected" }},
		{"toolchain", func(b *debug.BuildInfo) { b.GoVersion = "go1.0" }},
		{"dirty", func(b *debug.BuildInfo) { b.Settings[5].Value = "true" }},
		{"revision", func(b *debug.BuildInfo) { b.Settings[4].Value = treeID }},
		{"cgo", func(b *debug.BuildInfo) { b.Settings[2].Value = "1" }},
		{"missing setting", func(b *debug.BuildInfo) { b.Settings = b.Settings[1:] }},
		{"missing module", func(b *debug.BuildInfo) { b.Deps = nil }},
		{"duplicate", func(b *debug.BuildInfo) { b.Deps = append(b.Deps, b.Deps[0]) }},
		{"checksum", func(b *debug.BuildInfo) { b.Deps[0].Sum = "bad" }},
		{"version", func(b *debug.BuildInfo) { b.Deps[0].Version = "v1.0.1" }},
		{"unverified", func(b *debug.BuildInfo) { b.Deps[0].Path = "other" }},
		{"replacement", func(b *debug.BuildInfo) { b.Deps[0].Replace = &debug.Module{} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := &debug.BuildInfo{
				Path: app + "/cmd/kubemask", Main: debug.Module{Path: app}, GoVersion: toolchain,
				Settings: []debug.BuildSetting{
					{Key: "GOOS", Value: "darwin"}, {Key: "GOARCH", Value: "arm64"}, {Key: "CGO_ENABLED", Value: "0"},
					{Key: "vcs", Value: "git"}, {Key: "vcs.revision", Value: revision}, {Key: "vcs.modified", Value: "false"},
				},
				Deps: []*debug.Module{{Path: module, Version: "v1.0.0", Sum: "sum"}},
			}
			if tc.mutate != nil {
				tc.mutate(info)
			}
			linked, err := checkBinary(info, pins, "darwin", "arm64", revision, toolchain)
			if tc.mutate == nil {
				must(t, err)
				if len(linked) != 1 || linked[module] != testPin() {
					t.Fatalf("incorrect linked modules: %v", linked)
				}
			} else if err == nil {
				t.Fatal("invalid binary accepted")
			}
		})
	}
}

func TestArchive(t *testing.T) {
	dir := t.TempDir()
	path, bin := filepath.Join(dir, "archive.tar.gz"), filepath.Join(dir, "binary")
	must(t, os.WriteFile(bin, []byte("test"), 0o600))
	for _, tc := range []struct {
		name    string
		entries []string
	}{
		{"valid", []string{"test"}}, {"missing", nil}, {"duplicate", []string{"test", "test"}}, {"modified", []string{"edit"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			gz := gzip.NewWriter(&buf)
			tw := tar.NewWriter(gz)
			for _, body := range tc.entries {
				must(t, tw.WriteHeader(&tar.Header{Name: "kubemask", Mode: 0o755, Size: int64(len(body))}))
				_, err := tw.Write([]byte(body))
				must(t, err)
			}
			must(t, tw.Close())
			must(t, gz.Close())
			must(t, os.WriteFile(path, buf.Bytes(), 0o600))
			err := checkArchive(path, bin)
			if tc.name == "valid" {
				must(t, err)
			} else if err == nil {
				t.Fatal("invalid archive accepted")
			}
		})
	}
}

func TestInventory(t *testing.T) {
	data, err := inventory("1.2.3", revision, "go1.27.5", map[string]pin{module: testPin()})
	must(t, err)
	var bom struct {
		BOMFormat, SpecVersion string
		Metadata               struct {
			Component struct{ Name, Version string }
		}
		Components []struct {
			Name, Version, PURL string
			ExternalReferences  []struct{ URL string }
			Properties          []struct{ Name, Value string }
		}
	}
	must(t, json.Unmarshal(data, &bom))
	if bom.BOMFormat != "CycloneDX" || bom.SpecVersion != "1.5" || bom.Metadata.Component.Name != app || bom.Metadata.Component.Version != "1.2.3" || len(bom.Components) != 1 {
		t.Fatalf("incorrect inventory: %s", data)
	}
	c := bom.Components[0]
	if c.Name != module || c.Version != "v1.0.0" || c.PURL != "pkg:golang/"+module+"@v1.0.0" ||
		len(c.ExternalReferences) != 1 || c.ExternalReferences[0].URL != "https://"+module+"/commit/"+revision ||
		len(c.Properties) != 1 || c.Properties[0].Name != "go:module:sum" || c.Properties[0].Value != "sum" {
		t.Fatalf("incorrect component: %+v", c)
	}
}
