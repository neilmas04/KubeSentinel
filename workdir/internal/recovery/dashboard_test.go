package recovery

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestDashboardInventory(t *testing.T) {
	items, m := fixture(t)
	items.Items[0].Metadata.Annotations = map[string]string{"kubesentinel.io/recovery": "stateless"}
	items.Items[0].Spec.Replicas = 1
	offline := false
	c := Client{get: func(ctx context.Context, path string, dst any) error {
		switch path {
		case apps + "/deployments/" + app:
			*dst.(*resource) = items.Items[0]
		case apps + "/replicasets" + filter:
			*dst.(*inventory) = inventory{items.Items[1:2]}
		case core + "/pods" + filter:
			*dst.(*inventory) = inventory{items.Items[2:]}
		default:
			if !offline && strings.HasPrefix(path, proxy) && strings.Contains(path, usageMetric) {
				*dst.(*matrix) = m
				return nil
			}
			return errors.New("unavailable")
		}
		return nil
	}}
	lab, samples := c.DashboardRead(t.Context())
	if !lab.Kubernetes || !lab.Prometheus || len(samples) != 1 || lab.Nodes != nil || lab.Pods[0].CPU != nil {
		t.Fatal(lab)
	}
	offline = true
	lab, samples = c.DashboardRead(t.Context())
	if !lab.Kubernetes || lab.Prometheus || len(samples) != 0 || len(lab.Pods) != 1 {
		t.Fatal("missing inventory on Prometheus outage")
	}
	offline = false
	items.Items[1].Metadata.OwnerReferences[0].UID = "unrelated"
	lab, samples = c.DashboardRead(t.Context())
	if len(lab.Pods) != 0 || len(samples) != 0 {
		t.Fatal("unowned workload exposed")
	}
	items.Items[0].Metadata.Annotations = nil
	lab, samples = c.DashboardRead(t.Context())
	if lab.Desired != 0 || len(samples) != 0 {
		t.Fatal("missing opt-in")
	}
}

func TestCounterRate(t *testing.T) {
	items, m := fixture(t)
	p := items.Items[2]
	m.Data.Result = m.Data.Result[:1]
	r := &m.Data.Result[0]
	r.Values = [][2]json.RawMessage{{[]byte("1767225600"), []byte(`"1"`)}, {[]byte("1767225610"), []byte(`"1.5"`)}}
	now := time.Unix(1767225611, 0)
	if x := cpuRate(p, m, now); x == nil || *x != 50 {
		t.Fatal("rate")
	}
	if cpuRate(p, m, now.Add(time.Minute)) != nil {
		t.Fatal("stale CPU")
	}
	r.Values[1][1] = []byte(`"0.5"`)
	if cpuRate(p, m, now) != nil {
		t.Fatal("counter reset")
	}
}
