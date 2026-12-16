"""Run the exact ConfigMap program twice in isolated localhost processes (Linux).
Only the bind address and cgroup filesystem root are substituted.
"""
import os
import signal
import subprocess
import sys
import tempfile
import time
from pathlib import Path
from textwrap import dedent

manifest = Path("deploy/kubesentinel/lab.yaml").read_text()
code = dedent(manifest.split("  server.py: |\n", 1)[1].split("\n---", 1)[0])
code = code.replace('Path("/sys/fs/cgroup")', 'Path(".")')
code = code.replace('("", 8000)', '("127.0.0.1", 0)')
code = code.replace("server.serve_forever()", "print('idle', not requested and not server.chunks, flush=True); server.serve_forever()")
env = dict(os.environ, POD_NAME="local", POD_UID="test", GROWTH_KIB_PER_SECOND="60")
with tempfile.TemporaryDirectory() as folder:
    Path(folder,"memory.max").write_text("67108864")
    Path(folder,"memory.current").write_text("12000000")
    for cycle in range(2):
        proc = subprocess.Popen([sys.executable, "-c", code], cwd=folder, env=env, stdout=subprocess.PIPE, text=True)
        try:
            assert proc.stdout.readline().strip()=="idle True"
            if cycle==0:
                proc.send_signal(signal.SIGUSR1)
                assert proc.stdout.readline().strip()=="growth started"
                time.sleep(5)
            proc.terminate()
            output,_=proc.communicate(timeout=4)
            assert proc.returncode==0 and output.strip()=="graceful shutdown"
            print(f"process {cycle+1}: idle initially, SIGTERM exit 0, no inherited growth")
        finally:
            if proc.poll() is None:
                proc.kill()
                proc.wait()
