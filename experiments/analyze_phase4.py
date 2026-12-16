"""Summarize recorded Phase 4 trials. Does not access Kubernetes."""
import csv
import json
import statistics as stat
from datetime import datetime, timezone
from pathlib import Path

ROOT = Path(__file__).resolve().parent / "results/phase4"
NAMES = {"A":"Native", "B":"Threshold", "C":"Predictive", "N":"Healthy control"}
COLORS = {"A":"#a1432b", "B":"#8c6610", "C":"#006e78"}


def ts(s):
    return datetime.fromisoformat(s.replace("Z","+00:00")).timestamp() if s else None


def iso(t):
    return datetime.fromtimestamp(t,timezone.utc).isoformat(timespec="milliseconds") if t else None


def stream(folder,name):
    path=folder/(name+".jsonl")
    if not path.exists():
        return []
    return [json.loads(l) for l in path.read_text().splitlines() if l]


def table(name,rows):
    with (ROOT/name).open("w",encoding="utf-8",newline="") as f:
        w=csv.DictWriter(f,fieldnames=list(rows[0]))
        w.writeheader()
        for row in rows:
            w.writerow({k:round(v,6) if isinstance(v,float) else v for k,v in row.items()})


def summarize(folder):
    cfg=json.loads((folder/"trial.json").read_text())
    pause=folder/"interruption.json"
    if pause.exists() and cfg["outcome"]=="aborted":
        cfg.update(json.loads(pause.read_text()))
    kind,uid=cfg["kind"],cfg.get("target")
    done=cfg["outcome"]=="completed"
    events=stream(folder,"controller")
    states=stream(folder,"kubernetes")
    http=stream(folder,"http")
    metrics=stream(folder,"metrics")
    events_by_type={e["event"]:e for e in events if "event" in e}
    act=events_by_type.get("recovery_initiated",{})
    accepted=events_by_type.get("eviction_accepted",{})
    verified=events_by_type.get("recovery_verified",{})
    start=ts(cfg.get("growth_start"))
    pods=[p for s in states for p in s["pods"] if p["uid"]==uid]
    original=pods[0] if pods else {}
    changes={p["uid"] for s in states for p in s["pods"] if p["uid"] not in (uid,cfg["control"])}
    replacement=next((p for s in states for p in s["pods"] if p["uid"] in changes and p["id"]),{})
    terminations={term["containerID"]:term for p in pods for term in [p["last"],p["terminated"]]
                  if term and term.get("containerID")==original.get("id")}
    term=terminations.get(original.get("id"),{})
    oom=cfg.get("oom") or (term.get("finishedAt") if term.get("reason")=="OOMKilled" else None)
    trigger=ts(oom if kind=="A" else act.get("started_at"))
    forecast=next((e for e in events if e.get("pod_uid")==uid and e.get("status")=="predicted_failure"
                   and e.get("container_id")==original.get("id") and (not trigger or ts(e["timestamp"])<trigger)),{})
    ready=ts(verified.get("replacement_ready_at"))
    full=ts(verified.get("timestamp"))
    if kind=="A" and oom and done:
        full=ts(cfg["verified"])
        for s in states:
            p=next((p for p in s["pods"] if p["uid"]==uid and p["id"] and p["id"]!=original["id"] and p["ready"]),None)
            if p:
                ready=ts(p["ready"]) if ts(p["ready"])>=trigger else ts(s["at"])
                break
    values={}
    for row in metrics:
        p=row["series"].get(uid)
        if p and not p.get("bad") and p.get("limit")==cfg["limit"] and p.get("usage",0)>0:
            values[p["ts"]]=p["usage"]
    for e in events:
        if e.get("pod_uid")==uid and e.get("container_id")==original.get("id") and e.get("usage_bytes",0)>0:
            values[ts(e["observed_at"])]=e["usage_bytes"]
    pre=sorted((t,v) for t,v in values.items() if start and t>=start and (not trigger or t<trigger))
    decision=act.get("prediction",{})
    before=decision.get("usage_bytes") or (pre[-1][1] if pre and trigger else None)
    rate=(pre[-1][1]-pre[0][1])/1024/(pre[-1][0]-pre[0][0]) if len(pre)>1 and kind!="N" else None
    forecast_end=ts(forecast["observed_at"])+forecast["eta_seconds"] if forecast else None
    eligible=bool(kind=="A" and done and forecast and oom)
    error=forecast_end-ts(oom) if eligible else None
    new_container=next((p["id"] for p in pods if p["id"] and p["id"]!=original.get("id")),None)
    restarts=[p["restarts"] for p in pods if p.get("restarts") is not None]
    initial=original.get("restarts")
    result=dict(trial_id=cfg["id"],approach=kind,outcome=cfg["outcome"],reason=cfg.get("reason"),
        start=cfg["start"],growth_start=cfg.get("growth_start") if kind!="N" else None,end=cfg.get("end"),
        target=cfg.get("name"),target_uid=uid,original_container=original.get("id"),peer_uid=cfg["control"],
        initial_bytes=cfg.get("initial"),limit_bytes=cfg["limit"],growth_kib_s=rate,
        peak_observed_bytes=max(values.values(),default=None),intervention_bytes=before,
        intervention_pct=100*before/cfg["limit"] if before else None,
        intervention_sample=decision.get("observed_at") or (iso(pre[-1][0]) if pre and trigger else None),
        first_prediction=forecast.get("timestamp"),first_sample=forecast.get("observed_at"),
        eta_s=forecast.get("eta_seconds"),early_s=forecast.get("early_seconds"),late_s=forecast.get("late_seconds"),
        confidence=forecast.get("confidence"),forecast_exhaustion=iso(forecast_end),
        lead_s=ts(oom)-ts(forecast["timestamp"]) if eligible else None,signed_error_s=error,
        absolute_error_s=abs(error) if eligible else None,
        trigger=iso(trigger),action_id=act.get("action_id"),action_remaining_s=act.get("remaining_seconds"),
        eviction_accepted=accepted.get("accepted_at"),eviction_http=accepted.get("http_status"),
        termination=term.get("reason","unobserved"),exit_code=term.get("exitCode"),oom_at=oom,oom_count=int(bool(oom)),
        restart_delta=max(restarts)-initial if restarts and initial is not None else None,
        replacement_count=len(changes),replacement= replacement.get("name"),replacement_uid=replacement.get("uid"),
        new_container=replacement.get("id") or new_container,
        ready_at=iso(ready),ready_s=ready-trigger if ready and trigger else None,
        fully_verified=iso(full),verification_s=full-trigger if full and trigger else None,
        min_available=min((s["available"] for s in states),default=None),
        requests=len(http),successful=sum(h["ok"] for h in http),failed=sum(not h["ok"] for h in http),
        median_probe_wall_ms=stat.median(h["wall_ms"] for h in http) if http else None,
        unnecessary_actions=int(bool(act) and (kind in ("N","A") or decision["pod_uid"]!=uid)),
        final_bytes=cfg.get("final_usage"),final_available=states[-1]["available"] if states else None,
        final_healthy=(states[-1]["available"]==2 if done else None))
    return result,pre


