# Phase 4 complete | 14 December 2026 IST

The [final report](REPORT.md) and [summary](summary.csv) supersede the [shutdown checkpoint](paused-checkpoint.md). No trial remains. Leave STOP in place. The old launch instructions are historical.

Completed in order N | C A B | A B C | B C A. The [trial ledger](trials.csv) also retains an interrupted A and a timed-out B. The original 35 files passed [pause checksum](checkpoint-sha256.txt) verification. See [raw evidence](raw/), [final checksums](final-sha256.txt) and [figures](figures/). A separate approved maintenance eviction between B attempts is recorded in maintenance.txt.

The sequence exited successfully. No runner, recovery process or enabled gate remained. The target restarted after its final OOM, resetting all growth state. The untouched peer remained idle. At 10:13 IST, experiment was 2/2, Prometheus 1/1 and the disruption budget allowed one disruption. Fresh samples showed 11,755,520 bytes on jzm5t and 16,781,312 on xxl8d. The current restart counts of one each include a Docker startup restart on the peer. The target's restart belongs to native trial 3.

Phase 5 UI and API integration awaits its dedicated prompt. No UI changes were made.
