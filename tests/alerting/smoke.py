"""Проверяет синтетическую метрику от scrape Prometheus до кеша ntfy.

Запускается из Compose, сохраняет историю тестовых инцидентов и публикует в общий
топик. Получение уведомления клиентом Android проверяется отдельно.
"""

from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
import sys
from threading import Thread
import time
from urllib.parse import urlsplit
from uuid import UUID, uuid4

import requests


KEEP = "http://keep-backend:8080"
NTFY = "http://ntfy:8080"
PROMETHEUS = "http://prometheus:9090"
PROMETHEUS_SMOKE = "http://prometheus-smoke:9090"
TOPIC_PATH = "/metrics-alerts"
FIRING_TITLE = "Новая поломка метрик"
RESOLVED_TITLE = "Метрики восстановлены"
PHASE_TIMEOUT = 120
REQUEST_TIMEOUT = 5
# После доставки реального group update наблюдаем ещё один group_interval с запасом.
QUIET_PERIOD = 35
# Лимит запросов ntfy пополняется раз в 5 секунд; читаем кеш не чаще этого темпа.
NTFY_POLL_INTERVAL = 6


class SmokeError(Exception):
    """SmokeError содержит только безопасную диагностику, без данных ответа."""


class TemporaryError(SmokeError):
    """TemporaryError разрешает повтор чтения при временном отказе транспорта."""


def require(condition, message):
    """require не зависит от отключаемых Python assert."""
    if not condition:
        raise SmokeError(message)


class MetricsSource:
    """MetricsSource отдаёт одну управляемую метрику для двух независимых рядов."""

    def __init__(self, node):
        self.active = frozenset()

        class Handler(BaseHTTPRequestHandler):
            def do_GET(handler):
                if handler.path != "/metrics":
                    handler.send_error(404)
                    return
                active = self.active
                content = (
                    "# TYPE metrics_alerting_smoke gauge\n"
                    + "".join(
                        f'metrics_alerting_smoke{{node="{node}",environment="development",component="{component}"}}'
                        f" {int(component in active)}\n"
                        for component in ("primary", "secondary")
                    )
                ).encode("ascii")
                handler.send_response(200)
                handler.send_header("Content-Type", "text/plain; version=0.0.4")
                handler.send_header("Content-Length", str(len(content)))
                handler.end_headers()
                handler.wfile.write(content)

            def log_message(self, format, *args):
                pass

        self.server = ThreadingHTTPServer(("0.0.0.0", 8000), Handler)
        self.worker = Thread(target=self.server.serve_forever, daemon=True)

    def __enter__(self):
        self.worker.start()
        return self

    def __exit__(self, *args):
        self.server.shutdown()
        self.worker.join()
        self.server.server_close()

    def set_active(self, *components):
        """set_active меняет публикуемые значения на следующем scrape."""
        self.active = frozenset(components)


