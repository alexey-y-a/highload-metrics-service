.PHONY: help build run test fmt vet tidy

APP_NAME := highload-metrics-service
CMD_PATH := ./cmd/api

help:
	@echo "Доступные команды:"
	@echo "  make build - собрать бинарник в bin/"
	@echo "  make run   - запустить сервис"
	@echo "  make test  - запустить тесты с race detector"
	@echo "  make fmt   - форматировать код"
	@echo "  make vet   - проверить код"
	@echo "  make tidy  - обновить go.mod и go.sum"

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -trimpath -o bin/$(APP_NAME) $(CMD_PATH)

run:
	go run $(CMD_PATH)

test:
	go test ./... -race -count=1

fmt:
	go fmt ./...

vet:
	go vet ./...

tidy:
	go mod tidy
