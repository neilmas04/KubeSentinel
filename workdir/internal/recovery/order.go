package recovery

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"time"
)

// Display only. Order never enters the controller snapshot.
type OrderStatus struct {
	PodStatus
	Metrics *OrderMetrics `json:"metrics,omitempty"`
}
type OrderMetrics struct {
	Sample
	Success uint64 `json:"success"`
	Failed  uint64 `json:"failed"`
}

func (c Client) orderStatus(ctx context.Context) *OrderStatus {
	var pods inventory
	if c.get(ctx, core+"/pods?labelSelector=app%3Dorder", &pods) != nil || len(pods.Items) != 1 {
		return nil
	}
	p := pods.Items[0]
	if p.Metadata.Namespace != ns || p.Metadata.Labels["app"] != "order" || p.Metadata.DeletionTimestamp != nil || p.Metadata.UID == "" {
		return nil
	}
	o := &OrderStatus{}
	o.Namespace, o.Deployment, o.Container = ns, "order", "order"
	o.Pod = p.Metadata.Name
	o.UID = p.Metadata.UID
	if len(p.Status.ContainerStatuses) != 1 || len(p.Spec.Containers) != 1 || p.Spec.Containers[0].Name != "order" || p.Status.ContainerStatuses[0].Name != "order" {
		return o
	}
	st := p.Status.ContainerStatuses[0]
	o.ID = st.ContainerID
	o.Limit = memory(p.Spec.Containers[0].Resources.Limits["memory"])
	if st.RestartCount != nil {
		o.Restarts = *st.RestartCount
	}
	o.Ready = st.Ready && !readyAt(p).IsZero()
	var m matrix
	const q = `{job="order",namespace="kubesentinel-demo",container="order",__name__=~"container_memory_working_set_bytes|container_spec_memory_limit_bytes|orders_success_total|orders_failure_total"}[30s]`
	if o.Ready && c.get(ctx, proxy+url.QueryEscape(q), &m) == nil && m.valid() {
		o.Metrics = m.orders(p, time.Now())
	}
	return o
}
func (m matrix) orders(p resource, now time.Time) *OrderMetrics {
	var mem matrix
	counters := map[string]series{}
	for _, r := range m.Data.Result {
		if r.Metric["uid"] != p.Metadata.UID {
			continue
		}
		key := r.Metric["__name__"]
		if key == usageMetric || key == limitMetric {
			mem.Data.Result = append(mem.Data.Result, r)
			continue
		}
		if _, ok := counters[key]; ok {
			return nil
		}
		counters[key] = r
	}
	s, err := mem.matchContainer(p, "order")
	if err != nil || s.At.After(now) || now.Sub(s.At) > 30*time.Second {
		return nil
	}
	o := &OrderMetrics{Sample: s}
	for name, dst := range map[string]*uint64{"orders_success_total": &o.Success, "orders_failure_total": &o.Failed} {
		r := counters[name]
		l := r.Metric
		if len(r.Values) == 0 || l["job"] != "order" || l["container"] != "order" || l["namespace"] != ns || l["pod"] != s.Pod || l["instance"] != p.Status.PodIP+":8000" {
			return nil
		}
		v := r.Values[len(r.Values)-1]
		var ts float64
		var raw string
		if json.Unmarshal(v[0], &ts) != nil || json.Unmarshal(v[1], &raw) != nil || int64(ts*1000+.5) != s.At.UnixMilli() {
			return nil
		}
		*dst, err = strconv.ParseUint(raw, 10, 64)
		if err != nil {
			return nil
		}
	}
	return o
}
