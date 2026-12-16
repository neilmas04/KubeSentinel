package recovery

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func fixture(t *testing.T) (inventory, matrix) {
	t.Helper()
	var items inventory
	err := json.Unmarshal([]byte(`{"items":[
 {"kind":"Deployment","metadata":{"name":"`+app+`","uid":"dep"}},
 {"kind":"ReplicaSet","metadata":{"name":"rs","uid":"rs","ownerReferences":[{"controller":true,"kind":"Deployment","uid":"dep"}]}},
 {"kind":"Pod","metadata":{"name":"a","uid":"uid-a","ownerReferences":[{"controller":true,"kind":"ReplicaSet","uid":"rs"}]},
 "spec":{"containers":[{"name":"`+app+`","resources":{"limits":{"memory":"64Mi"}}}]},
 "status":{"podIP":"10.0.0.1","containerStatuses":[{"name":"`+app+`","ready":true,"restartCount":0,"containerID":"id-a","state":{"running":{"startedAt":"2025-12-31T23:59:59Z"}}}]}}
 ]}`), &items)
	if err != nil {
		t.Fatal(err)
	}
	for i := range items.Items {
		meta := &items.Items[i].Metadata
		meta.Namespace = ns
		meta.Labels = map[string]string{"kubesentinel-lab": "true", "app": app}
	}
	var m matrix
	m.Status = "success"
	m.Data.ResultType = "matrix"
	for name, v := range map[string]string{usageMetric: "12582912", limitMetric: "67108864"} {
		r := series{Metric: map[string]string{"namespace": ns, "job": app, "container": app, "pod": "a", "uid": "uid-a", "instance": "10.0.0.1:8000", "__name__": name}}
		r.Values = append(r.Values, [2]json.RawMessage{[]byte("1767225600"), []byte(`"` + v + `"`)})
		m.Data.Result = append(m.Data.Result, r)
	}
	return items, m
}

func TestTelemetry(t *testing.T) {
	for name, change := range map[string]func(*inventory, *matrix){
		"valid":         func(i *inventory, m *matrix) {},
		"opt out":       func(i *inventory, m *matrix) { delete(i.Items[0].Metadata.Labels, "kubesentinel-lab") },
		"wrong owner":   func(i *inventory, m *matrix) { i.Items[1].Metadata.UID = "other" },
		"deleted":       func(i *inventory, m *matrix) { i.Items[2].Metadata.DeletionTimestamp = &epoch },
		"missing limit": func(i *inventory, m *matrix) { i.Items[2].Spec.Containers[0].Resources.Limits = nil },
		"wrong limit":   func(i *inventory, m *matrix) { i.Items[2].Spec.Containers[0].Resources.Limits["memory"] = "32Mi" },
		"previous container": func(i *inventory, m *matrix) {
			i.Items[2].Status.ContainerStatuses[0].State.Running.StartedAt = epoch.Add(time.Second)
		},
		"empty":        func(i *inventory, m *matrix) { m.Data.Result = nil },
		"partial":      func(i *inventory, m *matrix) { m.Data.Result = m.Data.Result[:1] },
		"ambiguous":    func(i *inventory, m *matrix) { m.Data.Result = append(m.Data.Result, m.Data.Result[0]) },
		"wrong target": func(i *inventory, m *matrix) { m.Data.Result[0].Metric["instance"] = "other" },
		"other uid":    func(i *inventory, m *matrix) { m.Data.Result[0].Metric["uid"] = "other" },
		"misaligned":   func(i *inventory, m *matrix) { m.Data.Result[0].Values[0][0] = []byte("1767225600.001") },
		"nan":          func(i *inventory, m *matrix) { m.Data.Result[0].Values[0][1] = []byte(`"NaN"`) },
		"warning":      func(i *inventory, m *matrix) { m.Warnings = []string{"partial response"} },
	} {
		t.Run(name, func(t *testing.T) {
			items, m := fixture(t)
			change(&items, &m)
			got, err := read(func(dst any, args ...string) error {
				switch v := dst.(type) {
				case *matrix:
					*v = m
				case *inventory:
					*v = items
				}
				return nil
			})
			if name == "valid" {
				if err != nil || len(got) != 1 || got[0] != sample(0) {
					t.Fatal(got, err)
				}
			} else if err == nil || len(got) > 0 {
				t.Fatal(got, err)
			}
		})
	}
}

func TestQueryUnavailable(t *testing.T) {
	got, err := read(func(dst any, args ...string) error { return errors.New("confidential transport detail") })
	if err == nil || err.Error() != "Prometheus query failed or empty" || len(got) != 0 {
		t.Fatal(got, err)
	}
}
