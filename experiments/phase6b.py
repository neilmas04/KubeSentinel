"""Phase 6B operator adapted from phase6.py. Fixed shop scope and separate run files."""
import argparse
import ctypes
import json
import os
import subprocess
import time
import uuid
from datetime import datetime
from urllib.parse import quote
from urllib.request import urlopen

from phase4 import ROOT, now, rows, log, write, require

NS = "kubesentinel-demo"
LIMIT = 64 << 20
QUERY = '{job="inventory",namespace="kubesentinel-demo",container="inventory",__name__=~"container_memory_working_set_bytes|container_spec_memory_limit_bytes"}[35s]'
URL = f"/api/v1/namespaces/{NS}/services/prometheus:9090/proxy/api/v1/query?query=" + quote(QUERY, safe="")


def k(*args, body=None):
    cmd = ["kubectl.exe", "--context", "kind-microservices-lab", "-n", NS, "--request-timeout=5s", *args]
    proc = subprocess.run(cmd, input=body, capture_output=True, timeout=8)
    require(proc.returncode == 0, "kubectl failed: " + args[0])
    return proc.stdout.decode().strip()


def permission(name):
    # The idle Role has no eviction rule. Replace with a resourceVersion precondition.
    role = json.loads(k("get", "role", "kubesentinel", "-o", "json"))
    rules = [r for r in role["rules"] if "pods/eviction" in r["resources"]]
    if name is None:
        if not rules:
            return
        role["rules"] = [r for r in role["rules"] if r not in rules]
    else:
        require(name.startswith("inventory-") and not rules, "invalid or existing grant")
        role["rules"].append(dict(apiGroups=[""], resources=["pods/eviction"],
                                  resourceNames=[name], verbs=["create"]))
    k("replace", "-f", "-", body=json.dumps(role).encode())


def probe(folder):
    at, start = now(), time.monotonic()
    try:
        result=json.loads(k("exec","deployment/prometheus","--","wget","-q","-T","3","-O","-",
                            "--post-data=x","http://order:8000/orders"))
        ok=bool(result["status"]=="accepted" and result["quantity"]==1 and result["stock"]["SKU"]=="MUG-01"
                and result["stock"]["Available"]>0 and result["stock"]["InventoryUID"])
    except (RuntimeError, ValueError, KeyError, TypeError, subprocess.TimeoutExpired):
        result,ok=None,False
    log(folder/"http.jsonl",dict(at=at,ok=ok,response=result,wall_ms=round((time.monotonic()-start)*1000,1)))
    return ok


def state():
    pods = json.loads(k("get", "pods", "-l", "app=inventory", "-o", "json"))["items"]
    dep = json.loads(k("get", "deployment", "inventory", "-o", "json"))
    items = []
    for p in pods:
        meta, st = p["metadata"], p["status"]
        c = p["spec"]["containers"][0]
        cs = (st.get("containerStatuses") or [{}])[0]
        ready = next((x for x in st.get("conditions", []) if x["type"] == "Ready" and x["status"] == "True"), {})
        items.append(dict(name=meta["name"], uid=meta["uid"], created=meta["creationTimestamp"],
                          deleting=meta.get("deletionTimestamp"), node=p["spec"].get("nodeName"),
                          ready=ready.get("lastTransitionTime"), id=cs.get("containerID"),
                          restarts=cs.get("restartCount"), image=cs.get("imageID"),
                          last=cs.get("lastState", {}).get("terminated"),
                          terminated=cs.get("state", {}).get("terminated"),
                          started=cs.get("state", {}).get("running", {}).get("startedAt"),
                          limits=c["resources"]["limits"], requests=c["resources"]["requests"]))
    return dict(at=now(), pods=items, desired=dep["spec"]["replicas"], available=dep["status"].get("availableReplicas",0),
                deployment=dep["metadata"]["uid"], generation=dep["metadata"]["generation"])


