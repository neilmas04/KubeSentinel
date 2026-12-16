package recovery

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

func TestThresholdIndependence(t *testing.T) {
	p := Defaults()
	p.ThresholdBaseline = true
	e := forecast(epoch)
	e.Limit = 100
	e.Usage = 84
	if p.reject(e, epoch) != "below_threshold" {
		t.Fatal("forecast bypassed threshold")
	}
	e.Status = "healthy"
	e.Confidence = 0
	e.ETA = 0
	e.Usage = 85
	if p.reject(e, epoch) != "" || Defaults().reject(e, epoch) == "" {
		t.Fatal("threshold must be independent")
	}
	if p.reject(e, epoch.Add(time.Minute)) == "" {
		t.Fatal("stale")
	}
	e.Status = "invalid_data"
	if p.reject(e, epoch) == "" {
		t.Fatal("invalid")
	}
}

func TestTrialThirdObservation(t *testing.T) {
	for _, threshold := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			now := time.Now().UTC()
			uid := forecast(now).UID
			file := filepath.Join(t.TempDir(), "gate")
			if err := os.WriteFile(file, []byte(uid), 0600); err != nil {
				t.Fatal(err)
			}
			c := Controller{Mode: "active", TrialUID: uid, EnableFile: file, Policy: Defaults(), Log: func(Decision) {}}
			c.ThresholdBaseline = threshold
			calls := 0
			for i := 2; i >= 0; i-- {
				e := forecast(now.Add(-time.Duration(i) * 10 * time.Second))
				s := labSnapshot(t, e)
				if threshold {
					e.Usage = 60 << 20
					e.Status = "healthy"
					e.ETA = 0
					e.Confidence = 0
					for _, r := range s.metrics.Data.Result {
						if r.Metric["__name__"] == usageMetric && r.Metric["uid"] == uid {
							r.Values[0][1] = []byte(`"62914560"`)
						}
					}
				}
				c.Client = fakeClient(s, func(context.Context, Identity) (int, error) { calls++; return 429, invalid })
				for j := 0; j < 2; j++ {
					c.Step([]Sample{e.Sample}, []Event{e})
				}
				if i > 0 && calls != 0 {
					t.Fatal("premature")
				}
			}
			if calls != 1 {
				t.Fatal(calls)
			}
		})
	}
}
