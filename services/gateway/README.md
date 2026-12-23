# arus-gateway (Go)

Stdlib-only reverse proxy in front of the Arus Node server. No external
modules, so it builds offline.

```bash
go build -o arus-gateway .
ARUS_UPSTREAM=http://127.0.0.1:3000 ARUS_GATEWAY_ADDR=:8080 ./arus-gateway
```

Flags override environment variables when set.

| Env | Flag | Default | Meaning |
| --- | --- | --- | --- |
| `ARUS_GATEWAY_ADDR` | `-addr` | `:8080` | Listen address |
| `ARUS_UPSTREAM` | `-upstream` | `http://127.0.0.1:3000` | Upstream server URL |
| `ARUS_RATE_LIMIT_RPS` | `-rps` | `20` | Sustained requests per second per client IP |
| `ARUS_RATE_LIMIT_BURST` | `-burst` | `40` | Burst size per client IP |

## Endpoints

- `GET /healthz` – liveness check. Returns
  `{"status":"ok","service":"arus-gateway"}` as JSON.
- `GET /metrics` – Prometheus metrics in text exposition format.
- Everything else is reverse proxied to the upstream server.

## Rate limiting

Requests are limited per client IP with a token bucket (`-rps` refill rate,
`-burst` capacity). Rejected requests get `429 Too Many Requests` with a JSON
body and a `Retry-After` header. `/healthz` and `/metrics` are exempt.

The bucket key is the TCP peer address (`RemoteAddr`); `X-Forwarded-For` is not
trusted. When running behind another proxy or load balancer, all traffic will
appear to come from that proxy's IP.

Idle buckets are swept every minute and dropped once they are full again, so
memory usage stays bounded by the number of recently active client IPs.

## Metrics

| Metric | Type | Description |
| --- | --- | --- |
| `arus_gateway_requests_total{status_class="2xx"}` | counter | Requests handled, by status class (`1xx`–`5xx`) |
| `arus_gateway_request_duration_seconds_sum` | summary | Total request duration in seconds |
| `arus_gateway_request_duration_seconds_count` | summary | Number of timed requests |
| `arus_gateway_rate_limited_total` | counter | Requests rejected by the rate limiter |

## Shutdown

`SIGINT` / `SIGTERM` trigger a graceful shutdown: the server stops accepting
connections and waits up to 10 seconds for in-flight requests to finish.

## Tests

```bash
gofmt -w .
go build ./...
go test ./...
```
