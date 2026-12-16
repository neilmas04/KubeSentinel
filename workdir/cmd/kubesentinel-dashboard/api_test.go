package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/benfradjselim/ruptura/internal/recovery"
)

func fixture(t *testing.T) (*state, http.Handler) {
	t.Helper()
	t.Chdir("../../..")
	s := &state{mode: "observe", start: time.Now(), policy: recovery.Defaults()}
	return s, handler(s)
}
func request(h http.Handler, method, path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+addr+path, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func TestReadOnlyContract(t *testing.T) {
	_, h := fixture(t)
	t.Setenv("KUBECONFIG", "NEVER_EXPORT_TEST_VALUE")
	for _, p := range []string{"overview", "health", "recoveries", "research/summary", "research/trials"} {
		w := request(h, "GET", "/api/v1/"+p)
		b := w.Body.Bytes()
		if w.Code != 200 || !json.Valid(b) {
			t.Fatalf("%s: %d", p, w.Code)
		}
		for _, secret := range []string{"NEVER_EXPORT_TEST_VALUE", "Bearer ", "kubeconfig", "certificate-authority-data", "authorization", "token"} {
			if bytes.Contains(b, []byte(secret)) {
				t.Error("sensitive data", p)
			}
		}
	}
	w := request(h, "GET", "/api/v1/overview")
	var v map[string]any
	if json.Unmarshal(w.Body.Bytes(), &v) != nil || v["fresh"] != false || v["recovery_enabled"] != false || v["mode"] != "observe" || len(v["predictions"].([]any)) != 0 {
		t.Fatal(v)
	}
}
func TestRequestGuards(t *testing.T) {
	_, h := fixture(t)
	for _, c := range []struct {
		method, path string
		code         int
	}{
		{"POST", "/api/v1/overview", 405}, {"GET", "/api/v1/overview?file=foo", 400}, {"GET", "/api/v1/evict", 404},
		{"GET", "/figures/../STOP", 400}, {"GET", "/figures/%2e%2e%2fSTOP", 400}, {"GET", "/assets/%5C..%5Csecret", 400},
		{"GET", "/figures/other.png", 404}, {"GET", "/experiments/results/phase3/live.jsonl", 404}} {
		w := request(h, c.method, c.path)
		if w.Code != c.code || !json.Valid(w.Body.Bytes()) {
			t.Errorf("%s %d", c.path, w.Code)
		}
	}
	r := httptest.NewRequest("GET", "http://untrusted.test/api/v1/overview", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}
func TestArchive(t *testing.T) {
	s, h := fixture(t)
	s.decision(recovery.Decision{Action: "test-session", Event: "would_recover"})
	var v struct{ Phase3, Session []recovery.Decision }
	w := request(h, "GET", "/api/v1/recoveries")
	if !bytes.Contains(w.Body.Bytes(), []byte("2026-12-13T19:25:57.7383549Z")) {
		t.Fatal("missing replacement detection")
	}
	if json.Unmarshal(w.Body.Bytes(), &v) != nil || len(v.Phase3) != 5 || len(v.Session) != 1 || v.Session[0].Action != "test-session" || v.Phase3[4].Replacement == nil || v.Phase3[4].Ready == nil || v.Phase3[4].Event != "recovery_verified" {
		t.Fatal(v)
	}
	data, err := load(results + "phase4/trials.csv")
	rows, err2 := dataset(data, "trial_id")
	if err != nil || err2 != nil || len(rows) != 12 {
		t.Fatal(err, err2, len(rows))
	}
	if _, err = dataset([]byte("approach,completed\nZ,3"), "completed"); err == nil {
		t.Fatal("accepted invalid policy")
	}
	t.Chdir(t.TempDir())
	if request(h, "GET", "/api/v1/research/summary").Code != 503 {
		t.Fatal("missing CSV")
	}
}
func update(s *state, at time.Time, id string) {
	sample := recovery.Sample{Identity: recovery.Identity{ID: id, UID: id, Limit: 100}, At: at, Usage: 20}
	s.update(at, recovery.LabStatus{Kubernetes: true, Prometheus: true}, []recovery.Sample{sample}, []recovery.Event{{Sample: sample, Status: "predicted_failure", ETA: 10}})
}
func TestFreshnessIdentityAndBounds(t *testing.T) {
	s, _ := fixture(t)
	now := time.Now()
	for i := 0; i < 200; i++ {
		update(s, now.Add(time.Duration(i-200)*time.Second), "a")
	}
	snap := s.snapshot(now)
	if len(snap["workloads"].([]stream)[0].Points) != 180 || len(snap["predictions"].([]recovery.Event)) != 1 {
		t.Fatal("window")
	}
	update(s, now, "b")
	if len(s.snapshot(now)["workloads"].([]stream)[0].Points) != 1 {
		t.Fatal("merged identities")
	}
	old := s.snapshot(now.Add(31 * time.Second))
	if old["fresh"] != false || old["lab"].(recovery.LabStatus).Kubernetes || len(old["predictions"].([]recovery.Event)) != 0 {
		t.Fatal("stale status")
	}
	s.update(now, recovery.LabStatus{}, nil, nil)
	if s.snapshot(now)["fresh"] != false {
		t.Fatal("failed collection")
	}
}
func TestConcurrentSnapshots(t *testing.T) {
	s, h := fixture(t)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Go(func() {
			for j := 0; j < 100; j++ {
				update(s, time.Now(), "a")
				s.decision(recovery.Decision{Event: "would_recover"})
				if request(h, "GET", "/api/v1/overview").Code != 200 {
					t.Error("snapshot")
				}
			}
		})
	}
	wg.Wait()
	if len(s.decisions) != 100 {
		t.Fatal("unbounded decisions")
	}
}
