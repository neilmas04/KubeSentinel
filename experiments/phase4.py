"""Windows operator runner. One fresh scoped Go controller per sequential lab trial."""
import argparse
import ctypes
import hashlib
import json
import os
from datetime import datetime, timezone
from pathlib import Path
import subprocess
import tempfile
import time
import uuid
from urllib.parse import quote

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / "experiments/results/phase4"
EXE = Path(tempfile.gettempdir()) / "kubesentinel-phase4.exe"
CTX, NS = "kind-microservices-lab", "kubesentinel-lab"
LIMIT = 64 << 20
STOP = OUT / "STOP"
QUERY = '{job="experiment",namespace="kubesentinel-lab",container="experiment",__name__=~"container_memory_working_set_bytes|container_spec_memory_limit_bytes"}[35s]'
URL = f"/api/v1/namespaces/{NS}/services/prometheus:9090/proxy/api/v1/query?query=" + quote(QUERY, safe="")


def now():
    return datetime.now(timezone.utc).isoformat(timespec="milliseconds")


def write(path, obj):
    path.write_text(json.dumps(obj, indent=2), encoding="utf-8")


def log(path, obj):
    with path.open("a", encoding="utf-8") as f:
        print(json.dumps(obj, separators=(",", ":")), file=f)


def require(ok, reason):
    if not ok:
        raise RuntimeError(reason)


def k(*args):
    cmd = ["kubectl.exe", "--context", CTX, "-n", NS, "--request-timeout=5s", *args]
    p = subprocess.run(cmd, capture_output=True, timeout=8)
    require(p.returncode == 0, "kubectl failed: " + args[0])
    return p.stdout.decode().strip()


def signal_pod(pod, sig):
    k("exec", pod, "--", "/bin/sh", "-c", "kill -" + sig + " 1")


def state():
    pods = json.loads(k("get", "pods", "-l", "app=experiment", "-o", "json"))["items"]
    dep = json.loads(k("get", "deployment", "experiment", "-o", "json"))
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
                          limits=c["resources"]["limits"], requests=c["resources"]["requests"],
                          rate=next((v.get("value") for v in c["env"] if v["name"]=="GROWTH_KIB_PER_SECOND"), None)))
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


def probe(folder):
    at, start = now(), time.monotonic()
    try:
        result = k("exec","deployment/prometheus","--","wget","-q","-T","2","-O","-","http://experiment:8000/metrics")
        pod = result.split('pod="')[1].split('"')[0]
        ok = "container_memory_working_set_bytes" in result
    except (RuntimeError, IndexError, subprocess.TimeoutExpired):
        pod, ok = None, False
    log(folder/"http.jsonl",dict(at=at,ok=ok,pod=pod,wall_ms=round((time.monotonic()-start)*1000,1)))


def launch(folder, kind, uid, gate):
    # Same endpoint, CA and short-lived ServiceAccount pipe as run.ps1.
    args = [str(EXE),"-samples","-duration","23m","-scoped","-mode","observe" if kind=="A" else "active"]
    if kind!="A":
        args += ["-trial-uid",uid,"-enable-file",str(gate)]
        if kind=="B":
            args += ["-threshold-baseline"]
    server=k("config","view","--minify","-o","jsonpath={.clusters[0].cluster.server}")
    ca=k("config","view","--minify","--raw","-o","jsonpath={.clusters[0].cluster.certificate-authority-data}")
    token=k("create","token","kubesentinel","--duration=30m")
    with (folder/"controller.jsonl").open("wb") as output:
        proc=subprocess.Popen(args,stdin=subprocess.PIPE,stdout=output)
    proc.stdin.write(f"{server} {ca} {token}\n".encode())
    proc.stdin.close()
    return proc


def rows(path):
    return [json.loads(l) for l in path.read_bytes().splitlines(keepends=True) if l.endswith(b"\n")]


