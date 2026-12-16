package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/benfradjselim/ruptura/internal/recovery"
)

func TestControllerFeed(t *testing.T) {
	t.Chdir(t.TempDir())
	const dir = results + recovery.Feed + "/"
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	e := recovery.Event{Status: "predicted_failure", Time: now}
	e.Namespace = recovery.Namespace
	e.Deployment = recovery.Workload
	e.Container = recovery.Workload
	e.Pod = recovery.Workload + "-test"
	e.UID = "uid"
	e.ID = "container"
	e.At = now
	pods := []stream{{Event: e}}
	v := demoView{Run: strings.Repeat("a", 32), Pod: e.Pod, Target: e.UID, Container: e.ID, Started: now.Add(-time.Minute), Heartbeat: now, Outcome: "running", Forecast: &e, Armed: true}
	save := func() {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(dir+"current.json", b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	save()
	if got := demo(now, pods); got == nil || !got.Live || got.Forecast == nil || !got.Armed {
		t.Fatal("live")
	}
	if demo(now, nil).Forecast != nil {
		t.Fatal("unmatched after restart")
	}
	if got := demo(now.Add(15*time.Second), pods); got.Live || got.Armed || got.Forecast != nil {
		t.Fatal("stale heartbeat")
	}
	if err := os.WriteFile(dir+"STOP", nil, 0600); err != nil {
		t.Fatal(err)
	}
	if got := demo(now, pods); got.Live || got.Armed || got.Forecast != nil {
		t.Fatal("STOP")
	}
	v.Outcome = "verified"
	v.Decisions = []recovery.Decision{{Prediction: e, Timestamp: now, Action: "recorded", Event: "recovery_verified"}}
	save()
	if got := demo(now, pods); got.Live || got.Forecast != nil || len(got.Decisions) != 1 {
		t.Fatal("archive")
	}
	v.Decisions[0].Prediction.Namespace = "other"
	save()
	if demo(now, pods) != nil {
		t.Fatal("wrong namespace")
	}
	v.Decisions = make([]recovery.Decision, 33)
	save()
	if demo(now, pods) != nil {
		t.Fatal("oversized")
	}
}
