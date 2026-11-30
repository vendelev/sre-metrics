"""Проверяет, что Keep сам обновляет карту из синтетических трейсов."""

import os
import sys
from time import monotonic, sleep, time_ns
from uuid import uuid4

import requests


CLIENT = "metrics-smoke-client"
SERVER = "metrics-smoke-server"
COLLECTOR = "http://metrics-otel-collector:4318/v1/traces"
TEMPO = "http://tempo:3200"
PROMETHEUS = "http://prometheus:9090"
KEEP = "http://keep-backend:8080"
QUERY = f'traces_service_graph_request_total{{client="{CLIENT}",server="{SERVER}"}}'


def send_trace(session):
    """send_trace отправляет клиентский спан и его дочерний серверный спан одним пакетом."""
    trace_id, client_id, server_id = uuid4().hex, uuid4().hex[:16], uuid4().hex[:16]
    started = time_ns() - 200_000_000

    def resource_spans(service, span_id, kind, start, end, parent=None):
        span = {
            "traceId": trace_id,
            "spanId": span_id,
            "name": "Проверка топологии",
            "kind": kind,
            "startTimeUnixNano": str(started + start),
            "endTimeUnixNano": str(started + end),
        }
        if parent:
            span["parentSpanId"] = parent
        return {
            "resource": {"attributes": [{"key": "service.name", "value": {"stringValue": service}}]},
            "scopeSpans": [{"spans": [span]}],
        }

    response = session.post(
        COLLECTOR,
        json={"resourceSpans": [
            resource_spans(CLIENT, client_id, 3, 0, 100_000_000),
            resource_spans(SERVER, server_id, 2, 20_000_000, 80_000_000, client_id),
        ]},
        timeout=5, allow_redirects=False,
    )
    if response.status_code != 200:
        raise RuntimeError(f"Collector вернул HTTP {response.status_code}.")
    partial = response.json().get("partialSuccess", {})
    if int(partial.get("rejectedSpans", 0)):
        raise RuntimeError("Collector отклонил часть спанов.")
    return trace_id


def counter(session):
    """counter читает значение счётчика выбранной тестовой связи в Prometheus."""
    response = session.get(f"{PROMETHEUS}/api/v1/query", params={"query": QUERY}, timeout=5)
    response.raise_for_status()
    return sum(float(row["value"][1]) for row in response.json()["data"]["result"])


def edge_updated_at(session, api_key):
    """edge_updated_at читает время обновления тестового ребра, не обновляя карту."""
    response = session.get(
        f"{KEEP}/topology", headers={"X-API-KEY": api_key}, timeout=5, allow_redirects=False,
    )
    response.raise_for_status()
    return next((
        row["updated_at"] for row in response.json()
        if row["service"] == CLIENT and any(edge["serviceName"] == SERVER for edge in row["dependencies"])
    ), None)


def check(session):
    """check ждёт появления трейса, роста счётчика и ребра в Keep."""
    api_key = os.environ.get("KEEP_TOPOLOGY_API_KEY")
    if not api_key:
        raise RuntimeError("В работающем Keep отсутствует ключ топологии. Примените настройки через make up.")
    baseline = counter(session)
    previous_update = edge_updated_at(session, api_key)
    trace_id = send_trace(session)
    print(f"Отправлен тестовый трейс {trace_id}. Ждём Tempo, Prometheus и обновление Keep.", flush=True)
    deadline = monotonic() + 145
    next_trace_at = monotonic() + 5
    trace_visible = counter_grew = False
    while monotonic() < deadline:
        if monotonic() >= next_trace_at:
            send_trace(session)
            next_trace_at = monotonic() + 5
        if not trace_visible:
            response = session.get(f"{TEMPO}/api/traces/{trace_id}", timeout=5)
            if response.status_code != 404:
                response.raise_for_status()
                trace_visible = response.ok
        if not counter_grew:
            counter_grew = counter(session) > baseline
        if trace_visible and counter_grew:
            current_update = edge_updated_at(session, api_key)
            if current_update and current_update != previous_update:
                print(f"OK: Tempo сохранил трейс, счётчик Prometheus вырос, Keep обновил {CLIENT} → {SERVER}.")
                return
        sleep(2)
    raise RuntimeError(
        f"За время ожидания проверка не завершилась: трейс в Tempo — {'да' if trace_visible else 'нет'}, "
        f"рост счётчика — {'да' if counter_grew else 'нет'}, ребро в Keep не подтверждено."
    )


if __name__ == "__main__":
    try:
        with requests.Session() as session:
            session.trust_env = False
            check(session)
    except RuntimeError as error:
        print(f"Ошибка проверки топологии: {error}", file=sys.stderr)
        sys.exit(1)
    except (requests.RequestException, ValueError, KeyError, TypeError):
        print("Ошибка проверки топологии: API недоступен или вернул неожиданный ответ.", file=sys.stderr)
        sys.exit(1)
