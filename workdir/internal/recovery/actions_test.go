package recovery

import (
	"encoding/json"
	"testing"
	"time"
)

func TestEviction(t *testing.T) {
	e := forecast(epoch)
	path, body, err := eviction(e.Identity)
	var obj struct {
		APIVersion, Kind string
		DeleteOptions    struct{ Preconditions struct{ UID string } }
	}
	if err != nil || path != "/api/v1/namespaces/"+ns+"/pods/"+app+"-a/eviction" || json.Unmarshal(body, &obj) != nil ||
		obj.APIVersion != "policy/v1" || obj.Kind != "Eviction" || obj.DeleteOptions.Preconditions.UID != e.UID {
		t.Fatal(path, string(body))
	}
	e.Namespace = "default"
	if _, _, err := eviction(e.Identity); err == nil {
		t.Fatal("cross namespace")
	}
}

func TestVerification(t *testing.T) {
	e := forecast(epoch)
	start := epoch.Add(time.Second)
	before := labSnapshot(t, e)
	base, reason := before.safety(e, epoch, Defaults())
	if reason != "" {
		t.Fatal(reason)
	}
	d := Decision{Prediction: e, Started: &start}
	now := epoch.Add(15 * time.Second)
	if before.verified(&d, base, now, 30*time.Second) {
		t.Fatal("original still present")
	}
	f := forecast(now)
	f.Pod, f.UID = app+"-c", "new"
	after := labSnapshot(t, f)
	p := &after.pods.Items[0]
	p.Metadata.CreationTimestamp = start.Add(time.Second)
	p.Status.Conditions[0].LastTransitionTime = start.Add(4 * time.Second)
	after.deployment.Status.AvailableReplicas = 1
	if after.verified(&d, base, now, 30*time.Second) {
		t.Fatal("deployment short")
	}
	after.deployment.Status.AvailableReplicas = 2
	if after.verified(&d, base, now.Add(time.Minute), 30*time.Second) {
		t.Fatal("stale replacement")
	}
	if !after.verified(&d, base, now, 30*time.Second) || d.Replacement.UID != "new" || d.Ready == nil || d.Gone == nil {
		t.Fatal(d)
	}
}

func TestReleaseCancelsStreak(t *testing.T) {
	c := Controller{Policy: Defaults(), Mode: "dry-run", Log: func(Decision) {}}
	eng := engine()
	var ev Event
	for i := 0; i <= 60; i++ {
		s := sample(i)
		ev = eng.Observe(s.At, []Sample{s})[0]
	}
	c.Window = 15 * time.Minute
	c.runs = map[Identity]streak{}
	c.consider(ev, ev.At)
	if c.runs[ev.Identity].count != 1 {
		t.Fatal("expected candidate")
	}
	drop := sample(61)
	drop.Usage = sample(0).Usage
	ev = eng.Observe(drop.At, []Sample{drop})[0]
	c.consider(ev, ev.At)
	if ev.Reset != "memory_release" || len(c.runs) != 0 {
		t.Fatal(ev)
	}
}
