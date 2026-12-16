// Package recovery currently provides observation-only memory forecasts.
package recovery

import (
	"time"

	"github.com/benfradjselim/ruptura/internal/failuremodes"
)

type Identity struct {
	Namespace  string `json:"namespace"`
	Deployment string `json:"deployment"`
	Pod        string `json:"pod"`
	UID        string `json:"pod_uid"`
	Container  string `json:"container"`
	ID         string `json:"container_id"`
	Restarts   int    `json:"restarts"`
	Limit      int64  `json:"limit_bytes"`
}

type Sample struct {
	Identity
	At    time.Time `json:"observed_at"`
	Usage int64     `json:"usage_bytes"`
}

type Event struct {
	Sample
	Time       time.Time `json:"timestamp"`
	Status     string    `json:"status"`
	Percent    float64   `json:"utilization_pct"`
	Failure    string    `json:"failure_type,omitempty"`
	Severity   string    `json:"severity,omitempty"`
	ETA        float64   `json:"eta_seconds,omitempty"`
	Early      float64   `json:"early_seconds,omitempty"`
	Late       float64   `json:"late_seconds,omitempty"`
	Confidence float64   `json:"confidence,omitempty"`
	Reset      string    `json:"history_reset,omitempty"`
}

type history struct {
	estimator   *failuremodes.Saturation
	first, last time.Time
	count       int
	usage       int64
}

type Engine struct {
	Fresh, Warning, Critical time.Duration
	histories                map[Identity]*history
}

// Observe accepts one validated snapshot. Missing identities lose their history.
// Identical scrapes are silent, even when the poll cadence exceeds the scrape rate.
func (e *Engine) Observe(now time.Time, samples []Sample) []Event {
	next := make(map[Identity]*history)
	var events []Event
	for _, s := range samples {
		ev := Event{Sample: s, Time: now, Status: "invalid_data"}
		h := e.histories[s.Identity]
		switch {
		case s.Limit <= 0 || s.Usage <= 0 || s.Usage >= s.Limit || s.At.After(now):
			// Fail closed and omit this history from the next snapshot.
		case now.Sub(s.At) > e.Fresh:
			ev.Status = "stale_data"
		case h != nil && s.At.Before(h.last):
			// The source moved backwards. Discard the old timeline.
		case h != nil && s.At.Equal(h.last):
			if s.Usage == h.usage {
				next[s.Identity] = h
				continue
			}
		default:
			// A sudden release can leave the robust median slope positive.
			// Restart warm-up after a drop of ten percentage points of capacity.
			if h != nil && s.At.Sub(h.last) > e.Fresh {
				ev.Reset = "gap"
			} else if h != nil && float64(h.usage-s.Usage) >= 0.10*float64(s.Limit) {
				ev.Reset = "memory_release"
			}
			if h == nil || ev.Reset != "" {
				h = &history{estimator: failuremodes.NewSaturation(), first: s.At}
			}
			next[s.Identity] = h
			h.count++
			h.last, h.usage = s.At, s.Usage
			ev.Percent = 100 * float64(s.Usage) / float64(s.Limit)
			est, ok := h.estimator.Observe(s.At, float64(s.Usage), float64(s.Limit), s.Restarts)
			// Mirror the upstream minimums for display only. Observe decides
			// whether the trend qualifies for a forecast.
			ev.Status = "warming_up"
			if h.count >= 5 && s.At.Sub(h.first) >= 10*time.Minute {
				ev.Status = "healthy"
			}
			if ok && est.ETF > 0 {
				ev.Status = "predicted_failure"
				ev.Failure = "memory_exhaustion"
				ev.ETA, ev.Early, ev.Late = est.ETF.Seconds(), est.ETFEarly.Seconds(), est.ETFLate.Seconds()
				ev.Confidence = est.Confidence
				ev.Severity = "info"
				if est.ETF <= e.Warning {
					ev.Severity = "warning"
				}
				if est.ETF <= e.Critical {
					ev.Severity = "critical"
				}
			}
		}
		events = append(events, ev)
	}
	e.histories = next
	return events
}
