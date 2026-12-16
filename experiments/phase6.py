"""Windows-only Phase 6 operator. Reuse the fixed lab reads, signal and probe helpers only."""
import argparse
import ctypes
import json
import os
import subprocess
import time
import uuid
from datetime import datetime
from urllib.request import urlopen

from phase4 import ROOT, k, now, metrics, state, valid, probe, rows, log, write, require, signal_pod

OUT = ROOT / "experiments/results/phase6"
STOP = OUT / "STOP"
FEED = OUT / "current.json"
SERVER = "http://127.0.0.1:8765/api/v1/overview"
BINARY = ROOT / "dashboard/kubesentinel-demo.exe"


def snapshot():
    with urlopen(SERVER, timeout=4) as response:
        return json.load(response)


def guard():
    s = state()
    m = metrics()
    d = json.loads(k("get", "deployment", "experiment", "-o", "json"))
    require(d["metadata"]["annotations"]["kubesentinel.io/recovery"] == "stateless", "opt-in missing")
    require(s["desired"] == s["available"] == len(s["pods"]) == 2, "need two replicas")
    pdb = json.loads(k("get", "pdb", "experiment", "-o", "json"))
    require(pdb["spec"]["minAvailable"] == 1 and pdb["status"]["disruptionsAllowed"] >= 1, "PDB")
    for p in s["pods"]:
        require(p["ready"] and not p["deleting"] and valid(p, m) and p["rate"] == "60"
                and p["limits"]["memory"] == "64Mi" and m[p["uid"]]["usage"] < 20 << 20, "baseline")
        logs = k("logs", p["name"])
        require(logs.rfind("growth started") <= logs.rfind("growth stopped"), "growth already running")
    return s, m


def launch(folder, gate):
    # No trial bypass. The CLI must complete its dry-run before a later fresh decision.
    server = k("config","view","--minify","-o","jsonpath={.clusters[0].cluster.server}")
    ca = k("config","view","--minify","--raw","-o","jsonpath={.clusters[0].cluster.certificate-authority-data}")
    token = k("create","token","kubesentinel","--duration=30m")
    args = [str(BINARY),"-scoped","-samples","-duration","18m","-mode","active","-enable-file",str(gate)]
    with (folder/"controller.jsonl").open("xb") as out:
        proc = subprocess.Popen(args, stdin=subprocess.PIPE, stdout=out)
    try:
        proc.stdin.write(f"{server} {ca} {token}\n".encode())
        proc.stdin.close()
    except Exception:
        proc.terminate()
        raise
    return proc


def span(p):
    return (datetime.fromisoformat(p["points"][-1]["at"])-datetime.fromisoformat(p["points"][0]["at"])).total_seconds()


