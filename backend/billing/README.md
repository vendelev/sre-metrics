# Модуль billing

## Назначение и границы

Сборщик считает задачи печати чеков ККТ и время их выполнения за каждую завершённую календарную минуту.
Печать подтверждается успешным результатом задачи в PostgreSQL.

## Статус

Реализованы опрос БД, отправка через OTLP/HTTP и
[линейный график Grafana](../../docker/grafana/dashboards/billing.json).

## Входы и выходы

[Запрос](internal/application/query/totals.go) учитывает `PRINT_CHECK`, включая строки
с признаком `deleted`. Создание относится к минуте `created`, успешная печать —
к минуте `completed` при статусе `1` и коде результата `0`. Без `completed` печать не учитывается.

[Экспортёр](internal/infrastructure/otel/recorder.go) передаёт Gauge с отметкой начала минуты. 
В Prometheus это `billing_ccm_print_task_created_per_minute` и
`billing_ccm_print_task_succeeded_per_minute`, а также
`billing_ccm_print_task_duration_per_minute` — сумма времени от `created` до `completed` для успешных задач.
Длительности группируются по минуте `completed`; предполагается, что `created` всегда задан и не позже `completed`. 
Среднее за минуту — сумма секунд, делённая на число успешных задач.
Без успешных задач среднее отсутствует. 

## Устройство и запуск

[Точка входа](../cmd/billing/main.go) запускает [модуль](bootstrap/app.go).
Первый опрос выполняется сразу за предыдущую минуту. Затем
[сборщик](internal/application/usecase/collect.go) одним запросом читает все
завершённые минуты с последней успешной отправки текущего процесса.

Настройки [окружения](../../.env.example): `BILLING_DATABASE_URL` обязателен,
`BILLING_POLL_INTERVAL` — период опроса (1 мин), `BILLING_QUERY_TIMEOUT` — общий
бюджет чтения и отправки (10 с), `BILLING_SHUTDOWN_TIMEOUT` — остановка экспортёра (10 с).
В Compose имя сервиса и атрибуты задают `BILLING_OTEL_SERVICE_NAME` и `BILLING_OTEL_RESOURCE_ATTRIBUTES`.
Задайте `NODE_NAME` и `ENVIRONMENT` перед `BILLING_OTEL_RESOURCE_ATTRIBUTES`, как в [примере `.env`](../../.env.example).
Compose подставляет их в атрибуты сборщика и в [правило `BillingCollectorAbsent`](../../docker-compose.grafana.yml).
После изменения пересоздайте контейнеры `billing-metrics` и `prometheus`.
Используется общий `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT`. Для сохранения времени точек
[локальный Collector](../../docker/otel-collector/local.yaml) направляет эти метрики
в Prometheus через Remote Write, исключая их из обычного scrape.
Сборка — `make build-billing`, запуск — по [инструкции](../../docs/development.md).

## Ограничения и дальнейшее чтение

Один сборщик на базу. При ошибке опроса или отправки возникает пропуск;
следующий опрос повторяет диапазон в пределах работающего процесса.
После перезапуска более ранняя история не восстанавливается. Изменения, зафиксированные
в БД после публикации соответствующей минуты, не пересчитываются. Часы БД и сборщика
должны быть синхронизированы.
