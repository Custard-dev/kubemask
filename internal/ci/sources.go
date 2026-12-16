package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

func github(endpoint string, dst any) error {
	return readJSON(exec.Command("gh", "api", "--hostname", "github.com", endpoint), dst)
}

// signedTree follows either a lightweight or annotated tag. Only regular files
// from the pinned, verified commit may appear in a module archive.
func signedTree(path string, p pin, api func(string, any) error) (map[string]string, error) {
	base := "repos/" + strings.TrimPrefix(path, "github.com/") + "/git/"
	type ref struct{ Object struct{ Type, SHA string } }
	var tag ref
	if err := api(base+"ref/tags/"+p.Version, &tag); err != nil {
		return nil, err
	}
	if tag.Object.Type == "tag" {
		if !commitID.MatchString(tag.Object.SHA) {
			return nil, errors.New("invalid annotated tag")
		}
		var annotated ref
		if err := api(base+"tags/"+tag.Object.SHA, &annotated); err != nil {
			return nil, err
		}
		tag = annotated
	}
	if tag.Object.Type != "commit" || tag.Object.SHA != p.Commit {
		return nil, errors.New("tag moved")
	}
	var commit struct {
		SHA          string
		Tree         struct{ SHA string }
		Verification struct {
			Verified bool
			Reason   string
		}
	}
	if err := api(base+"commits/"+p.Commit, &commit); err != nil {
		return nil, err
	}
	if commit.SHA != p.Commit || !commit.Verification.Verified || commit.Verification.Reason != "valid" {
		return nil, errors.New("no verified upstream commit signature")
	}
	if !commitID.MatchString(commit.Tree.SHA) {
		return nil, errors.New("missing Git tree")
	}
	var tree struct {
		SHA       string
		Truncated *bool
		Tree      []struct{ Path, Type, Mode, SHA string }
	}
	if err := api(base+"trees/"+commit.Tree.SHA+"?recursive=1", &tree); err != nil {
		return nil, err
	}
	if tree.Truncated == nil || *tree.Truncated || tree.SHA != commit.Tree.SHA {
		return nil, errors.New("incomplete Git tree")
	}
	files := make(map[string]string)
	for _, f := range tree.Tree {
		if f.Type == "blob" && (f.Mode == "100644" || f.Mode == "100755") {
			files[f.Path] = f.SHA
		}
	}
	return files, nil
}

type download struct{ Path, Version, Sum, GoModSum, Zip, GoMod string }

// Git blob IDs include the uncompressed length and a NUL before the payload.
// This matches Git's object format, independently of Go's module checksums.
func gitBlob(r io.Reader, size uint64) (string, error) {
	h := sha1.New()
	_, _ = fmt.Fprintf(h, "blob %d\x00", size)
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func checkFiles(path string, p pin, d download, tree map[string]string) (int, error) {
	if d.Path != path || d.Version != p.Version || d.Sum != p.Sum || d.GoModSum != p.ModSum {
		return 0, errors.New("module checksum mismatch")
	}
	z, err := zip.OpenReader(d.Zip)
	if err != nil {
		return 0, err
	}
	defer func() { _ = z.Close() }()
	prefix := path + "@" + p.Version + "/"
	seen := make(map[string]bool)
	hasGo := false
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name, ok := strings.CutPrefix(f.Name, prefix)
		if !ok || seen[name] || tree[name] == "" || !f.Mode().IsRegular() {
			return 0, fmt.Errorf("unexpected module file %s", name)
		}
		r, err := f.Open()
		if err != nil {
			return 0, err
		}
		id, err := gitBlob(r, f.UncompressedSize64)
		closeErr := r.Close()
		if err != nil || closeErr != nil {
			return 0, errors.Join(err, closeErr)
		}
		if id != tree[name] {
			return 0, fmt.Errorf("upstream Git source mismatch for %s", name)
		}
		seen[name] = true
		hasGo = hasGo || strings.HasSuffix(name, ".go")
	}
	if !seen["go.mod"] || !hasGo {
		return 0, errors.New("missing module sources")
	}
	mod, err := os.ReadFile(d.GoMod)
	if err != nil {
		return 0, err
	}
	id, err := gitBlob(bytes.NewReader(mod), uint64(len(mod)))
	if err != nil || id != tree["go.mod"] {
		return 0, errors.New("go.mod mismatch")
	}
	return len(seen), nil
}

func verifySources() error {
	pins, _, err := policy()
	if err != nil {
		return err
	}
	// Download outside the checkout with no project go.sum and an empty
	// module cache, so Go checks the public checksum log independently.
	work, err := os.MkdirTemp("", "kubemask-modules-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()
	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return err
	}
	goBin := filepath.Join(strings.TrimSpace(string(root)), "bin", "go")
	for _, path := range slices.Sorted(maps.Keys(pins)) {
		p := pins[path]
		tree, err := signedTree(path, p, github)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		cmd := exec.Command(goBin, "mod", "download", "-json", path+"@"+p.Version)
		cmd.Dir = work
		cmd.Env = append(cmd.Environ(), "GOENV=off", "GOWORK=off", "GOTOOLCHAIN=local",
			"GOMODCACHE="+filepath.Join(work, "modules"), "GOFLAGS=-modcacherw",
			"GOPROXY=https://proxy.golang.org", "GOSUMDB=sum.golang.org",
			"GOPRIVATE=", "GONOPROXY=", "GONOSUMDB=", "GOINSECURE=")
		var d download
		if err := readJSON(cmd, &d); err != nil {
			return err
		}
		count, err := checkFiles(path, p, d, tree)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		fmt.Printf("%s %s %s verified (%d files)\n", path, p.Version, p.Commit, count)
	}
	return nil
}