class Smoke:
    """Smoke изолирует запросы, дедлайны и синтетические данные одного запуска."""

    def __init__(self):
        required = (
            "KEEP_DEFAULT_USERNAME", "KEEP_DEFAULT_PASSWORD", "KEEP_PUBLIC_URL",
            "NTFY_READER_PASSWORD", "NTFY_PUBLISHER_TOKEN",
        )
        require(all(os.environ.get(key) for key in required), "Не заданы обязательные переменные окружения.")
        self.username = os.environ["KEEP_DEFAULT_USERNAME"]
        self.password = os.environ["KEEP_DEFAULT_PASSWORD"]
        self.keep_public_url = urlsplit(os.environ["KEEP_PUBLIC_URL"])
        self.node = f"smoke-{uuid4()}"
        self.fingerprint = f"AlertingSmoke,{self.node},development"
        self.notices = {}
        self.next_ntfy_poll = 0
        self.deadline = None
        self.stage = "Подготовка"
        self.keep = requests.Session()
        self.reader = requests.Session()
        self.publisher = requests.Session()
        self.public = requests.Session()
        for session in (self.keep, self.reader, self.publisher, self.public):
            # Исключаем прокси и неявную авторизацию из .netrc.
            session.trust_env = False
        self.reader.auth = ("metrics-reader", os.environ["NTFY_READER_PASSWORD"])
        self.publisher.headers["Authorization"] = "Bearer " + os.environ["NTFY_PUBLISHER_TOKEN"]

    def phase(self, name):
        """phase начинает независимый этап с общим бюджетом не более 120 секунд."""
        self.stage = name
        self.deadline = time.monotonic() + PHASE_TIMEOUT
        print(f"{name}.", flush=True)

    def request(self, session, method, base, path, expected=(200,), **kwargs):
        """request ограничивает HTTP и не включает секреты в исключения."""
        remaining = self.deadline - time.monotonic()
        require(remaining > 0, f"{self.stage}: истекло время ожидания.")
        try:
            response = session.request(
                method,
                base + path,
                timeout=min(REQUEST_TIMEOUT, remaining),
                allow_redirects=False,
                **kwargs,
            )
        except requests.RequestException:
            raise TemporaryError(f"{self.stage}: {method} {path}, транспорт недоступен.") from None
        if response.status_code not in expected:
            message = f"{self.stage}: {method} {path}, HTTP {response.status_code}."
            if response.status_code >= 500 or response.status_code == 429:
                raise TemporaryError(message)
            raise SmokeError(message)
        return response

    def get_json(self, session, base, path, **kwargs):
        """get_json разбирает ответ без вывода его содержимого."""
        response = self.request(session, "GET", base, path, **kwargs)
        return self.decode_json(response, path)

    def decode_json(self, response, path):
        """decode_json не раскрывает тело некорректного JSON."""
        try:
            return response.json()
        except ValueError:
            raise SmokeError(f"{self.stage}: {path}, некорректный JSON.") from None

    def eventually(self, check):
        """eventually опрашивает асинхронный результат в пределах бюджета этапа."""
        last_error = None
        while time.monotonic() < self.deadline:
            try:
                result = check()
                if result:
                    require(time.monotonic() < self.deadline, f"{self.stage}: истекло время ожидания.")
                    return result
                last_error = None
            except TemporaryError as error:
                last_error = error
            remaining = self.deadline - time.monotonic()
            if remaining > 0:
                time.sleep(min(1, remaining))
        if last_error:
            raise SmokeError(str(last_error)) from None
        raise SmokeError(f"{self.stage}: истекло время ожидания.")

    def signin(self):
        """signin получает bearer ровно через контракт DB-аутентификации Keep."""
        response = self.request(
            self.keep, "POST", KEEP, "/signin",
            json={"username": self.username, "password": self.password},
        )
        data = self.decode_json(response, "/signin")
        token = data.get("accessToken") if isinstance(data, dict) else None
        require(
            isinstance(token, str) and token and "\r" not in token and "\n" not in token,
            "Вход: Keep не вернул корректный токен.",
        )
        require(data.get("email") == self.username, "Вход: неожиданный пользователь Keep.")
        self.keep.headers["Authorization"] = f"Bearer {token}"
        return True

    def prometheus_ready(self, base):
        """prometheus_ready проверяет discovery AM у заданного экземпляра."""
        data = self.get_json(self.public, base, "/api/v1/alertmanagers")
        require(isinstance(data, dict) and data.get("status") == "success", "Prometheus: неверный формат ответа.")
        payload = data.get("data")
        require(isinstance(payload, dict), "Prometheus: отсутствует результат discovery.")
        active = payload.get("activeAlertmanagers")
        require(isinstance(active, list), "Prometheus: отсутствует список активных Alertmanager.")
        for endpoint in active:
            require(isinstance(endpoint, dict), "Prometheus: неверный формат endpoint.")
            try:
                address = urlsplit(endpoint.get("url", ""))
                if address.hostname == "alertmanager" and address.port == 9093:
                    return True
            except ValueError:
                raise SmokeError("Prometheus: неверный адрес активного Alertmanager.") from None
        return False

    def alert_state(self, component):
        """alert_state читает наблюдаемый статус конкретного ряда тестового правила."""
        data = self.get_json(self.public, PROMETHEUS_SMOKE, "/api/v1/alerts")
        require(isinstance(data, dict) and data.get("status") == "success", "Prometheus: неверный ответ alerts.")
        for alert in data["data"]["alerts"]:
            labels = alert["labels"]
            if labels.get("node") == self.node and labels.get("component") == component:
                return alert["state"]
        return None

    def incident(self, incident_id):
        """incident читает конкретный инцидент и проверяет его принадлежность smoke."""
        data = self.get_json(self.keep, KEEP, f"/incidents/{incident_id}")
        require(isinstance(data, dict), f"{self.stage}: неверный формат инцидента.")
        require(data.get("id") == incident_id, f"{self.stage}: неожиданный ID инцидента.")
        require(data.get("rule_fingerprint") == self.fingerprint, f"{self.stage}: чужой инцидент.")
        return data

    def find_incident(self, excluded=()):
        """find_incident ищет по уникальной ноде, не по общему имени правила."""
        # alert.* поддерживается CEL-маппером v0.55.0; выборка не зависит от числа
        # чужих инцидентов и не требует неограниченной пагинации всей истории.
        data = self.get_json(
            self.keep, KEEP, "/incidents",
            params={"cel": f'alert.labels.node == "{self.node}"', "limit": 10, "offset": 0},
        )
        require(isinstance(data, dict) and isinstance(data.get("items"), list),
                f"{self.stage}: /incidents, ожидалась страница items.")
        count = data.get("count")
        require(isinstance(count, int) and 0 <= count <= 10, f"{self.stage}: неожиданное число инцидентов.")
        require(all(isinstance(item, dict) for item in data["items"]), f"{self.stage}: неверный элемент items.")
        matches = [
            item for item in data["items"]
            if item.get("rule_fingerprint") == self.fingerprint and item.get("id") not in excluded
        ]
        require(len(matches) <= 1, f"{self.stage}: несколько инцидентов одной синтетической группы.")
        if not matches:
            return None
        try:
            incident_id = str(UUID(matches[0]["id"]))
        except (ValueError, TypeError, KeyError, AttributeError):
            raise SmokeError(f"{self.stage}: неверный ID инцидента.") from None
        return self.incident(incident_id)

    def messages(self):
        """messages читает кеш ntfy и сохраняет только сообщения уникальной ноды."""
        if time.monotonic() < self.next_ntfy_poll:
            return list(self.notices.values())
        self.next_ntfy_poll = time.monotonic() + NTFY_POLL_INTERVAL
        response = self.request(
            self.reader, "GET", NTFY, TOPIC_PATH + "/json",
            params={"poll": "1", "since": "all"},
        )
        try:
            rows = [json.loads(line) for line in response.text.splitlines() if line.strip()]
        except ValueError:
            raise SmokeError(f"{self.stage}: ntfy вернул некорректный JSON.") from None
        for row in rows:
            require(isinstance(row, dict), f"{self.stage}: неверный формат сообщения ntfy.")
            if row.get("event") != "message":
                continue
            body = row.get("message", "")
            if not isinstance(body, str) or self.node not in body:
                continue
            require(isinstance(row.get("id"), str) and row["id"], f"{self.stage}: нет ID сообщения ntfy.")
            self.notices[row["id"]] = row
        return list(self.notices.values())

    def notification_counts(self, incident_id):
        """notification_counts требует и уникальную ноду в теле, и ссылку на ID."""
        counts = {FIRING_TITLE: 0, RESOLVED_TITLE: 0}
        for message in self.messages():
            try:
                click = urlsplit(message.get("click", ""))
            except (TypeError, ValueError):
                raise SmokeError(f"{self.stage}: неверная ссылка уведомления ntfy.") from None
            if click.path != f"/incidents/{incident_id}/alerts":
                continue
            require((click.scheme, click.netloc) == (self.keep_public_url.scheme, self.keep_public_url.netloc),
                    f"{self.stage}: неверный origin ссылки на Keep.")
            title = message.get("title")
            require(title in counts, f"{self.stage}: неожиданный тип уведомления ntfy.")
            counts[title] += 1
        return counts[FIRING_TITLE], counts[RESOLVED_TITLE]

    def notifications(self, incident_id, expected):
        """notifications отклоняет дубли сразу, а недоставленные сообщения ожидает."""
        counts = self.notification_counts(incident_id)
        require(all(actual <= limit for actual, limit in zip(counts, expected)),
                f"{self.stage}: лишнее уведомление ntfy.")
        return counts == expected

    def annotate(self, incident):
        """annotate оставляет в истории явную отметку о синтетическом происхождении."""
        self.request(
            self.keep, "POST", KEEP, f"/incidents/{incident['id']}/comment",
            json={
                "status": incident["status"],
                "comment": f"Синтетическая метрика {self.node}; не реальная поломка.",
            },
        )

    def scenario(self, source):
        """scenario проверяет переходы Prometheus, доставку и жизненный цикл инцидента."""
        self.phase("Вход в Keep")
        self.eventually(self.signin)

        self.phase("Discovery Alertmanager в Prometheus и ограничения доступа ntfy")
        self.eventually(lambda: self.prometheus_ready(PROMETHEUS))
        self.eventually(lambda: self.prometheus_ready(PROMETHEUS_SMOKE))
        self.request(self.public, "GET", NTFY, TOPIC_PATH + "/json",
                     expected=(401, 403), params={"poll": "1"})
        self.request(self.reader, "POST", NTFY, TOPIC_PATH,
                      expected=(403,), data="Синтетическая проверка запрета публикации.")
        self.request(self.publisher, "GET", NTFY, TOPIC_PATH + "/json",
                     expected=(403,), params={"poll": "1"})
        require(not self.messages(), "Подготовка: найдены сообщения нового синтетического запуска.")

        self.phase("Синтетическая метрика → pending → firing в Prometheus")
        source.set_active("primary")
        self.eventually(lambda: self.alert_state("primary") == "pending")
        require(not self.find_incident(), "Pending: инцидент появился до firing.")
        self.eventually(lambda: self.alert_state("primary") == "firing")
        self.phase("Alertmanager → новый инцидент Keep")
        first = self.eventually(self.find_incident)
        first_id = first["id"]
        require(first.get("status") == "firing" and not first.get("assignee"),
                "Первый firing: неожиданный статус или назначение.")
        self.annotate(first)
        self.phase("Новое уведомление в ntfy")
        self.eventually(lambda: self.notifications(first_id, (1, 0)))

        self.phase("ACK инцидента и автоматическое назначение")
        self.request(
            self.keep, "POST", KEEP, f"/incidents/{first_id}/status",
            json={"status": "acknowledged", "comment": f"Синтетический smoke {self.node}: принятие."},
        )

        def acknowledged():
            incident = self.incident(first_id)
            return incident if incident.get("status") == "acknowledged" and incident.get("assignee") == self.username else None

        assigned = self.eventually(acknowledged)["assignee"]

        self.phase("Реальное обновление группы: два firing, сохранение ACK и отсутствие повторного push")
        source.set_active("primary", "secondary")
        self.eventually(lambda: self.alert_state("secondary") == "firing")
        quiet_since = None

        def group_updated():
            nonlocal quiet_since
            incident = self.incident(first_id)
            require(incident.get("status") == "acknowledged" and incident.get("assignee") == assigned,
                    "Обновление группы: потеряны ACK или назначенный пользователь.")
            self.notifications(first_id, (1, 0))
            count = incident.get("alerts_count")
            require(isinstance(count, int), "Обновление группы: неверный alerts_count.")
            if count < 2:
                return False
            if quiet_since is None:
                quiet_since = time.monotonic()
            return time.monotonic() - quiet_since >= QUIET_PERIOD

        self.eventually(group_updated)

        self.phase("Восстановление только одного алерта не закрывает инцидент")
        source.set_active("secondary")
        self.eventually(lambda: self.alert_state("primary") is None)
        partial_at = time.monotonic()

        def still_acknowledged():
            current = self.incident(first_id)
            require(current["status"] == "acknowledged" and current.get("assignee") == assigned,
                    "Частичное восстановление изменило статус или назначение.")
            self.notifications(first_id, (1, 0))
            return time.monotonic() - partial_at >= QUIET_PERIOD

        self.eventually(still_acknowledged)

        self.phase("Завершение последнего алерта и одно уведомление о восстановлении")
        source.set_active()
        self.eventually(lambda: self.alert_state("primary") is None and self.alert_state("secondary") is None)

        def resolved():
            incident = self.incident(first_id)
            return incident.get("status") == "resolved" and self.notifications(first_id, (1, 1))

        self.eventually(resolved)

        self.phase("Повторная поломка: новый инцидент без старого назначения и новый push")
        source.set_active("primary")
        self.eventually(lambda: self.alert_state("primary") == "firing")
        second = self.eventually(lambda: self.find_incident(excluded=(first_id,)))
        require(second.get("status") == "firing" and not second.get("assignee"),
                "Повторная поломка: перенесены статус или назначение старого инцидента.")
        self.annotate(second)

        def recurrence_notified():
            require(self.incident(first_id).get("status") == "resolved",
                    "Повторная поломка: старый инцидент вновь открыт.")
            self.notifications(first_id, (1, 1))
            current = self.incident(second["id"])
            require(current.get("status") == "firing" and not current.get("assignee"),
                    "Повторная поломка: новый инцидент не остался неназначенным firing.")
            return self.notifications(second["id"], (1, 0))

        self.eventually(recurrence_notified)

        self.phase("Ручное закрытие при продолжающемся firing не считается восстановлением")
        self.request(
            self.keep, "POST", KEEP, f"/incidents/{second['id']}/status",
            json={"status": "resolved", "comment": f"Синтетическая ручная проверка {self.node}."},
        )
        closed_at = time.monotonic()

        def no_false_recovery():
            current = self.incident(second["id"])
            require(current["status"] == "resolved" and current["end_time"],
                    "Keep не подтвердил ручное закрытие.")
            require(self.alert_state("primary") == "firing", "Источник не остался в firing.")
            self.notifications(second["id"], (1, 0))
            return time.monotonic() - closed_at >= QUIET_PERIOD

        self.eventually(no_false_recovery)
        source.set_active()
        self.eventually(lambda: self.alert_state("primary") is None)

    def run(self):
        """run закрывает источник метрик и HTTP-сессии, не удаляя историю."""
        try:
            with MetricsSource(self.node) as source:
                try:
                    self.scenario(source)
                finally:
                    if source.active:
                        source.set_active()
                        self.phase("Завершение синтетического ряда")
                        try:
                            self.eventually(lambda: all(
                                self.alert_state(component) is None for component in ("primary", "secondary")
                            ))
                        except SmokeError:
                            print("Очистка: не подтверждено завершение синтетического ряда.", file=sys.stderr)
        finally:
            for session in (self.keep, self.reader, self.publisher, self.public):
                session.close()


def main():
    """main не выводит traceback, тела HTTP-ответов, токены и учётные данные."""
    try:
        Smoke().run()
    except SmokeError as error:
        print(f"Ошибка smoke: {error}", file=sys.stderr)
        return 1
    except KeyboardInterrupt:
        print("Smoke прерван; история синтетических событий сохранена.", file=sys.stderr)
        return 130
    except Exception:
        print("Ошибка smoke: непредвиденный сбой; данные запросов скрыты.", file=sys.stderr)
        return 1
    print("Smoke успешен: scrape → pending → firing → Alertmanager → Keep → ntfy; push на Android не проверялся.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
