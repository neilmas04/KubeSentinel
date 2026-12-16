# KubeSentinel source walkthrough

Paths are relative to the repository root. Line numbers refer to the Phase 6 checkout. The two files in the estimator section are inherited Apache-2.0 Ruptura code. The lab, observation adapter, policy, operator workflow and dashboard are KubeSentinel additions.

## 1. Trace the measurement

- `deploy/kubesentinel/lab.yaml` lines 24–44, `Handler.do_GET`, exports the cgroup working set, limit and CPU counter with pod UID labels. Prometheus scrapes the headless Service every 10 seconds (lines 172–179).
- `workdir/internal/recovery/actions.go` lines 126–158, `Client.inventory` and `Client.Read`, collect Deployment, ReplicaSet and pod identities. In `workdir/internal/recovery/metrics.go` lines 176–220, `read` queries the namespace-local Prometheus Service proxy using `proxy+url.QueryEscape(selector)`. The 60-second range is for finding a recent sample. It does not substitute for the estimator history.
- `matrix.match` in that file, lines 110–167, requires exactly one matching working-set and limit pair at the same timestamp after container start. It checks the UID, pod, instance and configured limit. Missing, ambiguous or mismatched telemetry fails closed.
- `workdir/internal/recovery/prediction.go` lines 9–23 and 55–88, `Engine.Observe`, indexes histories by identity including pod UID, container ID, restart count and limit. Duplicate samples are silent. Missing identities lose history. Gaps and large memory releases restart warm-up.

```go
est, ok := h.estimator.Observe(s.At, float64(s.Usage), float64(s.Limit), s.Restarts)
```

## 2. Explain the inherited Ruptura estimator

`workdir/internal/failuremodes/saturation.go` lines 73–116, `NewSaturation` and `Saturation.Observe`, normalize usage by limit. They retain at most 120 samples within 30 minutes and require five points spanning at least ten minutes.

`workdir/internal/failuremodes/band.go` lines 10–21, `pairSlopes`, computes every forward-time pair's change in usage fraction per second, then sorts the slopes.

```go
slopes = append(slopes, (points[j].usage-points[i].usage)/dt)
```

`theilSen` in saturation.go lines 197–218 takes the central sorted slope, averaging both central slopes for an even count. Flat pairs contribute to the median but are excluded from the agreement denominator.

```go
return median, float64(positive) / float64(changing)
```

Agreement measures direction among changing pairs. It is not a calibrated probability. A positive slope, at least 80% agreement and the sustained-growth, deceleration and cycle guards are required. Lines 100–115 calculate the exhaustion horizon.

```go
slope, agree := theilSen(slopes)
```

```go
etf := time.Duration(remaining / slope * float64(time.Second))
```

The remaining fraction is one minus current usage. `slopeBand` and `failureBand` in band.go lines 25–46 use quartile slopes for bounds. A nonpositive lower slope leaves the late bound unknown. Small positive idle trends can produce a distant informational estimate.

## 3. Distinguish prediction, eligibility and authorization

`workdir/cmd/kubesentinel/main.go` lines 57–109 write structured observations and decisions. The CLI calls `e.Observe(now, samples)` and `c.Step(samples, events)`. It has its own history. The dashboard never supplies a decision input.

`workdir/internal/recovery/policy.go` lines 15–50, `Defaults`, `remaining` and `Policy.reject`, require an age-adjusted ETA in (0, 600] seconds, at least 90% agreement and samples at most 30 seconds old. `snapshot.safety` at line 104 checks opt-in, stable capacity, PDB, stateless ownership, exact target prediction, unchanged peers and at least one healthy peer.

`workdir/internal/recovery/controller.go` lines 54–96, `Controller.enabled`, `Step` and `consider`, guard a single operation and count distinct qualifying predictions. Phase 6 never sets TrialUID. Three qualifying predictions and a successful preflight lead to line 183.

```go
emit("would_recover", "safety_checks_passed")
```

`experiments/phase6.py` lines 42–57, `launch`, starts the scoped CLI with an absent gate. `run` at line 63 holds the existing Windows mutex. The approved ALRM growth signal is sent at line 113. `authorize` at line 185 checks the live run, exact target identity and dry-run decision before creating the UID file. A later observation must still pass policy, preflight and the final gate recheck. The 600-second cooldown and 120-second verification deadline are unchanged.

## 4. Follow the Kubernetes action

- `workdir/internal/recovery/actions.go` lines 45–105, `Scoped`, reads the local HTTPS endpoint, CA and short-lived ServiceAccount token through stdin. It validates the endpoint, subject and expiry, pins the CA, refuses redirects and uses a bounded HTTP client. The request is created with `http.NewRequestWithContext` at line 74. The Authorization header is set at line 78 and `resp, err := h.Do(req)` runs at line 80.
- `eviction`, lines 108–118, builds a policy/v1 Eviction with a UID precondition. The scoped closure at line 103 posts it to the namespaced pod eviction subresource. The observer's `Reader` at line 33 has only GET access in code.

```go
"deleteOptions": map[string]any{"preconditions": map[string]string{"uid": id.UID}},
```

- `controller.go` lines 198–218 inspect the HTTP result, distinguish unknown responses and rejections, and only enter verification for a successful response. There is no delete fallback.
- `workdir/internal/recovery/verification.go` lines 8–27, `Controller.verify`, polls every two seconds. `snapshot.verified` at line 29 checks original absence, unchanged generation and peers, one new Ready UID from the same ReplicaSet, fresh matched telemetry, zero replacement restarts and restored capacity. The operator adds a separate 30-second stability check.

## 5. Trace what the browser displays

- `workdir/cmd/kubesentinel-dashboard/main.go` lines 81–155, `state.snapshot` and `state.run`, keep the dashboard observer independent. `workdir/internal/recovery/dashboard.go` line 30, `Client.DashboardRead`, uses the same metric matcher. Browser polling does not trigger actions.
- `experiments/phase6.py` lines 89–100, `publish`, atomically updates a local summary of the latest target observation and up to 32 CLI decisions. The original JSONL remains in the run folder. The API does not accept a log path.
- `workdir/cmd/kubesentinel-dashboard/demo.go` lines 30–64, `demoView.matches` and `demo`, validate typed fields, source identity, freshness, heartbeat and STOP. A stale or finished run can show recorded decisions but never a live controller forecast. On dashboard restart a matching current observation is required.
- `workdir/cmd/kubesentinel-dashboard/api.go` lines 149–153 add the separate demo value to GET /api/v1/overview. `dashboard/src/App.svelte` lines 58–62, 107–122 and 227–251 poll and label the source. `dashboard/src/data.js` lines 33–61, `projection`, `controllerSeries` and `timeline`, turn the actual ETA and decision timestamps into a dashed guide and timeline. `dashboard/src/History.svelte` line 27 renders the event sequence. Phase 3 remains separately labeled.
