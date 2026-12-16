# Contributing to KubeMask

Use invented resource names and values in examples, tests and bug reports. Please include the CLI command, expected result and observed result. Avoid uploading real manifests or decoded output.

## Local checks

```sh
gofmt -w cmd internal pkg
go mod tidy -diff
go vet ./...
go test -race -cover ./...
go build -o kubemask ./cmd/kubemask
./kubemask ask examples/input.yaml
```

Tests use local fixtures and stub HTTP transports and temporary stand-ins for the Codex and Claude Code executables. No provider credentials or running cluster are needed.

For a new diagnostic, include a failing example, a control that changes the smallest relevant field and an inconclusive case. Verify that the output preserves the intended condition after parsing the generated YAML again. Add exclusion tests for unrelated data in output, diagnostics and provider payloads.

See [SECURITY.md](SECURITY.md) for private reporting.

## Supply chain checks

Use the exact Go toolchain from `go.mod`, Python 3.10+ and an authenticated GitHub CLI. Check any module change against the upstream source before updating `scripts/sources.json`. Keep the release tag, exact commit and checksum changes together. A missing signature blocks the change.

```sh
python3 -B -m unittest discover -s scripts
python3 -B scripts/verify_sources.py
go mod download
go mod verify
```

After committing your changes, run `scripts/dist.sh` with a new directory outside the checkout. It checks all four builds and generates the shared inventory. Only the tagged CI workflow publishes signed releases. See the [verification guide](SECURITY.md#verify-a-release).
