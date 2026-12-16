package provider

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// The installed client owns sign-in. KubeMask neither reads its token
// files nor implements a second OAuth client.
type localCLI struct {
	program string
	login   string
	args    []string
}

func cliRequest(name, model, text string) Request {
	var client localCLI
	switch name {
	case "codex":
		client = localCLI{
			program: "codex", login: "codex login",
			args: []string{"exec", "--ephemeral", "--ignore-user-config", "--skip-git-repo-check",
				"--sandbox", "read-only", "--color", "never",
				"--disable", "shell_tool", "--disable", "unified_exec", "--disable", "plugins",
				"--disable", "apps", "--disable", "hooks", "--disable", "multi_agent", "--disable", "multi_agent_v2",
				"-c", `web_search="disabled"`, "-c", "project_doc_max_bytes=0"},
		}
	case "claude":
		client = localCLI{
			program: "claude", login: "claude auth login",
			args: []string{"--print", "--safe-mode", "--no-session-persistence",
				"--output-format", "text", "--strict-mcp-config", "--tools", "", "--disable-slash-commands",
				"--no-chrome", "--permission-mode", "dontAsk"},
		}
	}
	if model != "" {
		client.args = append(client.args, "--model", model)
	} else {
		model = "CLI default"
	}
	if name == "codex" {
		client.args = append(client.args, "-")
	}
	return Request{name: name, cli: &client, body: []byte(text),
		endpoint: fmt.Sprintf("Local %s CLI (model: %s). The CLI controls authentication and remote processing.\nPrompt on stdin:", name, model)}
}

// Carry the user's login locations, not arbitrary provider tokens,
// Kubernetes settings or the directory containing the input file.
func cliEnvironment() []string {
	env := []string{"TERM=dumb", "NO_COLOR=1"}
	for _, key := range []string{"PATH", "HOME", "USER", "LOGNAME", "LANG", "LC_ALL",
		"TMPDIR", "TEMP", "TMP", "SystemRoot", "USERPROFILE", "APPDATA", "LOCALAPPDATA",
		"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_RUNTIME_DIR", "CODEX_HOME", "CLAUDE_CONFIG_DIR"} {
		if value := os.Getenv(key); value != "" {
			env = append(env, key+"="+value)
		}
	}
	return env
}

var errExcessOutput = errors.New("CLI response exceeds 1 MiB")

type limitedOutput struct{ buf bytes.Buffer }

func (w *limitedOutput) Write(p []byte) (int, error) {
	if len(p) > maxReply-w.buf.Len() {
		return 0, errExcessOutput
	}
	return w.buf.Write(p)
}

func (c localCLI) run(parent context.Context, prompt []byte) (answer string, err error) {
	path, err := exec.LookPath(c.program)
	if err != nil || !filepath.IsAbs(path) {
		return "", fmt.Errorf("install %s on PATH and sign in with %s", c.program, c.login)
	}
	dir, err := os.MkdirTemp("", "kubemask-")
	if err != nil {
		return "", errors.New("cannot create temporary CLI directory")
	}
	defer func() {
		if os.RemoveAll(dir) != nil {
			// Never include the private temporary path or client output in a diagnostic.
			answer = ""
			err = errors.Join(err, errors.New("cannot remove temporary CLI directory"))
		}
	}()
	ctx, cancel := context.WithTimeout(parent, 90*time.Second)
	defer cancel()
	var out limitedOutput
	cmd := exec.CommandContext(ctx, path, c.args...)
	cmd.Dir = dir
	cmd.Env = cliEnvironment()
	cmd.Stdin = bytes.NewReader(prompt)
	cmd.Stdout = &out
	// Discard stderr. Login hints and diagnostics may contain account data.
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if errors.Is(err, errExcessOutput) {
			return "", errExcessOutput
		}
		return "", fmt.Errorf("%s failed. Check your CLI version, model and sign-in with %s", c.program, c.login)
	}
	return cleanText(out.buf.String())
}
