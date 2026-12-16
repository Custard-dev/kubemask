package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
)

// Cobra links this module only on Windows, outside the release matrix.
const windowsOnly = "github.com/inconshreveable/mousetrap"

func checkBinary(info *debug.BuildInfo, pins map[string]pin, goos, arch, revision, toolchain string) (map[string]pin, error) {
	if info.Path != app+"/cmd/kubemask" || info.Main.Path != app {
		return nil, errors.New("unexpected entry point")
	}
	if info.GoVersion != toolchain {
		return nil, errors.New("unexpected toolchain")
	}
	settings := make(map[string]string)
	for _, s := range info.Settings {
		settings[s.Key] = s.Value
	}
	for key, expected := range map[string]string{
		"GOOS": goos, "GOARCH": arch, "CGO_ENABLED": "0",
		"vcs": "git", "vcs.revision": revision, "vcs.modified": "false",
	} {
		if settings[key] != expected {
			return nil, fmt.Errorf("incorrect build setting %s", key)
		}
	}
	linked := make(map[string]pin)
	for _, dep := range info.Deps {
		p, ok := pins[dep.Path]
		_, duplicate := linked[dep.Path]
		if !ok || dep.Replace != nil || duplicate || dep.Path == windowsOnly {
			return nil, fmt.Errorf("unexpected or replaced module %s", dep.Path)
		}
		if dep.Version != p.Version || dep.Sum != p.Sum {
			return nil, fmt.Errorf("incorrect version or checksum for %s", dep.Path)
		}
		linked[dep.Path] = p
	}
	for path := range pins {
		if _, ok := linked[path]; !ok && path != windowsOnly {
			return nil, fmt.Errorf("missing linked module %s", path)
		}
	}
	return linked, nil
}

func checkArchive(filename, binary string) error {
	want, err := os.ReadFile(binary)
	if err != nil {
		return err
	}
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	found := false
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if h.Name != "kubemask" {
			continue
		}
		if found || h.Typeflag != tar.TypeReg || h.Size != int64(len(want)) {
			return errors.New("unexpected packaged executable")
		}
		got, err := io.ReadAll(tr)
		if err != nil {
			return err
		}
		if !bytes.Equal(got, want) {
			return errors.New("packaged executable differs from verified binary")
		}
		found = true
	}
	if !found {
		return errors.New("missing packaged executable")
	}
	// Drain the gzip footer so a damaged archive fails the checksum check.
	_, err = io.Copy(io.Discard, gz)
	return err
}

func inventory(version, revision, toolchain string, linked map[string]pin) ([]byte, error) {
	type object = map[string]any
	source := func(path, commit string) []object {
		return []object{{"type": "vcs", "url": "https://" + path + "/commit/" + commit}}
	}
	components := make([]object, 0, len(linked))
	for _, path := range slices.Sorted(maps.Keys(linked)) {
		p := linked[path]
		components = append(components, object{
			"type": "library", "name": path, "version": p.Version,
			"purl":               "pkg:golang/" + path + "@" + p.Version,
			"externalReferences": source(path, p.Commit),
			"properties":         []object{{"name": "go:module:sum", "value": p.Sum}},
		})
	}
	return json.MarshalIndent(object{
		"bomFormat": "CycloneDX", "specVersion": "1.5", "version": 1,
		"metadata": object{"component": object{
			"type": "application", "name": app, "version": version,
			"externalReferences": source(app, revision),
			"properties":         []object{{"name": "go:toolchain", "value": toolchain}},
		}},
		"components": components,
	}, "", "  ")
}

func verifyDist(dest, version string) error {
	pins, toolchain, err := policy()
	if err != nil {
		return err
	}
	head, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		return err
	}
	revision := strings.TrimSpace(string(head))
	var linked map[string]pin
	for _, goos := range []string{"darwin", "linux"} {
		for _, arch := range []string{"arm64", "amd64"} {
			name := fmt.Sprintf("kubemask_%s_%s_%s", version, goos, arch)
			binary := filepath.Join(dest, "bin", name)
			info, err := buildinfo.ReadFile(binary)
			if err != nil {
				return err
			}
			linked, err = checkBinary(info, pins, goos, arch, revision, toolchain)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if err := checkArchive(filepath.Join(dest, name+".tar.gz"), binary); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			fmt.Printf("%s: verified %d linked modules and source revision\n", name, len(linked))
		}
	}
	data, err := inventory(version, revision, toolchain, linked)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dest, "sbom.cdx.json"), append(data, '\n'), 0o644)
}
