# Rate Limiter — Go Expert Challenge

HTTP middleware that enforces per-IP and per-token request rate limits backed by Redis.

## How It Works

Two limiting strategies run in parallel:

| Strategy | Identifier | Header |
|----------|-----------|--------|
| IP-based | Client IP (or `X-Forwarded-For`) | — |
| Token-based | API token | `API_KEY` |

**Precedence rule**: when the `API_KEY` header is present, the token bucket is used exclusively — the IP bucket is ignored entirely. This means a token with a higher limit can make more requests than the IP-only limit, and a blocked IP can still make requests if it provides a valid token.

When a limit is exceeded the client is **blocked for the configured duration** — all requests from that key during the block window receive:

```
HTTP 429 Too Many Requests
you have reached the maximum number of requests or actions allowed within a certain time frame
```

## Configuration

All settings are read from environment variables (or a `.env` file in the project root).

| Variable | Default | Description |
|----------|---------|-------------|
| `MAX_REQUESTS_PER_SECOND_IP` | `10` | Max requests/second per IP address |
| `MAX_REQUESTS_PER_SECOND_TOKEN` | `100` | Max requests/second per API token |
| `BLOCK_DURATION_SECONDS` | `300` | How long a blocked client stays blocked (seconds) |
| `REDIS_HOST` | `localhost` | Redis hostname |
| `REDIS_PORT` | `6379` | Redis port |
| `REDIS_PASSWORD` | _(empty)_ | Redis password (leave empty for no auth) |

## Running the Application

```bash
# Start Redis + the rate-limited server (port 8080)
docker compose up --build
```

Test it:

```bash
# Should return 200 OK
curl -i http://localhost:8080/

# Use a token (subject to token limit instead of IP limit)
curl -i -H "API_KEY: my-token" http://localhost:8080/
```

## Running the Tests

Tests run inside Docker against a live server with tighter limits configured in `.env.test`:

```bash
docker compose --env-file .env.test --profile test up \
  --build --abort-on-container-exit --exit-code-from test
```

What the test suite covers:

1. **IP rate limiting** — succeeds up to the limit, 429 on the next request
2. **Token rate limiting** — same, for token-identified requests
3. **Token precedence over IP** — token continues working after the same IP is blocked
4. **Blocking persistence** — once blocked, every subsequent request in the window is 429
5. **Response body** — exact body text required by the spec

## Strategy Pattern for Persistence

The storage layer is decoupled from the limiter via the `storage.Storer` interface (`internal/storage/storage.go`):

```go
type Storer interface {
    IsBlocked(key string) (bool, error)
    Increment(key string, expiry time.Duration) (int64, error)
    Block(key string, duration time.Duration) error
}
```

To swap Redis for another backend (e.g., in-memory, Postgres, Memcached):
1. Create a new struct in `internal/storage/` that implements `Storer`
2. Instantiate it in `cmd/server/main.go` instead of `RedisStorage`

No changes are required in `limiter` or `middleware`.

## Project Structure

```
.
├── cmd/server/main.go              # Entry point — wires config, storage, limiter, middleware
├── internal/
│   ├── config/config.go            # Environment variable loading
│   ├── limiter/limiter.go          # Business logic (strategy-agnostic)
│   ├── middleware/ratelimit.go     # HTTP middleware (IP vs token routing)
│   └── storage/
│       ├── storage.go              # Storer interface (strategy contract)
│       └── redis.go                # Redis implementation
└── tests/integration_test.go      # Integration tests (run via Docker Compose)
```
