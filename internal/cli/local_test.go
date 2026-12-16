package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Stand-in executables let CI exercise the real process boundary without
// a signed-in client or network access.
func TestLocalCLIRoundTrip(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX stubs")
	}
	for _, name := range []string{"codex", "claude"} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("PATH", home)
			for _, env := range []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "CODEX_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN", "KUBECONFIG", "PRIVATE_MARKER"} {
				t.Setenv(env, "test-secret")
			}
			stub := `#!/bin/sh
set -eu
[ -z "${OPENAI_API_KEY-}${ANTHROPIC_API_KEY-}${CODEX_API_KEY-}${CLAUDE_CODE_OAUTH_TOKEN-}${KUBECONFIG-}${PRIVATE_MARKER-}" ] || exit 1
pwd > "$HOME/cwd"
printf '%s\n' "$@" > "$HOME/argv"
/bin/cat > "$HOME/body"
/usr/bin/sed -n 's/^Service \([^ ]*\).*Pod \([^ ]*\) has .*/Compare \1 with \2./p' "$HOME/body"
`
			if err := os.WriteFile(filepath.Join(home, name), []byte(stub), 0700); err != nil {
				t.Fatal(err)
			}
			read := func(file string) string {
				t.Helper()
				data, err := os.ReadFile(filepath.Join(home, file))
				if err != nil {
					t.Fatal(err)
				}
				return string(data)
			}
			args := []string{"ask", sample, "--provider", name}
			preview, _, err := execute(environment{}, "", args...)
			if err != nil || !strings.Contains(preview, "Nothing sent") {
				t.Fatal(err)
			}
			checkPrivate(t, preview)
			args = append(args, "--send")
			if _, _, err := execute(environment{}, "no\n", args...); err == nil {
				t.Fatal("confirmed with no")
			}
			if _, err := os.Stat(filepath.Join(home, "body")); !os.IsNotExist(err) {
				t.Fatal("CLI launched before confirmation")
			}
			out, prompt, err := execute(environment{}, "yes\n", args...)
			if err != nil {
				t.Fatal(err)
			}
			body := read("body")
			if !strings.Contains(prompt, body) || !strings.Contains(body, "Control snapshot:") {
				t.Fatal("preview was not the supplied prompt")
			}
			if !strings.Contains(out, "Compare payments-api with payments-v2-7d9c6f84b5-k8m2p.") {
				t.Fatal(out)
			}
			argv := read("argv")
			if strings.Contains(argv, "snapshot") || strings.Contains(argv, "input.yaml") {
				t.Fatal("prompt or filename exposed on argv")
			}
			// The fixture namespace "sandbox" also occurs in the static --sandbox flag.
			checkPrivate(t, body+prompt+strings.ReplaceAll(argv, "--sandbox\n", ""))
			cwd := strings.TrimSpace(read("cwd"))
			if !strings.HasPrefix(filepath.Base(cwd), "kubemask-") {
				t.Fatal("missing isolated working directory")
			}
			if _, err := os.Stat(cwd); !os.IsNotExist(err) {
				t.Fatal("working directory not removed")
			}
			out, _, err = execute(environment{}, "", append(args, "--yes", "--masked")...)
			if err != nil || !strings.Contains(out, "Compare service-") {
				t.Fatal(err, out)
			}
			checkPrivate(t, out)
		})
	}
}
