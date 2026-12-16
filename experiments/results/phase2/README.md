# Phase 2 live experiment

## Results on 14 December 2026 IST

The 690-second observer recorded 70 distinct scrapes per replica in [live.jsonl](live.jsonl), including baseline and release. The target was experiment-fbf45bb8b-66zrn. Operator signal times from the workload log were 18:52:21.571 to 19:02:15.086 UTC on 13 December (9m 53.5s active). The ten-minute history includes about 22 seconds of baseline. The control experiment-fbf45bb8b-lpppc had no forecasts. Both replicas and Prometheus finished Ready with zero restarts. No OOM or recovery action occurred.

| Target sample UTC | Working set bytes | Observation |
| --- | ---: | --- |
| 18:52:19.064 | 11,960,320 | Before growth |
| 18:57:29.064 | 23,244,800 | Warming up |
| 19:01:59.064 | 33,144,832 | First prediction after 61 samples, 49.39% used |
| 19:02:09.064 | 33,439,744 | Last sample before stop |
| 19:02:19.064 | 12,185,600 | Mappings released |

The measured rise to the first forecast was about 35.7 KiB/s over 580 seconds. The first ETA was 931.69s (early 911.54s, late 941.34s), agreement 0.999453, severity info. The second ETA was 923.60s. Both exceeded the 900s warning horizon. No actual exhaustion time was measured.

The raw log also includes two lagging forecasts at 19:02:19 and 19:02:29 UTC after release. The final wrapper restarts warm-up when working set drops by at least ten percentage points of capacity in one step. This provisional rule was validated by replay, not a second live growth run. Replay exactly matched both pre-stop forecasts and suppressed both lagging ones. The final executable also passed a live snapshot check. [Focused results](tests.txt) include the replay. Build and vet passed with Go 1.26.12.

To repeat the archived replay from workdir with Go on PATH, run

```bash
KUBESENTINEL_PHASE2_LOG="$(realpath ../experiments/results/phase2/live.jsonl)" go test -count=1 -v ./internal/recovery -run TestPhase2Replay
```

## Reproduce

Use Ubuntu WSL with the Phase 1 Windows kubectl.exe credentials and Go toolchain. Start from the repository root. The predictor reads only the opted-in experiment in `kind-microservices-lab`. The two signal commands below are separate operator actions inside one lab pod. No signal is sent by the Go program.

```bash
cd /mnt/d/KubeSentinel
lab() { kubectl.exe --context kind-microservices-lab -n kubesentinel-lab "$@"; }
lab apply -f deploy/kubesentinel/lab.yaml
lab rollout status deployment/experiment --timeout=120s
lab rollout status deployment/prometheus --timeout=120s
cd workdir
export PATH="$HOME/.local/kubesentinel-4698793/go/bin:$PATH" GOPROXY=off
go test -count=1 -v ./internal/recovery ./cmd/kubesentinel
go vet ./internal/recovery ./cmd/kubesentinel
go build -o /tmp/kubesentinel-phase2 ./cmd/kubesentinel
/tmp/kubesentinel-phase2 -once
```

Allow DNS discovery and scrapes. Confirm two fresh warming_up events with 67108864-byte limits, low initial usage and two Ready replicas. Use a fresh log so previous predictions cannot be mistaken for this run. Run in the same shell.

```bash
pod=$(lab get pods -l app=experiment,kubesentinel-lab=true -o jsonpath='{.items[0].metadata.name}' | tr -d '\r')
lab get pods -l app=experiment -o wide
log=$(mktemp)
echo "$pod $log"
timeout 690 /tmp/kubesentinel-phase2 -samples > "$log" &
observer=$!
sleep 16
tail -n 2 "$log"
lab exec "$pod" -- /bin/sh -c 'kill -USR1 1'
tail -f "$log"
```

At the first `predicted_failure` for the chosen pod or any safety concern, press Ctrl-C to leave tail and immediately stop growth in the same shell. Verify release on the next scrapes. The observer exits at its time limit with timeout status 124.

```bash
lab exec "$pod" -- /bin/sh -c 'kill -USR2 1'
sleep 20
lab logs "$pod" --timestamps | grep growth
lab get pods -l app=experiment
tail -n 4 "$log"
wait "$observer"
```

## Interpretation and safety

- Each step maps and touches 140 KiB every four seconds. Set `GROWTH_KIB_PER_SECOND` in the manifest to change the rate (1–40). Only the signaled pod grows. Independent of the observer, the server releases mappings after 780 seconds, before adding more than 27 MiB, or if the next step would reach 70% of cgroup memory.max using memory.current. These checks run in the server loop. USR2 releases early.
- The 35 KiB/s setting with about 11.4 MiB initially used implies about 25.6 minutes to 64 MiB if sustained without the safeguards. The forecast extrapolates working set. Page cache, allocator overhead, garbage collection and other cgroup charges affect actual OOM timing.
- Polls every eight seconds select the newest aligned pair of raw scrape timestamps. The service proxy uses the host identity. Inventory checks require the Deployment, ReplicaSet and pod opt-in labels, matching owner UIDs, a single Ready experiment container and a matching limit. Supported limit formats are integer bytes, Ki, Mi and Gi. An invalid query or incomplete snapshot clears history. Duplicate samples are silent. The default age and gap cutoff is 30s (`-fresh`).
- Unchanged Ruptura saturation uses at least five observations over ten minutes, a 30-minute window capped at 120 points, at least 80% rising agreement and additional trend guards. Confidence is the fraction of changing sample pairs that rise. ETA bounds derive from slope quartiles. Neither confidence nor bounds quantify the probability of an OOM.
- Provisional severity is info beyond 15 minutes, warning within 15 minutes and critical within 5 minutes (`-warning`, `-critical`). ETA starts at observed_at. Healthy means no qualifying forecast after warm-up. Without `-samples`, the application reports transitions and one-minute updates. All times in the evidence are UTC.
