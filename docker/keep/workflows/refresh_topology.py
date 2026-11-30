"""Обновляет карту через Keep и обходит деление на ноль в GrafanaProvider 0.55.0."""

from math import isfinite
import os
import re
from time import time

import requests

from keep.api.core.dependencies import SINGLE_TENANT_UUID
from keep.api.models.db.topology import TopologyServiceInDto
from keep.api.tasks.process_topology_task import process_topology


KEEP = "http://keep-backend:8080/topology"
PROMETHEUS = "http://prometheus:9090/api/v1/query"
REQUEST_RATE = "traces_service_graph_request_total"
LATENCY_RATE = "traces_service_graph_request_server_seconds_sum"


def rates(session, metric, instant):
    """rates читает тот же срез service graph, что и встроенный провайдер."""
    response = session.get(
        PROMETHEUS,
        params={"query": f"sum by (client, server) (rate({metric}[3600s]))", "time": instant},
        timeout=(3, 5),
        allow_redirects=False,
    )
    response.raise_for_status()
    payload = response.json()
    if payload["status"] != "success" or payload.get("warnings") or payload["data"]["resultType"] != "vector":
        raise RuntimeError("Prometheus не вернул полный срез топологии.")
    return {
        (labels["client"], labels["server"]): float(row["value"][1])
        for row in payload["data"]["result"]
        if (labels := row["metric"]).get("client") and labels.get("server")
    }


def snapshot_is_owned(rows, provider_id):
    """snapshot_is_owned исключает ручные узлы и рёбра между разными владельцами."""
    owned = {row["id"] for row in rows if row["source_provider_id"] == provider_id}
    return all(
        (row["id"] not in owned or not row["is_manual"])
        and all((row["id"] in owned) == (dep["serviceId"] in owned) for dep in row["dependencies"])
        for row in rows
    )


def refresh(provider_id):
    """refresh оставляет старую карту, если нет положительных рёбер для замены."""
    if re.fullmatch(r"[0-9a-f]{32}", provider_id) is None:
        raise ValueError("Не задан идентификатор провайдера топологии Keep.")

    with requests.Session() as session:
        session.trust_env = False
        instant = time()
        requests_rate = rates(session, REQUEST_RATE, instant)
        positive = {edge: rate for edge, rate in requests_rate.items() if isfinite(rate) and rate > 0}
        if not positive:
            # process_topology не удаляет предыдущий снимок при пустом результате.
            return "Нет активных рёбер; сохранён предыдущий снимок."

        # Не посылаем административный ключ Keep в Prometheus.
        headers = {"X-API-KEY": os.environ["KEEP_TOPOLOGY_API_KEY"]}
        # И штатный pull, и обход заменяют снимок провайдера целиком.
        current = session.get(KEEP, headers=headers, timeout=(3, 5), allow_redirects=False)
        current.raise_for_status()
        if not snapshot_is_owned(current.json(), provider_id):
            raise RuntimeError("Обновление отменено: карта провайдера пересекается с ручной или сторонней.")

        zero = {edge for edge, rate in requests_rate.items() if rate == 0}
        latency_rate = rates(session, LATENCY_RATE, instant) if zero else {}
        if not zero.intersection(latency_rate):
            session.post(
                f"{KEEP}/pull", params={"provider_ids": provider_id}, headers=headers,
                timeout=(3, 20), allow_redirects=False,
            ).raise_for_status()
            return "Выполнен штатный запрос обновления топологии."

    # Публичный API не умеет заменить снимок одного провайдера.
    services = {
        name: TopologyServiceInDto(source_provider_id=provider_id, service=name, display_name=name)
        for name in sorted({name for edge in positive for name in edge})
    }
    for (client, server), rate in positive.items():
        latency = latency_rate.get((client, server))
        protocol = (
            f"{round(rate, 2)}r/sec || {round(latency / rate * 1000, 2)}ms/r"
            if latency is not None and isfinite(latency) else "unknown"
        )
        services[client].dependencies[server] = protocol
    process_topology(SINGLE_TENANT_UUID, list(services.values()), provider_id, "grafana")
    return "Топология обновлена по положительным рёбрам из Prometheus."
