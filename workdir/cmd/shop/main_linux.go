// The same static binary runs in two distinct Deployments.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

type stock struct {
	SKU, Product, InventoryPod, InventoryUID string
	Available                                int
}
type service struct {
	role, pod, uid, url string
	success, failed     atomic.Uint64
	client              http.Client
}

func (s *service) routes() http.Handler {
	mux := http.NewServeMux()
	for _, path := range []string{"GET /healthz", "GET /readyz"} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "ok") })
	}
	mux.HandleFunc("GET /metrics", s.metrics)
	if s.role == "inventory" {
		mux.HandleFunc("GET /inventory", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(stock{"MUG-01", "Ceramic mug", s.pod, s.uid, 42})
		})
	} else {
		mux.HandleFunc("POST /orders", s.order)
	}
	return mux
}
func (s *service) order(w http.ResponseWriter, r *http.Request) {
	req, err := http.NewRequestWithContext(r.Context(), "GET", s.url, nil)
	var item stock
	if err == nil {
		resp, e := s.client.Do(req)
		if e == nil {
			defer resp.Body.Close()
			if resp.StatusCode == 200 && json.NewDecoder(resp.Body).Decode(&item) == nil && item.SKU == "MUG-01" && item.Available > 0 && item.InventoryUID != "" && item.InventoryPod != "" {
				n := s.success.Add(1)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(201)
				json.NewEncoder(w).Encode(map[string]any{"order": fmt.Sprintf("%s-%d", s.pod, n), "status": "accepted", "quantity": 1, "stock": item})
				return
			}
		}
	}
	s.failed.Add(1)
	http.Error(w, "stock unavailable", 503)
}
func value(file, key string) (int64, error) {
	b, err := os.ReadFile("/sys/fs/cgroup/" + file)
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(string(b))
	if key == "" {
		return strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	}
	for i := 0; i+1 < len(fields); i += 2 {
		if fields[i] == key {
			return strconv.ParseInt(fields[i+1], 10, 64)
		}
	}
	return 0, fmt.Errorf("missing %s", key)
}
func (s *service) metrics(w http.ResponseWriter, r *http.Request) {
	mem, a := value("memory.current", "")
	limit, b := value("memory.max", "")
	cache, c := value("memory.stat", "inactive_file")
	cpu, d := value("cpu.stat", "usage_usec")
	if a != nil || b != nil || c != nil || d != nil || mem <= cache {
		http.Error(w, "cgroup unavailable", 503)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	emit := func(name, kind string, v any) {
		fmt.Fprintf(w, "# TYPE %s %s\n%s{namespace=%q,pod=%q,uid=%q,container=%q} %v\n", name, kind, name, "kubesentinel-demo", s.pod, s.uid, s.role, v)
	}
	emit("container_memory_working_set_bytes", "gauge", mem-cache)
	emit("container_spec_memory_limit_bytes", "gauge", limit)
	emit("container_cpu_usage_seconds_total", "counter", float64(cpu)/1e6)
	if s.role == "order" {
		emit("orders_success_total", "counter", s.success.Load())
		emit("orders_failure_total", "counter", s.failed.Load())
	}
}

// Only local exec can signal PID 1. Release mappings on stop, timeout or pressure.
func ramp(ch <-chan os.Signal) {
	const step = 240 * 1024
	for sig := range ch {
		if sig != syscall.SIGUSR1 {
			continue
		}
		log.Print("growth started")
		var blocks [][]byte
		tick := time.NewTicker(4 * time.Second)
		deadline := time.NewTimer(790 * time.Second)
	loop:
		for {
			select {
			case sig := <-ch:
				if sig == syscall.SIGUSR2 {
					break loop
				}
			case <-deadline.C:
				break loop
			case <-tick.C:
				used, a := value("memory.current", "")
				limit, b := value("memory.max", "")
				if a != nil || b != nil || limit != 64<<20 || (used+step)*100 >= limit*90 || len(blocks) >= 195 {
					break loop
				}
				block, err := syscall.Mmap(-1, 0, step, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
				if err != nil {
					break loop
				}
				for i := 0; i < len(block); i += os.Getpagesize() {
					block[i] = 1
				}
				blocks = append(blocks, block)
			}
		}
		tick.Stop()
		deadline.Stop()
		for _, block := range blocks {
			if err := syscall.Munmap(block); err != nil {
				log.Fatal(err)
			}
		}
		log.Print("growth stopped")
	}
}
func main() {
	s := service{role: os.Getenv("ROLE"), pod: os.Getenv("POD_NAME"), uid: os.Getenv("POD_UID"), url: "http://inventory:8000/inventory",
		client: http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}}
	if s.uid == "" || s.pod == "" || (s.role != "inventory" && s.role != "order") {
		log.Fatal("invalid identity")
	}
	if len(os.Args) > 1 {
		if s.role != "inventory" || len(os.Args) != 3 || os.Args[2] != s.uid {
			log.Fatal("wrong target")
		}
		sig := syscall.SIGUSR2
		switch os.Args[1] {
		case "grow":
			sig = syscall.SIGUSR1
		case "release":
		default:
			log.Fatal("invalid command")
		}
		if err := syscall.Kill(1, sig); err != nil {
			log.Fatal(err)
		}
		return
	}
	if s.role == "inventory" {
		ch := make(chan os.Signal, 2)
		signal.Notify(ch, syscall.SIGUSR1, syscall.SIGUSR2)
		go ramp(ch)
	}
	srv := http.Server{Addr: ":8000", Handler: s.routes(), ReadTimeout: 4 * time.Second, WriteTimeout: 5 * time.Second}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM)
	go func() {
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
}
