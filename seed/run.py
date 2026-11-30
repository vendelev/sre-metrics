"""Наполняет запущенный стенд и подтверждает результаты одного учебного прогона."""

from collections import defaultdict
from datetime import datetime, timezone
import json
import os
import signal
import sys
from time import monotonic, sleep, time
from urllib.parse import unquote, urlencode
from uuid import UUID, uuid4

import requests
import yaml

from telemetry import auth_signal, file_metrics, login_scenario


PROMETHEUS = "http://prometheus:9090"
KEEP = "http://keep-backend:8080"
TEMPO = "http://tempo:3200"
NTFY = "http://ntfy:8080"
LOGIN = "http://user-login-metrics:8080"
AUTH_ALERT = "SeedAuthCodeCheckTimeout"
AUTH_TITLE = "МИС не может проверить код в Auth"
FILE_ALERTS = ("FileInboxLagHigh", "FileInboxVolumeUsageHigh")
ALERTS = (AUTH_ALERT, *FILE_ALERTS)
WORKFLOW_TITLES = {
    "metrics-prometheus-incident-created": "[SEED] Новая поломка метрик",
    "metrics-prometheus-incident-resolved": "[SEED] Метрики восстановлены",
}
MODES = ("existing_session", "credentials")
FILE_GAUGES = (
    "file_inbox_files", "file_inbox_size_bytes",
    "file_inbox_oldest_file_age_seconds", "file_inbox_volume_usage_ratio",
)
COMPLETED = "mis_login_scenarios_completed_total"
ERRORS = "mis_login_scenarios_technical_errors_total"
DURATIONS = "mis_login_scenario_duration_seconds_count"
SLIS = ("mis_login:sli_success:ratio1h", "mis_login:sli_timely_by_mode:ratio1h")
EDGE = 'traces_service_graph_request_total{client="demo-mis",server="demo-auth"}'
AUTH_LIFETIME = 20 * 60
MIN_ACK_WINDOW = 10 * 60


class SeedError(Exception):
    """SeedError содержит диагностику без секретов и тел HTTP-ответов."""


class TemporaryError(SeedError):
    """TemporaryError означает, что наблюдение можно повторить."""


def labels(**values):
    """labels строит селектор с экранированными значениями."""
    return "{" + ",".join(f"{key}={json.dumps(value, ensure_ascii=False)}" for key, value in values.items()) + "}"


def metric_union(metrics, selector):
    """metric_union не схлопывает одноимённые наборы labels у разных инструментов."""
    return " or on(__name__) ".join(metric + selector for metric in metrics)


def utc(epoch):
    """utc форматирует момент для отчёта о прогоне."""
    return datetime.fromtimestamp(epoch, timezone.utc).strftime("%Y-%m-%d %H:%M:%S UTC")


def trace_link(grafana, trace_id, ended):
    """trace_link открывает конкретный трейс в Grafana Explore."""
    pane = {"datasource": "tempo", "queries": [{
        "refId": "A", "datasource": {"type": "tempo", "uid": "tempo"},
        "queryType": "traceql", "query": trace_id,
    }], "range": {"from": str(int((ended - 120) * 1000)), "to": str(int((ended + 60) * 1000))}}
    return f"{grafana}/explore?" + urlencode({
        "schemaVersion": 1, "orgId": 1, "panes": json.dumps({"seed": pane}, separators=(",", ":")),
    })


