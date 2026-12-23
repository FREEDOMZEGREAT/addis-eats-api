## API Endpoints

| Method | Endpoint | Success Code |
|--------|----------|--------------|
| GET | /api/v1/health | 200 |
| POST | /api/v1/auth/login | 200 |
| POST | /api/v1/auth/refresh | 200 |
| GET | /api/v1/dishes | 200 |
| POST | /api/v1/dishes | 201 |
| GET | /api/v1/dishes/{id} | 200 |
| PATCH | /api/v1/dishes/{id} | 200 |
| GET | /api/v1/menu | 200 |
| GET | /api/v1/menu/{id} | 200 |
| POST | /api/v1/orders | 201 |
| GET | /api/v1/orders | 200 |
| GET | /api/v1/orders/{id} | 200 |
| PATCH | /api/v1/orders/{id} | 200 |

The health endpoint returns plain text `ok`. Other success responses use `{"data": ...}`. Both `/api/v1/menu` and `/api/v1/dishes` expose the menu. Errors use `{"error":{"message":"...","request_id":"..."}}`; validation failures return 422 and include a `fields` object keyed by JSON field name.

## Authorization matrix

| Endpoint | Public | Customer | Courier | Restaurant |
|---|---|---|---|---|
| GET `/api/v1/dishes` | Yes | Yes | Yes | Yes |
| POST `/api/v1/dishes` | No | 403 | 403 | Create own dishes |
| PATCH `/api/v1/dishes/{id}` | No | 403 | 403 | Update own dishes only |
| POST `/api/v1/orders` | No | Create | 403 | 403 |
| GET `/api/v1/orders` | No | Own orders | Assigned orders | Orders containing own dishes |
| GET `/api/v1/orders/{id}` | No | Own only | Assigned only | Orders containing own dishes |
| PATCH `/api/v1/orders/{id}` | No | Cancel own pending order | Update assigned order status | Accept/reject orders containing own dishes |

Authentication failures return 401; role-level refusals return 403. Requests for objects the caller cannot access return the same 404 response as a missing object, avoiding confirmation that another user's order or another restaurant's dish exists. Order collections are filtered in the store using identity from the verified token; clients cannot supply or widen the owner filter. Cancellation is only allowed while an order is `placed`. Restaurant decisions are `accepted` or `rejected`; assigned couriers move orders from `cooking` to `on_the_way` and then `delivered`.

Malformed JSON and unknown fields return 400. Valid JSON with invalid values (such as an invalid TeleBirr number, an unserved area, or an unknown dish ID) returns 422. Missing resources return 404, and invalid order-status transitions return 409. Unexpected server errors return a generic 500 response and are logged.

Order phone numbers are normalised before validation; for example, `+251 911 223344` is stored as `0911223344`. Order requests require a served area, between 1 and 50 unique dish IDs, and a valid Ethiopian mobile number.

## Middleware

Requests pass through panic recovery, request ID assignment, access logging, per-client rate limiting, security headers, CORS, and then routing. Each response includes an `X-Request-Id`; request logs include the method, path, status, duration, and request ID.

## Security

| Check | Status | Evidence / limitation |
| --- | --- | --- |
| Login brute force | Protected | Five login attempts per minute per client IP; excess requests return 429 with `Retry-After` and rate-limit headers. |
| Cross-user object access | Protected | Order and dish ownership checks return 404 for inaccessible objects. |
| PATCH mass assignment | Protected | Request structs accept only permitted fields; unknown JSON fields are rejected. |
| Oversized request bodies | Protected | Write handlers cap JSON bodies at 1 MiB. |
| Unbounded collection pages | Protected | Collection page sizes are clamped to 100. |
| Error verbosity | Protected | Client errors use generic messages; stack traces are logged only. |
| CORS whitelist | Protected | Origins are matched exactly against `CORS_ALLOWED_ORIGINS`; unlisted origins receive no allow-origin header. |
| Secrets | Partially protected | Startup fails without a sufficiently long `JWT_SECRET`; secrets must be injected through environment configuration. Rotation and automated secret scanning are not implemented. |
| Security headers | Protected | Responses include `nosniff`, `DENY`, and CORS responses vary by `Origin`. |