def trial(kind,control):
    tag=datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")+"-"+kind+"-"+uuid.uuid4().hex[:6]
    folder=OUT/"raw"/tag
    folder.mkdir(parents=True)
    gate=folder/"enabled"
    cfg=dict(id=tag,kind=kind,context=CTX,namespace=NS,start=now(),outcome="aborted",
             binary=hashlib.sha256(EXE.read_bytes()).hexdigest(),
             manifest=hashlib.sha256((ROOT/"deploy/kubesentinel/lab.yaml").read_bytes()).hexdigest(),
             control=control,rate_kib_s=60,post_s=30,period_s=3,limit=LIMIT)
    write(folder/"trial.json",cfg)
    print(tag,"preflight",flush=True)
    proc=None
    growing=False
    try:
        initial=state()
        write(folder/"initial.json",initial)
        pods=initial["pods"]
        require(len(pods)==initial["desired"]==initial["available"]==2,"capacity")
        peer=next(p for p in pods if p["uid"]==control)
        target=next(p for p in pods if p!=peer)
        uid=target["uid"]
        require(json.loads(k("get","pdb","experiment","-o","json"))["status"]["disruptionsAllowed"]>=1,"budget")
        m=metrics()
        for p in pods:
            require(p["ready"] and not p["deleting"] and p["id"] and p["image"]==target["image"] and
                    p["limits"]["memory"]=="64Mi" and p["requests"]["memory"]=="24Mi" and p["rate"]=="60"
                    and valid(p,m) and m[p["uid"]]["usage"]<20<<20,"initial conditions")
        require(9<<20 <= m[uid]["usage"] <= 17<<20,"target baseline")
        cfg.update(target=uid,name=target["name"],initial=m[uid]["usage"],image=target["image"])
        proc=launch(folder,kind,uid,gate)
        path=folder/"controller.jsonl"
        for _ in range(40):
            if len(rows(path))>=2 or proc.poll() is not None:
                break
            time.sleep(.5)
        require({x.get("pod_uid") for x in rows(path) if x.get("status")=="warming_up"}=={control,uid},"controller startup")
        require(not STOP.exists(),"operator stop")
        if kind!="A":
            gate.write_text(uid)
        probe(folder)
        if kind!="N":
            growing=True
            signal_pod(target["name"], "HUP" if kind=="A" else "ALRM")
        cfg["growth_start"]=now()
        write(folder/"trial.json",cfg)
        print(tag,"started",cfg["growth_start"],uid,flush=True)
        start=time.monotonic()
        post=None
        reported=0
        last_ts=None
        last_sample=start
        while True:
            cycle=time.monotonic()
            elapsed=cycle-start
            require(not STOP.exists() and elapsed < 1250,"operator stop or timeout")
            s=state()
            log(folder/"kubernetes.jsonl",s)
            peer_now=next((p for p in s["pods"] if p["uid"]==control), None)
            require(peer_now and peer_now["id"]==peer["id"] and peer_now["ready"] and not peer_now["deleting"]
                    and s["available"]>=1 and s["desired"]==2 and s["generation"]==initial["generation"]
                    and s["deployment"]==initial["deployment"],"peer or deployment changed")
            probe(folder)
            m=metrics()
            if last_ts!=m:
                log(folder/"metrics.jsonl",dict(at=now(),series=m))
                last_ts=m
            events=rows(path)
            actions=[x for x in events if "event" in x]
            if len(actions)!=reported:
                print(tag,actions[-1]["event"],actions[-1]["reason"],flush=True)
                reported=len(actions)
            end=actions[-1]["event"] if actions else None
            require(end not in ("eviction_rejected","recovery_failed"),"controller failure")
            require(proc.poll() is None or end=="recovery_verified","premature controller exit")
            other=[p for p in s["pods"] if p["uid"]!=control]
            orig=next((p for p in other if p["uid"]==uid),None)
            if orig and valid(orig,m):
                last_sample=cycle
            if not actions and orig and orig["id"]==target["id"]:
                require(cycle-last_sample<32,"stale target")
            healthy=(s["available"]==2 and len(other)==1 and all(p["ready"] and not p["deleting"] and valid(p,m) for p in s["pods"]))
            if kind=="N":
                require(not any(x["event"]=="recovery_initiated" for x in actions) and orig and orig["id"]==target["id"],"unnecessary intervention")
                done=elapsed>=650 and healthy
            elif kind=="A":
                require(orig and len(other)==1 and not orig["deleting"],"unexpected native replacement")
                term=orig["last"] or orig["terminated"] or {}
                if term.get("reason")=="OOMKilled" and term.get("containerID")==target["id"]:
                    cfg.setdefault("oom",term["finishedAt"])
                    growing=False
                done=healthy and "oom" in cfg and orig["id"]!=target["id"] and orig["restarts"]==target["restarts"]+1
            else:
                if orig and orig["restarts"] is not None:
                    require(orig["restarts"]==target["restarts"] and (orig["terminated"] or {}).get("reason")!="OOMKilled","unexpected termination")
                done=end=="recovery_verified" and healthy and not orig
                if not orig:
                    growing=False
            if post is None and done:
                post=cycle
                cfg["verified"]=now()
                gate.unlink(missing_ok=True)
                print(tag,"post observation",flush=True)
            if post is None:
                require(elapsed<1105 or "oom" in cfg or end in ("eviction_accepted","recovery_verified"),"growth timeout")
            elif cycle-post>=30:
                require(healthy and done,"post-recovery instability")
                replacement=other[0]
                require(m[replacement["uid"]]["usage"]<20<<20,"growth persisted")
                cfg["final_usage"]=m[replacement["uid"]]["usage"]
                write(folder/"final.json",s)
                cfg["outcome"]="completed"
                break
            time.sleep(max(0,3-(time.monotonic()-cycle)))
    except BaseException as exc:
        cfg["reason"]=str(exc) if isinstance(exc,RuntimeError) else type(exc).__name__
        raise
    finally:
        gate.unlink(missing_ok=True)
        if proc and proc.poll() is None:
            proc.terminate()
            proc.wait(timeout=10)
        if growing:
            try:
                if any(p["uid"]==uid and p["id"]==target["id"] for p in state()["pods"]):
                    signal_pod(target["name"],"USR2")
                    cfg["stop"]="release requested"
            except Exception:
                cfg["stop"]="check original manually"
        cfg["end"]=now()
        write(folder/"trial.json",cfg)
        print(tag,cfg["outcome"],cfg.get("reason",""),flush=True)


if __name__=="__main__":
    parser=argparse.ArgumentParser()
    parser.add_argument("sequence",help="N healthy, A reactive, B threshold, C predictive")
    parser.add_argument("--control",required=True)
    parser.add_argument("--allow-oom",action="store_true")
    parser.add_argument("--allow-active",action="store_true")
    args=parser.parse_args()
    require(set(args.sequence)<=set("NABC") and ("A" not in args.sequence or args.allow_oom)
            and (args.sequence=="A"*len(args.sequence) or args.allow_active),"missing explicit authorization")
    kernel=ctypes.WinDLL("kernel32",use_last_error=True)
    kernel.CreateMutexW.restype=ctypes.c_void_p
    lock=kernel.CreateMutexW(None,True,"Local\\KubeSentinelMicroservicesLab")
    require(lock and ctypes.get_last_error()!=183,"another lab controller is active")
    for approach in args.sequence:
        require(not STOP.exists(),"stop file present")
        trial(approach,args.control)