class Seed:
    """Seed управляет отправкой и ожиданиями в одном процессе."""

    def __init__(self, session):
        self.session = session
        self.node = f"seed-{uuid4().hex}"
        self.file_selector = labels(node=self.node, environment="seed")
        self.file_phase = None
        self.file_sequence = 0
        self.next_file_send = 0
        self.started = time()
        self.keep_headers = {}
        self.keep_public = os.environ["KEEP_PUBLIC_URL"].rstrip("/")
        self.grafana = os.environ["GRAFANA_PUBLIC_URL"].rstrip("/")
        self.ntfy_public = os.environ["NTFY_PUBLIC_URL"].rstrip("/")
        self.reader_password = os.getenv("NTFY_READER_PASSWORD")
        self.notices = set()
        self.next_ntfy_poll = 0

    def request(self, method, base, path, *, expected=(200,), timeout=5, **kwargs):
        """request не выводит секреты и не повторяет запросы записи."""
        try:
            response = self.session.request(
                method, base + path, timeout=timeout, allow_redirects=False, **kwargs,
            )
        except requests.RequestException:
            raise TemporaryError(f"{method} {base}{path}: транспорт недоступен.") from None
        if response.status_code not in expected:
            message = f"{method} {base}{path}: HTTP {response.status_code}."
            if response.status_code >= 500 or response.status_code == 429:
                raise TemporaryError(message)
            raise SeedError(message)
        return response

    def prom(self, path, **params):
        """prom возвращает данные успешного ответа HTTP API Prometheus."""
        response = self.request("GET", PROMETHEUS, f"/api/v1/{path}", params=params).json()
        if response.get("status") != "success":
            raise SeedError(f"Prometheus не вернул результат {path}.")
        return response["data"]

    def query(self, expression):
        """query выполняет мгновенный запрос к основному Prometheus."""
        return self.prom("query", query=expression)["result"]

    def keep(self, path, **params):
        """keep читает данные Keep через сессию администратора."""
        return self.request("GET", KEEP, path, headers=self.keep_headers, params=params).json()

    def wait(self, description, check, seconds):
        """wait ждёт конкретный результат, одновременно поддерживая файловые ряды."""
        print(f"Ждём: {description}.", flush=True)
        deadline = monotonic() + seconds
        last_error = None
        while monotonic() < deadline:
            try:
                self.send_file_metrics()
                result = check()
                if result:
                    return result
                last_error = None
            except TemporaryError as error:
                last_error = error
            sleep(min(5, max(0, deadline - monotonic())))
        detail = f" Последний сбой: {last_error}" if last_error else ""
        raise SeedError(f"Не удалось подтвердить: {description} ({seconds} с).{detail}")

    def preflight(self):
        """preflight проверяет доступность стенда до публикации синтетики."""
        for name, base, path, expected in (
            ("приёмник user-login", LOGIN, "/metrics/b/user-login/events", (405,)),
            ("готовность Tempo", TEMPO, "/ready", (200,)),
            ("готовность Grafana", "http://grafana:3000", "/api/health", (200,)),
            ("готовность Keep", KEEP, "/healthcheck", (200,)),
            ("готовность ntfy", NTFY, "/v1/health", (200,)),
        ):
            self.wait(name, lambda: self.request("GET", base, path, expected=expected).status_code, 120)
        configured_rules = {rule["name"] for group in self.prom("rules", type="alert")["groups"]
                            for rule in group["rules"]}
        missing = set(ALERTS) - configured_rules
        if missing:
            raise SeedError(
                f"Основной Prometheus не загрузил правила: {', '.join(sorted(missing))}. "
                "Примените конфигурацию стенда через make up."
            )
        active = self.prom("alertmanagers")["activeAlertmanagers"]
        if not any(row["url"].startswith("http://alertmanager:9093/") for row in active):
            raise SeedError("Основной Prometheus не обнаружил штатный Alertmanager.")
        token = self.request("POST", KEEP, "/signin", json={
            "username": os.environ["KEEP_DEFAULT_USERNAME"],
            "password": os.environ["KEEP_DEFAULT_PASSWORD"],
        }).json()["accessToken"]
        if not token or "\r" in token or "\n" in token:
            raise SeedError("Keep не вернул пригодный токен для чтения.")
        self.keep_headers = {"Authorization": f"Bearer {token}"}
        self.workflow_ids = {}
        for row in self.keep("/workflows"):
            if row.get("provisioned"):
                definition = yaml.safe_load(row["workflow_raw"]) or {}
                workflow_id = definition.get("workflow", {}).get("id")
                if workflow_id in WORKFLOW_TITLES:
                    self.workflow_ids[workflow_id] = row["id"]
        if self.workflow_ids.keys() != WORKFLOW_TITLES.keys():
            raise SeedError("Keep не загрузил штатные workflow уведомлений.")
        self.read_notices()

    def login_identity(self):
        """login_identity находит ноду и окружение штатного user-login."""
        candidates = {(row["metric"]["node"], row["metric"]["environment"])
                      for row in self.query(f'{COMPLETED}{{node!="",environment!=""}}')}
        attrs = {}
        for pair in os.getenv("SEED_LOGIN_RESOURCE_ATTRIBUTES", "").split(","):
            key, sep, value = pair.partition("=")
            if sep:
                attrs[key.strip()] = unquote(value.strip())
        expected = attrs.get("host.name"), attrs.get("deployment.environment.name")
        if all(expected):
            return expected if expected in candidates else None
        if len(candidates) > 1:
            raise SeedError("Найдено несколько источников входа. Проверьте OTEL_RESOURCE_ATTRIBUTES в .env.")
        return next(iter(candidates), None)

    def login_counters(self):
        """login_counters читает ряды дашбордов без сброса накопленных значений."""
        expression = metric_union((COMPLETED, ERRORS, DURATIONS), self.login_selector)
        result = defaultdict(float)
        for row in self.query(expression):
            metric = row["metric"]
            key = metric["__name__"], metric.get("outcome", metric.get("mode"))
            result[key] += float(row["value"][1])
        return result

    def counters_grew(self, baseline, expected):
        """counters_grew отличает рост в этом прогоне от накопленной истории."""
        current = self.login_counters()
        return current if all(current[key] >= baseline[key] + count for key, count in expected.items()) else None

    def login_wave(self, count, *, failed=False, trace=False):
        """login_wave создаёт одинаковое число сценариев обоих вариантов."""
        trace_id = None
        for mode in MODES:
            for index in range(count):
                durations = (1, 2, 3, 4, 5) if mode == "existing_session" else (8, 12, 16, 22, 30)
                result = login_scenario(
                    self.request, mode, failed=failed, duration=None if failed else durations[index % len(durations)],
                    trace=trace and trace_id is None,
                )
                if result:
                    trace_id = result
        return trace_id

    def login_slis(self, *, technical=False):
        """login_slis ждёт пересчёта SLI после последнего подтверждённого сбора."""
        epoch = float(self.query(f"max(timestamp({COMPLETED}{self.login_selector}))")[0]["value"][1])
        sli = [name + self.login_selector for name in SLIS]
        slis_updated = "min(" + " or ".join(f"timestamp({expr})" for expr in sli) + ")"

        def ready():
            timestamp = self.query(slis_updated)
            if not timestamp or float(timestamp[0]["value"][1]) < epoch:
                return False
            rows = self.query(metric_union(SLIS, self.login_selector))
            values = {(row["metric"]["__name__"], row["metric"].get("mode")): float(row["value"][1])
                      for row in rows}
            if not all(0 <= values.get(key, -1) <= 1 for key in
                       [(SLIS[0], None), *((SLIS[1], mode) for mode in MODES)]):
                return False
            if technical:
                error_rows = self.query(f"sum by (mode) (increase({ERRORS}{self.login_selector}[5m])) > 0")
                return {row["metric"]["mode"] for row in error_rows} >= set(MODES)
            return True

        return ready

    def send_file_metrics(self):
        """send_file_metrics обновляет диагностику до сбора и выдержки штатных правил."""
        if self.file_phase is None or monotonic() < self.next_file_send:
            return
        file_metrics(self.request, self.node, phase=self.file_phase, sequence=self.file_sequence)
        self.file_sequence += 1
        self.next_file_send = monotonic() + 20

    def set_file_phase(self, phase):
        """set_file_phase отправляет новую фазу файлового входа немедленно."""
        self.file_phase = phase
        self.next_file_send = 0
        self.send_file_metrics()

    def file_data(self, *, normal):
        """file_data подтверждает состояние в тех же рядах, что читает Grafana."""
        rows = self.query(metric_union((*FILE_GAUGES, "file_inbox_events_total"), self.file_selector))
        values = {row["metric"]["__name__"]: float(row["value"][1]) for row in rows
                  if row["metric"]["__name__"] in FILE_GAUGES}
        has_accepted = any(row["metric"].get("outcome") == "accepted" for row in rows)
        if len(values) != len(FILE_GAUGES) or not has_accepted:
            return False
        age = values["file_inbox_oldest_file_age_seconds"]
        usage = values["file_inbox_volume_usage_ratio"]
        return (age <= 120 and usage < 0.8) if normal else (age > 120 and usage >= 0.8)

    def file_activity(self):
        """file_activity подтверждает графики принятых файлов и ошибок обработки."""
        series = "file_inbox_events_total" + self.file_selector
        rows = self.query(f"sum by (outcome) (increase({series}[5m])) > 0")
        outcomes = {row["metric"]["outcome"] for row in rows}
        return "accepted" in outcomes and bool(outcomes & {"invalid_event", "retry", "io_error", "unlink_failed"})

    def edge_counter_increased_at(self):
        """edge_counter_increased_at находит новую точку связи, учитывая сброс счётчика."""
        samples = max(1, int(time() - self.edge_started) + 120)
        for row in self.query(f"{EDGE}[{samples}s]"):
            previous = None
            for epoch, raw in row["values"]:
                current = float(raw)
                if epoch >= self.edge_started and current > 0 and current != previous:
                    return epoch
                previous = current
        return None

    def edge_updated_at(self):
        """edge_updated_at читает карту, не инициируя её обновление."""
        for row in self.keep("/topology"):
            if row["service"] == "demo-mis" and any(dep["serviceName"] == "demo-auth" for dep in row["dependencies"]):
                updated = datetime.fromisoformat(row["updated_at"])
                return (updated if updated.tzinfo else updated.replace(tzinfo=timezone.utc)).timestamp()
        return 0

    def tempo_trace(self, trace_id, *, timeout=False):
        """tempo_trace подтверждает сохранение трейса и клиентского спана таймаута."""
        response = self.request("GET", TEMPO, f"/api/traces/{trace_id}", expected=(200, 404))
        if response.status_code == 404:
            return False
        if not timeout:
            return True
        for batch in response.json()["batches"]:
            if not any(attr["key"] == "service.name" and attr["value"].get("stringValue") == "demo-mis"
                       for attr in batch["resource"]["attributes"]):
                continue
            for scope in batch["scopeSpans"]:
                for span in scope["spans"]:
                    if span["name"] == "POST /token" and any(
                        attr["key"] == "error.type" and attr["value"].get("stringValue") == "timeout"
                        for attr in span.get("attributes", [])
                    ):
                        return True
        return False

    def firing(self, names):
        """firing подтверждает выдержку правил основного Prometheus для этого прогона."""
        firing = {row["labels"]["alertname"] for row in self.prom("alerts")["alerts"]
                  if row["labels"].get("node") == self.node and row["state"] == "firing"}
        return set(names) <= firing

    def get_incident(self, name, *, resolved=False):
        """get_incident ищет только этот alertname, ноду прогона и окружение seed."""
        data = self.keep("/incidents", cel=f'alert.labels.node == "{self.node}"', limit=10, offset=0)
        expected = f"{name},{self.node},seed"
        matches = [row for row in data["items"] if row.get("rule_fingerprint") == expected]
        if len(matches) > 1:
            raise SeedError(f"Keep вернул несколько инцидентов для {name} в этом прогоне.")
        if not matches:
            return None
        details = self.keep(f"/incidents/{UUID(matches[0]['id'])}")
        if resolved:
            return details if details["status"] == "resolved" and not details.get("end_time") else None
        return details if details["status"] in ("firing", "acknowledged") else None

    def incident_link(self, incident):
        """incident_link ведёт к карточке с исходными алертами."""
        return f"{self.keep_public}/incidents/{UUID(incident['id'])}/alerts"

    def trace_in_incident(self, incident, trace_id, trace_url):
        """trace_in_incident проверяет ссылку в алерте, приложенном к карточке."""
        data = self.keep(f"/incidents/{UUID(incident['id'])}/alerts", limit=10, offset=0)
        return any(row.get("url") == trace_url and row.get("annotations", {}).get("trace_id") == trace_id
                   for row in data["items"])

    def published(self, incident, workflow_id, title):
        """published сверяет подтверждение ntfy с запуском workflow этого инцидента."""
        incident_id = str(UUID(incident["id"]))
        runs = self.keep(f"/incidents/{incident_id}/workflows", limit=25, offset=0)["items"]
        for row in runs:
            if row["workflow_id"] != workflow_id or row["status"] != "success":
                continue
            run = self.keep(f"/workflows/runs/{UUID(row['id'])}")
            if run["event_type"] != "incident" or run["event_id"] != incident_id or run["status"] != "success":
                continue
            for result in (run.get("results") or {}).get("notify-ntfy", []):
                body = result.get("body") or {}
                if (result.get("status") is True and result.get("status_code") == 200
                        and body.get("id") and body.get("topic") == "metrics-alerts"
                        and body.get("click") == self.incident_link(incident) and body.get("title") == title):
                    return body["id"]
        return None

    def read_notices(self):
        """read_notices читает кеш общего топика, не используя токен публикации."""
        if not self.reader_password or monotonic() < self.next_ntfy_poll:
            return
        self.next_ntfy_poll = monotonic() + 6
        response = self.request(
            "GET", NTFY, "/metrics-alerts/json",
            params={"poll": "1", "since": int(self.started)}, auth=("metrics-reader", self.reader_password),
        )
        for line in response.text.splitlines():
            if not line:
                continue
            row = json.loads(line)
            if row.get("event") == "message" and row.get("topic") == "metrics-alerts" and self.node in row["message"]:
                self.notices.add((row.get("id"), row.get("title"), row.get("click")))

    def verify_ntfy(self, incidents):
        """verify_ntfy проверяет приём публикаций и, при наличии доступа, чтение кеша."""
        for name, incident in incidents.items():
            workflow_keys = list(WORKFLOW_TITLES) if name in FILE_ALERTS else list(WORKFLOW_TITLES)[:1]
            for key in workflow_keys:
                title = WORKFLOW_TITLES[key]
                msg_id = self.wait(
                    f"ntfy / metrics-alerts принял: {title} ({name})",
                    lambda: self.published(incident, self.workflow_ids[key], title), 90,
                )
                if self.reader_password:
                    def cached():
                        self.read_notices()
                        return (msg_id, title, self.incident_link(incident)) in self.notices

                    self.wait(f"ntfy / metrics-alerts доступен подписчику: {title} ({name})", cached, 45)
        print("ntfy подтвердил приём трёх открытий и двух восстановлений через штатные workflow.", flush=True)
        if self.reader_password:
            print("Кеш ntfy: те же пять сообщений подтверждены с учётной записью подписчика.", flush=True)
        else:
            print("Кеш ntfy не читался: NTFY_READER_PASSWORD не задан.", flush=True)

    def scenario(self):
        """scenario запускает вход МИС и отдельный файловый сценарий."""
        print(f"Прогон {self.node}. Workflow Keep отправляют реальные уведомления в metrics-alerts.", flush=True)
        self.preflight()
        self.login_node, self.login_env = self.wait("исходные метрики штатного user-login", self.login_identity, 150)
        self.login_selector = labels(node=self.login_node, environment=self.login_env)
        before = self.login_counters()
        self.set_file_phase("baseline")
        self.edge_started = time()
        success_id = self.login_wave(1, trace=True)
        expected = {(DURATIONS, mode): 1 for mode in MODES}
        expected[(COMPLETED, "success")] = 2
        warm = self.wait(
            "первый сбор успешных входов обоих вариантов и штатного фона файлового входа",
            lambda: self.file_data(normal=True) and self.counters_grew(before, expected), 150,
        )
        self.set_file_phase("incident")
        self.login_wave(6, trace=True)
        expected = {(DURATIONS, mode): 6 for mode in MODES}
        expected[(COMPLETED, "success")] = 12
        normal = self.wait("рост успешных входов и гистограмм обоих вариантов", lambda: self.counters_grew(warm, expected), 150)
        self.wait("SLI успешного фона", self.login_slis(), 100)

        first_failures = 4
        problem_id = self.login_wave(first_failures, failed=True, trace=True)
        link = trace_link(self.grafana, problem_id, time())
        expected = {(ERRORS, mode): first_failures for mode in MODES}
        expected[(COMPLETED, "technical_error")] = first_failures * 2
        failing = self.wait("первая волна технических ошибок обоих вариантов", lambda: self.counters_grew(normal, expected), 150)

        second_failures = 8
        self.login_wave(second_failures, failed=True)
        expires_at = int(time()) + AUTH_LIFETIME
        auth_signal(self.request, self.node, problem_id, link, expires_at)
        expected = {(ERRORS, mode): second_failures for mode in MODES}
        expected[(COMPLETED, "technical_error")] = second_failures * 2
        self.wait("вторая волна технических ошибок обоих вариантов", lambda: self.counters_grew(failing, expected), 150)
        self.wait("SLI и скользящие 5 минут технических ошибок", self.login_slis(technical=True), 100)

        self.wait("Prometheus: файловые метрики превысили штатные пороги", lambda: self.file_data(normal=False), 90)
        self.wait("Prometheus: активность и ошибки файлового входа для Grafana", self.file_activity, 65)
        self.wait("основной Prometheus: firing для Auth", lambda: self.firing((AUTH_ALERT,)), 200)
        auth = self.wait("Keep: открытый инцидент Auth", lambda: self.get_incident(AUTH_ALERT), 105)
        self.wait("Keep: ссылка на проблемный трейс в инциденте Auth",
                  lambda: self.trace_in_incident(auth, problem_id, link), 90)
        if AUTH_TITLE not in (auth.get("user_generated_name") or auth.get("generated_name") or ""):
            raise SeedError("Keep не применил учебное название инцидента Auth.")
        if "demo-auth" not in (auth.get("services") or []):
            raise SeedError("Keep не привязал инцидент к сервису demo-auth.")

        incidents = {AUTH_ALERT: auth}
        for name in FILE_ALERTS:
            self.wait(f"основной Prometheus: firing для {name}", lambda: self.firing((name,)), 420)
            incidents[name] = self.wait(f"Keep: открытый инцидент {name}", lambda: self.get_incident(name), 105)
        self.set_file_phase("recovered")
        self.wait("Prometheus: файловые метрики вернулись ниже порогов", lambda: self.file_data(normal=True), 90)
        for name in FILE_ALERTS:
            self.wait(f"Keep: автоматическое восстановление {name}", lambda: self.get_incident(name, resolved=True), 170)
        self.verify_ntfy(incidents)

        self.wait(f"Tempo: успешный трейс {success_id}", lambda: self.tempo_trace(success_id), 60)
        self.wait(f"Tempo: трейс {problem_id} с таймаутом МИС",
                  lambda: self.tempo_trace(problem_id, timeout=True), 60)
        edge_observed = self.wait("Prometheus: рост счётчика связи demo-mis → demo-auth",
                                  self.edge_counter_increased_at, 75)
        self.wait("Keep: обновление ребра demo-mis → demo-auth после сбора",
                  lambda: self.edge_updated_at() >= edge_observed, 155)
        if time() > expires_at - MIN_ACK_WINDOW or not self.get_incident(AUTH_ALERT):
            raise SeedError("Не подтверждено: Auth остаётся открытым ещё минимум 10 минут для принятия.")
        self.report(incidents, link, expires_at)

    def report(self, incidents, problem_link, expires_at):
        """report печатает ссылки с точным диапазоном и нужными фильтрами."""
        end = time()
        start = self.started - 120
        print(f"\nДанные и инциденты подтверждены. Диапазон Grafana: {utc(start)} — {utc(end)}.")
        print(f"Фильтры входа: environment={self.login_env}, node={self.login_node}.")
        print(f"Фильтры файлового входа: environment=seed, node={self.node}.")
        for uid, title, node, env in (
            ("auth-login-attempts", "Вход МИС: исходы сценариев", self.login_node, self.login_env),
            ("enterprise-login-journeys", "Вход МИС: SLI и длительности", self.login_node, self.login_env),
            ("file-inbox", "Файловый вход: диагностика", self.node, "seed"),
        ):
            params = urlencode({"from": int(start * 1000), "to": int(end * 1000),
                                "var-environment": env, "var-node": node})
            print(f"  {title}: {self.grafana}/d/{uid}?{params}")
        print(f"Карта demo-mis → demo-auth: {self.keep_public}/topology")
        print(f"Фильтры учебных алертов Keep: environment=seed, node={self.node}.")
        for name, incident in incidents.items():
            title = AUTH_TITLE if name == AUTH_ALERT else name
            print(f"  {title}: {self.incident_link(incident)}")
        print(f"Проблемный трейс: {problem_link}")
        print(f"Сигнал Auth активен до {utc(expires_at)}; примите инцидент в Keep до этого времени.")
        print(f"Общий топик: {self.ntfy_public}/metrics-alerts. Push на Android не проверялся.", flush=True)


def interrupt(_signum, _frame):
    """interrupt позволяет штатно закончить файловый сценарий при остановке контейнера."""
    raise KeyboardInterrupt


def main():
    """main запускает прогон и оставляет историю всех уже принятых данных."""
    signal.signal(signal.SIGTERM, interrupt)
    try:
        with requests.Session() as session:
            session.trust_env = False
            seed = Seed(session)
            try:
                seed.scenario()
            finally:
                if seed.file_phase == "incident":
                    try:
                        seed.set_file_phase("recovered")
                    except SeedError:
                        print("Не удалось отправить нормальные значения файлового входа; синтетические ряды истекут.",
                              file=sys.stderr)
    except SeedError as error:
        print(f"Ошибка наполнения: {error}", file=sys.stderr)
        return 1
    except RuntimeError:
        print("Ошибка наполнения: Collector отклонил часть синтетической телеметрии.", file=sys.stderr)
        return 1
    except KeyboardInterrupt:
        print("Наполнение прервано; история сохранена.", file=sys.stderr)
        return 130
    except (KeyError, ValueError, TypeError, IndexError, yaml.YAMLError):
        print("Ошибка наполнения: отсутствует настройка или API вернул неожиданный формат.", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
