# Highload Metrics Service

[![CI](https://github.com/alexey-y-a/highload-metrics-service/actions/workflows/ci.yml/badge.svg)](https://github.com/alexey-y-a/highload-metrics-service/actions/workflows/ci.yml)

Высоконагруженный сервис на Go для приёма и статистического анализа потоковых метрик IoT-устройств.

## Что делает сервис

- принимает метрики устройств по HTTP: `device_id`, `timestamp`, `cpu`, `rps`;
- хранит окно последних 50 событий по каждому устройству;
- считает rolling average и стандартное отклонение;
- детектирует аномалии по z-score при `|z| > 2`;
- кэширует последние метрики и результаты анализа в Redis;
- публикует метрики Prometheus;
- разворачивается в Kubernetes (Kind или Minikube) с HPA и NGINX Ingress.

Kafka не используется: достаточно HTTP-приёма и Redis-кэша. Аналитика реализована на чистом Go, без внешних ML-библиотек.

## Стек

- Go 1.27
- Redis 7
- Prometheus, Grafana, Alertmanager
- Docker, Kubernetes (Kind/Minikube), NGINX Ingress, HPA
- logrus, prometheus/client_golang, go-redis

## Эндпоинты

| Метод | Путь | Назначение |
|---|---|---|
| POST | `/api/v1/metrics` | приём метрики и расчёт статистики |
| GET | `/analyze?device_id=...` | последний результат анализа |
| GET | `/api/v1/metrics/latest?device_id=...` | последняя метрика из Redis или памяти |
| GET | `/metrics` | метрики Prometheus |
| GET | `/healthz` | проверка живости |

## Архитектура

```mermaid
flowchart LR
    Client[IoT / load generator] --> Ingress[NGINX Ingress]
    Ingress --> Service[Service]
    Service --> Pod1[Go pod 1]
    Service --> Pod2[Go pod 2]
    Pod1 --> Redis[(Redis)]
    Pod2 --> Redis
    Pod1 --> Prom[Prometheus]
    Pod2 --> Prom
    Prom --> Grafana[Grafana]
    HPA[HPA: CPU 70%] -.-> Pod1
    HPA -.-> Pod2
```

## Быстрый старт

```bash
make run

curl -s http://localhost:8080/metrics | grep analytics_
```

## Docker

```bash
make docker-build
docker images highload-metrics-service
make docker-up
curl http://localhost:8080/healthz
make docker-down
```

## Kubernetes

```bash
make k8s-render >/tmp/metrics-k8s.yaml
make redis-install
kubectl apply -k deploy/k8s
kubectl get pods -n metrics
kubectl get svc -n metrics
kubectl get hpa -n metrics
kubectl get ingress -n metrics
```

## Локальный Kind-кластер

```bash
kind create cluster --name metrics --config kind-config.yaml
kubectl config use-context kind-metrics

kubectl apply -f https://raw.githubusercontent.com/kubernetes/ingress-nginx/controller-v1.11.3/deploy/static/provider/kind/deploy.yaml
kubectl wait --namespace ingress-nginx --for=condition=ready pod \
  --selector=app.kubernetes.io/component=controller --timeout=240s

kubectl apply -f https://github.com/kubernetes-sigs/metrics-server/releases/latest/download/components.yaml
kubectl patch deployment metrics-server -n kube-system --type='json' \
  -p='[{"op":"add","path":"/spec/template/spec/containers/0/args/-","value":"--kubelet-insecure-tls"}]'
kubectl wait --namespace kube-system --for=condition=ready pod \
  --selector=k8s-app=metrics-server --timeout=180s

kind load docker-image highload-metrics-service:local --name metrics
make redis-install
kubectl apply -k deploy/k8s

kubectl wait -n metrics --for=condition=ready pod -l app.kubernetes.io/name=redis --timeout=180s
kubectl wait -n metrics --for=condition=ready pod -l app=metrics-service --timeout=180s

kubectl get pods -n metrics -o wide
kubectl get svc -n metrics
kubectl get hpa -n metrics
kubectl get ingress -n metrics
```

## Мониторинг

```bash
make monitoring-install
kubectl get pods -n monitoring
```

Prometheus:

```bash
kubectl port-forward -n monitoring svc/prometheus-server 9090:80
```

Открой `http://localhost:9090`, проверь `Status -> Targets`: поды `metrics-service` должны быть `UP`, а в `Alerts` - правило `HighAnomalyRate`.

Grafana:

```bash
kubectl port-forward -n monitoring svc/grafana 3000:80
```

Открой `http://localhost:3000`, логин `admin`, пароль `admin`. Дашборды:

- `Metrics Service - Overview`;
- `Metrics Service - Analytics`;
- `Metrics Service - Cache`.

Alertmanager:

```bash
kubectl port-forward -n monitoring svc/prometheus-alertmanager 9093:9093
```

Открой `http://localhost:9093`. Правило `HighAnomalyRate` срабатывает, когда `analytics_anomalies_total` превышает 5 аномалий в минуту в течение 1 минуты.

Удалить monitoring stack:

```bash
make monitoring-delete
```

## Нагрузочный тест

k6 генерирует поток метрик со случайным CPU по 20 устройствам и проверяет, что p95 latency меньше 50 мс.

```bash
make loadtest
```

Параметры:

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `LOADTEST_BASE_URL` | `http://host.docker.internal:8080` | адрес Ingress |
| `LOADTEST_RATE` | `500` | запросов в секунду |
| `LOADTEST_DURATION` | `5m` | длительность теста |

Пример:

```bash
make loadtest LOADTEST_RATE=1500 LOADTEST_DURATION=3m
```

HPA: min 2, max 5, целевая загрузка CPU 70%. Во время теста HPA масштабирует `metrics-service`:

```bash
kubectl get hpa -n metrics -w
kubectl get pods -n metrics -w
```

## Переменные окружения

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `SERVER_HOST` | `0.0.0.0` | адрес прослушивания |
| `SERVER_PORT` | `8080` | порт HTTP-сервера |
| `READ_HEADER_TIMEOUT` | `3s` | таймаут чтения заголовков |
| `SHUTDOWN_TIMEOUT` | `10s` | таймаут graceful shutdown |
| `LOG_LEVEL` | `info` | уровень logrus |
| `LOG_FORMAT` | `text` | формат логов: `text` или `json` |
| `ANALYTICS_WORKERS` | `4` | число шардов analyzer |
| `ANALYTICS_WINDOW_SIZE` | `50` | размер окна |
| `ANALYTICS_Z_THRESHOLD` | `2.0` | порог аномалии в сигмах |
| `REDIS_ADDR` | `localhost:6379` | адрес Redis |
| `REDIS_PASSWORD` | пусто | пароль Redis |
| `REDIS_DB` | `0` | номер базы Redis |
| `CACHE_TTL` | `5m` | TTL Snapshot в кэше |

Файл `.env` не обязателен. В Kubernetes значения приходят из ConfigMap и Secret.

## Доменная модель

Метрика: `device_id`, `timestamp`, `cpu`, `rps`.

Правила:

- `device_id` - от 1 до 64 символов, латиница, цифры, `-`, `_`, `.`;
- `timestamp` не может быть нулевым;
- `cpu` - от 0 до 100;
- `rps` не может быть отрицательным.

## Аналитика

Окно хранит последние 50 значений. Для каждого нового события:

- `rolling average` - среднее по предыдущим значениям;
- `stddev` - стандартное отклонение по предыдущим значениям;
- `z-score` - `(value - mean) / stddev`;
- аномалия - `|z| > 2`.

Если в окне меньше двух значений или `stddev = 0`, z-score равен 0.

## Analyzer

Метрики шардируются по `device_id` между N горутинами. Каждый шард владеет окнами своих устройств, поэтому мьютексы на окна не нужны. Последний `Snapshot` хранится в `sync.Map` и будет отдаваться через `/analyze`.

## API

| Метод | Путь | Назначение |
|---|---|---|
| POST | `/api/v1/metrics` | приём метрики и расчёт статистики |
| GET | `/analyze?device_id=...` | последний результат анализа |
| GET | `/healthz` | проверка живости |
| GET | `/metrics` | метрики Prometheus |
| GET | `/api/v1/metrics/latest?device_id=...` | последний Snapshot из Redis или памяти |

Пример:

```bash
curl -X POST http://localhost:8080/api/v1/metrics \
  -H 'Content-Type: application/json' \
  -d '{"device_id":"sensor-1","timestamp":"2026-12-02T12:00:00Z","cpu":42,"rps":100}'

curl 'http://localhost:8080/analyze?device_id=sensor-1'
```

## Метрики

`GET /metrics` отдаёт:

- `http_requests_total{method,path,status}`;
- `http_request_duration_seconds{method,path}`;
- `metrics_ingested_total{device_id}`;
- `analytics_anomalies_total{device_id}`;
- `analytics_rolling_average{device_id}`;
- `analytics_stddev{device_id}`;
- `analytics_zscore{device_id}`;
- `analytics_window_size{device_id}`;
- `analytics_sample_count{device_id}`.

Пути нормализуются: `/api/v1/metrics`, `/api/v1/metrics/latest`, `/analyze`, `/healthz`, `/metrics`. Остальные помечаются как `unknown`, чтобы не раздувать кардинальность.

## Кэширование

Последний `Snapshot` хранится в Redis по ключу `snapshot:<device_id>` с TTL из `CACHE_TTL`.

`GET /api/v1/metrics/latest`:

- сначала читает Redis;
- при попадании возвращает `X-Cache: HIT`;
- при промахе берёт Snapshot из analyzer, записывает его в Redis и возвращает `X-Cache: MISS`;
- если Redis недоступен, используется Noop-кэш и сервис продолжает работать.

Redis устанавливается Helm-чартом `bitnami/redis` 20.8.0 из локального архива `deploy/redis/redis-20.8.0.tgz`. Используется standalone-режим, без пароля, с `--maxmemory 128mb` и `--maxmemory-policy allkeys-lru`.

## Статус

Реализация ведётся по шагам.
- Шаг 1: создан репозиторий и README.
- Шаг 2: добавлены Go-модуль, Makefile, HTTP-сервер и `/healthz`.
- Шаг 3: добавлены config на cleanenv, logrus и таймауты сервера.
- Шаг 4: добавлены доменная модель Metric, валидация и линтер.
- Шаг 5: добавлено скользящее окно, rolling average и z-score.
- Шаг 6: добавлен шардированный analyzer на goroutines и channels.
- Шаг 7: добавлены HTTP-хендлеры, middleware, request ID, логирование и recover.
- Шаг 8: добавлены метрики Prometheus и endpoint `/metrics`.
- Шаг 9: добавлен Redis-кэш и endpoint `/api/v1/metrics/latest`.
- Шаг 10: добавлен CLI оценки точности на синтетических данных.
- Шаг 11: добавлены Dockerfile и docker-compose с Redis.
- Шаг 12: добавлены Kubernetes-манифесты: Deployment, Service, Redis, HPA и Ingress.
- Шаг 13: добавлен локальный Kind-кластер и initContainer wait-for-redis.
- Шаг 14: добавлены Prometheus, Grafana и три дашборда.
- Шаг 15: включён Alertmanager, добавлено правило HighAnomalyRate и нагрузочный тест k6.
- Шаг 16: добавлен GitHub Actions CI и финальная полировка.
- Шаг 17: HPA max 5, Redis Helm-чарт, pprof, eviction policy и нагрузка 500 RPS 5 минут.

## Оценка качества

```bash
make evaluate
```

## Документация

- `deploy/` - Dockerfile, docker-compose, Kubernetes-манифесты и мониторинг.
- `.github/workflows/ci.yml` - GitHub Actions CI.

## CI

Workflow `.github/workflows/ci.yml` запускается на push в `main` и `step_*`, на pull request и на теги `v*`.

- `test` - `go test ./... -race -count=1` и `go build ./...`;
- `lint` - `golangci-lint`;
- `manifests` - `kubectl kustomize` и `helm template` для Prometheus и Grafana;
- `docker` - сборка Docker-образа без push.

## Профилирование

Сервис публикует стандартные pprof-эндпоинты:

```bash
curl -s http://localhost:8080/debug/pprof/
curl -s -o cpu.pprof 'http://localhost:8080/debug/pprof/profile?seconds=30'
go tool pprof -top cpu.pprof
```

Эндпоинты доступны внутри кластера и через port-forward. Ingress их не публикует.

## Проверки

```bash
make test
make lint
make build
```
