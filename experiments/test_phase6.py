"""Offline authorization checks. All gate writes use a temporary directory."""
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch
import phase6 as demo


class GateTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        self.run_id = "a"*32
        (root/self.run_id).mkdir()
        self.gate = root/self.run_id/"enabled"
        cfg = patch.multiple(demo, OUT=root, FEED=root/"current.json", STOP=root/"STOP",
                             state=lambda: {"pods":[{"uid":"target","id":"original","ready":True}]})
        cfg.start()
        self.addCleanup(cfg.stop)
        self.data = dict(outcome="running", target="target", run=self.run_id,
                         heartbeat=demo.now(), container="original",
                         decisions=[dict(event="would_recover",prediction=dict(pod_uid="target",container_id="original"))])

    def test_exact_gate(self):
        demo.write(demo.FEED,self.data)
        demo.authorize("target")
        self.assertEqual(self.gate.read_text(),"target")
        with self.assertRaises(FileExistsError): demo.authorize("target")

    def test_reject(self):
        for change in [dict(outcome="verified"),dict(target="peer"),dict(container="new"),
                       dict(heartbeat="2000-01-01T00:00:00+00:00"),dict(run="../outside"),
                       dict(decisions=[dict(event="recovery_candidate")])]:
            demo.write(demo.FEED,{**self.data,**change})
            with self.assertRaises(RuntimeError): demo.authorize("target")
            self.assertFalse(self.gate.exists())
        demo.write(demo.FEED,self.data)
        demo.STOP.touch()
        with self.assertRaises(RuntimeError): demo.authorize("target")
        self.assertFalse(self.gate.exists())


if __name__=="__main__": unittest.main()
