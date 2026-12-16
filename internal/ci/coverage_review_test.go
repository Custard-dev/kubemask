package main

import (
	"errors"
	"strings"
	"testing"
)

func TestReviewCountsChangedBlocksOnce(t *testing.T) {
	const profile = "mode: atomic\n" +
		app + "/a.go:1.1,2.1 1 0\n" +
		app + "/a.go:4.2,9.3 2 0\n" +
		app + "/a.go:11.2,13.3 1 5\n" +
		app + "/b.go:4.1,5.1 1 0\n" +
		app + "/a.go:11.1,11.3 0 0\n"
	calls := make(map[string]int)
	total, missed, err := review(strings.NewReader(profile), func(path string) (string, error) {
		calls[path]++
		if path == "a.go" {
			return "@@ -1 +1,0 @@\n@@ -3 +5 @@\n@@ -6 +8,4 @@ func example()", nil
		}
		return "", nil
	})
	must(t, err)
	if total != 2 || len(missed) != 1 || missed[0] != (location{"a.go", 5}) || calls["a.go"] != 1 || calls["b.go"] != 1 {
		t.Fatalf("total=%d missed=%v calls=%v", total, missed, calls)
	}
}

func TestReviewIgnoresDeletionsAndUnsafePaths(t *testing.T) {
	const profile = "mode: atomic\n" +
		app + "/a.go:1.1,4.1 1 0\n" +
		app + "/../bad.go:1.1,4.1 1 0\n" +
		app + "/x,other.go:1.1,4.1 1 0\n" +
		"other.example/file.go:1.1,4.1 1 0\n"
	total, missed, err := review(strings.NewReader(profile), func(path string) (string, error) {
		if path != "a.go" {
			t.Fatalf("unexpected path %s", path)
		}
		return "@@ -1,3 +1,0 @@", nil
	})
	must(t, err)
	if total != 0 || len(missed) != 0 {
		t.Fatalf("total=%d missed=%v", total, missed)
	}
}

func TestReviewErrors(t *testing.T) {
	if err := run([]string{"coverage", "missing", "--bad"}); err == nil || !strings.Contains(err.Error(), "base commit SHA") {
		t.Fatalf("bad base: %v", err)
	}
	failure := errors.New("git diff failed")
	_, _, err := review(strings.NewReader(app+"/file.go:3.1,4.1 1 0"), func(string) (string, error) { return "", failure })
	if !errors.Is(err, failure) {
		t.Fatalf("lost diff error: %v", err)
	}
}
