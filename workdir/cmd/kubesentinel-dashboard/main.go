// Local dashboard for the fixed Kind experiment. The client has no eviction function.
package main

import (
	"context"
	"flag"
	"github.com/benfradjselim/ruptura/internal/recovery"
	"log"
	"net/http"
	"os"
	"sort"
	"sync"
	"time"
)

type point struct {
	At    time.Time `json:"at"`
	Usage int64     `json:"bytes"`
}
type stream struct {
	recovery.Event
	Points []point `json:"points"`
}
type state struct {
	sync.Mutex
	start, checked, success time.Time
	status                  recovery.LabStatus
	mode                    string
	policy                  recovery.Policy
	streams                 map[recovery.Identity]stream
	decisions               []recovery.Decision
	activity                []recovery.Event
}

func tail[T any](items []T, v T, max int) []T {
	if len(items) >= max {
		items = items[1:]
	}
	return append(items, v)
}
func (s *state) decision(d recovery.Decision) {
	s.Lock()
	defer s.Unlock()
	s.decisions = tail(s.decisions, d, 100)
}
func (s *state) update(now time.Time, status recovery.LabStatus, samples []recovery.Sample, events []recovery.Event) {
	s.Lock()
	defer s.Unlock()
	s.checked = now
	s.status = status
	next := map[recovery.Identity]stream{}
	for _, sample := range samples {
		id := sample.Identity
		if old, ok := s.streams[id]; ok {
			next[id] = old
		}
	}
	valid := len(samples) > 0
	for _, ev := range events {
		h, ok := next[ev.Identity]
		if !ok || ev.Reset != "" || h.Status != ev.Status || h.Severity != ev.Severity {
			s.activity = tail(s.activity, ev, 30)
		}
		if ev.Reset != "" {
			h.Points = nil
		}
		h.Event = ev
		if ev.Status == "invalid_data" || ev.Status == "stale_data" {
			valid = false
			h.Points = nil
		} else {
			h.Points = tail(h.Points, point{ev.At, ev.Usage}, 180)
		}
		next[ev.Identity] = h
	}
	if valid {
		s.success = now
	}
	s.streams = next
}
func (s *state) snapshot(now time.Time) map[string]any {
	s.Lock()
	defer s.Unlock()
	current := !s.checked.IsZero() && now.Sub(s.checked) <= s.policy.Fresh
	status := s.status
	if o := status.Order; o != nil && o.Metrics != nil && now.Sub(o.Metrics.At) > s.policy.Fresh {
		copyOrder := *o
		copyOrder.Metrics = nil
		status.Order = &copyOrder
	}
	if !current {
		status = recovery.LabStatus{}
	}
	fresh := current && len(s.streams) > 0
	telemetry := "unavailable"
	if current && status.Prometheus {
		telemetry = "invalid_data"
	} else if !current && !s.success.IsZero() {
		telemetry = "stale_data"
	}
	pods := []stream{}
	predictions := []recovery.Event{}
	var latest *time.Time
	for _, h := range s.streams {
		if !current || now.Sub(h.At) > s.policy.Fresh || h.Status == "stale_data" || h.Status == "invalid_data" {
			fresh = false
			if h.Status != "invalid_data" {
				telemetry = "stale_data"
			}
		}
		if latest == nil || h.At.After(*latest) {
			t := h.At
			latest = &t
		}
		h.Points = append([]point(nil), h.Points...)
		pods = append(pods, h)
	}
	sort.Slice(pods, func(i, j int) bool { return pods[i].Pod < pods[j].Pod })
	if fresh {
		telemetry = "fresh"
		for _, p := range pods {
			if p.Status == "predicted_failure" {
				predictions = append(predictions, p.Event)
			}
		}
	} else {
		pods = []stream{}
		latest = nil
	}
	var last *time.Time
	if !s.success.IsZero() {
		t := s.success
		last = &t
	}
	var stop *bool
	if _, err := os.Stat("experiments/results/phase4/STOP"); err == nil || os.IsNotExist(err) {
		present := err == nil
		stop = &present
	}
	policy := s.policy
	return map[string]any{"server_time": now, "uptime_s": int(now.Sub(s.start).Seconds()), "mode": s.mode, "recovery_enabled": false, "phase4_stop": stop, "telemetry": telemetry,
		"cluster": "kind-microservices-lab", "namespace": recovery.Namespace, "deployment": recovery.Workload, "lab": status, "fresh": fresh, "last_success": last, "latest": latest,
		"workloads": pods, "predictions": predictions, "activity": append([]recovery.Event{}, s.activity...), "session": append([]recovery.Decision{}, s.decisions...),
		"policy": map[string]any{"window_s": policy.Window.Seconds(), "fresh_s": policy.Fresh.Seconds(), "cooldown_s": policy.Cooldown.Seconds(), "timeout_s": policy.Timeout.Seconds(), "consecutive": policy.Consecutive, "min_peers": policy.MinRemaining, "agreement": policy.Confidence}}
}
func (s *state) run() {
	c := recovery.Controller{Mode: s.mode, Policy: s.policy, Client: recovery.Reader(), Log: s.decision}
	e := recovery.Engine{Fresh: c.Fresh, Warning: 15 * time.Minute, Critical: 5 * time.Minute}
	tick := time.NewTicker(8 * time.Second)
	defer tick.Stop()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
		lab, samples := c.Client.DashboardRead(ctx)
		cancel()
		now := time.Now().UTC()
		events := e.Observe(now, samples)
		s.update(now, lab, samples, events)
		c.Step(samples, events)
		<-tick.C
	}
}

const addr = recovery.DashboardAddress

func main() {
	mode := flag.String("mode", "observe", "observe or dry-run")
	flag.Parse()
	if *mode != "observe" && *mode != "dry-run" {
		log.Fatal("only observe and dry-run are supported")
	}
	s := &state{start: time.Now(), mode: *mode, policy: recovery.Defaults()}
	server := http.Server{Addr: addr, Handler: handler(s), ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	go s.run()
	log.Print("KubeSentinel http://" + addr)
	log.Fatal(server.ListenAndServe())
}
