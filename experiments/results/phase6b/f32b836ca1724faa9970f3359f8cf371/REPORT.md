# KubeSentinel | Live Inventory recovery

14 December 2026 · kind-microservices-lab / kubesentinel-demo · action `60656fde71fd15c9`

**Verified.** One approved Inventory eviction returned HTTP 201. Kubernetes restored two Ready replicas. All 19 customer-path requests started between initiation and verification succeeded. The replacement used 95.16% less working-set memory than the original at the decision sample.

[Five-minute explanation and exact repeat commands](../live-20261214-2143/WALKTHROUGH.md) · [Read-only dashboard](http://127.0.0.1:8766/#history)

## Show these screens in order

1. [Healthy shop](../live-20261214-2143/before-overview.png) and [original identity](../live-20261214-2143/before-monitoring.png)
2. [Controlled growth on hx8mc](growth.png)
3. [Scoped CLI forecast and projection](forecast.png)
4. [Dry-run passed](eligible.png)
5. [Eviction accepted while Inventory had one Ready pod](accepted.png)
6. [Original and replacement UIDs with verified timeline](verified-history.png)
7. [Replacement memory and readiness](replacement.png)
8. [Customer order counters after recovery](availability.png)

## What happened

The [controller log](controller.jsonl) records successive observations, decisions and API status. Times below are UTC. Dashboard screenshots use IST.

| Time | Evidence |
|---|---|
| 16:19:56.754 | Growth requested on hx8mc alone after approval. The scoped controller started with eviction disabled. |
| 16:29:55.253 | First forecast at observation 61 after 600 seconds of samples. 42.97 MiB of 64 MiB, 67.14%, ETA 353.96 s and 99.89% rising-pair agreement. |
| 16:30:11.275 | Observation 63 passed the third qualifying forecast and safety checks. ETA at sample 334.11 s, agreement 99.90%, 68.98% memory. The gate remained closed pending separate approval. |
| 16:31:47.291 | After explicit approval the CLI initiated one policy/v1 eviction with UID precondition on observation 72. The sample ETA was 253.13 s. Adjusted remaining time was 245.60 s. |
| 16:31:47.385 | API accepted the request with HTTP 201. The local client records the status and discards the response body. |
| 16:31:47.477 | The [Kubernetes watch](pod-watch.txt) saw the new replica Pending after the original entered deletion. The original then reached Succeeded with zero restarts. |
| 16:31:50 | Replacement Ready according to Kubernetes, approximately 2.71 s from initiation. The Ready timestamp has whole-second precision. |
| 16:32:09.406 | Full verification after 22.12 s. Original absent, unchanged peer, both replicas available and matching fresh replacement telemetry. Working set fell from 48.97 MiB (76.52%) to 2.37 MiB (3.70%). |
| 16:32:42.336 | Operator finished the stability check with two available replicas and 2.71 MiB on the replacement. |

| Inventory role | Pod | UID |
|---|---|---|
| Original | inventory-864667d8f4-hx8mc | ad2215ec-1f39-4d41-95a0-6766623909ee |
| Replacement | inventory-864667d8f4-hwbd9 | b0bf3933-03e5-439a-bd26-84e41f0a9e07 |
| Unchanged peer | inventory-864667d8f4-l6tn7 | 0d4f9c9d-843b-47b8-93fa-d6d321174c82 |

## Checkout availability and limitations

[Interval records](recovery-orders.json) include requests started from 16:31:47.291248 through 16:32:09.406479 UTC. The [continuous client](../orders-78c89c24844a45fdb050ad7f24c829d0/http.jsonl) recorded 19 successes and zero failures. The peer answered 13 and the replacement answered six. The separate [operator](http.jsonl) recorded eight successes and zero failures during that same interval, and 257/257 across the run. The pre-existing traffic client stopped with the operator STOP before its 1,500-request cap. The dashboard counters are cumulative across the Order process lifetime.

The [Kubernetes snapshots](kubernetes.jsonl) show a temporary availability dip to 1/2. [Events](events.txt) show a refused readiness connection on the departing pod and one during replacement startup. The observer temporarily withheld incomplete memory samples while waiting for fresh telemetry. No OOM or restart was observed. Successful samples cannot prove uninterrupted service, and the actual exhaustion time remains unknown because the pod was replaced and growth was bounded.

[Initial](initial.json) and [final](final.json) identities · [Metrics](metrics.jsonl) · [Run summary](run.json) · [Final dashboard](after.json) · [Pod and budget status](after.txt) · [Cleanup](cleanup.txt)

The original process and its memory mappings are gone. The replacement and peer are idle. The CLI exited, STOP is present, the UID gate and temporary eviction permission are absent, and the dashboard remains in observe mode. All 114 frozen Phase 4 checksums matched. This authorization is consumed. A repeat needs fresh, separate approvals and a current UID.