def run(uid):
    lock = ctypes.WinDLL("kernel32", use_last_error=True)
    lock.CreateMutexW.restype = ctypes.c_void_p
    handle = lock.CreateMutexW(None, True, "Local\\KubeSentinelMicroservicesLab")
    require(handle and ctypes.get_last_error() != 183, "controller already running")
    require(STOP.exists() and (ROOT/"experiments/results/phase4/STOP").exists(), "expected STOP safeguards")
    require(not list(OUT.glob("*/enabled")), "unexpected authorization")
    dashboard = snapshot()
    require(dashboard["fresh"] and dashboard["mode"]=="observe" and "demo" in dashboard
            and len(dashboard["workloads"])==2 and all(span(p)>=600 for p in dashboard["workloads"]),
            "wait for ten minutes of fresh dashboard observations")
    initial, baseline = guard()
    target = next(p for p in initial["pods"] if p["uid"]==uid)
    peer = next(p for p in initial["pods"] if p["uid"]!=uid)
    require(any(p["container_id"]==target["id"] and p["pod_uid"]==uid for p in dashboard["workloads"]), "target changed")
    require(baseline[uid]["usage"] <= 17<<20, "target baseline too high")
    folder = OUT / uuid.uuid4().hex
    folder.mkdir()
    gate = folder/"enabled"
    write(folder/"initial.json",initial)
    write(folder/"dashboard-before.json",dashboard)
    meta = dict(run=folder.name, target=uid, pod=target["name"], started=now(),
                container=target["id"], initial_bytes=baseline[uid]["usage"], outcome="interrupted")
    proc = None
    growing = False
    events = []
    def publish():
        data = dict(meta,heartbeat=now(),armed=gate.exists(),stopped=STOP.exists(),
                    decisions=events[-32:])
        temp = OUT/"current.tmp"
        write(temp,data)
        # Windows may briefly hold a read handle during an API snapshot.
        for attempt in range(6):
            try:
                os.replace(temp,FEED)
                break
            except PermissionError:
                if attempt==5: raise
                time.sleep(.05)
    print("Phase 6",folder.name,target["name"],uid,flush=True)
    STOP.rename(folder/"initial-stop.txt")
    try:
        proc = launch(folder,gate)
        path = folder/"controller.jsonl"
        for _ in range(30):
            if len(rows(path))>=2: break
            time.sleep(.5)
        require({r.get("container_id") for r in rows(path) if r.get("status")=="warming_up"}=={target["id"],peer["id"]}, "startup")
        require(not STOP.exists() and proc.poll() is None and not gate.exists(), "stopped")
        growing=True
        signal_pod(target["name"],"ALRM")
        start = time.monotonic()
        meta.update(outcome="running",growth_start=now())
        publish()
        reported = 0
        post = None
        while True:
            cycle = time.monotonic()
            require(not STOP.exists() and cycle-start<1000,"stop or timeout")
            s = state()
            log(folder/"kubernetes.jsonl",s)
            m = metrics()
            log(folder/"metrics.jsonl",dict(at=now(),series=m))
            probe(folder)
            require(s["deployment"]==initial["deployment"] and s["generation"]==initial["generation"]
                    and any(p["uid"]==peer["uid"] and p["id"]==peer["id"] and p["ready"] for p in s["pods"]), "peer or deployment changed")
            records = rows(path)
            events = [r for r in records if r.get("event") and r["prediction"]["pod_uid"]==uid]
            observations = [r for r in records if r.get("pod_uid")==uid or r.get("status")=="invalid_data"]
            latest = observations[-1]
            if latest.get("status")=="predicted_failure" and latest.get("container_id")==target["id"]:
                meta["forecast"]=latest
            else:
                meta.pop("forecast",None)
            if len(events)>reported:
                for e in events[reported:]: print(e["timestamp"],e["event"],e.get("reason"),flush=True)
                reported=len(events)
            last=events[-1] if events else {}
            event=last.get("event")
            if event in ("eviction_accepted","recovery_verified","eviction_rejected","recovery_failed"):
                gate.unlink(missing_ok=True)
            require(event not in ("eviction_rejected","recovery_failed"),"controller failure")
            original=next((p for p in s["pods"] if p["uid"]==uid),None)
            if original:
                require(original["id"]==target["id"] or original["deleting"],"original restarted")
            else:
                growing=False
            if event=="recovery_verified":
                if post is None: post=cycle
                if cycle-post>=30:
                    require(not original and len(s["pods"])==s["available"]==2 and
                            all(p["ready"] and valid(p,m) for p in s["pods"]), "final health")
                    replacement=next(p for p in s["pods"] if p["uid"]==last["replacement"]["pod_uid"])
                    require(m[replacement["uid"]]["usage"] < 20<<20,"replacement baseline")
                    meta.update(outcome="verified",final_bytes=m[replacement["uid"]]["usage"])
                    break
            elif event!="eviction_accepted":
                require(proc.poll() is None and original and cycle-start<810, "controller exited or growth timeout")
                require(valid(original,m),"target telemetry")
                if cycle-start>90 and m[uid]["usage"] < baseline[uid]["usage"]+2*1024*1024:
                    raise RuntimeError("growth stopped early")
            publish()
            time.sleep(max(0,3-time.monotonic()+cycle))
    finally:
        gate.unlink(missing_ok=True)
        STOP.write_text("Phase 6 stopped\n")
        if proc and proc.poll() is None:
            proc.terminate()
            proc.wait(timeout=10)
        if growing:
            if any(p["uid"]==uid and p["id"]==target["id"] for p in state()["pods"]):
                signal_pod(target["name"],"USR2")
                meta["release_requested"]=now()
        meta.update(ended=now())
        if meta["outcome"]=="running":meta["outcome"]="interrupted"
        meta.pop("forecast",None)
        publish()
        write(folder/"run.json",meta)
        write(folder/"final.json",state())
        print(meta["outcome"],folder,flush=True)


def authorize(uid):
    data=json.loads(FEED.read_text())
    require(data["outcome"]=="running" and data["target"]==uid and not STOP.exists(),"no matching live run")
    require(len(data["run"])==32 and uuid.UUID(data["run"]).hex==data["run"],"run ID")
    folder=OUT/data["run"]
    last=data["decisions"][-1]
    require(last["event"]=="would_recover" and last["prediction"]["pod_uid"]==uid and
            last["prediction"]["container_id"]==data["container"],"no eligible dry-run")
    require(any(p["uid"]==uid and p["id"]==data["container"] and p["ready"] for p in state()["pods"]), "identity changed")
    require(0<=time.time()-datetime.fromisoformat(data["heartbeat"]).timestamp()<10 and not STOP.exists(),"stale runner")
    gate=folder/"enabled"
    with gate.open("x") as f: f.write(uid)
    if STOP.exists():
        gate.unlink(missing_ok=True)
        raise RuntimeError("operator stopped")
    print("Enabled one matching UID after dry-run",uid)


if __name__=="__main__":
    parser=argparse.ArgumentParser()
    parser.add_argument("operation",choices=["Grow","Authorize"])
    parser.add_argument("uid")
    args=parser.parse_args()
    (run if args.operation=="Grow" else authorize)(args.uid)
