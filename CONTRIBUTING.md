# Contributing to KubeMask

Use invented resource names and values in examples, tests and bug reports. Please include the CLI command, expected result and observed result. Avoid uploading real manifests or decoded output.

## Changelog

When a change affects users or contributors, add a short entry under **Unreleased** in [CHANGELOG.md](CHANGELOG.md) in the same PR. Explain what changed and any action needed to upgrade. Use the existing categories and link the relevant issue or PR when available. Skip internal changes that leave behavior and workflows unchanged.

Coding agents should follow [AGENTS.md](https://github.com/wonderg/kubemask/blob/main/AGENTS.md) for entry and release instructions.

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

Run `go test -count=1 -run '^TestSyntheticRollout' ./internal/cli` to check a selector change, denied reads and prompt privacy. A temporary `kubectl` returns fictional objects from `internal/cli/testdata/rollout.json` and 250 generated Pods. Use invented data for new cases. Keep cluster exports out of fixtures, even after redaction.

For a new diagnostic, include a failing example, a control that changes the smallest relevant field and an inconclusive case. Verify that the output preserves the intended condition after parsing the generated YAML again. Add exclusion tests for unrelated data in output, diagnostics and provider payloads.

See [SECURITY.md](SECURITY.md) for private reporting.

## Performance

Use the [benchmarks and profiling guide](https://github.com/wonderg/kubemask/tree/main/docs/performance) to compare the collector with ordinary file input. Use fictional fixtures. Keep raw profiles and test binaries outside the checkout.

## Pull request checks

The `lint` job checks Go, shell scripts and GitHub Actions. CI verifies the SHA-256 digest of each linter archive before running it. See [the installer](scripts/install-ci-linters.sh) for the exact versions. On your machine, install the tools for your platform and run these commands from the repository root.

```sh
golangci-lint run ./...
actionlint
shellcheck scripts/*.sh
zizmor --offline .github/workflows
```

The `test` job checks all six provider previews with synthetic data. It also fuzzes the selector logic for 15 seconds. To reproduce that step, run `go test -run='^$' -fuzz='^FuzzReproduce$' -fuzztime=15s -parallel=2 ./pkg/kubemask`.

On pull requests, the job summary highlights Go blocks that overlap changed lines and received no test coverage. These are review hints. The report uses local Git history and the Go coverage profile. It sends no source or coverage data to an external review service.

To check your committed changes locally, run the following with an up-to-date `origin/main`.

```sh
go test -race -coverprofile=coverage.out ./...
go run ./internal/ci coverage coverage.out "$(git merge-base origin/main HEAD)"
```

## Supply chain checks

Use the exact Go toolchain from `go.mod` and an authenticated GitHub CLI. The checks in `internal/ci` use only the Go standard library. Run them from the repository root. The verifier downloads each pinned module into an isolated cache for comparison with the signed upstream source.

Check any module change against the upstream source before updating `scripts/sources.json`. Keep the release tag, exact commit and checksum changes together. A missing signature blocks the change.

```sh
GOPROXY=off go test ./internal/ci
GOPROXY=off go run ./internal/ci verify-sources
go mod download
go mod verify
```

After committing your changes, run `scripts/dist.sh` with a new directory outside the checkout. It checks all four builds and generates the shared inventory. Only the tagged CI workflow publishes signed releases. See the [verification guide](SECURITY.md#verify-a-release).
