package recovery

import (
	"math"
	"time"
)

type Policy struct {
	ThresholdBaseline                bool
	Window, Fresh, Cooldown, Timeout time.Duration
	Confidence                       float64
	Consecutive, MinRemaining        int
}

func Defaults() Policy {
	return Policy{Window: 600 * time.Second, Fresh: 30 * time.Second, Cooldown: 600 * time.Second, Timeout: 120 * time.Second, Confidence: .90, Consecutive: 3, MinRemaining: 1}
}

func (p Policy) Valid() bool {
	return p.Window > 0 && p.Fresh > 0 && p.Fresh <= time.Minute && p.Cooldown > 0 && p.Timeout > 0 && p.Confidence >= 0 && p.Confidence <= 1 && p.Consecutive > 0 && p.MinRemaining >= 1
}

func remaining(e Event, now time.Time) float64 { return e.ETA - now.Sub(e.At).Seconds() }

func (p Policy) reject(e Event, now time.Time) string {
	age := now.Sub(e.At)
	switch {
	case e.Namespace != ns || e.Deployment != app || e.Container != app || e.ID == "" || e.UID == "" || e.Restarts < 0:
		return "wrong_identity"
	case e.Usage <= 0 || e.Usage >= e.Limit:
		return "no_forecast"
	case age < 0 || age > p.Fresh || e.Time.Before(e.At) || e.Time.After(now):
		return "stale_prediction"
	case p.ThresholdBaseline:
		if e.Status != "healthy" && e.Status != "warming_up" && e.Status != "predicted_failure" {
			return "invalid_data"
		}
		if float64(e.Usage)/float64(e.Limit) < 0.85 {
			return "below_threshold"
		}
		return ""
	case e.Status != "predicted_failure" || e.Failure != "memory_exhaustion":
		return "no_forecast"
	case !(e.Confidence >= p.Confidence && e.Confidence <= 1):
		return "low_agreement"
	case !(remaining(e, now) > 0 && remaining(e, now) <= p.Window.Seconds()):
		return "outside_window"
	}
	return ""
}

func (r resource) live() bool {
	m := r.Metadata
	return m.Namespace == ns && m.UID != "" && m.DeletionTimestamp == nil && m.Labels["kubesentinel-lab"] == "true"
}

func (s snapshot) owned(p resource) bool {
	if !p.live() || p.Metadata.Labels["app"] != app {
		return false
	}
	for _, rs := range s.sets.Items {
		if rs.live() && rs.Metadata.UID == p.owner("ReplicaSet") && rs.owner("Deployment") == s.deployment.Metadata.UID {
			return true
		}
	}
	return false
}

func readyAt(p resource) time.Time {
	for _, cond := range p.Status.Conditions {
		if cond.Type == "Ready" && cond.Status == "True" {
			return cond.LastTransitionTime
		}
	}
	return time.Time{}
}

func restored(d resource) bool {
	n, st := d.Spec.Replicas, d.Status
	return d.live() && d.Metadata.Name == app && d.Metadata.Generation == st.ObservedGeneration && n >= 2 && st.Replicas == n && st.UpdatedReplicas == n && st.AvailableReplicas == n && st.ReadyReplicas == n
}

// Only the single-container lab workload with ConfigMap volumes is eligible.
func stateless(p resource) bool {
	spec := p.Spec
	if spec.HostPID || spec.HostNetwork || spec.HostIPC || len(spec.InitContainers) != 0 || len(spec.Containers) != 1 {
		return false
	}
	for _, v := range spec.Volumes {
		if v["configMap"] == nil {
			return false
		}
	}
	return true
}

type baseline struct {
	deployment, rs string
	generation     int64
	desired        int
	peers          map[string]Identity
}

func (s snapshot) safety(e Event, now time.Time, policy Policy) (baseline, string) {
	d, b := s.deployment, s.budget
	base := baseline{d.Metadata.UID, "", d.Metadata.Generation, d.Spec.Replicas, map[string]Identity{}}
	if reason := policy.reject(e, now); reason != "" {
		return base, reason
	}
	if d.Metadata.Annotations["kubesentinel.io/recovery"] != "stateless" {
		return base, "missing_opt_in"
	}
	if !restored(d) || len(s.pods.Items) != base.desired {
		return base, "deployment_unstable"
	}
	sel := b.Spec.Selector
	if b.Metadata.Namespace != ns || b.Metadata.Name != app || b.Metadata.DeletionTimestamp != nil ||
		b.Spec.MinAvailable != 1 || len(sel.MatchLabels) != 1 || sel.MatchLabels["app"] != app || len(sel.MatchExpressions) > 0 ||
		b.Status.ObservedGeneration != b.Metadata.Generation || b.Status.ExpectedPods != base.desired || b.Status.CurrentHealthy != base.desired || b.Status.DisruptionsAllowed < 1 {
		return base, "pdb_blocked"
	}
	for _, pod := range s.pods.Items {
		if !s.owned(pod) || !stateless(pod) || readyAt(pod).IsZero() {
			return base, "unsafe_replica"
		}
		sample, err := s.metrics.match(pod)
		if err != nil || sample.Usage >= sample.Limit || now.Before(sample.At) || now.Sub(sample.At) > policy.Fresh {
			return base, "invalid_telemetry"
		}
		if sample.UID == e.UID {
			if sample != e.Sample {
				return base, "prediction_changed"
			}
			base.rs = pod.owner("ReplicaSet")
		} else {
			base.peers[sample.UID] = sample.Identity
		}
	}
	if base.rs == "" {
		return base, "target_not_found"
	}
	if len(base.peers) < policy.MinRemaining {
		return base, "insufficient_peers"
	}
	return base, ""
}

func percent(s Sample) float64 { return math.Round(10000*float64(s.Usage)/float64(s.Limit)) / 100 }
