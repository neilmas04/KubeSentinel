// Command kubesentinel forecasts lab saturation and defaults to dry-run.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/benfradjselim/ruptura/internal/recovery"
)

func main() {
	var e recovery.Engine
	c := recovery.Controller{Policy: recovery.Defaults(), Client: recovery.Reader()}
	flag.StringVar(&c.Mode, "mode", "dry-run", "observe, dry-run or active")
	flag.StringVar(&c.EnableFile, "enable-file", "", "active only: file containing the authorized pod UID after dry-run")
	flag.BoolVar(&c.Disabled, "disabled", false, "disable recovery")
	flag.BoolVar(&c.ThresholdBaseline, "threshold-baseline", false, "evaluation only: fixed 85 percent utilization trigger")
	flag.StringVar(&c.TrialUID, "trial-uid", "", "pre-authorized comparison UID, still requires active mode and matching enable file")
	scoped := flag.Bool("scoped", false, "read runtime settings from the lab launcher")
	flag.DurationVar(&c.Window, "window", c.Window, "maximum remaining ETA")
	flag.Float64Var(&c.Confidence, "confidence", c.Confidence, "minimum slope agreement")
	flag.IntVar(&c.Consecutive, "consecutive", c.Consecutive, "required fresh forecasts")
	flag.IntVar(&c.MinRemaining, "min-remaining", c.MinRemaining, "minimum healthy peers")
	flag.DurationVar(&c.Cooldown, "cooldown", c.Cooldown, "cooldown after an operation")
	flag.DurationVar(&c.Timeout, "verify-timeout", c.Timeout, "verification deadline")
	flag.DurationVar(&e.Fresh, "fresh", 30*time.Second, "maximum sample age and gap (up to 60s)")
	flag.DurationVar(&e.Warning, "warning", 15*time.Minute, "warning ETA")
	flag.DurationVar(&e.Critical, "critical", 5*time.Minute, "critical ETA")
	all := flag.Bool("samples", false, "also log each distinct observation")
	once := flag.Bool("once", false, "check a single snapshot")
	duration := flag.Duration("duration", 0, "stop polling after this duration (zero runs continuously)")
	flag.Parse()
	c.Fresh = e.Fresh
	if recovery.Workload == "inventory" && (c.TrialUID != "" || c.ThresholdBaseline || c.Policy != recovery.Defaults()) {
		flag.Usage()
		os.Exit(2)
	}
	if !c.Valid() || (c.Mode != "observe" && c.Mode != "dry-run" && c.Mode != "active") ||
		(c.Mode == "active" && (!*scoped || c.EnableFile == "")) {
		flag.Usage()
		os.Exit(2)
	}
	if *scoped {
		client, err := recovery.Scoped(os.Stdin)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		c.Client = client
	}
	if e.Fresh <= 0 || e.Fresh > time.Minute || e.Critical <= 0 || e.Warning < e.Critical {
		flag.Usage()
		os.Exit(2)
	}
	out := json.NewEncoder(os.Stdout)
	start := time.Now()
	finished := false
	c.Log = func(d recovery.Decision) {
		if d.Event == "recovery_verified" || d.Event == "eviction_rejected" || d.Event == "recovery_failed" {
			finished = true
		}
		if out.Encode(d) != nil {
			os.Exit(1)
		}
	}
	tick := time.NewTicker(8 * time.Second)
	defer tick.Stop()
	last := map[recovery.Identity]recovery.Event{}
	reason := ""
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
		samples, err := c.Client.Read(ctx)
		cancel()
		now := time.Now().UTC()
		events := e.Observe(now, samples)
		if err != nil {
			if reason != err.Error() {
				reason = err.Error()
				out.Encode(map[string]any{"timestamp": now, "status": "invalid_data", "reason": reason})
			}
			clear(last)
			if *once {
				os.Exit(1)
			}
		} else {
			reason = ""
			for id := range last {
				found := false
				for _, s := range samples {
					if s.Identity == id {
						found = true
					}
				}
				if !found {
					delete(last, id)
				}
			}
			for _, ev := range events {
				prev := last[ev.Identity]
				if *all || ev.Reset != "" || prev.Status != ev.Status || prev.Severity != ev.Severity || ev.Time.Sub(prev.Time) >= time.Minute {
					out.Encode(ev)
					last[ev.Identity] = ev
				}
				if *once && (ev.Status == "invalid_data" || ev.Status == "stale_data") {
					os.Exit(1)
				}
			}
		}
		c.Step(samples, events)
		if *once || finished || (*duration > 0 && time.Since(start) >= *duration) {
			return
		}
		<-tick.C
	}
}
