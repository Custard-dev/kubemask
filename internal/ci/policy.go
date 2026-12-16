package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

type pin struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Sum     string `json:"-"`
	ModSum  string `json:"-"`
}

type manifest struct {
	Go               string
	Require          []struct{ Path, Version string }
	Replace, Exclude []json.RawMessage
}

func policy() (map[string]pin, string, error) {
	var mod manifest
	if err := readJSON(exec.Command("go", "mod", "edit", "-json"), &mod); err != nil {
		return nil, "", err
	}
	if _, err := os.Lstat("vendor"); err == nil {
		return nil, "", errors.New("unexpected vendored code")
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, "", err
	}
	data, err := os.ReadFile("scripts/sources.json")
	if err != nil {
		return nil, "", err
	}
	var pins map[string]pin
	if err := json.Unmarshal(data, &pins); err != nil {
		return nil, "", err
	}
	sums, err := os.ReadFile("go.sum")
	if err != nil {
		return nil, "", err
	}
	if err := checkPolicy(mod, pins, string(sums)); err != nil {
		return nil, "", err
	}
	return pins, "go" + mod.Go, nil
}

func checkPolicy(mod manifest, pins map[string]pin, sums string) error {
	if len(mod.Replace) != 0 || len(mod.Exclude) != 0 {
		return errors.New("module replacements and exclusions are not allowed")
	}
	declared := make(map[string]string)
	for _, m := range mod.Require {
		declared[m.Path] = m.Version
	}
	if len(declared) != len(pins) || len(declared) != len(mod.Require) {
		return errors.New("all dependencies must match scripts/sources.json")
	}
	digests := make(map[string]string)
	for line := range strings.Lines(sums) {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return errors.New("malformed go.sum entry")
		}
		key := fields[0] + " " + fields[1]
		if _, ok := digests[key]; ok {
			return fmt.Errorf("duplicate checksum for %s", key)
		}
		digests[key] = fields[2]
	}
	pathPattern := regexp.MustCompile(`^github\.com/[a-z0-9-]+/[a-z0-9-]+$`)
	versionPattern := regexp.MustCompile(`^v\d+\.\d+\.\d+$`)
	for path, p := range pins {
		if !pathPattern.MatchString(path) || !versionPattern.MatchString(p.Version) || !commitID.MatchString(p.Commit) {
			return fmt.Errorf("unsupported source pin for %s", path)
		}
		if declared[path] != p.Version {
			return fmt.Errorf("%s: version must match scripts/sources.json", path)
		}
		key := path + " " + p.Version
		p.Sum, p.ModSum = digests[key], digests[key+"/go.mod"]
		if p.Sum == "" || p.ModSum == "" {
			return fmt.Errorf("%s: missing checksum", path)
		}
		pins[path] = p
	}
	return nil
}
