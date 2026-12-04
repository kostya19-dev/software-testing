SHELL := /bin/bash
.DEFAULT_GOAL := help

-include .env
export YOOKASSA_SHOP_ID YOOKASSA_SECRET_KEY

COMPOSE   := docker compose --profile mock
GOTESTSUM := go run gotest.tools/gotestsum@v1.13.0
API_URL   := http://localhost:18080
MOCK_URL  := http://localhost:19095
GUI_URL   := http://localhost:18090
REAL_URL  := https://api.yookassa.ru/v3
SCALE     ?= 0.25
LOAD_SCENARIOS ?= fixed fixed-nopay
REPORTS   := reports
RESULTS   := results
GRAFANA   := docker compose -f grafana/compose.yaml
GRAFANA_URL := http://localhost:3000

.PHONY: help check up-mock up-real down logs status contract-mock contract-real test-e2e e2e-mock e2e-real \
        pipeline demo-mock demo-real load-setup load load-index grafana grafana-down clean need-real

help:
	@printf '%s\n' \
	  'make check            go vet и юнит-тесты: mock-сервер, контракт на mock, клиника' \
	  'make up-mock          поднять стенд: клиника + mock-сервер ЮKassa (payments.mode=mock)' \
	  'make up-real          поднять стенд: клиника + api.yookassa.ru (payments.mode=real, нужен .env)' \
	  'make e2e-mock         стенд с mock, контрактные тесты провайдера и E2E клиники' \
	  'make e2e-real         то же с реальной ЮKassa (нужен .env)' \
	  'make contract-real    контракт api.yookassa.ru; без .env — часть, доступная без магазина' \
	  'make pipeline         весь пайплайн локально: check, e2e-mock, e2e-real или contract-real' \
	  'make demo-mock        стенд для демонстрации с mock, адреса GUI и mock' \
	  'make demo-real        стенд для демонстрации с реальной ЮKassa' \
	  'make load-setup       образы для нагрузочного теста ЛР4' \
	  'make load SCALE=1     фиксированная нагрузка ЛР4 с mock-сервером (SCALE=1 — 8 минут)' \
	  'make grafana          дашборд Grafana по результатам нагрузки: http://localhost:3000' \
	  'make grafana-down     остановить Grafana' \
	  'make status           контейнеры стенда и режим оплаты' \
	  'make logs             последние логи API и mock-сервера' \
	  'make down             остановить стенд и удалить данные'

check:
	go vet ./...
	go test -count=1 ./...
	cd ../project/VitaLineClinic && go vet ./... && go test -count=1 ./...

need-real:
	@test -n "$$YOOKASSA_SHOP_ID" -a -n "$$YOOKASSA_SECRET_KEY" || { \
	  echo 'Нет YOOKASSA_SHOP_ID / YOOKASSA_SECRET_KEY: скопируйте .env.example в .env'; exit 2; }

up-mock:
	PAYMENTS_MODE=mock $(COMPOSE) up -d --build --wait
	@curl -fsS $(API_URL)/health && echo

up-real: need-real
	$(COMPOSE) stop yookassa-mock 2>/dev/null || true
	PAYMENTS_MODE=real docker compose up -d --build --wait
	@curl -fsS $(API_URL)/health && echo

down:
	$(COMPOSE) down -v --remove-orphans

logs:
	$(COMPOSE) logs --tail 200 api yookassa-mock

status:
	$(COMPOSE) ps
	@docker compose logs api 2>/dev/null | grep -m1 'payments configured' || true

contract-mock:
	mkdir -p $(REPORTS)/mock
	PROVIDER_URL=$(MOCK_URL)/v3 PROVIDER_SHOP_ID=100500 PROVIDER_SECRET_KEY=test_mock_secret_key \
	  $(GOTESTSUM) --junitfile $(REPORTS)/mock/contract.xml --format testdox -- -count=1 -v ./contract/

contract-real:
	mkdir -p $(REPORTS)/real
	PROVIDER_URL=$(REAL_URL) PROVIDER_SHOP_ID=$$YOOKASSA_SHOP_ID PROVIDER_SECRET_KEY=$$YOOKASSA_SECRET_KEY \
	  $(GOTESTSUM) --junitfile $(REPORTS)/real/contract.xml --format testdox -- -count=1 -v ./contract/

test-e2e:
	@test "$(MODE)" = mock -o "$(MODE)" = real || { echo 'Укажите MODE=mock или MODE=real'; exit 2; }
	mkdir -p $(REPORTS)/$(MODE)
	PAYMENTS_MODE=$(MODE) CLINIC_URL=$(API_URL) MOCK_URL=$(MOCK_URL) \
	  $(GOTESTSUM) --junitfile $(REPORTS)/$(MODE)/e2e.xml --format testdox -- -count=1 -v ./e2e/

e2e-mock: up-mock contract-mock
	$(MAKE) --no-print-directory test-e2e MODE=mock

e2e-real: need-real up-real contract-real
	$(MAKE) --no-print-directory test-e2e MODE=real

pipeline: check e2e-mock
	@if [ -n "$$YOOKASSA_SHOP_ID" ]; then $(MAKE) --no-print-directory e2e-real; \
	  else echo 'e2e-real пропущен: нет .env, проверяю контракт ЮKassa без ключей'; \
	  $(MAKE) --no-print-directory contract-real; fi
	$(MAKE) --no-print-directory down

demo-mock: up-mock
	@printf '\nGUI клиники:  %s/appointments  → «Оплатить»\nMock ЮKassa:  %s/__mock/requests  (журнал запросов клиники)\nAPI:          %s/api/payments?appointment_id=...\n' $(GUI_URL) $(MOCK_URL) $(API_URL)

demo-real: up-real
	@printf '\nGUI клиники:  %s/appointments  → «Оплатить» → страница ЮKassa, карта 5555 5555 5555 4477\n' $(GUI_URL)

load-setup:
	docker build --quiet --tag vitaline-lab4-api:base ../project/VitaLineClinic
	docker build --quiet --target loadgen --tag vitaline-lab4-loadgen:1 ../lab4
	docker build --quiet --target exporter --tag vitaline-lab4-exporter:1 ../lab4
	docker build --quiet --target yookassa-mock --tag vitaline-lab8-yookassa-mock:1 .
	docker pull --quiet mongo:7
	docker pull --quiet prom/prometheus:v3.5.0
	$(MAKE) --no-print-directory -C ../lab4 build

load:
	$(MAKE) --no-print-directory -C ../lab4 build
	../lab4/bin/runner -lab . run -scale $(SCALE) $(LOAD_SCENARIOS)

load-index:
	../lab4/bin/runner -lab . index

clean: down
	rm -rf $(REPORTS)

grafana:
	go run ./cmd/grafana-export -results $(RESULTS) -out $(RESULTS)/grafana
	$(GRAFANA) down --volumes --remove-orphans
	$(GRAFANA) up -d --wait
	@printf '\nGrafana: %s\n' $(GRAFANA_URL)

grafana-down:
	$(GRAFANA) down --volumes --remove-orphans
