<p align="center">
  <a href="assets/kubemask.svg"><img src="assets/kubemask.png" width="154" height="154" alt="KubeMask, a cube wearing a diving mask and snorkel"></a>
</p>

<h1 align="center">KubeMask</h1>

[![CI](https://github.com/wonderg/kubemask/actions/workflows/ci.yml/badge.svg)](https://github.com/wonderg/kubemask/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/wonderg/kubemask/pkg/kubemask.svg)](https://pkg.go.dev/github.com/wonderg/kubemask/pkg/kubemask)

**Find out why a Kubernetes Service selects no Pods. Keep your production YAML private.**

## Why KubeMask?

Pasting a manifest into an AI chat or a public issue can expose internal service names, private registry URLs, team contacts and environment values. Redacting it by hand can hide the bug.

In this [payments rollout](examples/input.yaml), the `payments-api` Service still selects `release=payments-v1`. The new Pod has `release=payments-v2`. Replace both values with `REDACTED` and the selector appears to match.

KubeMask gives each value its own alias and builds two small examples on your machine. It leaves out unrelated fields and verifies that the first example reproduces the mismatch. In the second, changing one Pod label makes the selector match.

**Offline by default.** You can inspect both examples or get a local explanation without a cluster, kubeconfig or AI account. [Install with Homebrew](#install-with-homebrew) or [build from source](#build-from-source).

## What happens when you ask an AI provider?

<p align="center">
  <a href="assets/flow.png"><img src="assets/flow.png" width="800" alt="KubeMask turns your local Kubernetes YAML into fictional examples. If you send them to Claude, GPT or Gemini, the provider replies with aliases. The alias map stays on your device, where KubeMask restores the original names."></a>
</p>

*The diagram shortens the aliases for readability. KubeMask generates fresh aliases on each run.*

With `--send`, you can review the fixed question, the comparison and both fictional examples before confirming. The provider can still see how the Service and Pod relate. The original YAML and alias map stay on your machine.

KubeMask restores recognized names and label values in the reply locally. **Treat the decoded answer as sensitive.** Use `--masked` if you plan to share it. [Read the privacy limits](SECURITY.md#before-sharing).

## Install with Homebrew

Install from [wonderg/tap](https://github.com/wonderg/homebrew-tap) on macOS or Linux, on ARM64 or x86-64. The formula includes a sample, so you can try KubeMask without a checkout. To follow the diagram, save [the payments example](examples/input.yaml) and pass its path to `kubemask ask`.

```sh
brew install wonderg/tap/kubemask
kubemask --version
sample="$(brew --prefix kubemask)/share/kubemask/examples/input.yaml"
kubemask ask "$sample"
```

To update, run `brew upgrade wonderg/tap/kubemask`. [Release archives and checksums](https://github.com/wonderg/kubemask/releases/latest) are available for manual installation.

## Verify your installation

From v0.2.0, each [release](https://github.com/wonderg/kubemask/releases/latest) includes signed build provenance, checksums and a CycloneDX inventory of linked Go modules. CI verifies the pinned upstream commit signatures and module contents before publishing.

```sh
gh attestation verify "$(command -v kubemask)" --repo wonderg/kubemask \
  --signer-workflow wonderg/kubemask/.github/workflows/ci.yml \
  --source-ref refs/tags/v0.2.0 --deny-self-hosted-runners
```

Use the tag matching your downloaded release. See the [verification guide](SECURITY.md#verify-a-release) for checking archives and understanding the scope of each check.

## Use your Codex or Claude Code login

KubeMask can invoke the CLI you already use. You don't need to give KubeMask an API key. Check your sign-in with `codex login status` or `claude auth status`. If needed, use `codex login` or `claude auth login` in your terminal.

Using the Homebrew sample above, choose one of the following commands. You can substitute your own YAML path for `"$sample"`.

```sh
kubemask ask "$sample" --provider codex --send
kubemask ask "$sample" --provider claude --send
```

Review the fictional prompt and type `yes` to continue. Omit `--send` to preview without starting either CLI. Leave `--model` out to use the client's default model. To keep the response fictional too, add `--masked`.

The [Codex CLI](https://learn.chatgpt.com/docs/non-interactive-mode) and [Claude Code](https://code.claude.com/docs/en/headless) handle their own sign-ins and may send data to their services. Account limits and charges can apply. KubeMask only previews the text it supplies to the client. A client can add its own instructions, policies and metadata. See [privacy and security](SECURITY.md) for details.

## Build from source

With [Go](https://go.dev/dl/) 1.27.5 or newer, run the following from a terminal.

```sh
git clone https://github.com/wonderg/kubemask.git
cd kubemask
go build -o kubemask ./cmd/kubemask
./kubemask ask examples/input.yaml
```

The offline answer uses the names from the [fictional input](examples/input.yaml).

```text
Service payments-api in checkout-prod selects no supplied Pods. Pod payments-v2-7d9c6f84b5-k8m2p has release=payments-v2, but the selector requires release=payments-v1. The control changes only this Pod label.
```

The other Pod still runs the old release in a different namespace. The Service can only select Pods in its own namespace.

```sh
./kubemask reproduce examples/input.yaml --out review
diff -u review/mismatch.yaml review/control.yaml
```

The entire change is one label value. Your aliases will be different each run. A normal `diff` exits with status 1 when files differ.

```diff
-    key-a64f3c7b0091-2: value-a64f3c7b0091-3
+    key-a64f3c7b0091-2: value-a64f3c7b0091-2
```

Read the files as separate snapshots. Both use a placeholder image for static analysis. **Do not deploy the examples.** Changing the Pod label demonstrates a match. Whether to change your real Service or workload depends on which Pods it should serve.

## Use your own manifests

Pass a single rendered multi-document YAML file or `-` for stdin. Without `--out`, `reproduce` previews both snapshots. The output directory must be new.

```sh
./kubemask reproduce examples/input.yaml \
  --service checkout-prod/payments-api \
  --pod checkout-prod/payments-v2-7d9c6f84b5-k8m2p
```

Omit the name flags when the selection is unambiguous. Names in command arguments can appear in shell history. Use `ask --masked` to keep aliases in terminal output.

### Supported case

- A core `v1` Service with a nonempty selector matches zero supplied Pods in its namespace. One candidate Pod has all required keys and exactly one differing value.
- All Services and Pods need explicit namespaces and names. KubeMask compares the supplied Pods only, even when other kinds such as Deployments are present. It does not evaluate workload templates, readiness, endpoints or network connectivity.
- Use rendered documents separated by `---`. Split resource lists before use. Anchors, aliases, duplicate keys and explicit YAML tags are rejected. Quote numeric and boolean-like label values.
- Limits are 4 MiB per input, 1,024 documents and 128 entries per inspected label or selector map. KubeMask stops on ambiguous input or a failed verification.

The CLI builds new objects, then reopens both serialized snapshots and checks the [selector semantics](https://kubernetes.io/docs/concepts/overview/working-with-objects/labels/#label-selectors). Original comments, extra resources, images, annotations, ports and environment variables are excluded from the generated YAML. The [privacy guide](SECURITY.md) explains what remains visible.

## Direct API and Ollama providers

First preview the destination and request body. This step makes no network request and reads no API key.

```sh
./kubemask ask examples/input.yaml --provider ollama --model gemma3:1b
```

If Ollama is running with that model installed, add `--send`. Review the exact new request and type `yes` to send it.

```sh
./kubemask ask examples/input.yaml --provider ollama --model gemma3:1b --send
```

| Provider | API | Credential |
|---|---|---|
| `demo` (default) | Offline selector comparison | None |
| `codex` | Local `codex exec` | Codex CLI sign-in |
| `claude` | Local `claude --print` | Claude Code sign-in |
| `ollama` | [Chat](https://docs.ollama.com/api/chat) at `127.0.0.1:11434` | None |
| `openai` | [Responses](https://developers.openai.com/api/reference/resources/responses/methods/create) with `store: false` | `OPENAI_API_KEY` |
| `anthropic` | [Messages](https://platform.claude.com/docs/en/api/messages/create) | `ANTHROPIC_API_KEY` |
| `gemini` | [Generate content](https://ai.google.dev/gemini-api/docs/generate-content/text-generation) | `GEMINI_API_KEY` |

For the direct OpenAI, Anthropic and Gemini APIs, set the relevant credential in your environment and supply a model ID available to your account. Normal API charges and provider data policies may apply. The model ID is sent as supplied. The `openai` and `anthropic` API options are separate from the `codex` and `claude` CLI options. Check where your Ollama server processes the selected model.

**What leaves your machine?** The request includes a fixed question, a fictional diagnosis and the two fictional snapshots. KubeMask keeps the mapping in memory for one invocation. It replaces recognized aliases in the response locally, once. The program displays the verified result and the model's unverified commentary separately. Models may change a name, omit it or make an incorrect inference.

For unattended use, `--send --yes` skips confirmation. This is required when sending with stdin as the manifest source. Protect decoded output from shared logs. There is no arbitrary prompt field, persisted session or live cluster access.

## Use the Go library

```go
import "github.com/wonderg/kubemask/pkg/kubemask"

// input is an io.Reader containing rendered YAML.
pair, err := kubemask.Reproduce(input, kubemask.Options{})
if err != nil {
    return err
}
// pair.Mismatch and pair.Control contain the fictional YAML.
// Decode locally, using the same Example that created the aliases.
fmt.Println(pair.Decode(pair.Explanation()))
```

To install just the CLI, run `go install github.com/wonderg/kubemask/cmd/kubemask@latest`.

[Contributing](CONTRIBUTING.md) · [Privacy and security](SECURITY.md) · [Apache 2.0](LICENSE)