def metrics():
    data = json.loads(k("get", "--raw", URL))
    require(data["status"]=="success" and not data.get("warnings"), "Prometheus query")
    pairs = {}
    for r in data["data"]["result"]:
        l = r["metric"]
        uid = l["uid"]
        key = "usage" if "working_set" in l["__name__"] else "limit"
        ts,v = r["values"][-1]
        pair = pairs.setdefault(uid, dict(ts=ts, pod=l["pod"]))
        if key in pair or ts != pair["ts"]:
            pair["bad"] = True
        pair[key] = int(float(v))
    return pairs


def valid(p, m):
    row = m.get(p["uid"], {})
    return (row.get("pod")==p["name"] and not row.get("bad") and row.get("limit")==LIMIT
            and 0 < row.get("usage",0) <= LIMIT and 0 <= time.time()-row["ts"] <= 30
            and p["started"] and row["ts"] > datetime.fromisoformat(p["started"]).timestamp())


OUT = ROOT / "experiments/results/phase6b"
STOP = OUT / "STOP"
FEED = OUT / "current.json"
SERVER = "http://127.0.0.1:8766/api/v1/overview"
BINARY = ROOT / "dashboard/shop-cli.exe"


def snapshot():
    with urlopen(SERVER, timeout=4) as response:
        return json.load(response)


