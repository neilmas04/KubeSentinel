package recovery

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

func forecast(at time.Time) Event {
	s := sample(0)
	s.Pod = app + "-a"
	s.At = at
	return Event{Sample: s, Time: at, Status: "predicted_failure", Failure: "memory_exhaustion", ETA: 590, Confidence: .95}
}

func labSnapshot(t *testing.T, e Event) snapshot {
	items, m := fixture(t)
	d, rs, p := items.Items[0], items.Items[1], items.Items[2]
	d.Metadata.Annotations = map[string]string{"kubesentinel.io/recovery": "stateless"}
	d.Spec.Replicas = 2
	d.Status.Replicas, d.Status.AvailableReplicas, d.Status.UpdatedReplicas, d.Status.ReadyReplicas = 2, 2, 2, 2
	var budget resource
	budget.Metadata.Name, budget.Metadata.Namespace = app, ns
	budget.Spec.MinAvailable = 1
	budget.Spec.Selector.MatchLabels = map[string]string{"app": app}
	budget.Status.CurrentHealthy, budget.Status.ExpectedPods, budget.Status.DisruptionsAllowed = 2, 2, 1
	s := snapshot{deployment: d, budget: budget, sets: inventory{[]resource{rs}}, metrics: m}
	s.metrics.Data.Result = nil
	for i := 0; i < 2; i++ {
		pod := p
		pod.Metadata.Name, pod.Metadata.UID = e.Pod, e.UID
		if i == 1 {
			pod.Metadata.Name, pod.Metadata.UID = app+"-b", "uid-b"
		}
		pod.Status.PodIP = fmt.Sprintf("10.0.0.%d", i+1)
		pod.Status.ContainerStatuses[0].State.Running.StartedAt = e.At.Add(-time.Hour)
		pod.Status.Conditions = make([]struct {
			Type, Status       string
			LastTransitionTime time.Time
		}, 1)
		pod.Status.Conditions[0].Type = "Ready"
		pod.Status.Conditions[0].Status = "True"
		pod.Status.Conditions[0].LastTransitionTime = e.At.Add(-time.Minute)
		s.pods.Items = append(s.pods.Items, pod)
		for _, r := range m.Data.Result {
			labels := map[string]string{}
			for k, v := range r.Metric {
				labels[k] = v
			}
			labels["pod"], labels["uid"], labels["instance"] = pod.Metadata.Name, pod.Metadata.UID, pod.Status.PodIP+":8000"
			values := [][2]json.RawMessage{r.Values[0]}
			values[0][0] = []byte(fmt.Sprintf("%.3f", float64(e.At.UnixMilli())/1000))
			s.metrics.Data.Result = append(s.metrics.Data.Result, series{Metric: labels, Values: values})
		}
	}
	return s
}

func TestSafety(t *testing.T) {
	e := forecast(epoch)
	for name, change := range map[string]func(*snapshot){
		"ok":          func(*snapshot) {},
		"optout":      func(s *snapshot) { s.deployment.Metadata.Annotations = nil },
		"owner":       func(s *snapshot) { s.sets.Items[0].Metadata.UID = "other" },
		"uid":         func(s *snapshot) { s.pods.Items[0].Metadata.UID = "other" },
		"restart":     func(s *snapshot) { *s.pods.Items[0].Status.ContainerStatuses[0].RestartCount = 1 },
		"container":   func(s *snapshot) { s.pods.Items[0].Status.ContainerStatuses[0].ContainerID = "other" },
		"peer":        func(s *snapshot) { s.pods.Items[1].Status.Conditions = nil },
		"terminating": func(s *snapshot) { s.pods.Items[0].Metadata.DeletionTimestamp = &epoch },
		"pdb":         func(s *snapshot) { s.budget.Status.DisruptionsAllowed = 0 },
		"namespace":   func(s *snapshot) { s.pods.Items[0].Metadata.Namespace = "other" },
		"stateful": func(s *snapshot) {
			s.pods.Items[0].Spec.Volumes = []map[string]json.RawMessage{{"persistentVolumeClaim": nil}}
		},
		"changed": func(s *snapshot) { s.metrics.Data.Result[0].Values[0][1] = []byte(`"1024"`) },
	} {
		t.Run(name, func(t *testing.T) {
			s := labSnapshot(t, e)
			change(&s)
			_, reason := s.safety(e, epoch, Defaults())
			if (reason == "") != (name == "ok") {
				t.Fatal(reason)
			}
		})
	}
}

