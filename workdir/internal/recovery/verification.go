package recovery

import (
	"context"
	"time"
)

func (c *Controller) verify(d *Decision, base baseline) bool {
	ctx, cancel := context.WithTimeout(context.Background(), c.Timeout)
	defer cancel()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		s, err := c.Client.check(ctx)
		now := time.Now().UTC()
		d.Duration = now.Sub(*d.Started).Seconds()
		if err == nil && ctx.Err() == nil && s.verified(d, base, now, c.Fresh) {
			return true
		}
		select {
		case <-ctx.Done():
			d.Duration = time.Since(*d.Started).Seconds()
			return false
		case <-tick.C:
		}
	}
}

func (s snapshot) verified(d *Decision, b baseline, now time.Time, fresh time.Duration) bool {
	deploy := s.deployment
	d.Available = deploy.Status.AvailableReplicas
	if deploy.Metadata.UID != b.deployment || deploy.Metadata.Generation != b.generation || deploy.Spec.Replicas != b.desired {
		return false
	}
	original := false
	for _, p := range s.pods.Items {
		if p.Metadata.UID == d.Prediction.UID {
			original = true
		}
	}
	if !original && d.Gone == nil {
		d.Gone = &now
	}
	peers := 0
	var replacement *Sample
	for _, pod := range s.pods.Items {
		if pod.Metadata.UID == d.Prediction.UID {
			continue
		}
		ready := readyAt(pod)
		if !s.owned(pod) || !stateless(pod) || ready.IsZero() {
			return false
		}
		sample, err := s.metrics.match(pod)
		if err != nil || sample.Usage >= sample.Limit || now.Before(sample.At) || now.Sub(sample.At) > fresh {
			return false
		}
		if before, ok := b.peers[sample.UID]; ok {
			if sample.Identity != before {
				return false
			}
			peers++
			continue
		}
		if replacement != nil || pod.owner("ReplicaSet") != b.rs || sample.Restarts != 0 || sample.Limit != d.Prediction.Limit ||
			pod.Metadata.CreationTimestamp.Before(d.Started.Truncate(time.Second)) || ready.Before(pod.Metadata.CreationTimestamp) ||
			sample.At.Before(ready) || sample.At.Before(*d.Started) {
			return false
		}
		replacement = &sample
		d.Ready = &ready
	}
	if original || peers != len(b.peers) || replacement == nil || !restored(deploy) {
		return false
	}
	d.Replacement = replacement
	d.ReplacementPercent = percent(*replacement)
	return true
}
