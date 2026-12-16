package recovery

import (
	"testing"
	"time"
)

func TestOrderReadOnly(t *testing.T) {
	items, m := fixture(t)
	p := items.Items[2]
	p.Spec.Containers[0].Name = "order"
	p.Status.ContainerStatuses[0].Name = "order"
	for _, r := range m.Data.Result {
		r.Metric["container"] = "order"
		r.Metric["job"] = "order"
	}
	for _, key := range []string{"orders_success_total", "orders_failure_total"} {
		r := m.Data.Result[0]
		r.Metric = map[string]string{}
		for k, v := range m.Data.Result[0].Metric {
			r.Metric[k] = v
		}
		r.Metric["__name__"] = key
		m.Data.Result = append(m.Data.Result, r)
	}
	o := m.orders(p, epoch)
	if o == nil || o.Success == 0 || m.orders(p, epoch.Add(time.Minute)) != nil {
		t.Fatal("order sample")
	}
	if _, _, err := eviction(o.Identity); err == nil {
		t.Fatal("order eviction")
	}
	if _, err := m.match(p); err == nil {
		t.Fatal("order entered recovery")
	}
	m.Data.Result[2].Metric["uid"] = "wrong"
	if m.orders(p, epoch) != nil {
		t.Fatal("wrong identity")
	}
}