def guard():
    s = state()
    m = metrics()
    d = json.loads(k("get", "deployment", "inventory", "-o", "json"))
    require(d["metadata"]["annotations"]["kubesentinel.io/recovery"] == "stateless", "opt-in missing")
    require(s["desired"] == s["available"] == len(s["pods"]) == 2, "need two replicas")
    pdb = json.loads(k("get", "pdb", "inventory", "-o", "json"))
    require(pdb["spec"]["minAvailable"] == 1 and pdb["status"]["disruptionsAllowed"] >= 1, "PDB")
    for p in s["pods"]:
        require(p["ready"] and not p["deleting"] and valid(p, m)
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


def order_counts(checks, events):
    """Count client probes by request start, including both interval endpoints."""
    counts = dict(orders_ok=sum(r["ok"] for r in checks),
                  orders_failed=sum(not r["ok"] for r in checks))
    verified = next((e for e in events if e["event"] == "recovery_verified"), None)
    if verified:
        accepted = next((e for e in events if e["event"] == "eviction_accepted"
                         and e["action_id"] == verified["action_id"]), None)
        if accepted:
            start = datetime.fromisoformat(accepted["started_at"])
            end = datetime.fromisoformat(verified["timestamp"])
            during = [r for r in checks if start <= datetime.fromisoformat(r["at"]) <= end]
            counts.update(recovery_ok=sum(r["ok"] for r in during),
                          recovery_failed=sum(not r["ok"] for r in during))
    return counts


def run(uid):
    lock = ctypes.WinDLL("kernel32", use_last_error=True)
    lock.CreateMutexW.restype = ctypes.c_void_p
    handle = lock.CreateMutexW(None, True, "Local\\KubeSentinelMicroservicesLab")
    require(handle and ctypes.get_last_error() != 183, "controller already running")
    require(STOP.exists() and (ROOT/"experiments/results/phase4/STOP").exists(), "expected STOP safeguards")
    require(not list(OUT.glob("*/enabled")), "unexpected authorization")
    dashboard = snapshot()
    require(dashboard["fresh"] and dashboard["mode"]=="observe" and dashboard["namespace"]==NS and dashboard["lab"]["order"]["ready"] and "demo" in dashboard
            and len(dashboard["workloads"])==2 and all(span(p)>=600 for p in dashboard["workloads"]),
            "wait for ten minutes of fresh dashboard observations")
    require((ROOT/"experiments/results/phase6/STOP").exists(), "lab running")
    initial, baseline = guard()
    target = next(p for p in initial["pods"] if p["uid"]==uid)
    peer = next(p for p in initial["pods"] if p["uid"]!=uid)
    require(any(p["container_id"]==target["id"] and p["pod_uid"]==uid for p in dashboard["workloads"]), "target changed")
    require(baseline[uid]["usage"] <= 17<<20, "target baseline too high")
    folder = OUT / uuid.uuid4().hex
    folder.mkdir()
    require(probe(folder), "order path unavailable")
    permission(None)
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
    print("Phase 6B",folder.name,target["name"],uid,flush=True)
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
        k("exec",target["name"],"--","/shop","grow",uid)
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
            if gate.exists() and event in ("eviction_accepted","recovery_verified","eviction_rejected","recovery_failed"):
                gate.unlink(missing_ok=True)
                permission(None)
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
        STOP.write_text("Phase 6B stopped\n")
        if proc and proc.poll() is None:
            proc.terminate()
            proc.wait(timeout=10)
        try:
            if growing and any(p["uid"]==uid and p["id"]==target["id"] and not p["deleting"] for p in state()["pods"]):
                k("exec",target["name"],"--","/shop","release",uid)
                meta["release_requested"]=now()
        finally:
            permission(None)
        meta.update(ended=now(), **order_counts(rows(folder/"http.jsonl"), events))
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
    require(data.get("decisions") and not data.get("armed"), "no pending dry-run")
    last=data["decisions"][-1]
    require(last["event"]=="would_recover" and last["prediction"]["pod_uid"]==uid and
            last["prediction"]["container_id"]==data["container"],"no eligible dry-run")
    require(any(p["uid"]==uid and p["id"]==data["container"] and p["name"]==data["pod"] and p["ready"] and not p["deleting"] for p in state()["pods"]), "identity changed")
    require(0<=time.time()-datetime.fromisoformat(data["heartbeat"]).timestamp()<10 and not STOP.exists(),"stale runner")
    gate=folder/"enabled"
    forecast=data.get("forecast") or {}
    require(forecast.get("status")=="predicted_failure" and forecast.get("pod_uid")==uid and
            forecast.get("container_id")==data["container"] and
            0<=time.time()-datetime.fromisoformat(forecast["observed_at"]).timestamp()<25,"stale forecast")
    require(not gate.exists(), "already authorized")
    logs=k("logs",data["pod"])
    require(logs.rfind("growth started")>logs.rfind("growth stopped"), "ramp ended")
    permission(data["pod"])
    try:
        require(not STOP.exists() and time.time()-datetime.fromisoformat(data["heartbeat"]).timestamp()<10,"stopped")
        with gate.open("x") as f: f.write(uid)
    except Exception:
        permission(None)
        raise
    if STOP.exists():
        gate.unlink(missing_ok=True)
        permission(None)
        raise RuntimeError("operator stopped")
    print("Enabled one matching UID after dry-run",uid)


def traffic(count):
    folder=OUT/("orders-"+uuid.uuid4().hex)
    folder.mkdir()
    print(folder)
    passed=0
    started=time.time_ns()
    for i in range(count):
        try:
            if STOP.stat().st_mtime_ns > started:
                print("Traffic stopped", flush=True)
                return
        except FileNotFoundError:
            pass
        ok=probe(folder)
        passed+=int(ok)
        print(i+1,"passed",passed,"failed",i+1-passed,flush=True)
        if i+1<count:
            time.sleep(1)
    require(passed==count,"see http.jsonl for failures")


if __name__=="__main__":
    parser=argparse.ArgumentParser()
    parser.add_argument("operation",choices=["Grow","Authorize","Traffic","Stop"])
    parser.add_argument("value", nargs="?")
    args=parser.parse_args()
    if args.operation=="Stop":
        STOP.write_text("Operator stop\n")
        for gate in OUT.glob("*/enabled"):
            gate.unlink(missing_ok=True)
        permission(None)
    elif args.operation=="Traffic":
        traffic(int(args.value))
    else:
        (run if args.operation=="Grow" else authorize)(args.value)
