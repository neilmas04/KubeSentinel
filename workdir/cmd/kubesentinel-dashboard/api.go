package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"github.com/benfradjselim/ruptura/internal/recovery"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const results = "experiments/results/"

func load(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const max = 2 << 20
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if len(data) > max || len(data) == 0 {
		return nil, errors.New("invalid size")
	}
	return data, err
}
func dataset(data []byte, required string) ([]map[string]string, error) {
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil || len(rows) < 2 {
		return nil, errors.New("invalid CSV")
	}
	var out []map[string]string
	for _, row := range rows[1:] {
		v := map[string]string{}
		for j, k := range rows[0] {
			v[k] = row[j]
		}
		if v[required] == "" || len(v["approach"]) != 1 || !strings.Contains("ABCN", v["approach"]) {
			return nil, errors.New("invalid dataset")
		}
		out = append(out, v)
	}
	return out, nil
}
func history(data []byte) ([]recovery.Decision, error) {
	var events []recovery.Decision
	dec := json.NewDecoder(bytes.NewReader(data))
	for {
		var d recovery.Decision
		err := dec.Decode(&d)
		if err == io.EOF && len(events) > 0 {
			return events, nil
		}
		if err != nil || d.Action == "" || d.Prediction.Namespace != "kubesentinel-lab" || d.Prediction.Deployment != "experiment" || len(events) >= 100 {
			return nil, errors.New("invalid history")
		}
		events = append(events, d)
	}
}

// The first probe containing the verified UID is an observed detection time,
// distinct from both Kubernetes creation and the Ready transition.
func detections(events []recovery.Decision) map[string]time.Time {
	found := map[string]time.Time{}
	data, err := load(results + "phase3/probe.jsonl")
	if err != nil {
		return found
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	for {
		var probe struct {
			Timestamp time.Time
			Pods      []struct{ UID string }
		}
		if dec.Decode(&probe) != nil {
			return found
		}
		for _, d := range events {
			if d.Replacement == nil || d.Accepted == nil || probe.Timestamp.Before(*d.Accepted) || probe.Timestamp.After(d.Timestamp) {
				continue
			}
			for _, p := range probe.Pods {
				if p.UID == d.Replacement.UID && found[d.Action].IsZero() {
					found[d.Action] = probe.Timestamp
				}
			}
		}
	}
}

func handler(s *state) http.Handler {
	// Resolve paths at startup. Requests can only select an exact entry.
	dist := "dashboard/dist"
	if recovery.Workload == "inventory" {
		dist = "dashboard/shop-dist"
	}
	assets := map[string]string{"/": dist + "/index.html"}
	entries, _ := os.ReadDir(dist + "/assets")
	for _, e := range entries {
		switch filepath.Ext(e.Name()) {
		case ".js", ".css", ".woff", ".woff2":
			assets["/assets/"+e.Name()] = dist + "/assets/" + e.Name()
		}
	}
	for _, n := range []string{"01-memory", "02-oom", "03-recovery", "04-utilization", "05-http", "06-exhaustion", "07-error"} {
		assets["/figures/"+n+".png"] = results + "phase4/figures/" + n + ".png"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Type", "application/json")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'")
		fail := func(code int) {
			w.WriteHeader(code)
			json.NewEncoder(w).Encode(map[string]string{"error": http.StatusText(code)})
		}
		if r.Host != addr || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+addr) {
			fail(403)
			return
		}
		if r.Method != "GET" {
			h.Set("Allow", "GET")
			fail(405)
			return
		}
		if r.URL.RawQuery != "" || r.URL.ForceQuery || r.URL.RawPath != "" || r.ContentLength != 0 || strings.ContainsAny(r.URL.Path, "\\%") || strings.Contains(r.URL.Path, "..") {
			fail(400)
			return
		}
		path := r.URL.Path
		if file, ok := assets[path]; ok {
			data, err := load(file)
			if err != nil {
				fail(404)
				return
			}
			h.Set("Content-Type", map[string]string{".png": "image/png", ".js": "text/javascript", ".css": "text/css", ".html": "text/html; charset=utf-8", ".woff2": "font/woff2", ".woff": "font/woff"}[filepath.Ext(file)])
			w.Write(data)
			return
		}
		var v any
		var err error
		switch path {
		case "/api/v1/health":
			v = map[string]string{"application": "running"}
		case "/api/v1/overview":
			now := time.Now().UTC()
			view := s.snapshot(now)
			view["demo"] = demo(now, view["workloads"].([]stream))
			v = view
		case "/api/v1/recoveries":
			data, _ := load(results + "phase3/recovery.jsonl")
			archive, e := history(data)
			v = map[string]any{"phase3": archive, "phase3_detections": detections(archive), "archive_available": e == nil, "session": s.snapshot(time.Now().UTC())["session"]}
		case "/api/v1/research/summary", "/api/v1/research/trials":
			name := filepath.Base(path)
			data, _ := load(results + "phase4/" + name + ".csv")
			v, err = dataset(data, map[string]string{"summary": "completed", "trials": "trial_id"}[name])
		default:
			fail(404)
			return
		}
		if err != nil {
			fail(503)
			return
		}
		json.NewEncoder(w).Encode(v)
	})
}
