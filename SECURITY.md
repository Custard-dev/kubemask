# Privacy and security

## Before sharing

KubeMask generates an example of a specific selector error. Review the generated files before sharing them. Their structure reveals that a Service and Pod exist, the number of selector conditions, equality between values and the nature of the mismatch.

- The original Service, Pod, namespace and selected labels are associated with fictional aliases for the current process. The reverse mapping is never written to the output directory or included in provider requests. Process memory is not guaranteed to be erased on exit.
- The CLI generates new objects from a small set of fields. Its examples omit unrelated objects and fields, including Secret contents, annotations and environment variables. This is a narrow transformation. Do not rely on it to sanitize arbitrary YAML, logs or files.
- Decoded text contains original names and label values. Treat it as sensitive. Use `--masked` in shared terminals and avoid putting sensitive identifiers in command arguments.
- Preview a provider request before sending. The body includes the fixed request text and fictional data. API credentials are added separately to the relevant provider's request headers. HTTP redirects are refused. Provider error bodies are suppressed. Model outputs are untrusted and may contradict the local check.
- No provider is contacted by default. `--send --yes` bypasses the interactive review. Anyone who controls your configured model service may have access to the transmitted data. Consider the provider's logging and retention policies.

## Reporting a problem

Use [GitHub private vulnerability reporting](https://github.com/wonderg/kubemask/security/advisories/new) for sensitive reports. Use invented manifests, include the version or commit and describe the minimum steps needed to observe the issue. Never attach credentials, actual production data or a private mapping.
