"""Применяет или проверяет настройки Keep v0.55.0, не имеющие файлового provisioning."""

import json
import os
from pathlib import Path
import re
import sys
from urllib.parse import urlsplit
from uuid import UUID, uuid4

import requests
import yaml


CORRELATION_RULES = {
    "correlation.json": "metrics-prometheus-by-node",
    "correlation-seed-auth.json": "metrics-seed-auth-by-node",
}
# Провайдер Prometheus v0.55.0 не переносит аннотации в штатное поле ссылки.
TRACE_EXTRACTION = {
    "name": "metrics-seed-auth-trace-url",
    "description": "Ссылка Grafana Explore в боковой панели синтетического алерта Auth.",
    "priority": 0,
    "attribute": "annotations.trace_url",
    "condition": (
        '"prometheus" in source && name == "SeedAuthCodeCheckTimeout" && environment == "seed" '
        '&& has(labels.node) && labels.node.matches("^seed-[0-9a-f]{32}$")'
    ),
    "disabled": False,
    "regex": r"\A(?P<url>https?://[^\s]+)\Z",
    "pre": False,
}
TOPOLOGY_PROVIDER = "metrics-service-graph"
GRAFANA_URL = "http://grafana:3000"
DATASOURCE_UID = "prometheus"
REQUEST_TIMEOUT = (3, 10)
FIELDS = {
    "ruleName": "name",
    "sqlQuery": "definition",
    "celQuery": "definition_cel",
    "timeframeInSeconds": "timeframe",
    "timeUnit": "timeunit",
    "groupingCriteria": "grouping_criteria",
    "groupDescription": "group_description",
    "requireApprove": "require_approve",
    "resolveOn": "resolve_on",
    "createOn": "create_on",
    "incidentNameTemplate": "incident_name_template",
    "incidentPrefix": "incident_prefix",
    "multiLevel": "multi_level",
    "multiLevelPropertyName": "multi_level_property_name",
    "threshold": "threshold",
    "assignee": "assignee",
}


class BootstrapError(Exception):
    """BootstrapError содержит только безопасное для вывода описание ошибки."""


def request(session, method, url, stage, **kwargs):
    """request выполняет ограниченный по времени запрос без вывода его данных."""
    try:
        response = session.request(
            method,
            url,
            timeout=REQUEST_TIMEOUT,
            allow_redirects=False,
            **kwargs,
        )
    except requests.RequestException:
        raise BootstrapError(f"{stage}: API недоступен или истекло время ожидания.") from None
    if not 200 <= response.status_code < 300:
        raise BootstrapError(f"{stage}: API вернул HTTP {response.status_code}.")
    return response


def read_response(response, stage):
    """read_response разбирает JSON, не включая тело ответа в диагностику."""
    try:
        return response.json()
    except ValueError:
        raise BootstrapError(f"{stage}: API вернул некорректный JSON.") from None


def grafana_token_ready(session, token):
    """grafana_token_ready проверяет доступ токена к источнику данных."""
    if not isinstance(token, str) or not token or "\r" in token or "\n" in token:
        return False
    try:
        response = session.get(
            f"{GRAFANA_URL}/api/datasources/uid/{DATASOURCE_UID}",
            headers={"Authorization": f"Bearer {token}"},
            timeout=REQUEST_TIMEOUT,
            allow_redirects=False,
        )
    except requests.RequestException:
        raise BootstrapError("Проверка токена: Grafana недоступна.") from None
    if response.status_code in (401, 403):
        return False
    if response.status_code != 200:
        raise BootstrapError(f"Проверка источника Prometheus: Grafana вернула HTTP {response.status_code}.")
    return True


