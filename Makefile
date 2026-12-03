# Цели, которые не являются файлами: Make выполняет их всегда.
.PHONY: help build run serve test fmt vet lint tidy evaluate docker-build docker-up docker-down k8s-render k8s-dry-run k8s-apply k8s-delete loadtest

APP_NAME := highload-metrics-service
CMD_PATH := ./cmd/api
COMPOSE_FILE := deploy/docker-compose.yml
K8S_DIR := deploy/k8s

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
	@echo "  make docker-up   - поднять стек в Docker (после step_011)"
	@echo "  make docker-down - остановить стек (после step_011)"
	@echo "  make loadtest    - прогнать нагрузочный тест (после step_016)"
	@echo "  make evaluate    - оценить точность на синтетике"
	@echo "  make docker-build - собрать Docker-образ"
	@echo "  make docker-up   - поднять стек в Docker"
	@echo "  make docker-down - остановить стек"
	@echo "  make k8s-render  - отрендерить Kubernetes-манифесты"
	@echo "  make k8s-dry-run - проверить Kubernetes-манифесты"
	@echo "  make k8s-apply   - применить манифесты в кластере"
	@echo "  make k8s-delete  - удалить ресурсы из кластера"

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

tidy:
	go mod tidy

evaluate:
	go run ./cmd/evaluate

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

k8s-apply:
	kubectl apply -k $(K8S_DIR)

k8s-delete:
	kubectl delete -k $(K8S_DIR)

loadtest:
	docker compose -f $(COMPOSE_FILE) --profile loadtest run --rm loadtest
