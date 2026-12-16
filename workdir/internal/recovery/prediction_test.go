package recovery

import (
	"bufio"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func engine() *Engine {
	return &Engine{Fresh: 30 * time.Second, Warning: 15 * time.Minute, Critical: 5 * time.Minute}
}

var epoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// TestPhase2Replay optionally checks the archived live run, including the
// pre-guard predictions immediately after the operator released memory.
func TestPhase2Replay(t *testing.T) {
	path := os.Getenv("KUBESENTINEL_PHASE2_LOG")
	if path == "" {
		t.Skip("set KUBESENTINEL_PHASE2_LOG to the archived live.jsonl")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	release := time.Date(2026, 12, 13, 19, 2, 15, 0, time.UTC)
	streams := map[Identity]*Engine{}
	scan := bufio.NewScanner(f)
	matched, suppressed := 0, 0
	for scan.Scan() {
		var raw Event
		if err := json.Unmarshal(scan.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		if streams[raw.Identity] == nil {
			streams[raw.Identity] = engine()
		}
		got := streams[raw.Identity].Observe(raw.Time, []Sample{raw.Sample})
		if len(got) != 1 {
			t.Fatal(raw)
		}
		ev := got[0]
		if raw.At.Before(release) {
			if ev != raw {
				t.Fatalf("pre-release mismatch: %+v versus %+v", ev, raw)
			}
			if ev.Status == "predicted_failure" {
				matched++
			}
		} else {
			if ev.Status == "predicted_failure" {
				t.Fatal(ev)
			}
			if raw.Status == "predicted_failure" {
				if ev.Status != "warming_up" {
					t.Fatal(ev)
				}
				suppressed++
			}
		}
	}
	if err := scan.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("matched %d live forecasts, suppressed %d post-release forecasts", matched, suppressed)
	if len(streams) != 2 || matched != 2 || suppressed != 2 {
		t.Fatal("unexpected phase 2 evidence")
	}
}

func sample(i int) Sample {
	return Sample{Identity: Identity{ns, app, "a", "uid-a", app, "id-a", 0, 64 << 20}, At: epoch.Add(time.Duration(i) * 10 * time.Second), Usage: (12 << 20) + int64(i)*(400<<10)}
}

func TestGrowthAndControl(t *testing.T) {
	e := engine()
	for i := 0; i <= 60; i++ {
		a, b := sample(i), sample(0)
		b.Pod, b.UID, b.ID, b.At = "b", "uid-b", "id-b", a.At
		events := e.Observe(a.At.Add(2*time.Second), []Sample{a, b})
		if len(events) != 2 {
			t.Fatal(events)
		}
		if i < 60 {
			if events[0].Status != "warming_up" || events[1].Status != "warming_up" {
				t.Fatal(events)
			}
			continue
		}
		f := events[0]
		if f.Status != "predicted_failure" || f.Severity != "warning" || f.Confidence != 1 || f.ETA < 731 || f.ETA > 732 || f.Early <= 0 || f.Late <= 0 || f.Failure != "memory_exhaustion" || events[1].Status != "healthy" {
			t.Fatal(events)
		}
	}
}

func TestTrendAndSeverity(t *testing.T) {
	for _, tc := range []struct {
		name     string
		stepKiB  int64
		severity string
	}{
		{"falling", -100, ""},
		{"slow", 200, "info"},
		{"fast", 650, "critical"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := engine()
			var ev Event
			for i := 0; i <= 60; i++ {
				s := sample(i)
				s.Usage = sample(0).Usage + int64(i)*tc.stepKiB*1024
				ev = e.Observe(s.At, []Sample{s})[0]
			}
			if ev.Severity != tc.severity || (tc.stepKiB < 0 && (ev.Status != "healthy" || ev.ETA != 0)) {
				t.Fatal(ev)
			}
		})
	}
}

func TestInvalidSamples(t *testing.T) {
	for _, tc := range []struct {
		name   string
		modify func(*Sample)
		status string
	}{
		{"stale", func(s *Sample) { s.At = s.At.Add(-31 * time.Second) }, "stale_data"},
		{"future", func(s *Sample) { s.At = s.At.Add(time.Second) }, "invalid_data"},
		{"zero limit", func(s *Sample) { s.Limit = 0 }, "invalid_data"},
		{"negative limit", func(s *Sample) { s.Limit = -1 }, "invalid_data"},
		{"at limit", func(s *Sample) { s.Usage = s.Limit }, "invalid_data"},
		{"zero usage", func(s *Sample) { s.Usage = 0 }, "invalid_data"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := engine()
			s := sample(0)
			tc.modify(&s)
			got := e.Observe(epoch, []Sample{s})[0]
			if got.Status != tc.status || got.ETA != 0 || len(e.histories) != 0 {
				t.Fatal(got)
			}
		})
	}
}

func TestDuplicateAndOrder(t *testing.T) {
	e := engine()
	s := sample(1)
	e.Observe(s.At, []Sample{s})
	if got := e.Observe(s.At.Add(time.Second), []Sample{s}); len(got) != 0 || e.histories[s.Identity].count != 1 {
		t.Fatal(got)
	}
	if got := e.Observe(s.At, []Sample{sample(0)})[0]; got.Status != "invalid_data" || len(e.histories) != 0 {
		t.Fatal(got)
	}
	e.Observe(s.At, []Sample{s})
	s.Usage++
	if got := e.Observe(s.At, []Sample{s})[0]; got.Status != "invalid_data" {
		t.Fatal(got)
	}
}

func TestHistoryReset(t *testing.T) {
	for name, change := range map[string]func(*Sample){
		"release":       func(s *Sample) { s.Usage = sample(0).Usage },
		"uid":           func(s *Sample) { s.UID = "replacement" },
		"container":     func(s *Sample) { s.ID = "replacement" },
		"restart":       func(s *Sample) { s.Restarts++ },
		"limit":         func(s *Sample) { s.Limit *= 2 },
		"gap":           func(s *Sample) { s.At = s.At.Add(21 * time.Second) },
		"disappearance": func(s *Sample) {},
	} {
		t.Run(name, func(t *testing.T) {
			e := engine()
			for i := 0; i < 60; i++ {
				s := sample(i)
				e.Observe(s.At, []Sample{s})
			}
			if name == "disappearance" {
				e.Observe(sample(59).At, nil)
			}
			s := sample(60)
			change(&s)
			got := e.Observe(s.At, []Sample{s})[0]
			if got.Status != "warming_up" || len(e.histories) != 1 || e.histories[s.Identity].count != 1 {
				t.Fatal(got)
			}
		})
	}
}
