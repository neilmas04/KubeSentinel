package recovery

import (
	"context"
	"encoding/json"
	"math"
	"net/url"
	"strconv"
	"time"
)

// LabStatus contains only display data. Never serialize the Kubernetes resources.
type LabStatus struct {
	Order      *OrderStatus `json:"order,omitempty"`
	Kubernetes bool         `json:"kubernetes"`
	Prometheus bool         `json:"prometheus"`
	Desired    int          `json:"desired"`
	Ready      int          `json:"ready"`
	Nodes      *int         `json:"nodes"`
	ReadyNodes int          `json:"ready_nodes"`
	Pods       []PodStatus  `json:"inventory"`
}
type PodStatus struct {
	Identity
	Ready bool     `json:"ready"`
	CPU   *float64 `json:"cpu_millicores,omitempty"`
}

// DashboardRead uses the same ownership and metric checks as Client.Read.
// Readiness can still be reported when a scrape is unavailable.
func (c Client) DashboardRead(ctx context.Context) (LabStatus, []Sample) {
	var s snapshot
	var state LabStatus
	if app == "inventory" {
		state.Order = c.orderStatus(ctx)
	}
	if c.inventory(ctx, &s) != nil {
		return state, nil
	}
	state.Kubernetes = true
	d := s.deployment
	if !d.live() || d.Metadata.Name != app || d.Metadata.Annotations["kubesentinel.io/recovery"] != "stateless" {
		return state, nil
	}
	state.Desired = d.Spec.Replicas
	for _, p := range s.pods.Items {
		if !s.owned(p) || len(p.Spec.Containers) != 1 || p.Spec.Containers[0].Name != app {
			continue
		}
		item := PodStatus{Identity: Identity{Namespace: ns, Deployment: app, Pod: p.Metadata.Name, UID: p.Metadata.UID, Container: app, Limit: memory(p.Spec.Containers[0].Resources.Limits["memory"])}}
		for _, st := range p.Status.ContainerStatuses {
			if st.Name == app && st.RestartCount != nil {
				item.ID = st.ContainerID
				item.Restarts = *st.RestartCount
				item.Ready = st.Ready && !readyAt(p).IsZero()
			}
		}
		if item.Ready {
			state.Ready++
		}
		state.Pods = append(state.Pods, item)
	}
	samples, err := read(func(dst any, args ...string) error {
		switch v := dst.(type) {
		case *inventory:
			v.Items = append([]resource{d}, s.sets.Items...)
			v.Items = append(v.Items, s.pods.Items...)
			return nil
		case *matrix:
			err := c.get(ctx, args[1], v)
			state.Prometheus = err == nil && v.valid()
			return err
		}
		return invalid
	})
	if err != nil {
		samples = nil
	}
	var nodes inventory
	if c.get(ctx, "/api/v1/nodes", &nodes) == nil {
		n := len(nodes.Items)
		state.Nodes = &n
		for _, node := range nodes.Items {
			if !readyAt(node).IsZero() {
				state.ReadyNodes++
			}
		}
	}
	// Optional CPU uses the last two raw counter values in this container lifetime.
	const query = `container_cpu_usage_seconds_total{job="` + app + `",namespace="` + ns + `",container="` + app + `"}[30s]`
	var cpu matrix
	if len(samples) > 0 && c.get(ctx, proxy+url.QueryEscape(query), &cpu) == nil && cpu.valid() {
		for i, p := range state.Pods {
			for _, pod := range s.pods.Items {
				if pod.Metadata.UID == p.UID && len(pod.Status.ContainerStatuses) == 1 {
					state.Pods[i].CPU = cpuRate(pod, cpu, time.Now())
				}
			}
		}
	}
	return state, samples
}

func cpuRate(p resource, m matrix, now time.Time) *float64 {
	running := p.Status.ContainerStatuses[0].State.Running
	if running == nil {
		return nil
	}
	var match *series
	for i, r := range m.Data.Result {
		if r.Metric["uid"] != p.Metadata.UID {
			continue
		}
		if match != nil || r.Metric["pod"] != p.Metadata.Name || r.Metric["instance"] != p.Status.PodIP+":8000" || len(r.Values) < 2 {
			return nil
		}
		match = &m.Data.Result[i]
	}
	if match == nil {
		return nil
	}
	values := match.Values
	a, b := values[len(values)-2], values[len(values)-1]
	var ta, tb float64
	var va, vb string
	if json.Unmarshal(a[0], &ta) != nil || json.Unmarshal(b[0], &tb) != nil || json.Unmarshal(a[1], &va) != nil || json.Unmarshal(b[1], &vb) != nil {
		return nil
	}
	x, e1 := strconv.ParseFloat(va, 64)
	y, e2 := strconv.ParseFloat(vb, 64)
	age := now.Sub(time.UnixMilli(int64(tb * 1000)))
	if e1 != nil || e2 != nil || ta <= float64(running.StartedAt.Unix()) || tb <= ta || tb-ta > 30 || age < 0 || age > 30*time.Second || x < 0 || y < x {
		return nil
	}
	rate := (y - x) * 1000 / (tb - ta)
	if math.IsNaN(rate) || math.IsInf(rate, 0) {
		return nil
	}
	return &rate
}