func TestQualification(t *testing.T) {
	p := Defaults()
	e := forecast(epoch)
	e.ETA = 605
	if p.reject(e, epoch) != "outside_window" || p.reject(e, epoch.Add(6*time.Second)) != "" {
		t.Fatal("elapsed ETA")
	}
	if p.reject(e, epoch.Add(31*time.Second)) != "stale_prediction" {
		t.Fatal("stale")
	}
	e.Confidence = .89
	if p.reject(e, epoch) != "low_agreement" {
		t.Fatal("confidence")
	}
	e = forecast(epoch)
	e.Failure = "cpu"
	if p.reject(e, epoch) == "" {
		t.Fatal("wrong mode")
	}
}

func fakeClient(s snapshot, post func(context.Context, Identity) (int, error)) Client {
	return Client{get: func(_ context.Context, path string, dst any) error {
		switch v := dst.(type) {
		case *resource:
			if path == pdb {
				*v = s.budget
			} else {
				*v = s.deployment
			}
		case *inventory:
			if path == apps+"/replicasets"+filter {
				*v = s.sets
			} else {
				*v = s.pods
			}
		case *matrix:
			*v = s.metrics
		}
		return nil
	}, evict: post}
}

func TestControllerModes(t *testing.T) {
	for _, mode := range []string{"observe", "dry-run", "disabled", "cooldown", "busy", "active", "timeout", "wrong_gate", "disarm"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				now := time.Now().UTC().Truncate(time.Millisecond)
				e := forecast(now)
				arm := filepath.Join(t.TempDir(), "enable")
				if err := os.WriteFile(arm, []byte(e.UID), 0600); err != nil {
					t.Fatal(err)
				}
				var events []Decision
				posts := 0
				c := Controller{Mode: "active", EnableFile: arm, Policy: Defaults(), Log: func(d Decision) {
					events = append(events, d)
					if mode == "disarm" && d.Event == "recovery_initiated" {
						if err := os.WriteFile(arm, nil, 0600); err != nil {
							t.Fatal(err)
						}
					}
				}}
				c.Timeout = time.Millisecond
				switch mode {
				case "wrong_gate":
					if err := os.WriteFile(arm, []byte("different-uid"), 0600); err != nil {
						t.Fatal(err)
					}
				case "disabled":
					c.Disabled = true
				case "observe", "dry-run":
					c.Mode = mode
				case "cooldown":
					c.until = now.Add(time.Minute)
				case "busy":
					c.mu.Lock()
					defer c.mu.Unlock()
				}
				for i := 3; i >= 0; i-- {
					f := forecast(now.Add(-time.Duration(i) * 8 * time.Second))
					c.Client = fakeClient(labSnapshot(t, f), func(_ context.Context, id Identity) (int, error) {
						posts++
						if id != e.Identity {
							t.Fatal(id)
						}
						if mode == "timeout" {
							return 201, nil
						}
						return 429, invalid
					})
					for j := 0; j < 2; j++ {
						c.Step([]Sample{f.Sample}, []Event{f})
					}
					if i > 0 && posts != 0 {
						t.Fatal("early eviction")
					}
				}
				if mode == "active" || mode == "timeout" {
					if events[len(events)-1].Reason != "previous_action_unverified" {
						t.Fatal("retry was not blocked")
					}
					last := events[len(events)-2]
					if posts != 1 || !c.blocked || (mode == "active" && (last.Event != "eviction_rejected" || last.Code != 429)) || (mode == "timeout" && last.Reason != "verification_timeout") {
						t.Fatal(posts, last)
					}
				} else if posts != 0 {
					t.Fatal(posts)
				}
				if mode == "dry-run" && (len(events) != 2 || events[1].Event != "would_recover" || events[1].Count != 3) {
					t.Fatal(events)
				}
			})
		})
	}
}
