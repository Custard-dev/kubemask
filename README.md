<p align="center">
  <a href="assets/kubemask.svg"><img src="assets/kubemask.png" width="154" height="154" alt="KubeMask, a cube wearing a diving mask and snorkel"></a>
</p>

<h1 align="center">KubeMask</h1>

<p align="center"><strong>KubeMask is your privacy layer between AI assistants and Kubernetes</strong></p>

[![CI](https://github.com/wonderg/kubemask/actions/workflows/ci.yml/badge.svg)](https://github.com/wonderg/kubemask/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/wonderg/kubemask/pkg/kubemask.svg)](https://pkg.go.dev/github.com/wonderg/kubemask/pkg/kubemask)

**Find out why a Kubernetes Service selects no Pods. Keep your production YAML private.**

## Why KubeMask?

Pasting a manifest into an AI chat or a public issue can expose internal service names, private registry URLs, team contacts and environment values. Redacting it by hand can hide the bug.

In this [payments rollout](examples/input.yaml), the `payments-api` Service still selects `release=payments-v1`. The new Pod has `release=payments-v2`. Replace both values with `REDACTED` and the selector appears to match.

KubeMask gives each value its own alias and builds two small examples on your machine. It leaves out unrelated fields and verifies that the first example reproduces the mismatch. In the second, changing one Pod label makes the selector match.

**Offline by default.** You can inspect both examples or get a local explanation without a cluster, kubeconfig or AI account. [Install with Homebrew](#install-with-homebrew) or [build from source](#build-from-source).

**Kubernetes access is read-only.** Only [`inspect --live`](#optional-read-only-collection) contacts the Kubernetes API. KubeMask never applies generated YAML, edits labels, scales workloads or runs commands inside Pods.

## Watch the offline chat demo

[![KubeMask finds a selector mismatch, exports a compact prompt with a token estimate and restores the sample labels in a simulated reply.](assets/chat.gif)](assets/chat.gif)

The [VHS recording](assets/chat.tape) uses the [fictional payments example](examples/input.yaml) and a scripted reply. It runs entirely offline. [Try the browser chat steps](#copy-a-prompt-into-a-browser-chat).

## What happens when you ask an AI provider?

<p align="center">
  <a href="assets/flow.png"><img src="assets/flow.png" width="800" alt="KubeMask turns your local Kubernetes YAML into fictional examples. If you send them to Claude, GPT or Gemini, the provider replies with aliases. The alias map stays on your device, where KubeMask restores the original names."></a>
</p>

*The diagram shortens the aliases for readability. KubeMask generates fresh aliases on each run.*

With `--send`, you can review the exact fictional prompt before confirming. The provider can still see how the Service and Pod relate. The original YAML and alias map stay on your machine.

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
  --source-ref refs/tags/v0.6.0 --deny-self-hosted-runners
```

Use the tag matching your downloaded release. See the [verification guide](SECURITY.md#verify-a-release) for checking archives and understanding the scope of each check.

## Copy a prompt into a browser chat

Use `chat` and `decode` offline. Neither command starts an AI client, opens a browser or contacts Kubernetes. KubeMask builds a fictional **Service and Pod selector mismatch** from your input. It cannot sanitize arbitrary configuration, logs or secrets for sharing.

Print the prompt to stdout, or save it and a private session for a later reply. Each export generates fresh aliases.

```sh
sample="$(brew --prefix kubemask)/share/kubemask/examples/input.yaml"
kubemask chat "$sample"
kubemask chat "$sample" --compact --usage --out prompt.txt --session case.key
```

Review and copy **only the contents of `prompt.txt`** into your chat. Keep the original file and `case.key` private. Save the response as plain text in `answer.txt`, then run the following locally.

```sh
kubemask decode "$sample" --session case.key --reply answer.txt --usage
```

Omit `--reply` to paste the reply into the terminal and press Ctrl-D on a new line. Only complete aliases from this export are restored. A reply with no recognized aliases is rejected. **Decoded text can contain real names and values.** Keep it out of the chat and shared logs.

Both output files must be new and are created with owner-only permissions. You can omit `--out` and still use `--session` with stdout. To decode, keep the exact original bytes and repeat any `--service`, `--pod`, `--include-missing` and `--max-changes` options. Delete the session when finished. [Read what the prompt reveals](SECURITY.md#before-sharing).

## Compare prompt sizes and token usage

```sh
kubemask chat "$sample" --compact --usage
kubemask ask "$sample" --provider codex --compact --usage --max-input-tokens 500
```

Both commands work offline. On the payments sample, compact mode reduces the prompt from 1,627 to 531 bytes (67%). Run `--usage` to measure your own case.

- **`--compact`** replaces the two default YAML snapshots with one row per selector key. Each row gives the fictional key, required value and current Pod value (`null` if absent). KubeMask reconstructs the mismatch and matching control and checks both against the full examples before export. This preserves the selector evidence, including repeated values. A model may still interpret the two formats differently.
- **`--usage`** prints exact prompt bytes and an estimated input token count to stderr. Compact mode compares both formats with the same aliases. On `decode`, it estimates the cleaned reply before restoring names. Estimates use a local heuristic for letters, digits, spaces and punctuation. Model tokenization, client instructions, history and request metadata can change actual usage.
- **`--max-input-tokens`** rejects an over-budget estimate before export, credential lookup or client launch. Zero disables the limit. The check never truncates the comparison and cannot cap the provider bill.

With `ask --send --usage`, KubeMask also prints the token counts returned by OpenAI, Anthropic, Gemini, Ollama, Codex or Claude Code when available. The CLI integrations request structured output for this option. Missing usage is shown as `unavailable`. Cache and reasoning counts can overlap other totals. Browser chats provide only local estimates. KubeMask keeps no spending history and does not calculate prices.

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

## Inspect a Service before making an example

Inspection requires v0.3.0 or later. Try the [fictional List](examples/list.yaml) to see how a scaled-down Deployment and equally close candidates appear together.

```sh
./kubemask inspect examples/input.yaml
./kubemask inspect examples/list.yaml --output json
kubectl --context lab -n checkout-prod get services,pods -o json \
  | ./kubemask inspect - --service checkout-prod/payments-api
```

The example finds zero matches and one Pod with a different value. Include **all Pods in the namespace** for a comparison. Filtering by the Service selector removes the very Pods you want to compare. A file can only establish what matched among the objects it contains.

The `v1alpha1` JSON report contains counts and states, without resource names, label text, endpoint addresses or owner IDs. The Go entry point is `kubemask.Inspect(reader, "namespace/service")`. Pass an empty string when the input contains one Service. A completed inspection succeeds even for `zero_matches`. Use `--fail-on-zero` in CI to print the report and then return an error for that state.

| Section | How to read it |
| --- | --- |
| `selection` | `matched`, `zero_matches`, `selectorless` or `external_name`. A terminal or deleting Pod can match labels but does not count as active and ready. Missing readiness is unknown. |
| `candidates` | For zero matches, distance counts absent keys and different values. Extra labels are free. Groups share the same differences and observed values. Controller counts use owner UIDs and follow supplied ReplicaSets to their controllers. The report counts Pods without a supplied controller separately and warns about tied similarity groups. Even a single group cannot establish workload intent. |
| `reproduction` | Availability under the default one-value rule. Inspection never picks a winner from a tie. |
| `templates` | Deployment, StatefulSet and DaemonSet template matches are separate from live Pods. Check desired scale before editing any labels. Unknown replicas and DaemonSets never imply scale-to-zero. |
| `endpointSlices` | Slice counts and endpoint condition observations across address families. Distinct selected Pod UIDs are counted once. Empty slices, unready entries and absent readiness are separate states. |
| `namedPorts` | Each zero-based Service port index with a named target reports the protocol and resolution across selected Pods, including restartable init containers. Slice port counts use the Service port name, protocol and any resolved port number. Numeric targets are skipped. |

Missing optional evidence in a file is `not_supplied`. Live reads distinguish `not_requested`, `unavailable` and a successful query with `no_slices`. Read the status before interpreting zero counts. These checks do not test network traffic.

### Optional read-only collection

```sh
./kubemask inspect --live --context lab --service checkout-prod/payments-api \
  --workloads --endpoints --events --output json
```

Live inspection is read-only. KubeMask uses only `kubectl get` for Kubernetes API reads. The optional [EKS checks](#optional-amazon-eks-health) also read the local context and can look up individual cluster-scoped Nodes when explicitly requested. Both `--context` and `--service namespace/name` are required. Kubernetes uses HTTP `GET` for both [reading a single object and listing a collection](https://kubernetes.io/docs/reference/access-authn-authz/authorization/#request-verb-resource). The [collector](internal/kube/collect.go) uses the following namespace permissions.

| When | Resources | Kubernetes RBAC verb |
| --- | --- | --- |
| Every live inspection | The named Service | `get` |
| Every live inspection | All Pods in that namespace, including near misses | `list` |
| With `--workloads` | Deployments, StatefulSets, DaemonSets and ReplicaSets in `apps` | `list` |
| With `--endpoints` | EndpointSlices in `discovery.k8s.io`, filtered by the Service name label | `list` |
| With `--events` (v0.4.0+) | Warning Events in the namespace, filtered by `type=Warning` | `list` |

KubeMask never requests Secrets, executes commands in Pods or writes to the Kubernetes API. Kubectl may also read API discovery information. Use trusted kubeconfigs and authentication plugins. Read-only access can still expose sensitive Pod fields to the local process. Live inspection prints an aggregate report and cannot send a request to an AI provider.

A failed required read stops inspection. A failed optional group is discarded and reported as unavailable. Separate reads can span a rollout. Add `--repeat-after 5s` to repeat the same read-only requests once after a delay of one second to one minute. The report shows the latest counts, both UTC collection times and whether the aggregate evidence changed. A swap between two Pods can leave the counts unchanged. The exit policy uses the latest result.

KubeMask limits each kubectl response to 32 MiB and each collection to two minutes. The projected objects must still fit the input limits below. See [collector privacy](SECURITY.md#live-inspection).

### Inspect Warning Events

Use `kubemask inspect --live --context lab --service checkout-prod/payments-api --events` to investigate why selected Pods may be unavailable. Without `--events` KubeMask makes no Event request and omits the section. Each enabled collection adds one paginated `kubectl get events --field-selector=type=Warning` list. The local process can see warnings for the entire namespace. KubeMask counts only records whose namespace, kind, name and UID match the Service or a currently selected Pod. With `--workloads`, it also includes Deployments, StatefulSets, DaemonSets and ReplicaSets whose Pod template matches the selector. A selectorless or ExternalName Service includes only its own warnings.

For example, a fictional JSON report might contain this section.

```json
{"events":{"status":"observed","warnings":3,"reasons":{"FailedScheduling":1,"Unhealthy":2}}}
```

Each retained Event counts once, even when Kubernetes groups repeated occurrences. Known reasons include `FailedMount`, `FailedCreate`, `FailedAttachVolume` and `BackOff`. Other reasons become `Other`. KubeMask never prints Event messages, notes or object references. A generic `Failed` or `BackOff` alone cannot distinguish image pulls from other failures.

- `observed` means at least one related Warning record was found.
- `no_warnings` means the list succeeded and no related warnings were found. Events can expire, and deleted Pods are outside the current selection.
- `unavailable` means the Event read failed or returned an incomplete or invalid list. Check namespace Event list permissions. Other evidence remains usable.

Check the template status separately when using `--workloads`. If that read fails, only Service and Pod warnings are eligible. `--repeat-after` compares the latest aggregate counts and reasons. Changes to a message or the occurrence count of a single Event do not change that summary.

### Diagnose backend health

In v0.5.0+, `--diagnose` summarizes regular and init containers for active Pods that match the Service. It uses the same Pod data as inspection. Run it on a supplied file offline, or add it to a live inspection. Use `--workloads` for Deployment progress, `--endpoints` for endpoint readiness and `--events` for related warnings.

```sh
kubemask inspect examples/list.yaml --diagnose
kubemask inspect --live --context lab --service checkout-prod/payments-api \
  --diagnose --workloads --endpoints --events -o json
```

Look at `diagnosis.regular` and `diagnosis.init` for observed container counts, readiness, restarts, waiting and termination reasons. A Pod with two waiting containers contributes two container observations and one `affectedPods` count. This count includes waiting containers during startup and current failed terminations. Successful init completion, prior terminations and restart history alone do not mark a Pod as affected. A previous `OOMKilled` is historical evidence. Check current status before inferring memory pressure. Missing status and unknown readiness are reported separately.

`findings` lists direct symptoms first, followed by contextual evidence and a read-only next check for each finding. A deployment counts as stalled only when the controller has observed the current generation and reports `Progressing=False` with `ProgressDeadlineExceeded`. A generic Event reason cannot establish an image pull failure. Reports include a local privacy summary. Omit the new flags to retain the original output. Existing exit policies are unchanged.

### Optional Amazon EKS health

Use a trusted AWS CLI with existing credentials. `--eks` enables diagnosis and requires an explicit profile, Region and cluster. Only this option enables EKS diagnostics. A kubeconfig authentication plugin may still use AWS to authenticate ordinary Kubernetes reads.

```sh
kubemask inspect --live --context lab --service checkout-prod/payments-api \
  --eks --aws-profile example --aws-region us-east-1 --eks-cluster lab
```

| Evidence | Additional read access | If unavailable |
| --- | --- | --- |
| Cluster | `eks:DescribeCluster` | Keep Kubernetes results. Skip other EKS reads. |
| Managed VPC CNI, CoreDNS, kube-proxy and EBS CSI | `eks:ListAddons`, `eks:DescribeAddon` | Report the read status. `not_managed` only means the add-on was absent from a complete managed list. |
| Optional `--eks-nodegroups` | Kubernetes `get` on individual Nodes, then `eks:DescribeNodegroup` for linked managed groups | Report missing mapping or access. Never infer a group for an unassigned Pod. |

The CLI uses `kubectl config view --minify` locally to compare the selected context's HTTPS server with the EKS endpoint. A mismatch, including an alternate proxy URL, suppresses AWS findings. The CLI leaves kubeconfig unchanged. No account or Region scans run.

Each sample allows up to two add-on pages, four add-on descriptions, six distinct assigned Nodes and four groups linked by the `eks.amazonaws.com/nodegroup` label. EKS enrichment has a separate 60-second budget, a 12-second limit per command and a 2 MiB response limit per command. Repeating an inspection repeats those reads. Check `limited`, `unmapped`, `denied`, `expired`, `invalid_token`, `authentication_failed`, `timeout` or `unavailable` before interpreting counts. For an invalid token, check the selected profile and its validity in that Region.

Read the infrastructure section separately. A degraded VPC CNI add-on alongside a Pod sandbox warning is a reason to investigate networking. It does not prove subnet exhaustion. Only fixed health categories and issue counts appear. Unknown issue codes become `Other`. No cluster-side installation or resource creation is needed.

### Additional examples with explicit change limits

`ask` and `reproduce` still default to one differing value. Add `--include-missing` to allow a key that is absent. The first snapshot omits it and the control adds it. Use `--max-changes 2 --pod namespace/name` to allow up to two changes on that Pod. The upper bound is eight. Combine both flags for mixed changes. The Go equivalent is `ReproduceWith(reader, options, Changes{IncludeMissing: true, MaxChanges: 2})` in the kubemask package.

Every control must match and every original difference must survive serialization. Any matching Pod in the Service namespace still blocks reproduction. The control demonstrates a comparison only. Confirm workload intent before making a real change.

## Use your own manifests

Pass a rendered YAML or JSON file or `-` for stdin. Without `--out`, `reproduce` previews both snapshots. The output directory must be new.

```sh
./kubemask reproduce examples/input.yaml \
  --service checkout-prod/payments-api \
  --pod checkout-prod/payments-v2-7d9c6f84b5-k8m2p
```

Omit the name flags when the selection is unambiguous. Names in command arguments can appear in shell history. Use `ask --masked` to keep aliases in terminal output.

### Default reproduction case

- A core `v1` Service with a nonempty selector matches zero supplied Pods in its namespace. One candidate Pod has all required keys and exactly one differing value.
- All Services and Pods need explicit namespaces and names. KubeMask compares the supplied Pods only, even when other kinds such as Deployments are present. Use `inspect` for additional evidence.
- Use rendered documents separated by `---`. A v1 List or a typed list of a supported resource also works. Nested lists, continuation tokens and conflicting item types are rejected. Anchors, aliases, duplicate keys and explicit YAML tags are rejected. Quote numeric and boolean-like label values.
- Limits are 4 MiB per input, 1,024 documents, 1,024 objects after expanding lists and 128 entries per inspected label or selector map. KubeMask stops on ambiguous input or a failed verification.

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

**What leaves your machine?** The request includes a fixed question and a fictional comparison, either as two YAML snapshots with a diagnosis or as compact rows. KubeMask keeps the mapping in memory for one invocation. It replaces recognized aliases in the response locally, once. The program displays the verified result and the model's unverified commentary separately. Models may change a name, omit it or make an incorrect inference.

For unattended use, `--send --yes` skips confirmation. This is required when sending with stdin as the manifest source. Protect decoded output from shared logs. Provider requests have no arbitrary prompt field or persisted session. Live inspection cannot send a provider request.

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

[Changelog](CHANGELOG.md) · [Contributing](CONTRIBUTING.md) · [Privacy and security](SECURITY.md) · [Apache 2.0](LICENSE)
