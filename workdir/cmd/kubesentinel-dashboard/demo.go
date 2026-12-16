package main

import (
	"encoding/json"
	"github.com/benfradjselim/ruptura/internal/recovery"
	"os"
	"regexp"
	"time"
)

// Only typed, size-limited output from the separate operator is visible.
// No path, raw log, credential, or user-supplied query is accepted.
type demoView struct {
	Run       string              `json:"run"`
	Target    string              `json:"target"`
	Container string              `json:"container"`
	Pod       string              `json:"pod"`
	Started   time.Time           `json:"started"`
	Heartbeat time.Time           `json:"heartbeat"`
	Outcome   string              `json:"outcome"`
	Armed     bool                `json:"armed"`
	Stopped   bool                `json:"stopped"`
	Forecast  *recovery.Event     `json:"forecast,omitempty"`
	Decisions []recovery.Decision `json:"decisions"`
	Live      bool                `json:"live"`
}

var runID = regexp.MustCompile("^[a-f0-9]{32}$")

func (v *demoView) matches(p recovery.Event) bool {
	return p.Namespace == recovery.Namespace && p.Deployment == recovery.Workload && p.Container == recovery.Workload && p.UID == v.Target && p.Pod == v.Pod && p.ID == v.Container
}

func demo(now time.Time, workloads []stream) *demoView {
	var v demoView
	data, err := load(results + recovery.Feed + "/current.json")
	if err != nil || len(data) > 128*1024 || json.Unmarshal(data, &v) != nil || !runID.MatchString(v.Run) || len(v.Decisions) > 32 || v.Target == "" || v.Container == "" {
		return nil
	}
	for _, d := range v.Decisions {
		if !v.matches(d.Prediction) || d.Timestamp.Before(v.Started) || d.Timestamp.After(v.Heartbeat) {
			return nil
		}
	}
	_, err = os.Stat(results + recovery.Feed + "/STOP")
	v.Stopped = !os.IsNotExist(err)
	v.Live = !v.Stopped && v.Outcome == "running" && !v.Heartbeat.After(now) && now.Sub(v.Heartbeat) < 12*time.Second
	v.Armed = v.Live && v.Armed
	if !v.Live && v.Outcome == "running" {
		v.Outcome = "inactive"
	}
	match := false
	for _, p := range workloads {
		if v.matches(p.Event) {
			match = true
		}
	}
	if f := v.Forecast; f != nil && (!v.Live || !match || !v.matches(*f) || f.Status != "predicted_failure" || f.At.After(now) || now.Sub(f.At) > 30*time.Second || f.Time.Before(v.Started) || f.Time.After(v.Heartbeat)) {
		v.Forecast = nil
	}
	return &v
}
