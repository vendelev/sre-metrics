"""Проверки синтетических пакетов без работающего стенда."""

import unittest
from datetime import datetime, timezone
from unittest.mock import Mock, patch
from uuid import UUID

from seed import telemetry


def attributes(item):
    return {entry["key"]: next(iter(entry["value"].values())) for entry in item["attributes"]}


def metric_batch(call):
    return call.kwargs["json"]["resourceMetrics"][0]["scopeMetrics"][0]["metrics"]


class TelemetryTest(unittest.TestCase):
    def setUp(self):
        self.request = Mock()
        self.request.return_value.json.return_value = {}

    def test_login_event_contract_without_trace(self):
        now = 1_800_000_000_123_456_789
        with patch.object(telemetry, "time_ns", return_value=now):
            self.assertIsNone(telemetry.login_scenario(self.request, "credentials", duration=30.0))

        self.assertEqual(self.request.call_count, 3)
        events = []
        for call in self.request.call_args_list:
            self.assertEqual(call.args, ("POST", "http://user-login-metrics:8080", "/metrics/b/user-login/events"))
            self.assertEqual(call.kwargs["expected"], (202,))
            self.assertEqual(call.kwargs["timeout"], 1)
            events.append(call.kwargs["json"])
        self.assertEqual(
            [(e["source"], e["type"], e.get("mode")) for e in events],
            [
                ("mis", "login_started", None),
                ("auth", "login_mode_determined", "credentials"),
                ("mis", "login_succeeded", None),
            ],
        )
        self.assertEqual(len({UUID(e["event_id"]) for e in events}), 3)
        self.assertEqual(len({UUID(e["correlation_id"]) for e in events}), 1)
        for event in events:
            self.assertRegex(event["occurred_at"], r"\.\d{3}Z$")
        start, mode, finish = [datetime.fromisoformat(e["occurred_at"].replace("Z", "+00:00")) for e in events]
        self.assertLess(start, mode)
        self.assertLess(mode, finish)
        self.assertEqual((finish - start).total_seconds(), 30)
        self.assertEqual(finish, datetime.fromtimestamp(1_800_000_000.123, timezone.utc))

    def test_no_retry_if_ingest_fails(self):
        self.request.side_effect = RuntimeError("HTTP 503")
        with self.assertRaisesRegex(RuntimeError, "503"):
            telemetry.login_scenario(self.request, "existing_session", trace=True)
        self.request.assert_called_once()

    def test_trace_topology_and_chronology(self):
        for mode in ("credentials", "existing_session"):
            for failed in (False, True):
                with self.subTest(mode=mode, failed=failed):
                    self.check_trace(mode, failed)

    def check_trace(self, mode, failed):
        self.request.reset_mock()
        trace_id = telemetry.login_scenario(self.request, mode, trace=True, failed=failed)
        self.assertRegex(trace_id, r"^[0-9a-f]{32}$")
        outcome = self.request.call_args_list[2].kwargs["json"]
        self.assertEqual(outcome["type"], "login_failed" if failed else "login_succeeded")
        self.assertEqual(outcome["source"], "mis")
        call = self.request.call_args
        self.assertEqual(call.args, ("POST", "http://metrics-otel-collector:4318", "/v1/traces"))
        services = {
            attributes(resource["resource"])["service.name"]: resource["scopeSpans"][0]["spans"]
            for resource in call.kwargs["json"]["resourceSpans"]
        }
        spans = {span["spanId"]: span for items in services.values() for span in items}
        self.assertEqual({s["traceId"] for s in spans.values()}, {trace_id})
        roots = [s for s in spans.values() if "parentSpanId" not in s]
        self.assertEqual(roots, services["demo-browser"])
        self.assertEqual(len(roots), 1)
        root = roots[0]

        def start(span):
            return int(span["startTimeUnixNano"])

        def end(span):
            return int(span["endTimeUnixNano"])

        for span in spans.values():
            self.assertLess(start(span), end(span))
            if parent_id := span.get("parentSpanId"):
                self.assertLessEqual(start(spans[parent_id]), start(span))
                self.assertLessEqual(end(span), end(spans[parent_id]))
        mis, auth = services["demo-mis"], services["demo-auth"]
        initial, callback, token = mis[:3]
        self.assertEqual((initial["name"], callback["name"], token["name"]), (
            "GET /protected", "GET /callback", "POST /token",
        ))
        authorize = next(s for s in auth if attributes(s).get("oauth.code.present"))
        self.assertEqual(authorize["name"], "GET /authorize")
        self.assertEqual(attributes(authorize)["redirect.path"], "/callback")
        self.assertEqual(attributes(authorize)["http.response.status_code"], "302")
        self.assertEqual(any(s["name"] == "POST /login" for s in auth), mode == "credentials")
        self.assertLess(end(initial), start(authorize))
        self.assertLess(end(authorize), start(callback))
        self.assertEqual([s for s in spans.values() if s["kind"] == 3], [token])
        self.assertEqual(token["parentSpanId"], callback["spanId"])
        token_servers = [s for s in auth if s["name"] == "POST /token"]
        browser_servers = [s for s in spans.values() if s["kind"] == 2 and s not in token_servers]
        self.assertTrue(all(s["parentSpanId"] == root["spanId"] for s in browser_servers))
        if failed:
            self.assertEqual(token_servers, [])
            self.assertEqual(len(mis), 3)
            self.assertEqual(attributes(token)["error.type"], "timeout")
            self.assertNotIn("http.response.status_code", attributes(token))
            self.assertEqual(token["status"]["code"], 2)
        else:
            self.assertEqual(len(token_servers), 1)
            self.assertEqual(token_servers[0]["parentSpanId"], token["spanId"])
            self.assertEqual(token_servers[0]["kind"], 2)
            self.assertLess(end(callback), start(mis[-1]))
            self.assertEqual(mis[-1]["name"], "GET /protected")
            self.assertEqual(attributes(mis[-1])["http.response.status_code"], "200")

    def test_file_phases_keep_same_cumulative_series(self):
        node = "seed-unit-file-inbox"
        with patch.object(telemetry, "_file_state", {}):
            for seq, phase in enumerate(("baseline", "incident", "recovered")):
                telemetry.file_metrics(self.request, node, phase=phase, sequence=seq)
            with self.assertRaises(ValueError):
                telemetry.file_metrics(self.request, node, phase="recovered", sequence=2)

        history = []
        for call in self.request.call_args_list:
            self.assertEqual(call.args[-1], "/v1/metrics")
            metrics = metric_batch(call)
            self.assertEqual([(m["name"], m["unit"]) for m in metrics], [
                ("file.inbox.files", "{file}"),
                ("file.inbox.size", "By"),
                ("file.inbox.oldest_file.age", "s"),
                ("file.inbox.volume.usage", "1"),
                ("file.inbox.events", "1"),
            ])
            gauges = [m["gauge"]["dataPoints"][0] for m in metrics[:-1]]
            for point in gauges:
                self.assertEqual(attributes(point), {"node": node, "environment": "seed"})
            counts = metrics[-1]["sum"]
            self.assertTrue(counts["isMonotonic"])
            self.assertEqual(counts["aggregationTemporality"], 2)
            history.append((gauges, counts["dataPoints"]))

        self.assertEqual(len(history), 3)
        for index, (gauges, points) in enumerate(history):
            incident = index == 1
            self.assertEqual(gauges[2]["asDouble"] > 120, incident)
            self.assertEqual(gauges[3]["asDouble"] >= 0.8, incident)
            self.assertEqual({attributes(p)["outcome"] for p in points}, {
                "accepted", "invalid_event", "retry", "io_error", "unlink_failed",
            })
            for point, previous in zip(points, history[max(0, index - 1)][1]):
                self.assertEqual(attributes(point), attributes(previous))
                self.assertEqual(point["startTimeUnixNano"], previous["startTimeUnixNano"])
                self.assertGreaterEqual(int(point["asInt"]), int(previous["asInt"]))

    def test_auth_signal_and_partial_success(self):
        node, trace_id, url = "seed-unit-auth", "1234" * 8, "http://grafana.test/explore"
        telemetry.auth_signal(self.request, node, trace_id, url, 1_800_000_010.5)
        metric, = metric_batch(self.request.call_args)
        self.assertEqual(metric["name"], "seed_auth_code_check_timeout_until_timestamp")
        self.assertEqual(metric["unit"], "s")
        point, = metric["gauge"]["dataPoints"]
        self.assertEqual(point["asDouble"], 1_800_000_010.5)
        self.assertEqual(attributes(point), {
            "node": node, "environment": "seed", "trace_id": trace_id, "trace_url": url,
        })
        self.request.return_value.json.return_value = {"partialSuccess": {"rejectedDataPoints": "1"}}
        with self.assertRaisesRegex(RuntimeError, "отклонил"):
            telemetry.auth_signal(self.request, node, trace_id, url, 1_800_000_010.5)