def reconcile_topology_provider(session, api_url, mode):
    """reconcile_topology_provider настраивает только зарезервированный провайдер Grafana."""
    topology_key = os.environ.get("KEEP_TOPOLOGY_API_KEY", "")
    if not re.fullmatch(r"[0-9a-f]{64}", topology_key):
        raise BootstrapError("Задайте KEEP_TOPOLOGY_API_KEY: 64 строчных шестнадцатеричных символа.")
    request(
        session, "GET", f"{api_url}/topology", "Проверка ключа топологии Keep",
        headers={"X-API-KEY": topology_key, "Authorization": None},
    )
    stage = "Чтение провайдеров Keep"
    rows = read_response(request(session, "GET", f"{api_url}/providers/export", stage), stage)
    matches = [row for row in rows if (row.get("details") or {}).get("name") == TOPOLOGY_PROVIDER]
    if len(matches) > 1 or any(row["type"] != "grafana" or row.get("provisioned") for row in matches):
        raise BootstrapError("Имя провайдера топологии занято несовместимой настройкой.")
    current = matches[0] if matches else None
    provider_id = UUID(current["id"]).hex if current else None
    auth = current["details"].get("authentication", {}) if current else {}
    token = auth.get("token")
    config = {"host": GRAFANA_URL, "datasource_uid": DATASOURCE_UID, "pulling_enabled": False}

    with requests.Session() as grafana:
        grafana.trust_env = False
        usable = grafana_token_ready(grafana, token)
        if (
            current and usable and auth.get("host") == GRAFANA_URL
            and auth.get("datasource_uid") == DATASOURCE_UID and current.get("pulling_enabled") is False
        ):
            return provider_id
        if mode == "check":
            raise BootstrapError("Провайдер топологии отсутствует или расходится с конфигурацией.")

        token_to_revoke = None
        if not usable:
            admin = ("admin", os.environ["GRAFANA_ADMIN_PASSWORD"])
            accounts = f"{GRAFANA_URL}/api/serviceaccounts"
            stage = "Поиск служебной учётки Grafana"
            result = read_response(
                request(grafana, "GET", f"{accounts}/search", stage, auth=admin,
                        params={"query": TOPOLOGY_PROVIDER}), stage,
            )
            found = [row for row in result["serviceAccounts"] if row["name"] == TOPOLOGY_PROVIDER]
            if len(found) > 1 or any(row["role"] != "Viewer" or row["isDisabled"] for row in found):
                raise BootstrapError("Имя служебной учётки Grafana занято несовместимой настройкой.")
            if not found:
                stage = "Создание служебной учётки Grafana"
                found = [read_response(
                    request(grafana, "POST", accounts, stage, auth=admin,
                            json={"name": TOPOLOGY_PROVIDER, "role": "Viewer"}), stage,
                )]
            tokens = f"{accounts}/{int(found[0]['id'])}/tokens"
            stage = "Выпуск токена Grafana"
            issued = read_response(
                request(grafana, "POST", tokens, stage, auth=admin,
                        json={"name": f"{TOPOLOGY_PROVIDER}-{uuid4().hex}"}), stage,
            )
            token_to_revoke = f"{tokens}/{int(issued['id'])}"
            token = issued["key"]

        try:
            if token_to_revoke and not grafana_token_ready(grafana, token):
                raise BootstrapError("Выпущенный токен Grafana не видит источник Prometheus.")
            config["token"] = token
            stage = "Настройка провайдера топологии Keep"
            if provider_id is None:
                config.update(provider_id="grafana", provider_name=TOPOLOGY_PROVIDER)
                result = read_response(
                    request(session, "POST", f"{api_url}/providers/install", stage, json=config), stage,
                )
                provider_id = UUID(result["id"]).hex
            else:
                request(session, "PUT", f"{api_url}/providers/{provider_id}", stage, json=config)
        except Exception:
            if token_to_revoke:
                try:
                    request(grafana, "DELETE", token_to_revoke, "Отзыв неиспользованного токена Grafana", auth=admin)
                except BootstrapError as error:
                    print(error, file=sys.stderr)
            raise

    print("Провайдер топологии Grafana настроен без загрузки алертов.")
    return provider_id


