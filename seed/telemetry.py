"""Отправка синтетических событий, трейсов и метрик для make seed."""

from datetime import datetime, timedelta, timezone
from math import isfinite
from time import time_ns
from uuid import uuid4


USER_LOGIN = "http://user-login-metrics:8080"
COLLECTOR = "http://metrics-otel-collector:4318"
EVENTS_PATH = "/metrics/b/user-login/events"
MIS = "demo-mis"
AUTH = "demo-auth"
BROWSER = "demo-browser"
ENVIRONMENT = "seed"
SCOPE = {"name": "metrics.seed"}
EPOCH = datetime(1970, 1, 1, tzinfo=timezone.utc)
NS_PER_MS = 1_000_000

INTERNAL, SERVER, CLIENT = 1, 2, 3
ERROR = 2
CUMULATIVE = 2
DEFAULT_DURATION = {
    ("credentials", False): 8,
    ("credentials", True): 9,
    ("existing_session", False): 1.2,
    ("existing_session", True): 2.4,
}

# Имена, единицы и HELP совпадают со штатными инструментами файлового входа,
# чтобы при совместном scrape экспортёр не видел конфликтов описаний.
# Суффиксы _bytes/_seconds/_ratio/_total добавляет экспортёр Prometheus.
FILE_GAUGES = (
    ("file.inbox.files", "{file}", "Число обычных файлов .json в каталоге входа до обработки пачки"),
    ("file.inbox.size", "By", "Сумма логических размеров обычных файлов .json в каталоге входа"),
    ("file.inbox.oldest_file.age", "s", "Возраст самого старого обычного файла .json по mtime"),
    ("file.inbox.volume.usage", "1", "Доля занятых блоков всей файловой системы тома, а не только каталога входа"),
)
FILE_OUTCOMES = ("accepted", "invalid_event", "retry", "io_error", "unlink_failed")
FILE_PHASES = {
    "baseline": ((6, 8_192, 4.0, 0.18), (40, 0, 0, 0, 0)),
    "incident": ((240, 1_048_576, 185.0, 0.88), (8, 4, 25, 2, 1)),
    "recovered": ((2, 2_560, 1.0, 0.12), (65, 0, 0, 0, 0)),
}
_file_state = {}


