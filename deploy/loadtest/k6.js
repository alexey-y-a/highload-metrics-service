import http from 'k6/http';
import { check } from 'k6';

// Адрес сервиса. По умолчанию k6 в Docker ходит на хост через host.docker.internal.
const BASE_URL = __ENV.BASE_URL || 'http://host.docker.internal:8080';
const RATE = Number(__ENV.RATE || 1500);
const DURATION = __ENV.DURATION || '3m';
const DEVICES = Number(__ENV.DEVICES || 20);

export const options = {
  scenarios: {
    ingest: {
      executor: 'constant-arrival-rate',
      rate: RATE,
      timeUnit: '1s',
      duration: DURATION,
      preAllocatedVUs: Math.max(20, Math.ceil(RATE / 10)),
      maxVUs: Math.max(100, RATE * 2),
      gracefulStop: '10s',
    },
  },
  thresholds: {
    http_req_duration: ['p(95)<50'],
    http_req_failed: ['rate<0.01'],
    checks: ['rate>0.99'],
  },
};

function randomInt(min, max) {
  return Math.floor(Math.random() * (max - min + 1)) + min;
}

export default function () {
  const device = `load-device-${randomInt(0, DEVICES - 1)}`;

  const payload = JSON.stringify({
    device_id: device,
    timestamp: new Date().toISOString(),
    cpu: randomInt(0, 100),
    rps: randomInt(50, 500),
  });

  const response = http.post(`${BASE_URL}/api/v1/metrics`, payload, {
    headers: { 'Content-Type': 'application/json' },
    tags: { endpoint: 'ingest' },
  });

  check(response, {
    'status is 201': (r) => r.status === 201,
  });
}
