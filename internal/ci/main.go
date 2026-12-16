// Command ci runs KubeMask's repository checks from the checkout root.
// Keep it standard-library only so it can check modules before they are used.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
)

const app = "github.com/wonderg/kubemask"

var commitID = regexp.MustCompile(`^[0-9a-f]{40}$`)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	switch {
	case len(args) == 1 && args[0] == "verify-sources":
		return verifySources()
	case len(args) == 3 && args[0] == "verify-dist":
		return verifyDist(args[1], args[2])
	case len(args) == 3 && args[0] == "coverage":
		return coverageReview(args[1], args[2])
	default:
		return errors.New("usage: ci verify-sources | verify-dist DIR VERSION | coverage PROFILE BASE_SHA")
	}
}

func readJSON(cmd *exec.Cmd, dst any) error {
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("%s: %w", cmd, err)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("%s: %w", cmd, err)
	}
	return nil
}
