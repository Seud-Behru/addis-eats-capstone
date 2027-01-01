# Addis Eats — Backend API

Food-delivery REST API connecting customers, restaurants, couriers, and operators in Addis Ababa, implemented according to [`docs/design.md`](docs/design.md).

## Architecture

```text
cmd/api/
  main.go         # Server bootstrap, config, seed data, 20s graceful shutdown
  routes.go       # /v1 route registration & middleware chain
  middleware.go   # Request ID, panic recovery, security headers, CORS, slog, JWT auth, rate limiting
  handlers.go     # REST, multipart upload, and WebSocket/SSE stream handlers
  helpers.go      # Strict JSON decoding (DisallowUnknownFields) and response helpers
  api_test.go     # Integration, RBAC, privacy, lifecycle, and concurrency tests
internal/
  user/           # User model, roles, Ethiopian phone validation
  menu/           # Dish model, validation, filtering
  order/          # Order model, lifecycle state machine, integer santim pricing
  complaint/      # Complaint model & validation
  auth/           # bcrypt hashing, HS256 JWT tokens, opaque refresh/stream tokens
  policy/         # RBAC and resource ownership checks
  store/          # Thread-safe in-memory store with defensive copies & token rotation
  upload/         # Dish image upload with magic-byte MIME check & size limits
  stream/         # Order event broker & RFC 6455 WebSocket upgrade helper
docs/
  design.md       # System design specification
  openapi.yaml    # OpenAPI 3.0 specification
```

## Quick Start

```bash
go run ./cmd/api
```

Environment variables (optional):
- `PORT` (default `8080`)
- `JWT_SECRET` (at least 16 bytes; generates an ephemeral random secret in dev if unset)
- `UPLOAD_DIR` (default `uploads`)
- `ALLOWED_ORIGIN` (default `http://localhost:3000`)

## Seeded Demo Accounts

All seeded accounts share the password `AddisEats2027!`:

| ID | Role | Phone |
|---|---|---|
| `cust-001` | `customer` | `+251911000001` |
| `cust-002` | `customer` | `+251911000002` |
| `rest-001` | `restaurant` | `+251911000010` |
| `rest-002` | `restaurant` | `+251911000020` |
| `cour-001` | `courier` | `+251911000030` |
| `op-001` | `operator` | `+251911000099` |

## Endpoints (`/v1`)

- `GET /v1/healthcheck` — Public health check
- `POST /v1/auth/login` — Authenticate and receive JWT + refresh token (rate-limited)
- `POST /v1/auth/refresh` — Rotate refresh token (old token is immediately revoked)
- `GET /v1/dishes` — List and filter dishes (`q`, `restaurant_id`, `is_fasting`, `available`, `max_price_santim`)
- `GET /v1/dishes/{id}` — Get a dish
- `POST /v1/dishes` — Create a dish (restaurant)
- `PATCH /v1/dishes/{id}` — Update a dish (owning restaurant)
- `POST /v1/dishes/{id}/image` — Upload JPEG/PNG/WebP image up to 5 MiB (owning restaurant)
- `POST /v1/orders` — Create an order with server-calculated integer santim totals (customer)
- `GET /v1/orders` — List role-scoped orders
- `GET /v1/orders/{id}` — Get order (returns `404` for unauthorized callers)
- `PATCH /v1/orders/{id}` — Transition order status (`pending → accepted → preparing → on_the_way → delivered`, or `pending → cancelled`)
- `GET /v1/orders/{id}/stream` — Real-time order updates via WebSocket (or SSE fallback)
- `POST /v1/complaints` — Submit a complaint for an accessible order

## Verification

```bash
go vet ./...
go test -v ./...
go build -o bin/addis-eats ./cmd/api
```

On systems with CGO/GCC and Make installed:
```bash
make verify
go test -race -v ./...
```
