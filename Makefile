.PHONY: build test lint up down seed alerting-check alerting-configure alerting-test

KEEP_RULE_MODE ?= apply

up:
	docker compose config --quiet
	docker compose build
	docker compose stop alertmanager
	docker compose up -d --wait --wait-timeout 300 --force-recreate ntfy keep-backend keep-frontend
	docker compose up -d --wait --wait-timeout 300 --force-recreate alertmanager prometheus
	docker compose up -d

down:
	docker compose --profile alerting-test down

seed:
	docker compose run --rm --no-deps --name metrics-seed seed

lint:
	cd backend && golangci-lint run ./...

lint-fix:
	golines --base-formatter=goimports -m 120 -w ./backend
	cd backend && golangci-lint run ./... --fix

test:
	go -C backend test -cover -race ./...

build-user-login:
	go -C backend build -o ../bin/user-login-server ./cmd/user-login-httpserver

build-billing:
	go -C backend build -o ../bin/billing ./cmd/billing

alerting-check:
	python3 tests/alerting/check_config.py docker compose
	docker compose run --rm --no-deps --entrypoint /bin/promtool prometheus check config /etc/prometheus/prometheus.yml
	docker compose run --rm --no-deps -v "$(CURDIR)/docker/prometheus:/tests:ro" --entrypoint /bin/promtool prometheus test rules /tests/file-inbox.test.yml
	docker compose run --rm --no-deps -v "$(CURDIR)/docker/prometheus:/tests:ro" --entrypoint /bin/promtool prometheus test rules /tests/seed.test.yml
	docker compose run --rm --no-deps -v "$(CURDIR)/docs/specs:/tests:ro" --entrypoint /bin/promtool prometheus test rules /tests/login-observability.prometheus.test.yml
	docker compose run --rm --no-deps --entrypoint /bin/promtool prometheus-smoke check config /etc/prometheus/prometheus.yml
	docker compose run --rm --no-deps --entrypoint /bin/amtool alertmanager check-config /etc/alertmanager/alertmanager.yml
	docker compose run --rm --no-deps --entrypoint /bin/amtool alertmanager config routes test --config.file=/etc/alertmanager/alertmanager.yml --verify.receivers=keep alertname=FileInboxLagHigh node=test-node environment=test
	docker compose run --rm --no-deps --entrypoint /bin/amtool alertmanager config routes test --config.file=/etc/alertmanager/alertmanager.yml --verify.receivers=drop-without-identity alertname=FileInboxLagHigh environment=test

alerting-configure:
	docker compose run --rm --no-deps keep-configure "$(KEEP_RULE_MODE)"

alerting-test:
	@trap 'docker compose --profile alerting-test stop prometheus-smoke' EXIT; \
		docker compose run --rm --use-aliases alerting-test