def reconcile_workflow_secrets(session, api_url, mode, provider_id):
    """reconcile_workflow_secrets обновляет параметры только помеченных workflow."""
    workflows = Path(__file__).with_name("workflows")
    desired_by_tag = {
        "metrics-ntfy": {
            "ntfy_publish_token": os.environ.get("NTFY_PUBLISHER_TOKEN"),
            "keep_public_url": os.environ.get("KEEP_PUBLIC_URL"),
        },
        "metrics-topology": {
            "topology_provider_id": provider_id,
            "topology_ready": "true",
        },
    }
    by_name = {}
    for file in sorted(workflows.iterdir()):
        if file.suffix not in {".yml", ".yaml"}:
            continue
        workflow = yaml.safe_load(file.read_text(encoding="utf-8"))["workflow"]
        desired = [values for tag, values in desired_by_tag.items() if tag in workflow.get("tags", [])]
        if not desired:
            continue
        name = workflow["name"]
        if len(desired) != 1 or not isinstance(name, str) or not name or name in by_name:
            raise BootstrapError("В YAML повторяется имя workflow или неоднозначна привязка параметров.")
        if not all(desired[0].values()):
            raise BootstrapError("Не заданы параметры помеченного workflow.")
        by_name[name] = desired[0]
    if not by_name:
        return

    selected = {}
    offset = 0
    while True:
        page = read_response(
            request(session, "POST", f"{api_url}/workflows/query", "Чтение workflow",
                    json={"offset": offset, "limit": 100}),
            "Чтение workflow",
        )
        if (
            not isinstance(page, dict)
            or not isinstance(page.get("results"), list)
            or not isinstance(page.get("count"), int)
            or any(not isinstance(entry, dict) for entry in page["results"])
        ):
            raise BootstrapError("Чтение workflow: API вернул неожиданный формат.")
        rows = page["results"]
        for entry in rows:
            name = entry.get("name")
            if name not in by_name:
                continue
            if name in selected or entry.get("provisioned") is not True:
                raise BootstrapError("Настройка разрешена только для однозначных provisioned workflow.")
            try:
                selected[name] = str(UUID(entry["id"]))
            except (KeyError, TypeError, ValueError, AttributeError):
                raise BootstrapError("Provisioned workflow имеет некорректный идентификатор.") from None
        offset += len(rows)
        if offset >= page["count"]:
            break
        if not rows:
            raise BootstrapError("Чтение workflow: API вернул неполную страницу.")
    if selected.keys() != by_name.keys():
        raise BootstrapError("Не все помеченные workflow загружены Keep из YAML.")

    for name, workflow_id in selected.items():
        endpoint = f"{api_url}/workflows/{workflow_id}/secrets"
        current = read_response(request(session, "GET", endpoint, "Чтение параметров workflow"),
                                "Чтение параметров workflow")
        if not isinstance(current, dict):
            raise BootstrapError("API Keep вернул неожиданный формат параметров workflow.")
        updates = {key: value for key, value in by_name[name].items() if current.get(key) != value}
        if not updates:
            continue
        if mode == "check":
            raise BootstrapError("Параметры workflow расходятся с конфигурацией.")
        request(session, "POST", endpoint, "Настройка параметров workflow", json=updates)


def read_correlation_rules():
    """read_correlation_rules загружает декларации только зарезервированных правил."""
    rules = {}
    for file, name in CORRELATION_RULES.items():
        try:
            rule = json.loads(Path(__file__).with_name(file).read_text(encoding="utf-8"))
        except (OSError, ValueError):
            raise BootstrapError(f"Не удалось прочитать корректный файл {file}.") from None
        if not isinstance(rule, dict) or rule.get("ruleName") != name:
            raise BootstrapError(f"В {file} изменено или отсутствует зарезервированное имя.")
        enabled = rule.pop("enabled", None)
        if not isinstance(enabled, bool) or set(rule) - FIELDS.keys():
            raise BootstrapError(f"В {file} некорректен enabled или есть неизвестные поля.")
        rules[name] = (enabled, rule)
    return rules


def reserved_rules(session, endpoint, names, stage):
    """reserved_rules читает зарезервированные правила и отклоняет неоднозначность."""
    rows = read_response(request(session, "GET", endpoint, stage), stage)
    if not isinstance(rows, list) or any(not isinstance(row, dict) for row in rows):
        raise BootstrapError(f"{stage}: API Keep вернул неожиданный формат.")
    selected = {}
    for row in rows:
        name = row.get("name")
        if name not in names:
            continue
        if name in selected:
            raise BootstrapError(f"Найдено несколько зарезервированных правил {name}; изменения отменены.")
        selected[name] = row
    return selected


def reconcile_trace_extraction(session, api_url, mode):
    """reconcile_trace_extraction переносит ссылку seed Auth в поле url алерта."""
    endpoint = f"{api_url}/extraction"
    name = TRACE_EXTRACTION["name"]
    current = reserved_rules(session, endpoint, {name}, "Чтение правил извлечения").get(name)
    if current is not None and all(current.get(key) == value for key, value in TRACE_EXTRACTION.items()):
        return
    if mode == "check":
        raise BootstrapError(f"Правило извлечения {name} отсутствует или расходится с декларацией.")
    if current is None:
        request(session, "POST", endpoint, "Создание правила извлечения", json=TRACE_EXTRACTION)
    else:
        rule_id = current.get("id")
        if type(rule_id) is not int or rule_id <= 0:
            raise BootstrapError("Зарезервированное правило извлечения имеет некорректный идентификатор.")
        request(session, "PUT", f"{endpoint}/{rule_id}", "Обновление правила извлечения", json=TRACE_EXTRACTION)