def login_scenario(request, mode, *, failed=False, duration=None, trace=False):
    """login_scenario отправляет три факта; с trace=True возвращает hex ID трейса."""
    if mode not in ("credentials", "existing_session"):
        raise ValueError("Неизвестный вариант синтетического входа.")
    if duration is None:
        duration = DEFAULT_DURATION[mode, failed]
    # Последний факт датирован текущим временем; начало должно остаться
    # в пределах 15 минут до обработки, с запасом на приём и очередь.
    if not isfinite(duration) or not 0.02 <= duration <= 890:
        raise ValueError("Длительность синтетического входа должна быть от 0,02 до 890 с.")
    elapsed = round(duration * 1000)
    step = min(50, elapsed // 20)
    finished = time_ns() // NS_PER_MS
    started = finished - elapsed
    token_end = finished if failed else finished - 4 * step
    token_duration = min(1_500, elapsed // 2) if failed else 4 * step
    token_start = token_end - token_duration
    mode_at = token_start - 2 * step

    correlation_id = str(uuid4())
    for source, kind, occurred_at in (
        ("mis", "login_started", started),
        ("auth", "login_mode_determined", mode_at),
        ("mis", "login_failed" if failed else "login_succeeded", finished),
    ):
        timestamp = EPOCH + timedelta(milliseconds=occurred_at)
        event = {
            "correlation_id": correlation_id,
            "event_id": str(uuid4()),
            "occurred_at": timestamp.isoformat(timespec="milliseconds").replace("+00:00", "Z"),
            "source": source,
            "type": kind,
        }
        if kind == "login_mode_determined":
            event["mode"] = mode
        request(
            "POST", USER_LOGIN, EVENTS_PATH,
            expected=(202,), timeout=1, json=event,
        )

    if not trace:
        return None
    trace_id = uuid4().hex
    resources = _login_spans(
        trace_id, mode, failed, started, mode_at, finished, token_start, token_end, step,
    )
    _send_otlp(request, "traces", {"resourceSpans": resources}, "rejectedSpans")
    return trace_id


def file_metrics(request, node, *, phase, sequence):
    """file_metrics отправляет один срез; sequence строго растёт для каждой ноды."""
    if phase not in FILE_PHASES:
        raise ValueError("Неизвестная фаза синтетического файлового входа.")
    if not node or type(sequence) is not int or sequence < 0:
        raise ValueError("Требуются имя ноды и неотрицательный целый номер среза.")

    now = time_ns()
    previous, since, counts = _file_state.get(node, (-1, now - 10**9, (0,) * len(FILE_OUTCOMES)))
    if sequence <= previous:
        raise ValueError("Номер среза файлового входа должен расти.")
    gauge_values, increments = FILE_PHASES[phase]
    labels = {"node": node, "environment": ENVIRONMENT}
    metrics = [
        _gauge(name, unit, description, _point(now, value, labels))
        for (name, unit, description), value in zip(FILE_GAUGES, gauge_values)
    ]
    # Смена фазы не меняет labels и не сбрасывает cumulative counter.
    counts = tuple(total + increment for total, increment in zip(counts, increments))
    metrics.append({
        "name": "file.inbox.events",
        "unit": "1",
        "description": "Исходы обработки публикаций и сбои операций файлового входа",
        "sum": {
            "isMonotonic": True,
            "aggregationTemporality": CUMULATIVE,
            "dataPoints": [
                _point(now, total, {**labels, "outcome": outcome}, since=since)
                for outcome, total in zip(FILE_OUTCOMES, counts)
            ],
        },
    })
    _send_metrics(request, "seed-file-inbox", node, metrics)
    _file_state[node] = sequence, since, counts


def auth_signal(request, node, trace_id, trace_url, expires_at):
    """auth_signal публикует срок действия сигнала в Unix-секундах и ссылку на трейс."""
    if not isfinite(expires_at):
        raise ValueError("Срок действия сигнала Auth должен быть конечным числом.")
    labels = {"node": node, "environment": ENVIRONMENT, "trace_id": trace_id, "trace_url": trace_url}
    signal = _gauge(
        "seed_auth_code_check_timeout_until_timestamp", "s",
        "Момент окончания учебного сигнала о таймауте Auth",
        _point(time_ns(), float(expires_at), labels),
    )
    _send_metrics(request, "seed-auth-signal", node, [signal])


def _login_spans(trace_id, mode, failed, started, mode_at, finished, token_start, token_end, step):
    spans = {BROWSER: [], MIS: [], AUTH: []}

    def add(service, name, kind, start, end, *, parent=None, attrs=None, error=None):
        span = {
            "traceId": trace_id,
            "spanId": uuid4().hex[:16],
            "name": name,
            "kind": kind,
            "startTimeUnixNano": str(start * NS_PER_MS),
            "endTimeUnixNano": str(end * NS_PER_MS),
            "attributes": _attributes(attrs or {}),
        }
        if parent:
            span["parentSpanId"] = parent
        if error:
            span["status"] = {"code": ERROR, "message": error}
        spans[service].append(span)
        return span["spanId"]

    def http(service, method, path, start, end, *, parent, status=None, kind=SERVER, attrs=None, error=None):
        attributes = {"http.request.method": method, "url.path": path, **(attrs or {})}
        if kind == SERVER:
            attributes["http.route"] = path
        if status is not None:
            attributes["http.response.status_code"] = status
        return add(service, f"{method} {path}", kind, start, end, parent=parent, attrs=attributes, error=error)

    outcome = "technical_error" if failed else "success"
    timeout_message = "Истёк срок ожидания проверки кода в Auth" if failed else None
    # Браузерные запросы — дочерние спаны INTERNAL, а не друг друга.
    # Единственная пара CLIENT → SERVER между МИС и Auth — POST /token.
    root = add(
        BROWSER, "Вход в МИС", INTERNAL, started - step, finished,
        attrs={"login.mode": mode, "login.outcome": outcome}, error=timeout_message,
    )
    http(
        MIS, "GET", "/protected", started - step, started, parent=root, status=302,
        attrs={"mis.session.present": False, "redirect.path": "/authorize"},
    )
    authorize_start = started + step
    if mode == "credentials":
        http(AUTH, "GET", "/authorize", authorize_start, authorize_start + step, parent=root, status=200)
        http(
            AUTH, "POST", "/login", mode_at - 3 * step, mode_at - 2 * step, parent=root, status=302,
            attrs={"redirect.path": "/authorize"},
        )
        authorize_start = mode_at - step
    http(
        AUTH, "GET", "/authorize", authorize_start, mode_at, parent=root, status=302,
        attrs={"redirect.path": "/callback", "oauth.code.present": True, "login.mode": mode},
    )
    callback_attrs = {"oauth.code.present": True}
    if not failed:
        callback_attrs["redirect.path"] = "/protected"
    callback = http(
        MIS, "GET", "/callback", token_start - step, finished if failed else token_end + step,
        parent=root, status=504 if failed else 302, attrs=callback_attrs, error=timeout_message,
    )
    token_client = http(
        MIS, "POST", "/token", token_start, token_end, parent=callback, kind=CLIENT,
        status=None if failed else 200, attrs={"error.type": "timeout"} if failed else None,
        error=timeout_message,
    )
    if not failed:
        http(AUTH, "POST", "/token", token_start + step, token_end - step, parent=token_client, status=200)
        http(
            MIS, "GET", "/protected", finished - 2 * step, finished, parent=root, status=200,
            attrs={"mis.session.present": True},
        )
    return [
        {"resource": _resource(service), "scopeSpans": [{"scope": SCOPE, "spans": items}]}
        for service, items in spans.items()
    ]


def _attributes(values):
    result = []
    for key, value in values.items():
        if isinstance(value, bool):
            encoded = {"boolValue": value}
        elif isinstance(value, int):
            encoded = {"intValue": str(value)}
        else:
            encoded = {"stringValue": value}
        result.append({"key": key, "value": encoded})
    return result


def _resource(service, node=None):
    attrs = {"service.name": service, "deployment.environment.name": ENVIRONMENT}
    if node is not None:
        attrs.update({"host.name": node, "service.instance.id": node})
    return {"attributes": _attributes(attrs)}


def _point(now, value, labels, *, since=None):
    point = {"timeUnixNano": str(now), "attributes": _attributes(labels)}
    if isinstance(value, int):
        point["asInt"] = str(value)
    else:
        point["asDouble"] = value
    if since is not None:
        point["startTimeUnixNano"] = str(since)
    return point


def _gauge(name, unit, description, point):
    return {"name": name, "unit": unit, "description": description, "gauge": {"dataPoints": [point]}}


def _send_metrics(request, service, node, metrics):
    payload = {"resourceMetrics": [{
        "resource": _resource(service, node),
        "scopeMetrics": [{"scope": SCOPE, "metrics": metrics}],
    }]}
    _send_otlp(request, "metrics", payload, "rejectedDataPoints")


def _send_otlp(request, signal, payload, rejected_field):
    response = request("POST", COLLECTOR, f"/v1/{signal}", json=payload)
    partial = response.json().get("partialSuccess", {})
    if int(partial.get(rejected_field, 0)):
        raise RuntimeError("Collector отклонил часть синтетической телеметрии.")