def numbers(rows,key):
    return [r[key] for r in rows if r[key] is not None]


def mean(values):
    return stat.mean(values) if values else None


def aggregate(rows,kind):
    group=[r for r in rows if r["approach"]==kind]
    complete=[r for r in group if r["outcome"]=="completed"]
    count=len(complete)
    requests=sum(r["requests"] for r in complete)
    failed=sum(r["failed"] for r in complete)
    errors=numbers(complete,"absolute_error_s")
    result=dict(approach=kind,attempted=len(group),completed=count,
                aborted=sum(r["outcome"]=="aborted" for r in group),
                interrupted=sum(r["outcome"]=="interrupted" for r in group),
                observed_oom=sum(r["oom_count"] for r in complete),
                all_attempts_oom=sum(r["oom_count"] for r in group),
                restarts=sum(numbers(complete,"restart_delta")),
                replacements=sum(numbers(complete,"replacement_count")),
                oom_free_proportion=mean([1-r["oom_count"] for r in complete]),
                mean_intervention_pct=mean(numbers(complete,"intervention_pct")),
                http_requests=requests,http_failures=failed,http_success_pct=100*(requests-failed)/requests if requests else None,
                http_successes=requests-failed,http_failure_pct=100*failed/requests if requests else None,
                minimum_available=min(numbers(complete,"min_available"),default=None),
                accuracy_n=len(errors),mae_s=mean(errors),mean_signed_error_s=mean(numbers(complete,"signed_error_s")),
                unnecessary_actions=sum(r["unnecessary_actions"] for r in group))
    for key in ("ready_s","verification_s","intervention_pct","growth_kib_s","lead_s","signed_error_s","absolute_error_s"):
        vals=numbers(complete,key)
        result["sd_"+key]=stat.stdev(vals) if len(vals)>1 else None
        for label,fn in [("mean",stat.mean),("median",stat.median),("min",min),("max",max)]:
            result[label+"_"+key]=fn(vals) if vals else None
    return result