def reconcile_correlation(session, api_url, mode, rules):
    """reconcile_correlation применяет изменения только к зарезервированным правилам."""
    endpoint = f"{api_url}/rules"
    current_rules = reserved_rules(session, endpoint, rules, "Чтение правил корреляции")
    for name, (enabled, rule) in rules.items():
        current = current_rules.get(name)
        if current is not None:
            try:
                rule_id = str(UUID(current["id"]))
            except (KeyError, TypeError, ValueError, AttributeError):
                raise BootstrapError("Зарезервированное правило корреляции имеет некорректный идентификатор.") from None
        if enabled:
            changes = (
                ["правило отсутствует"]
                if current is None
                else [key for key, field in FIELDS.items() if current.get(field) != rule.get(key)]
            )
        else:
            changes = ["правило ещё существует"] if current is not None else []
        if not changes:
            print(f"Правило корреляции {name} соответствует декларации.")
            continue
        if mode == "check":
            raise BootstrapError(f"Расхождение с декларацией {name}: " + ", ".join(changes) + ".")
        if not enabled:
            request(session, "DELETE", f"{endpoint}/{rule_id}", "Удаление правила корреляции")
        elif current is not None:
            request(session, "PUT", f"{endpoint}/{rule_id}", "Обновление правила корреляции", json=rule)
        else:
            payload = {key: value for key, value in rule.items() if value is not None}
            request(session, "POST", endpoint, "Создание правила корреляции", json=payload)
        print(f"Декларация правила корреляции {name} применена.")


def reconcile(mode):
    """reconcile синхронизирует параметры workflow и зарезервированные правила."""
    api_url = os.environ.get("KEEP_API_URL", "http://localhost:8080").rstrip("/")
    try:
        parsed_url = urlsplit(api_url)
        valid_url = (
            parsed_url.scheme in ("http", "https")
            and parsed_url.hostname
            and not parsed_url.username
            and not parsed_url.password
            and not parsed_url.query
            and not parsed_url.fragment
        )
    except ValueError:
        valid_url = False
    if not valid_url:
        raise BootstrapError("KEEP_API_URL должен содержать HTTP(S)-адрес без учётных данных.")

    username = os.environ.get("KEEP_DEFAULT_USERNAME")
    password = os.environ.get("KEEP_DEFAULT_PASSWORD")
    if not username or not password:
        raise BootstrapError("Не заданы KEEP_DEFAULT_USERNAME и KEEP_DEFAULT_PASSWORD.")

    rules = read_correlation_rules()
    with requests.Session() as session:
        # Не используем прокси и учётные данные из окружения или .netrc.
        session.trust_env = False
        response = request(
            session,
            "POST",
            f"{api_url}/signin",
            "Вход",
            json={"username": username, "password": password},
        )
        signin = read_response(response, "Вход")
        token = signin.get("accessToken") if isinstance(signin, dict) else None
        if not isinstance(token, str) or not token or "\n" in token or "\r" in token:
            raise BootstrapError("Вход: API Keep не вернул корректный токен доступа.")
        session.headers["Authorization"] = f"Bearer {token}"

        provider_id = reconcile_topology_provider(session, api_url, mode)
        reconcile_workflow_secrets(session, api_url, mode, provider_id)
        reconcile_trace_extraction(session, api_url, mode)
        reconcile_correlation(session, api_url, mode, rules)


def main():
    """main завершает настройку без вывода токенов, паролей и ответов API."""
    try:
        args = sys.argv[1:]
        if len(args) != 1 or args[0] not in {"apply", "check"}:
            raise BootstrapError("Укажите режим apply или check.")
        reconcile(args[0])
    except BootstrapError as error:
        print(f"Ошибка настройки Keep: {error}", file=sys.stderr)
        return 1
    except Exception:
        # Не выводим traceback: стороннее исключение может содержать данные запроса.
        print("Ошибка настройки Keep: непредвиденный сбой; данные запроса скрыты.", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
