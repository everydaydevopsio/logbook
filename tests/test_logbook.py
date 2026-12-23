import copy
import gzip
import json
import tempfile
import threading
import unittest
import urllib.error
import urllib.request
from contextlib import closing
from pathlib import Path
from unittest.mock import patch

import logbook


class TestLogbook(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.path = Path(self.tmp.name) / "test.sqlite"
        self.cfg = logbook.load_config("logbook.example.toml")
        self.db = logbook.db_open(self.path)
        self.run = logbook.register(self.db, self.cfg, "implementation", "codex", "private task")

    def tearDown(self):
        self.db.close()
        self.tmp.cleanup()

    def test_config(self):
        argv, env = logbook.launch_config(self.cfg, "claude", self.run)
        self.assertEqual(env["OTEL_LOG_USER_PROMPTS"], "0")
        self.assertIn(self.run, env["OTEL_EXPORTER_OTLP_LOGS_ENDPOINT"])
        argv, env = logbook.launch_config(self.cfg, "codex", self.run)
        self.assertIn("otel.log_user_prompt=false", argv)
        self.assertIn(self.run, " ".join(argv))
        self.assertEqual(len(logbook.factory_hash(self.cfg)), 64)
        altered = copy.deepcopy(self.cfg)
        altered["sdlc"]["design"]["required"] = False
        self.assertNotEqual(logbook.factory_hash(altered), logbook.factory_hash(self.cfg))

    def test_events_dedup_and_privacy(self):
        body = {"resourceLogs":[{"scopeLogs":[{"logRecords":[
            {"eventName":"codex.api_request","timeUnixNano":"123","body":{"stringValue":"SECRET"},
             "attributes":[{"key":"input_tokens","value":{"intValue":"14"}},
                           {"key":"session.id","value":{"stringValue":"private session"}},
                           {"key":"prompt","value":{"stringValue":"SECRET"}}]},
            {"eventName":"unknown-SECRET"}
        ]}]}]}
        for _ in range(2):
            logbook.evidence(self.db,self.cfg,"logs",body,self.run)
        data = logbook.packet(self.db,self.cfg)
        self.assertEqual(data["event_counts"],{"logs:codex.api_request":1})
        self.assertEqual(data["evidence"][0]["payload"]["input_tokens"],14)
        self.assertEqual(data["runs"][0]["evidence_count"],1)
        result=json.dumps(data)
        for secret in ["SECRET","private session","private task"]:
            self.assertNotIn(secret,result)

    def test_metric_temporality_and_unattributed(self):
        body={"resourceMetrics":[{"scopeMetrics":[{"metrics":[{
          "name":"claude_code.token.usage",
          "sum":{"aggregationTemporality":2,"dataPoints":[{"asInt":"40","timeUnixNano":"100"},
                                                        {"asInt":"90","timeUnixNano":"200"}]}
        }]}]}]}
        logbook.evidence(self.db,self.cfg,"metrics",body,None)
        data=logbook.packet(self.db,self.cfg)
        self.assertEqual(data["unattributed_count"],2)
        self.assertEqual([r["payload"]["asInt"] for r in data["evidence"]],[40,90])
        self.assertTrue(all(r["payload"]["temporality"]==2 for r in data["evidence"]))

    def test_http_otlp_and_errors(self):
        cfg=copy.deepcopy(self.cfg)
        # Ephemeral port is only used for the test. Keep configured factory unchanged.
        cfg["otel"]["port"]=0
        with logbook.receiver(cfg,self.path) as server:
            worker=threading.Thread(target=server.serve_forever,daemon=True)
            worker.start()
            url=f"http://127.0.0.1:{server.server_port}"
            try:
                body={"resourceSpans":[{"scopeSpans":[{"spans":[{"name":"claude_code.tool","startTimeUnixNano":"100","endTimeUnixNano":"200"}]}]}]}
                req=urllib.request.Request(url+"/v1/traces",data=gzip.compress(json.dumps(body).encode()),headers={"Content-Type":"application/json","Content-Encoding":"gzip"})
                with urllib.request.urlopen(req) as r:
                    self.assertEqual(r.status,200)
                    self.assertEqual(json.loads(r.read()),{})
                self.assertEqual(logbook.packet(self.db,cfg)["event_counts"],{"traces:claude_code.tool":1})
                req=urllib.request.Request(url+"/v1/logs",data=b"bad",headers={"Content-Type":"application/x-protobuf"})
                with self.assertRaises(urllib.error.HTTPError) as e:
                    urllib.request.urlopen(req)
                self.assertEqual(e.exception.code,415)
                req=urllib.request.Request(url+"/run/"+"a"*32+"/v1/logs",data=b'{"resourceLogs":[]}',headers={"Content-Type":"application/json"})
                with self.assertRaises(urllib.error.HTTPError) as e:
                    urllib.request.urlopen(req)
                self.assertEqual(e.exception.code,404)
            finally:
                server.shutdown()
                worker.join()

    def test_missing_stage(self):
        with self.assertRaises(ValueError):
            logbook.register(self.db,self.cfg,"implementation","human","x")
        self.assertEqual(logbook.packet(self.db,self.cfg)["runs"][0]["evidence_count"],0)


if __name__=="__main__":
    unittest.main()
