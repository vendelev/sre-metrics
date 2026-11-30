"""Проверки подтверждений учебного прогона без обращения к стенду."""

import os
import unittest
from unittest.mock import Mock, patch

import run


class SeedConfirmationTest(unittest.TestCase):
    def setUp(self):
        self.responses = {}
        session = Mock(spec=["request"])
        session.request.side_effect = self.respond
        with patch.dict(os.environ, {
            "KEEP_PUBLIC_URL": "https://keep.test",
            "GRAFANA_PUBLIC_URL": "https://grafana.test",
            "NTFY_PUBLIC_URL": "https://ntfy.test",
        }):
            self.seed = run.Seed(session)
        self.incident_id = "00000000-0000-4000-8000-000000000001"
        self.other_id = "00000000-0000-4000-8000-000000000002"
        self.incident = {"id": self.incident_id}
        self.incident_path = f"/incidents/{self.incident_id}"

    def respond(self, method, url, **_kwargs):
        self.assertEqual(method, "GET")
        body = self.responses[url]
        response = Mock(status_code=200)
        response.json.return_value = body
        return response

    def test_counters_grew_requires_new_growth_in_each_series(self):
        completed = (run.COMPLETED, "success")
        duration = (run.DURATIONS, "credentials")
        baseline = {completed: 100, duration: 50}
        expected = {completed: 2, duration: 1}
        partial = {completed: 102, duration: 50}
        enough = {completed: 102, duration: 51}
        with patch.object(self.seed, "login_counters", side_effect=[baseline.copy(), partial, enough]):
            self.assertIsNone(self.seed.counters_grew(baseline, expected))
            self.assertIsNone(self.seed.counters_grew(baseline, expected))
            self.assertEqual(self.seed.counters_grew(baseline, expected), enough)

    def test_edge_requires_a_new_counter_observation_even_after_reset(self):
        self.seed.edge_started = 120
        rows = [{"values": [[100, "20"], [110, "21"], [130, "21"]]}]
        with patch.object(self.seed, "query", return_value=rows):
            self.assertIsNone(self.seed.edge_counter_increased_at())
            rows[0]["values"].extend([[140, "0"], [150, "1"]])
            self.assertEqual(self.seed.edge_counter_increased_at(), 150)

    def test_get_incident_requires_exact_fingerprint(self):
        alert = run.AUTH_ALERT
        node = self.seed.node
        items = [
            {"id": self.other_id, "rule_fingerprint": f"FileInboxLagHigh,{node},seed"},
            {"id": self.other_id, "rule_fingerprint": f"{alert},seed-previous,seed"},
            {"id": self.other_id, "rule_fingerprint": f"{alert},{node},production"},
        ]
        self.responses[run.KEEP + "/incidents"] = {"items": items}
        self.responses[f"{run.KEEP}/incidents/{self.other_id}"] = {"id": self.other_id, "status": "firing"}
        details = {**self.incident, "status": "firing"}
        self.responses[run.KEEP + self.incident_path] = details

        self.assertIsNone(self.seed.get_incident(alert))
        items.append({**self.incident, "rule_fingerprint": f"{alert},{node},seed"})
        self.assertEqual(self.seed.get_incident(alert), details)

    def test_get_incident_requires_automatic_resolution(self):
        alert = "FileInboxLagHigh"
        self.responses[run.KEEP + "/incidents"] = {"items": [
            {**self.incident, "rule_fingerprint": f"{alert},{self.seed.node},seed"},
        ]}
        details = {**self.incident, "status": "resolved", "end_time": "2026-01-01T12:00:00Z"}
        self.responses[run.KEEP + self.incident_path] = details

        self.assertIsNone(self.seed.get_incident(alert, resolved=True))
        details["end_time"] = None
        self.assertEqual(self.seed.get_incident(alert, resolved=True), details)

    def test_published_requires_exact_incident_and_ntfy_confirmation(self):
        workflow_id = "00000000-0000-4000-8000-000000000003"
        run_id = "00000000-0000-4000-8000-000000000004"
        title = "[SEED] Новая поломка метрик"
        link = f"https://keep.test{self.incident_path}/alerts"
        self.responses[f"{run.KEEP}{self.incident_path}/workflows"] = {"items": [
            {"id": run_id, "workflow_id": workflow_id, "status": "success"},
        ]}
        run_url = f"{run.KEEP}/workflows/runs/{run_id}"
        event = {"event_type": "incident", "event_id": self.incident_id, "status": "success"}
        body = {"id": "ntfy-message-id", "topic": "metrics-alerts", "click": link, "title": title}
        for overrides, body_overrides in (
            ({"event_id": self.other_id}, {}),
            ({"event_type": "alert"}, {}),
            ({}, {"click": f"https://keep.test/incidents/{self.other_id}/alerts"}),
            ({}, {"click": link + "?tab=other"}),
            ({}, {"title": "Новая поломка метрик"}),
            ({}, {"title": "[SEED] Метрики восстановлены"}),
            ({}, {"topic": "other-topic"}),
            ({}, {"id": ""}),
            ({}, {}),
        ):
            with self.subTest(event=overrides, body=body_overrides):
                self.responses[run_url] = {
                    **event, **overrides,
                    "results": {"notify-ntfy": [
                        {"status": True, "status_code": 200, "body": {**body, **body_overrides}},
                    ]},
                }
                expected = None if overrides or body_overrides else body["id"]
                self.assertEqual(self.seed.published(self.incident, workflow_id, title), expected)

    def test_trace_in_incident_requires_url_and_trace_id_in_same_alert(self):
        trace_id = "1234" * 8
        link = "https://grafana.test/explore?panes=timeout"
        items = [
            {"annotations": {"trace_id": trace_id, "trace_url": link}},
            {"url": link, "annotations": {"trace_id": "abcd" * 8}},
        ]
        self.responses[f"{run.KEEP}{self.incident_path}/alerts"] = {"items": items}

        self.assertFalse(self.seed.trace_in_incident(self.incident, trace_id, link))
        items.append({"url": link, "annotations": {"trace_id": trace_id}})
        self.assertTrue(self.seed.trace_in_incident(self.incident, trace_id, link))
