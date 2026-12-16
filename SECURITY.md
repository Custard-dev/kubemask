# Privacy and security

## Before sharing

KubeMask generates an example of a specific selector error. Review the generated files before sharing them. Their structure reveals that a Service and Pod exist, the number of selector conditions, equality between values and the nature of the mismatch.

- The original Service, Pod, namespace and selected labels are associated with fictional aliases for the current process. The reverse mapping is never written to the output directory or included in provider requests. Process memory is not guaranteed to be erased on exit.
- The CLI generates new objects from a small set of fields. Its examples omit unrelated objects and fields, including Secret contents, annotations and environment variables. This is a narrow transformation. Do not rely on it to sanitize arbitrary YAML, logs or files.
- Decoded text contains original names and label values. Treat it as sensitive. Use `--masked` in shared terminals and avoid putting sensitive identifiers in command arguments.
- Preview a provider request before sending. The body includes the fixed request text and fictional data. For direct API calls, credentials are added separately to the relevant provider's request headers. HTTP redirects are refused. Provider error bodies are suppressed. Model outputs are untrusted and may contradict the local check.
- No provider is contacted by default. `--send --yes` bypasses the interactive review. Anyone who controls your configured model service may have access to the transmitted data. Consider the provider's logging and retention policies.

## Local client integrations

Only use `--provider codex` or `--provider claude` with trusted CLI installations on your `PATH`. KubeMask launches a fresh process in an empty temporary directory and sends the previewed prompt over stdin. It supplies a limited environment with paths to the user's home and CLI configuration, excluding API key environment variables. KubeMask never reads token files. The client handles its own authentication.

- Codex runs in ephemeral, read-only mode with user configuration, shell tools, web search, hooks, plugins and apps disabled.
- Claude Code runs in print mode with safe mode, no session persistence, an empty tool list and strict MCP configuration.
- These flags limit context. They cannot guarantee isolation from an installed application, machine policy, provider-side processing or logging. Use the offline default for sensitive work. Check [Codex](https://learn.chatgpt.com/docs/non-interactive-mode) or [Claude Code](https://code.claude.com/docs/en/cli-reference) documentation for client behavior.
- Keep the client up to date. Tested with Codex CLI 0.177.4 and Claude Code 2.1.332. A failed command stops the request without falling back to an API key or retrying with fewer restrictions.

## Reporting a problem

Use [GitHub private vulnerability reporting](https://github.com/wonderg/kubemask/security/advisories/new) for sensitive reports. Use invented manifests, include the version or commit and describe the minimum steps needed to observe the issue. Never attach credentials, actual production data or a private mapping.
