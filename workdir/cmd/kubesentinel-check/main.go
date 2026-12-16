// Command kubesentinel-check verifies lab telemetry from Ubuntu under WSL.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"time"
)

func get(dst any, args ...string) {
	cmd := exec.Command("kubectl.exe", append([]string{"--context", "kind-microservices-lab", "-n", "kubesentinel-lab", "--request-timeout=10s", "get"}, args...)...)
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		log.Fatal(err)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		log.Fatal(err)
	}
}

func main() {
	var pods struct {
		Items []struct {
			Metadata struct{ Name, UID string }
			Spec     struct {
				Containers []struct {
					Name      string
					Resources struct{ Limits map[string]string }
				}
			}
			Status struct {
				ContainerStatuses []struct {
					Ready        bool
					RestartCount int
				}
			}
		}
	}
	get(&pods, "pods", "-l", "app=experiment", "-o", "json")
	if len(pods.Items) != 2 {
		log.Fatal("expected two replicas")
	}
	expected := map[string]string{}
	for _, p := range pods.Items {
		c, s := p.Spec.Containers, p.Status.ContainerStatuses
		if len(c) != 1 || c[0].Name != "experiment" || c[0].Resources.Limits["memory"] != "64Mi" || len(s) != 1 || !s[0].Ready {
			log.Fatal("unexpected spec or readiness: ", p.Metadata.Name)
		}
		expected[p.Metadata.Name] = p.Metadata.UID
		fmt.Println(p.Metadata.Name, p.Metadata.UID, "64Mi restarts", s[0].RestartCount)
	}
	const query = `{job="experiment",namespace="kubesentinel-lab",container="experiment",__name__=~"container_memory_working_set_bytes|container_spec_memory_limit_bytes|container_cpu_usage_seconds_total"}[35s]`
	var response struct {
		Status string
		Data   struct {
			Result []struct {
				Metric map[string]string
				Values [][2]json.RawMessage
			}
		}
	}
	get(&response, "--raw", "/api/v1/namespaces/kubesentinel-lab/services/prometheus:9090/proxy/api/v1/query?query="+url.QueryEscape(query))
	if response.Status != "success" {
		log.Fatal("query failed")
	}
	seen := map[[2]string]bool{}
	for _, r := range response.Data.Result {
		pod, name := r.Metric["pod"], r.Metric["__name__"]
		if expected[pod] == "" || expected[pod] != r.Metric["uid"] {
			continue
		}
		n := len(r.Values)
		if n < 2 {
			log.Fatal("need two scrapes for ", pod, " ", name)
		}
		last := r.Values[n-1]
		var ts, prev float64
		var value string
		if json.Unmarshal(last[0], &ts) != nil || json.Unmarshal(r.Values[n-2][0], &prev) != nil || json.Unmarshal(last[1], &value) != nil {
			log.Fatal("invalid sample")
		}
		age := float64(time.Now().UnixMilli())/1000 - ts
		fmt.Printf("%s %s %s age=%.2fs interval=%.2fs\n", pod, name, value, age, ts-prev)
		v, err := strconv.ParseFloat(value, 64)
		key := [2]string{pod, name}
		if err != nil || !(v > 0) || (name == "container_spec_memory_limit_bytes" && v != 64<<20) || age < 0 || age > 20 || ts <= prev || seen[key] {
			log.Fatal("invalid, stale or duplicate sample")
		}
		seen[key] = true
	}
	if len(seen) != 6 {
		log.Fatalf("expected six live series, got %d", len(seen))
	}
}