The API also applies a process-local token bucket of two requests per second with a burst of four, keyed by verified user ID or the client IP. Login has its own stricter IP-keyed bucket. Idle limiter entries are swept every minute after ten minutes without activity. Client IPs come from the network connection; `X-Forwarded-For` is deliberately not trusted. Limits are per process, so multiple instances need a shared limiter store to enforce a deployment-wide quota. HTTPS must be terminated by a trusted production proxy/load balancer; HSTS is intentionally not enabled until the public TLS deployment is in place. The body, page, CORS, authorization, and error checks above are covered by the existing handlers and middleware; see `go test ./...` for the automated checks.

Set `CORS_ALLOWED_ORIGINS` to a comma-separated list of exact origins, for example `http://localhost:3000,https://addiseats.et`. Origins not on the list receive no `Access-Control-Allow-Origin` header. Allowed preflight requests return 204.

## Logging and API docs

Logs are written to stdout with `log/slog`. `APP_ENV=development` uses readable text logs at Debug level; other environments use JSON logs at Info level. Request logs include the request ID, method, path, status, duration, and response size; authenticated requests also include the user ID and role. Health-check requests are omitted. Passwords and tokens are never logged. Error responses include the matching `request_id`; server errors include structured error details and a stack trace in logs only.

Swagger UI is available at `http://localhost:8080/swagger/`, and its generated specification at `/swagger/doc.json`. Regenerate the committed docs after changing annotations with:

```bash
go install github.com/swaggo/swag/cmd/swag@v1.16.6
swag init -g cmd/api/main.go -o docs --parseInternal
```

## Authentication

The API uses 15-minute HS256 access tokens and seven-day opaque refresh tokens. Refresh tokens are stored by SHA-256 hash and rotated on every successful refresh; a refresh token can be used only once. Login uses bcrypt password hashes, and failed logins return the same generic 401 for an unknown phone and a wrong password. Access tokens are verified with a pinned algorithm, issuer, audience, and required expiry. OAuth 2 is not implemented: current clients authenticate directly; revisit delegated OAuth if third-party clients need access.

Before starting the server, set `JWT_SECRET` to at least 32 bytes of randomly generated secret material. Seed one customer, courier, and restaurant through `SEED_CUSTOMER_PHONE`, `SEED_CUSTOMER_PASSWORD`, `SEED_COURIER_PHONE`, `SEED_COURIER_PASSWORD`, `SEED_RESTAURANT_PHONE`, and `SEED_RESTAURANT_PASSWORD`. Seed passwords must be 8–72 bytes. The user, dish, order, and refresh-token stores are in memory and reset on restart. The initial dishes belong to the seeded restaurant. Courier assignments are internal for now: there is no public assignment endpoint. Use HTTPS in deployment and do not commit secret values.

### Configure and run

```bash
export JWT_SECRET="<at-least-32-random-bytes>"
export SEED_CUSTOMER_PHONE="<customer-phone>"
export SEED_CUSTOMER_PASSWORD="<customer-password>"
export SEED_COURIER_PHONE="<courier-phone>"
export SEED_COURIER_PASSWORD="<courier-password>"
export SEED_RESTAURANT_PHONE="<restaurant-phone>"
export SEED_RESTAURANT_PASSWORD="<restaurant-password>"
go run ./cmd/api
```

Replace the placeholders with your own values before running the command.

Call `POST /api/v1/auth/login` with `{"phone":"...","password":"..."}` to receive an access token and refresh token. Send the access token as `Authorization: Bearer <access-token>` when creating or updating orders. `POST /api/v1/auth/refresh` accepts `{"refresh_token":"..."}` and returns a new pair; the old refresh token is invalidated. Authentication responses use `Cache-Control: no-store`. Never put tokens in URLs or logs; access tokens are readable by anyone holding them, so do not put personal or payment data in their claims. Treat client-side storage as a security decision: avoid persistent browser storage where possible.

The Swagger UI and specification remain publicly available. Protected operations are marked with Bearer authentication in the spec. Access-token role changes can take up to the remaining 15-minute token lifetime to take effect; this bounded revocation window is accepted for this service.

The server listens on `http://localhost:8080`. Menu, order, user, and refresh-token storage is in memory and resets when the process restarts.