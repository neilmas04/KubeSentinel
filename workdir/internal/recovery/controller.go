package recovery

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"sync"
	"time"
)

type Decision struct {
	Policy             string     `json:"policy"`
	Timestamp          time.Time  `json:"timestamp"`
	Action             string     `json:"action_id"`
	Event              string     `json:"event"`
	Mode               string     `json:"mode"`
	Reason             string     `json:"reason,omitempty"`
	Prediction         Event      `json:"prediction"`
	Count              int        `json:"consecutive"`
	ETA                float64    `json:"remaining_seconds"`
	Started            *time.Time `json:"started_at,omitempty"`
	Accepted           *time.Time `json:"accepted_at,omitempty"`
	Code               int        `json:"http_status,omitempty"`
	Gone               *time.Time `json:"original_absent_at,omitempty"`
	Ready              *time.Time `json:"replacement_ready_at,omitempty"`
	Replacement        *Sample    `json:"replacement,omitempty"`
	ReplacementPercent float64    `json:"replacement_pct,omitempty"`
	Duration           float64    `json:"duration_seconds,omitempty"`
	Available          int        `json:"available_replicas,omitempty"`
}

type streak struct {
	last  time.Time
	id    string
	count int
	dry   bool
}

type Controller struct {
	Policy
	Client           Client
	Mode, EnableFile string
	TrialUID         string
	Disabled         bool
	Log              func(Decision)
	mu               sync.Mutex
	until            time.Time
	blocked          bool
	runs             map[Identity]streak
}

func (c *Controller) enabled(uid string) bool {
	if c.Mode != "active" || c.Disabled || c.Client.evict == nil || c.EnableFile == "" {
		return false
	}
	data, err := os.ReadFile(c.EnableFile)
	return err == nil && strings.TrimSpace(string(data)) == uid
}

// Step is synchronous. Keep the single operation slot through verification.
// A missing or invalid snapshot discards streaks even if no events were emitted.
func (c *Controller) Step(samples []Sample, events []Event) {
	if c.Mode == "observe" {
		return
	}
	if !c.mu.TryLock() {
		return
	}
	defer c.mu.Unlock()
	if c.runs == nil {
		c.runs = map[Identity]streak{}
	}
	present := map[Identity]Sample{}
	for _, s := range samples {
		present[s.Identity] = s
	}
	for id := range c.runs {
		if _, ok := present[id]; !ok {
			delete(c.runs, id)
		}
	}
	for _, e := range events {
		if s, ok := present[e.Identity]; !ok || s != e.Sample {
			delete(c.runs, e.Identity)
			continue
		}
		if c.consider(e, time.Now().UTC()) {
			clear(c.runs)
			return
		}
	}
}

func (c *Controller) consider(e Event, now time.Time) bool {
	r := c.runs[e.Identity]
	if c.TrialUID != "" && c.TrialUID != e.UID {
		return false
	}
	if r.count == 0 && ((!c.ThresholdBaseline && e.Status != "predicted_failure") || (c.ThresholdBaseline && c.reject(e, now) != "")) {
		return false
	}
	if r.id == "" {
		var nonce [8]byte
		rand.Read(nonce[:])
		r.id = hex.EncodeToString(nonce[:])
	}
	d := Decision{Timestamp: now, Action: r.id, Mode: "dry-run", Prediction: e, Count: r.count, ETA: remaining(e, now)}
	d.Policy = "predictive"
	trigger := "qualifying_forecast"
	if c.ThresholdBaseline {
		d.Policy = "threshold_85"
		trigger = "qualifying_utilization"
	}
	if e.ETA <= 0 {
		d.ETA = 0
	}
	emit := func(event, reason string) {
		d.Event, d.Reason = event, reason
		d.Timestamp = time.Now().UTC()
		c.Log(d)
	}
	skip := func(reason string) bool {
		delete(c.runs, e.Identity)
		emit("recovery_skipped", reason)
		return false
	}
	if !c.Valid() || c.Disabled {
		return skip("disabled")
	}
	if reason := c.reject(e, now); reason != "" {
		return skip(reason)
	}
	if c.blocked {
		return skip("previous_action_unverified")
	}
	if now.Before(c.until) {
		return skip("cooldown")
	}
	if e.At.Equal(r.last) {
		return false
	}
	if e.At.Before(r.last) {
		return skip("out_of_order")
	}
	if e.At.Sub(r.last) > c.Fresh {
		r.count = 0
		r.dry = false
	}
	r.last = e.At
	r.count++
	d.Count = r.count
	c.runs[e.Identity] = r
	if r.count == 1 {
		emit("recovery_candidate", trigger)
	}
	if r.count < c.Consecutive {
		return false
	}
	// A pre-authorized evaluation trial uses the same gate and all safety
	// checks, but submits on observation three without a manual transition.
	active := (r.dry || c.TrialUID == e.UID) && c.enabled(e.UID)
	if active {
		d.Mode = "active"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	s, err := c.Client.check(ctx)
	if err != nil {
		return skip(err.Error())
	}
	at := time.Now().UTC()
	base, reason := s.safety(e, at, c.Policy)
	if reason != "" {
		return skip(reason)
	}
	if e.ETA > 0 {
		d.ETA = remaining(e, at)
	}
	if !active {
		if !r.dry {
			emit("would_recover", "safety_checks_passed")
		}
		r.dry = true
		c.runs[e.Identity] = r
		return false
	}
	if !c.enabled(e.UID) || ctx.Err() != nil {
		return skip("disarmed")
	}
	d.Started = &at
	emit("recovery_initiated", "safety_checks_passed")
	if !c.enabled(e.UID) || c.reject(e, time.Now().UTC()) != "" || ctx.Err() != nil {
		return skip("expired_or_disarmed")
	}
	c.until = at.Add(c.Cooldown)
	d.Code, err = c.Client.evict(ctx, e.Identity)
	if err != nil || d.Code/100 != 2 {
		c.blocked = true
		if d.Code == 0 {
			emit("recovery_failed", "unknown_eviction_outcome")
		} else {
			emit("eviction_rejected", "api_rejected")
		}
		return true
	}
	accepted := time.Now().UTC()
	d.Accepted = &accepted
	emit("eviction_accepted", "awaiting_replacement")
	if c.verify(&d, base) {
		emit("recovery_verified", "replacement_ready_and_fresh")
	} else {
		c.blocked = true
		emit("recovery_failed", "verification_timeout")
	}
	c.until = time.Now().UTC().Add(c.Cooldown)
	return true
}
