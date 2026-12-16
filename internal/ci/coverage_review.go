package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

type lineRange struct{ first, last int }
type location struct {
	path string
	line int
}

var hunk = regexp.MustCompile(`(?m)^@@ -[\d,]+ \+(\d+)(?:,(\d+))? @@`)

func addedRanges(diff string) ([]lineRange, error) {
	var ranges []lineRange
	for _, match := range hunk.FindAllStringSubmatch(diff, -1) {
		first, err := strconv.Atoi(match[1])
		if err != nil {
			return nil, err
		}
		// Git omits the count on a one-line hunk. A deletion adds zero lines.
		count := 1
		if match[2] != "" {
			count, err = strconv.Atoi(match[2])
			if err != nil {
				return nil, err
			}
		}
		if count > 0 {
			ranges = append(ranges, lineRange{first, first + count - 1})
		}
	}
	return ranges, nil
}

func review(profile io.Reader, diffFor func(string) (string, error)) (int, []location, error) {
	changes := make(map[string][]lineRange)
	var missed []location
	var total int
	safePath := regexp.MustCompile(`^[\w./-]+\.go$`)
	scanner := bufio.NewScanner(profile)
	for scanner.Scan() {
		entry, ok := strings.CutPrefix(scanner.Text(), app+"/")
		if !ok {
			continue
		}
		path, positions, ok := strings.Cut(entry, ":")
		// Paths are printed in both Markdown and GitHub Actions annotations.
		if !ok || !safePath.MatchString(path) || strings.Contains("/"+path, "/../") || strings.HasPrefix(path, "/") {
			continue
		}
		var first, last, startCol, endCol, statements, hits int
		if _, err := fmt.Sscanf(positions, "%d.%d,%d.%d %d %d", &first, &startCol, &last, &endCol, &statements, &hits); err != nil {
			return 0, nil, fmt.Errorf("invalid coverage for %s: %w", path, err)
		}
		if statements == 0 {
			continue
		}
		if _, ok := changes[path]; !ok {
			diff, err := diffFor(path)
			if err != nil {
				return 0, nil, err
			}
			changes[path], err = addedRanges(diff)
			if err != nil {
				return 0, nil, err
			}
		}
		for _, span := range changes[path] {
			if span.first <= last && span.last >= first {
				total++
				if hits == 0 {
					missed = append(missed, location{path, max(span.first, first)})
				}
				break
			}
		}
	}
	return total, missed, scanner.Err()
}

func coverageReview(filename, base string) error {
	if !commitID.MatchString(base) {
		return errors.New("expected the base commit SHA")
	}
	f, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	total, missed, err := review(f, func(path string) (string, error) {
		diff, err := exec.Command("git", "diff", "--no-ext-diff", "--no-color", "-U0", base, "HEAD", "--", path).Output()
		return string(diff), err
	})
	if err != nil {
		return err
	}
	fmt.Print("### Test coverage of changed Go code\n\n")
	if total == 0 {
		fmt.Println("No changes overlap instrumented Go blocks.")
		return nil
	}
	fmt.Printf("Tests exercised %d of %d Go blocks touching changed lines.\n\n", total-len(missed), total)
	for _, m := range missed[:min(10, len(missed))] {
		fmt.Printf("- `%s:%d` was not exercised.\n", m.path, m.line)
		fmt.Fprintf(os.Stderr, "::notice file=%s,line=%d::Tests missed this changed Go block.\n", m.path, m.line)
	}
	if len(missed) > 10 {
		fmt.Printf("\n%d more blocks omitted.\n", len(missed)-10)
	}
	return nil
}
