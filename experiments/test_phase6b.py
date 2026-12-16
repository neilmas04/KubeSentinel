"""Offline authorization checks. All gate writes use a temporary directory."""
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch
import phase6b as demo


class GateTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        self.run_id = "a"*32
        (root/self.run_id).mkdir()
        self.gate = root/self.run_id/"enabled"
        self.real_permission=demo.permission
        cfg = patch.multiple(demo, OUT=root, FEED=root/"current.json", STOP=root/"STOP",
                             permission=lambda name: None, k=lambda *args: "growth started",
                             state=lambda: {"pods":[{"uid":"target","id":"original","ready":True,"name":"inventory-1","deleting":None}]})
        cfg.start()
        self.addCleanup(cfg.stop)
        self.data = dict(outcome="running", target="target", run=self.run_id,
                         heartbeat=demo.now(), container="original",pod="inventory-1",
                         forecast=dict(status="predicted_failure",pod_uid="target",container_id="original",observed_at=demo.now()),
                         decisions=[dict(event="would_recover",prediction=dict(pod_uid="target",container_id="original"))])

    def test_exact_gate(self):
        demo.write(demo.FEED,self.data)
        demo.authorize("target")
        self.assertEqual(self.gate.read_text(),"target")
        with self.assertRaises(RuntimeError): demo.authorize("target")

    def test_role_scope(self):
        with patch.object(demo,"permission",self.real_permission), patch.object(demo,"k",return_value=demo.json.dumps(dict(rules=[]))) as k:
            with self.assertRaises(RuntimeError): demo.permission("order-1")
            demo.permission("inventory-1")
            updated=k.call_args.kwargs["body"]
            self.assertEqual(demo.json.loads(updated)["rules"][0]["resourceNames"],["inventory-1"])
            k.return_value=updated
            with self.assertRaises(RuntimeError): demo.permission("inventory-2")
            demo.permission(None)
            self.assertEqual(demo.json.loads(k.call_args.kwargs["body"])["rules"],[])

    def test_ramp_ended(self):
        demo.write(demo.FEED,self.data)
        with patch.object(demo,"k",return_value="growth started growth stopped"):
            with self.assertRaises(RuntimeError): demo.authorize("target")
        self.assertFalse(self.gate.exists())

    def test_traffic_stop(self):
        with patch.object(demo,"probe",return_value=True) as probe, patch.object(demo.time,"sleep",side_effect=lambda _:demo.STOP.touch()):
            with patch.object(demo.time,"time_ns",return_value=1):
                demo.traffic(2)
            self.assertEqual(probe.call_count,1)

    def test_interval(self):
        def at(i):
            return f"2026-12-14T00:00:0{i}+00:00"
        probes = [dict(at=at(i), ok=i!=2) for i in range(5)]
        events = [dict(event="eviction_accepted",action_id="x",started_at=at(1))]
        self.assertNotIn("recovery_ok",demo.order_counts(probes, events))
        events.append(dict(event="recovery_verified",action_id="x",timestamp=at(3)))
        self.assertEqual(demo.order_counts(probes, events),
                         dict(orders_ok=4, orders_failed=1, recovery_ok=2, recovery_failed=1))
        self.assertEqual(demo.order_counts([],events)["recovery_ok"],0)

    def test_reject(self):
        for change in [dict(outcome="verified"),dict(target="peer"),dict(pod="order-1"),dict(forecast={}),dict(armed=True),dict(decisions=[]),dict(container="new"),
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
