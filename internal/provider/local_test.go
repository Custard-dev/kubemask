package provider

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/wonderg/kubemask/pkg/kubemask"
)

func TestLocalRequest(t *testing.T) {
	for _, name := range []string{"codex", "claude"} {
		t.Run(name, func(t *testing.T) {
			r, err := Prepare(name, "", kubemask.Example{})
			if err != nil || r.cli == nil || r.cli.program != name || r.credential != "" {
				t.Fatal("expected a local CLI with no API credential", err)
			}
			if slices.Contains(r.cli.args, "--model") {
				t.Fatal("default model was overridden")
			}
			flags := []string{"exec", "--ephemeral", "--ignore-user-config", "read-only", "shell_tool", "web_search=\"disabled\"", "-"}
			if name == "claude" {
				flags = []string{"--print", "--safe-mode", "--no-session-persistence", "--strict-mcp-config", "--tools", "", "dontAsk"}
			}
			for _, flag := range flags {
				if !slices.Contains(r.cli.args, flag) {
					t.Errorf("missing argument %q", flag)
				}
			}
			if _, err := Prepare(name, "--bad-model", kubemask.Example{}); err == nil {
				t.Fatal("accepted a model flag")
			}
			explicit, err := Prepare(name, "test-model", kubemask.Example{})
			if err != nil || !slices.Contains(explicit.cli.args, "test-model") || !strings.Contains(explicit.Preview(), "test-model") {
				t.Fatal("explicit model missing")
			}
			t.Setenv("PATH", t.TempDir())
			if _, err := r.Send(context.Background(), nil, nil); err == nil || !strings.Contains(err.Error(), r.cli.login) {
				t.Fatal("missing install hint", err)
			}
		})
	}
}

func TestCommandFailureIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX stub")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	stub := "#!/bin/sh\necho stdout-private\necho stderr-private >&2\nexit 2\n"
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(stub), 0700); err != nil {
		t.Fatal(err)
	}
	r, err := Prepare("claude", "", kubemask.Example{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := r.Send(context.Background(), nil, nil)
	if err == nil || result != "" || strings.Contains(err.Error(), "private") || !strings.Contains(err.Error(), "claude auth login") {
		t.Fatalf("expected private error, got %q %v", result, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.Send(ctx, nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

func TestCLICleanupFailureIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("requires POSIX directory permissions as an unprivileged user")
	}
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("PATH", dir)
	// Deny removal of the marker, then restore permissions for test cleanup.
	t.Cleanup(func() {
		dirs, _ := filepath.Glob(filepath.Join(dir, "kubemask-*"))
		for _, path := range dirs {
			if err := os.Chmod(path, 0700); err != nil {
				t.Error(err)
			}
		}
	})
	stub := "#!/bin/sh\necho private-output\n: > private-marker\n/bin/chmod 500 .\n"
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(stub), 0700); err != nil {
		t.Fatal(err)
	}
	r, err := Prepare("claude", "", kubemask.Example{})
	if err != nil {
		t.Fatal(err)
	}
	answer, err := r.Send(context.Background(), nil, nil)
	if answer != "" || err == nil || err.Error() != "cannot remove temporary CLI directory" {
		t.Fatalf("unexpected result on cleanup failure: %q, %v", answer, err)
	}
}

func TestLimitOutput(t *testing.T) {
	var dst limitedOutput
	if _, err := dst.Write([]byte("text")); err != nil {
		t.Fatal(err)
	}
	if _, err := dst.Write(make([]byte, maxReply)); !errors.Is(err, errExcessOutput) {
		t.Fatal(err)
	}
	if dst.buf.String() != "text" {
		t.Fatal("retained oversized response")
	}
}

func TestOpenAINullError(t *testing.T) {
	got, err := parse("openai", []byte(`{"error":null,"output":[{"type":"message","content":[{"type":"output_text","text":"ok"}]}]}`))
	if err != nil || got != "ok" {
		t.Fatalf("got %q %v", got, err)
	}
}