def figures(rows,traces):
    import matplotlib
    matplotlib.use("Agg")
    import matplotlib.pyplot as plt
    from matplotlib.ticker import PercentFormatter
    dest=ROOT/"figures"
    dest.mkdir(exist_ok=True)
    plt.rcParams.update({"font.size":10,"axes.spines.top":False,"axes.spines.right":False,
        "axes.edgecolor":"#89959d","axes.labelcolor":"#243541","text.color":"#243541",
        "svg.fonttype":"none","figure.dpi":115})
    groups={a:[r for r in rows if r["approach"]==a and r["outcome"]=="completed"] for a in "ABC"}
    def chart(title,subtitle):
        fig,ax=plt.subplots(figsize=(7.6,4.6))
        fig.subplots_adjust(left=.13,right=.96,bottom=.18,top=.77)
        fig.text(.05,.93,title,fontsize=15,weight="bold")
        fig.text(.05,.855,subtitle,fontsize=9)
        ax.grid(axis="y",color="#dde4e8",lw=.75)
        ax.set_axisbelow(True)
        return fig,ax
    def save(fig,name):
        for ext in ("png","svg"):
            fig.savefig(dest/(name+"."+ext),dpi=220,facecolor="white")
        plt.close(fig)
    def labels(ax):
        ax.set_xticks(range(3),[f"{NAMES[k]}\nn = {len(g)}" for k,g in groups.items()])
    fig,ax=chart("Working set before intervention","First completed trial per approach   •   markers show event time at the last observed level")
    for k,g in groups.items():
        if not g:continue
        row=g[0]
        start=ts(row["growth_start"])
        data=traces[row["trial_id"]]
        if not data:continue
        ax.plot([(t-start)/60 for t,_ in data],[v*100/row["limit_bytes"] for _,v in data],
                color=COLORS[k],ls={"A":"-","B":"--","C":":"}[k],lw=2,
                label=NAMES[k]+(" · OOM" if k=="A" else " · eviction"))
        ax.scatter((ts(row["trigger"])-start)/60,row["intervention_pct"],marker="X" if k=="A" else "o",
                   color=COLORS[k],edgecolor="white",s=85,zorder=5)
    ax.set(xlabel="Elapsed time since growth started (min)",ylabel="Working set / memory limit",ylim=(0,105),xlim=(0,None))
    ax.yaxis.set_major_formatter(PercentFormatter(100))
    ax.legend(frameon=False,loc="upper left")
    save(fig,"01-memory")
    fig,ax=chart("Observed container OOM events","Completed trials   •   counts from Kubernetes termination records")
    vals=[sum(r["oom_count"] for r in g) for g in groups.values()]
    bars=ax.bar(range(3),vals,width=.55,color=list(COLORS.values()))
    ax.bar_label(bars,padding=4)
    labels(ax)
    ax.set(ylabel="OOM events",ylim=(0,max(vals+[1])+.7),yticks=range(max(vals+[1])+1))
    save(fig,"02-oom")
    fig,ax=chart("Readiness and full verification","From OOM or eviction initiation   •   bars show means, points show individual trials")
    for i,(key,label,color) in enumerate([("ready_s","Ready","#126972"),("verification_s","Fully verified","#8b5437")]):
        for j,g in enumerate(groups.values()):
            vals=numbers(g,key)
            if not vals:continue
            x=j+(i-.5)*.36
            ax.bar(x,mean(vals),width=.32,color=color,alpha=.68,label=label if j==0 else None)
            ax.scatter([x+.05*(n-(len(vals)-1)/2) for n in range(len(vals))],vals,c=color,edgecolor="white",s=34,zorder=3)
    labels(ax)
    ax.set(ylabel="Elapsed time (s)",ylim=(0,ax.get_ylim()[1]*1.3))
    ax.legend(frameon=False,ncol=2,loc="upper left")
    save(fig,"03-recovery")
    fig,ax=chart("Memory utilization at failure or intervention","Native uses the last sample before OOM   •   proactive trials use the decision sample")
    for j,(k,g) in enumerate(groups.items()):
        vals=numbers(g,"intervention_pct")
        if not vals:continue
        ax.bar(j,mean(vals),width=.55,color=COLORS[k],alpha=.65)
        ax.scatter([j+.08*(n-(len(vals)-1)/2) for n in range(len(vals))],vals,c=COLORS[k],edgecolor="white",zorder=3)
        ax.text(j,mean(vals)/2,f"{mean(vals):.1f}% mean",ha="center",weight="bold",color="white")
    labels(ax)
    ax.set(ylabel="Working set / memory limit",ylim=(0,105))
    ax.yaxis.set_major_formatter(PercentFormatter(100))
    save(fig,"04-utilization")
    fig,ax=chart("Sampled HTTP success","Completed trials   •   labels show failed requests over total probes")
    for j,(k,g) in enumerate(groups.items()):
        requests=sum(r["requests"] for r in g)
        fails=sum(r["failed"] for r in g)
        if not requests:continue
        val=100*(requests-fails)/requests
        ax.bar(j,val,width=.55,color=COLORS[k])
        ax.text(j,val+2,f"{fails} / {requests:,} failed",ha="center")
    labels(ax)
    ax.set(ylabel="Successful probes",ylim=(0,113))
    ax.yaxis.set_major_formatter(PercentFormatter(100))
    save(fig,"05-http")
    eligible=[r for r in groups["A"] if r["absolute_error_s"] is not None]
    if eligible:
        fig,ax=chart("Forecast and observed exhaustion time",f"Native only   •   first valid forecast per trial   •   n = {len(eligible)}")
        for i,(key,label,color) in enumerate([("forecast_exhaustion","Forecast","#006e78"),("oom_at","Observed OOM","#a1432b")]):
            vals=[(ts(r[key])-ts(r["growth_start"]))/60 for r in eligible]
            bars=ax.bar([j+(i-.5)*.36 for j in range(len(vals))],vals,width=.33,color=color,label=label)
            ax.bar_label(bars,fmt="%.2f",padding=2)
        ax.set_xticks(range(len(eligible)),[f"Native {j+1}" for j in range(len(eligible))])
        ax.set(ylabel="Time since growth started (min)",ylim=(0,ax.get_ylim()[1]*1.3))
        ax.legend(frameon=False,ncol=2,loc="upper left")
        save(fig,"06-exhaustion")
        fig,ax=chart("First forecast timing error","Native trials only   •   negative values indicate early forecasts, positive values indicate late forecasts")
        errors=numbers(eligible,"signed_error_s")
        extent=max(1,max(map(abs,errors))*1.35)
        ax.axhline(0,color="#243541",lw=1)
        ax.vlines(range(len(errors)),0,errors,color=COLORS["C"],lw=3)
        ax.scatter(range(len(errors)),errors,color=COLORS["C"],s=60,zorder=3)
        for j,error in enumerate(errors):
            ax.text(j,error+(.12 if error>=0 else -.12)*extent,f"{error:+.2f} s",ha="center",va="center")
        ax.set_xticks(range(len(errors)),[f"Native {j+1}" for j in range(len(errors))])
        ax.set(ylabel="Forecast minus observed OOM (s)",ylim=(-extent,extent),xlim=(-.5,len(errors)-.5))
        save(fig,"07-error")


if __name__=="__main__":
    rows,traces=[],{}
    for path in sorted((ROOT/"raw").glob("*/trial.json")):
        if "end" not in json.loads(path.read_text()): continue
        row,trace=summarize(path.parent)
        rows.append(row)
        traces[row["trial_id"]]=trace
    if not rows:raise SystemExit("No finalized trials")
    table("trials.csv",rows)
    table("summary.csv",[aggregate(rows,k) for k in "ABCN"])
    if all(any(r["approach"]==k and r["outcome"]=="completed" for r in rows) for k in "ABC"):
        figures(rows,traces)
