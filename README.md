# Metrics

Репозиторий независимых сервисов с модульной организацией кода для сбора метрик
пользовательских сценариев. Каждый модуль в `backend/` имеет свою точку входа,
бинарник и контейнер; Go-модуль и инструменты разработки общие.

## Модули

| Модуль                                  | Назначение                     | Статус                                                    |
|-----------------------------------------|--------------------------------|-----------------------------------------------------------|
| [user-login](backend/user-login/README.md) | Измерение сценария входа в МИС | Работают HTTP- и файловый входы с общей очередью и OTLP/HTTP-экспорт; интеграция во внешнем pipeline не принята |
| [billing](backend/billing/README.md) | Создание счетов, печать чеков, нагрузка на ККТ и размер очереди печати | PostgreSQL → OTLP/HTTP → Collector → Prometheus Remote Write |

Сборщик метрик создания пациента планируется отдельно; его кода в проекте пока нет.

## Общие пакеты

| Пакет | Назначение |
| --- | --- |
| [clock](backend/pkg/clock/) | Контракт источника времени и реализация системных часов. |
| [configcheck](backend/pkg/configcheck/) | Валидация конфигурации по тегам с сохранением диагностических сообщений. |
| [fileinbox](backend/pkg/fileinbox/README.md) | Сканирование каталога файлового входа, приём и диагностика публикаций. |
| [httproute](backend/pkg/httproute/) | Сборка общего HTTP-маршрутизатора из маршрутов модулей с проверкой пересечения префиксов. |
| [httpserver](backend/pkg/httpserver/README.md) | Общий HTTP-сервер с явным управлением жизненным циклом. |
| [metricpoll](backend/pkg/metricpoll/README.md) | Опрос источников метрик с повтором неотправленных минут. |
| [otlpmetrics](backend/pkg/otlpmetrics/README.md) | Общий OTLP/HTTP-pipeline метрик с явным управлением жизненным циклом. |
| [task](backend/pkg/task/) | Передача сигнала завершения и результата фоновой задачи её владельцу; запуск горутины остаётся на стороне владельца. |

## Разработка и документация

- [Окружение, сборка и проверки](docs/development.md).
- [Как собираются метрики входа: карта кода от события до Grafana](docs/metrics-collection.md).
- [Файловый вход событий user-login](docs/file-inbox.md).
- [Асинхронный приём событий](docs/async-ingest.md).
- [Алертинг: конфигурация, инциденты Keep и уведомления ntfy на Android](docs/alerting.md).
- [Учебное наполнение стенда: `make seed`](seed/README.md).
- [Пример переменных окружения](.env.example) — скопируйте в `.env` для Compose.
- [Документация Go-пакетов на pkg.go.dev](https://pkg.go.dev/github.com/vendelev/sre-metrics).
- [Локальный интеграционный стенд: Compose, Collector, Prometheus и Grafana](docker/otel-collector/README.md).
- [Архитектурные правила](.agents/rules/Architecture.md).
- [Правила тестирования](.agents/rules/Testing.md).
- [Инструкции для агентов](AGENTS.md).
- [Лицензия MIT](LICENSE).
