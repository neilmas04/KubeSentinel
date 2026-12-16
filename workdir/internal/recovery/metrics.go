package recovery

import (
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	ns          = Namespace
	app         = Workload
	usageMetric = "container_memory_working_set_bytes"
	limitMetric = "container_spec_memory_limit_bytes"
	selector    = `{job="` + app + `",namespace="` + ns + `",container="` + app + `",__name__=~"container_memory_working_set_bytes|container_spec_memory_limit_bytes"}[60s]`
	proxy       = "/api/v1/namespaces/" + ns + "/services/prometheus:9090/proxy/api/v1/query?query="
)

type resource struct {
	Kind     string
	Metadata struct {
		Namespace, Name, UID string
		Labels               map[string]string
		Annotations          map[string]string
		Generation           int64
		CreationTimestamp    time.Time
		DeletionTimestamp    *time.Time
		OwnerReferences      []struct {
			Controller bool
			Kind, UID  string
		}
	}
	Spec struct {
		Replicas, MinAvailable int
		Selector               struct {
			MatchLabels      map[string]string
			MatchExpressions []json.RawMessage
		}
		Volumes                       []map[string]json.RawMessage
		HostNetwork, HostPID, HostIPC bool
		InitContainers                []json.RawMessage
		Containers                    []struct {
			Name      string
			Resources struct{ Limits map[string]string }
		}
	}
	Status struct {
		ObservedGeneration                                          int64
		AvailableReplicas, ReadyReplicas, UpdatedReplicas, Replicas int
		DisruptionsAllowed, CurrentHealthy, ExpectedPods            int
		Conditions                                                  []struct {
			Type, Status       string
			LastTransitionTime time.Time
		}
		PodIP             string
		ContainerStatuses []struct {
			Name, ContainerID string
			RestartCount      *int
			Ready             bool
			State             struct {
				Running *struct{ StartedAt time.Time }
			}
		}
	}
}

func (r resource) owner(kind string) string {
	for _, o := range r.Metadata.OwnerReferences {
		if o.Controller && o.Kind == kind {
			return o.UID
		}
	}
	return ""
}

// Support integer binary lab quantities. Reject other formats rather than guessing.
func memory(q string) int64 {
	for _, unit := range []struct {
		suffix string
		scale  int64
	}{{"Gi", 1 << 30}, {"Mi", 1 << 20}, {"Ki", 1 << 10}, {"", 1}} {
		if strings.HasSuffix(q, unit.suffix) {
			n, err := strconv.ParseInt(strings.TrimSuffix(q, unit.suffix), 10, 63)
			if err == nil && n > 0 && n <= (1<<53)/unit.scale {
				return n * unit.scale
			}
			return 0
		}
	}
	return 0
}

type series struct {
	Metric map[string]string
	Values [][2]json.RawMessage
}
type matrix struct {
	Status   string
	Warnings []string
	Data     struct {
		ResultType string
		Result     []series
	}
}

var invalid = errors.New("missing or ambiguous lab telemetry")

func (m matrix) match(p resource) (Sample, error) {
	return m.matchContainer(p, app)
}
func (m matrix) matchContainer(p resource, app string) (Sample, error) {
	var s Sample
	c, st := p.Spec.Containers, p.Status.ContainerStatuses
	if len(c) != 1 || len(st) != 1 || c[0].Name != app || st[0].Name != app || p.Status.PodIP == "" {
		return s, invalid
	}
	current := st[0]
	if !current.Ready || current.ContainerID == "" || current.RestartCount == nil || *current.RestartCount < 0 ||
		current.State.Running == nil || current.State.Running.StartedAt.IsZero() {
		return s, invalid
	}
	s.Identity = Identity{
		Namespace: ns, Deployment: app, Pod: p.Metadata.Name, UID: p.Metadata.UID,
		Container: app, ID: current.ContainerID, Restarts: *current.RestartCount,
		Limit: memory(c[0].Resources.Limits["memory"]),
	}
	if s.Limit == 0 {
		return s, invalid
	}
	seen := map[string]bool{}
	for _, r := range m.Data.Result {
		l := r.Metric
		if l["uid"] != s.UID {
			continue
		}
		name := l["__name__"]
		if seen[name] || l["pod"] != s.Pod || l["namespace"] != ns || l["container"] != app ||
			l["job"] != app || l["instance"] != p.Status.PodIP+":8000" || len(r.Values) == 0 {
			return s, invalid
		}
		seen[name] = true
		pair := r.Values[len(r.Values)-1]
		var ts float64
		var value string
		if json.Unmarshal(pair[0], &ts) != nil || json.Unmarshal(pair[1], &value) != nil {
			return s, invalid
		}
		at := time.UnixMilli(int64(ts*1000 + 0.5)).UTC()
		v, err := strconv.ParseInt(value, 10, 64)
		if err != nil || v <= 0 || !at.After(current.State.Running.StartedAt) || (!s.At.IsZero() && !s.At.Equal(at)) {
			return s, invalid
		}
		s.At = at
		switch name {
		case usageMetric:
			s.Usage = v
		case limitMetric:
			if v != s.Limit {
				return s, invalid
			}
		default:
			return s, invalid
		}
	}
	if len(seen) != 2 {
		return s, invalid
	}
	return s, nil
}

type inventory struct{ Items []resource }

func (m matrix) valid() bool {
	return m.Status == "success" && m.Data.ResultType == "matrix" && len(m.Warnings) == 0 && len(m.Data.Result) > 0
}

func read(get func(any, ...string) error) ([]Sample, error) {
	var m matrix
	if get(&m, "--raw", proxy+url.QueryEscape(selector)) != nil || !m.valid() {
		return nil, errors.New("Prometheus query failed or empty")
	}
	var items inventory
	if get(&items, "deployments,replicasets,pods", "-l", "kubesentinel-lab=true", "-o", "json") != nil {
		return nil, errors.New("lab inventory unavailable")
	}
	var deployment string
	owners := map[string]string{}
	var pods []resource
	for _, r := range items.Items {
		meta := r.Metadata
		if meta.Namespace != ns || meta.Labels["kubesentinel-lab"] != "true" || meta.DeletionTimestamp != nil || meta.UID == "" || meta.Name == "" {
			continue
		}
		switch r.Kind {
		case "Deployment":
			if meta.Name == app {
				deployment = meta.UID
			}
		case "ReplicaSet":
			owners[meta.UID] = r.owner("Deployment")
		case "Pod":
			if meta.Labels["app"] == app {
				pods = append(pods, r)
			}
		}
	}
	if deployment == "" || len(pods) == 0 {
		return nil, invalid
	}
	var out []Sample
	for _, p := range pods {
		if owners[p.owner("ReplicaSet")] != deployment {
			return nil, invalid
		}
		s, err := m.match(p)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}
