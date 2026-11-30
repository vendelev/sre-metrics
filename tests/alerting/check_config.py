"""Проверяет форматы и границы передачи секретов без вывода конфигурации Compose."""

import json
import re
import subprocess
import sys


def main():
    """Проверяет согласованность runtime-конфигурации без запуска сервисов."""
    result = subprocess.run(
        [*sys.argv[1:], "--profile", "alerting-test", "config", "--format", "json"],
        capture_output=True,
        text=True,
        check=False,
    )
    if result.returncode:
        print("Не удалось проверить Compose; запустите docker compose config --quiet.", file=sys.stderr)
        return 1
    try:
        config = json.loads(result.stdout)
        services = config["services"]
        application = services["user-login-metrics"].get("environment", {})
        keep = services["keep-backend"]["environment"]
        ntfy = services["ntfy"]["environment"]
        setup = services["keep-configure"]["environment"]
        token = setup["NTFY_PUBLISHER_TOKEN"]
        topology_key = setup["KEEP_TOPOLOGY_API_KEY"]
        # Compose экранирует $ в сериализованной эффективной конфигурации.
        users = ntfy["NTFY_AUTH_USERS"].replace("$$", "$").split(",")
        bcrypt = r"\$2[aby]\$[0-9]{2}\$[a-zA-Z0-9./]{53}"
        test = services["alerting-test"]["environment"]
        if (
            not re.fullmatch(r"tk_[a-z0-9]{29}", token)
            or ntfy["NTFY_AUTH_TOKENS"] != f"metrics-publisher:{token}"
            or test["NTFY_PUBLISHER_TOKEN"] != token
            or setup["KEEP_PUBLIC_URL"] != keep["KEEP_PLATFORM_URL"]
            or setup["KEEP_PUBLIC_URL"] != test["KEEP_PUBLIC_URL"]
            or len(users) != 2
            or any(
                not re.fullmatch(f"{name}:{bcrypt}:user", actual)
                for name, actual in zip(("metrics-publisher", "metrics-reader"), users)
            )
        ):
            print("Проверьте формат bcrypt-хешей и токена ntfy в .env.alerting.", file=sys.stderr)
            return 1
        webhook, topology = keep["KEEP_DEFAULT_API_KEYS"].split(",")
        if (
            config["secrets"]["keep-webhook-key"]["environment"] != "KEEP_WEBHOOK_API_KEY"
            or not webhook.startswith("alertmanager:webhook:")
            or not any(
                secret.get("source") == "keep-webhook-key" and secret.get("target") == "keep-api-key"
                for secret in services["alertmanager"]["secrets"]
            )
        ):
            raise ValueError("Нарушена привязка ключа Alertmanager.")
        webhook_key = webhook.split(":", 2)[-1]
        if (
            not re.fullmatch(r"[0-9a-f]{64}", topology_key)
            or keep["KEEP_TOPOLOGY_API_KEY"] != topology_key
            or topology != f"metrics-topology:admin:{topology_key}"
            or topology_key == webhook_key
            or setup["GRAFANA_ADMIN_PASSWORD"] != services["grafana"]["environment"]["GF_SECURITY_ADMIN_PASSWORD"]
            or any(
                topology_key in value
                for name, service in services.items() if name not in {"keep-backend", "keep-configure"}
                for value in service.get("environment", {}).values() if isinstance(value, str)
            )
        ):
            raise ValueError("Нарушена привязка ключа топологии.")
        secret_keys = {
            "KEEP_DEFAULT_PASSWORD", "KEEP_JWT_SECRET", "NEXTAUTH_SECRET", "PUSHER_APP_KEY",
            "PUSHER_APP_SECRET", "KEEP_WEBHOOK_API_KEY", "NTFY_READER_PASSWORD",
            "NTFY_READER_PASSWORD_HASH", "NTFY_PUBLISHER_PASSWORD_HASH", "NTFY_PUBLISHER_TOKEN",
        }
        secret_values = {env.get(key) for env in (keep, test, services["keep-frontend"]["environment"])
                         for key in secret_keys}
        secret_values.update([token, webhook_key, topology_key])
        secret_values.update(user.split(":")[1] for user in users)
        if secret_keys.intersection(application) or (secret_values - {None, ""}).intersection(application.values()):
            raise ValueError("Секрет алертинга попал в окружение приложения метрик.")
    except (KeyError, ValueError, TypeError):
        print("Нарушена структура Compose или изоляция секретов алертинга.", file=sys.stderr)
        return 1
    print("Форматы и границы передачи секретов алертинга проверены.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
