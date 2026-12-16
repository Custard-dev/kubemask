# KubeMask performance

Live inspection used to encode the collector's filtered objects as JSON, parse that JSON as YAML and decode the objects again. With 512 fictional Pods, local diagnosis took **30.43 ms** per operation. Reusing the filtered objects reduced that to **1.60 ms**.

The collector still encodes JSON to enforce the same 4 MiB limit. Only a complete, unread projection from the internal collector can reuse objects. KubeMask checks object counts, identities, labels, selectors and protocols. If it cannot validate this representation, it falls back to the original parser. Files and stdin always use the original parser.

## Results

The [benchmarks](../../pkg/kubemask/benchmark_test.go) use one Service and 512 Pods. Every fourth Pod matches and is ready. Both namespace benchmarks include projection, validation and analysis. They exclude kubectl, authentication, network calls and the initial decoding of kubectl output.

| Operation | Median time before | Median time after | Bytes allocated before | Bytes allocated after | Allocations before | Allocations after |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Inspect namespace | 32.44 ms | 1.57 ms | 41,897,940 | 1,090,037 | 642,425 | 4,567 |
| Diagnose namespace | 30.43 ms | 1.60 ms | 41,887,914 | 1,126,561 | 642,399 | 4,568 |
| Inspect sample file | 100.09 µs | 98.02 µs | 122,185 | 122,230 | 2,190 | 2,190 |
| Reproduce sample | 182.67 µs | 182.59 µs | 278,813 | 278,883 | 5,958 | 5,958 |
| Verify compact rows | 60.00 µs | 62.43 µs | 90,625 | 90,628 | 1,711 | 1,711 |

[Individual measurements](results.csv) come from seven paired runs on an Apple M3 Pro with Go 1.27.5, darwin/arm64 and `GOMAXPROCS=4`. Each benchmark ran for a target of 600 ms. The order of the two builds alternated. The baseline used [cecbdac](https://github.com/wonderg/kubemask/commit/cecbdac3d93b65ea224ff62cec4ecf70b5169880) with the benchmark harness and the existing JSON encoding extracted into a helper.

The small benchmarks use [the payments example](../../examples/input.yaml). Compact verification starts with a prepared example. Its median rose by 2.43 µs, with the same allocation count. The small benchmarks exercise the original file path. These runs show no consistent gain there.

## Flame graphs

The graphs use separate six-second Go pprof runs of `BenchmarkDiagnoseNamespace`. Read each stack from the bottom up. Frame width shows the fraction of samples with that call on the stack. Each panel has its own total. Use the table to compare absolute time and bytes per operation.

### Allocated bytes

Before the change, stacks through `parser.ParseBytes` accounted for 73% of allocated bytes. Another 21% went through `yaml.NodeToValue`. After the change, building the snapshot and encoding JSON account for about 43% and 42% respectively. These counts measure cumulative allocations. They cannot tell you peak memory use or retained heap size.

[![Allocation flame graphs before and after the change. The YAML parser and decoder disappear from the optimized path.](allocations.svg)](allocations.svg)

### CPU samples

The CPU profiles include Go runtime work such as memory management and scheduling. Runtime frames dominate both runs on this host. The application stacks shift from YAML parsing to JSON encoding, validation and selector checks.

[![CPU flame graphs before and after the change. Blue frames show KubeMask and purple frames show the Go runtime.](cpu.svg)](cpu.svg)

## Live checks

Read-only staging checks used the same Service and options for each pair of runs. Both builds returned a matching selection on all six clusters. One additional inspection per build included workloads, EndpointSlices and Warning Events. The Kubernetes responses showed only HTTP GET requests. No model requests ran.

The median elapsed time for `inspect --live --diagnose` was 3.53 s before and 3.08 s after. The kubectl processes accounted for 89% of the combined time after the change. Each cluster had one timed run per build with a fresh discovery cache. These times include the measurement wrapper. Network and authentication delays varied, so the live times cannot establish a speedup.

To isolate local work, we collected one snapshot and replayed it in memory through both paths. Both produced the same diagnosis. Across nine alternating batches of 30 operations per path, the median batch time per operation fell from 28.48 ms to 2.57 ms. The public profiles use fictional data only.

## Repeat the measurements

Run these commands from the repository root. They require no cluster, API key or AI client.

```sh
export GOMAXPROCS=4
go test ./pkg/kubemask -run '^$' -bench '^Benchmark' -benchmem -benchtime=600ms -count=7
```

For a local comparison on the current checkout, `BenchmarkDiagnoseNamespaceViaReader` passes the same JSON through an ordinary reader. This forces the file parser. `BenchmarkDiagnoseNamespace` uses the collector's typed result.

```sh
profiles="$(mktemp -d)"
go test -c -trimpath -o "$profiles/kubemask.test" ./pkg/kubemask
for bench in BenchmarkDiagnoseNamespaceViaReader BenchmarkDiagnoseNamespace; do
  "$profiles/kubemask.test" -test.run='^$' -test.bench="^${bench}$" \
    -test.benchtime=6s -test.benchmem \
    -test.cpuprofile="$profiles/$bench.cpu.pprof" \
    -test.memprofile="$profiles/$bench.mem.pprof"
done
```

Choose **Flame Graph** in the local pprof viewer. Stop each viewer with Ctrl-C before running the next command. Set `bench=BenchmarkDiagnoseNamespaceViaReader` to view the control.

```sh
bench=BenchmarkDiagnoseNamespace
go tool pprof -http=127.0.0.1:0 "$profiles/kubemask.test" "$profiles/$bench.cpu.pprof"
go tool pprof -http=127.0.0.1:0 -sample_index=alloc_space "$profiles/kubemask.test" "$profiles/$bench.mem.pprof"
```

Keep raw profiles and binaries private. They can contain source paths and build information.
