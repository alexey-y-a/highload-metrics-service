# Цели, которые не являются файлами: Make выполняет их всегда.
.PHONY: help build run serve test fmt vet lint ci tidy evaluate pprof redis-install redis-delete docker-build docker-up docker-down k8s-render k8s-dry-run k8s-apply k8s-delete monitoring-install monitoring-delete loadtest

APP_NAME := highload-metrics-service
CMD_PATH := ./cmd/api
COMPOSE_FILE := deploy/docker-compose.yml
K8S_DIR := deploy/k8s
APP_NAMESPACE := metrics
MONITORING_NAMESPACE := monitoring
REDIS_CHART := deploy/redis/redis-20.8.0.tgz
REDIS_VALUES := deploy/redis/values.yaml
LOADTEST_BASE_URL ?= http://host.docker.internal:8080
LOADTEST_RATE ?= 500
LOADTEST_DURATION ?= 5m

# gci установлен в GOPATH/bin, которого может не быть в PATH.
GCI := $(shell go env GOPATH)/bin/gci

help:
	@echo "Доступные команды:"
	@echo "  make build       - собрать бинарник в bin/"
	@echo "  make run         - запустить сервис из исходников"
	@echo "  make serve       - собрать и запустить бинарник"
	@echo "  make test        - запустить тесты с race detector"
	@echo "  make fmt         - отформатировать код через gofumpt"
	@echo "  make vet         - проверить код через go vet"
	@echo "  make lint        - форматирование, импорты и golangci-lint"
	@echo "  make tidy        - обновить go.mod и go.sum"
	@echo "  make docker-build - собрать Docker-образ"
	@echo "  make docker-up   - поднять стек в Docker"
	@echo "  make docker-down - остановить стек"
	@echo "  make loadtest    - прогнать нагрузочный тест k6"
	@echo "  make pprof       - снять CPU-профиль через pprof"
	@echo "  make evaluate    - оценить точность на синтетике"
	@echo "  make ci          - lint, тесты и сборка"
	@echo "  make k8s-render  - отрендерить Kubernetes-манифесты"
	@echo "  make k8s-dry-run - проверить Kubernetes-манифесты"
	@echo "  make k8s-apply   - применить манифесты в кластере"
	@echo "  make k8s-delete  - удалить ресурсы из кластера"
	@echo "  make redis-install - установить Redis Helm-чартом"
	@echo "  make redis-delete  - удалить Redis Helm-релиз"
	@echo "  make monitoring-install - установить Prometheus и Grafana"
	@echo "  make monitoring-delete  - удалить monitoring stack"

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -trimpath -o bin/$(APP_NAME) $(CMD_PATH)

run:
	go run $(CMD_PATH)

serve: build
	./bin/$(APP_NAME)

test:
	go test ./... -race -count=1

fmt:
	gofumpt -w .

vet:
	go vet ./...

lint: tidy fmt
	$(GCI) write . --skip-generated -s standard -s default
	golangci-lint run --fix

ci: lint test build

tidy:
	go mod tidy

evaluate:
	go run ./cmd/evaluate

pprof:
	go tool pprof 'http://localhost:8080/debug/pprof/profile?seconds=30'

docker-build:
	docker build -t $(APP_NAME):local .

docker-up:
	docker compose -f $(COMPOSE_FILE) up -d --build

docker-down:
	docker compose -f $(COMPOSE_FILE) down

k8s-render:
	@kubectl kustomize $(K8S_DIR)

k8s-dry-run:
	kubectl apply -k $(K8S_DIR) --dry-run=client

k8s-apply: redis-install
	kubectl apply -k $(K8S_DIR)

k8s-delete: redis-delete
	kubectl delete -k $(K8S_DIR)

redis-install:
	kubectl create namespace $(APP_NAMESPACE) --dry-run=client -o yaml | kubectl apply -f -
	helm upgrade --install redis $(REDIS_CHART) -n $(APP_NAMESPACE) -f $(REDIS_VALUES) --wait --timeout 5m

redis-delete:
	helm uninstall redis -n $(APP_NAMESPACE) || true

monitoring-install:
	helm repo add prometheus-community https://prometheus-community.github.io/helm-charts || true
	helm repo add grafana https://grafana.github.io/helm-charts || true
	helm repo update prometheus-community grafana
	kubectl create namespace $(MONITORING_NAMESPACE) --dry-run=client -o yaml | kubectl apply -f -
	kubectl create configmap grafana-dashboards -n $(MONITORING_NAMESPACE) --from-file=deploy/monitoring/dashboards/ --dry-run=client -o yaml | kubectl apply -f -
	helm upgrade --install prometheus prometheus-community/prometheus --version 31.0.2 -n $(MONITORING_NAMESPACE) -f deploy/monitoring/prometheus-values.yaml --wait --timeout 5m
	helm upgrade --install grafana grafana/grafana --version 10.5.15 -n $(MONITORING_NAMESPACE) -f deploy/monitoring/grafana-values.yaml --wait --timeout 5m

monitoring-delete:
	helm uninstall grafana -n $(MONITORING_NAMESPACE) || true
	helm uninstall prometheus -n $(MONITORING_NAMESPACE) || true
	kubectl delete namespace $(MONITORING_NAMESPACE) --ignore-not-found

loadtest:
	BASE_URL=$(LOADTEST_BASE_URL) RATE=$(LOADTEST_RATE) DURATION=$(LOADTEST_DURATION) docker compose -f $(COMPOSE_FILE) --profile loadtest run --rm loadtest
