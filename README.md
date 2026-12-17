## API Endpoints

| Method | Endpoint | Success Code |
|--------|----------|--------------|
| GET | /api/v1/health | 200 |
| GET | /api/v1/dishes | 200 |
| GET | /api/v1/dishes/{id} | 200 |
| GET | /api/v1/menu | 200 |
| GET | /api/v1/menu/{id} | 200 |
| POST | /api/v1/orders | 201 |
| GET | /api/v1/orders | 200 |
| GET | /api/v1/orders/{id} | 200 |
| PATCH | /api/v1/orders/{id} | 200 |

The health endpoint returns plain text `ok`. Other success responses use `{"data": ...}`. Both `/api/v1/menu` and `/api/v1/dishes` expose the menu. Errors use `{"error":{"message":"...","request_id":"..."}}`; validation failures return 422 and include a `fields` object keyed by JSON field name.

Malformed JSON and unknown fields return 400. Valid JSON with invalid values (such as an invalid TeleBirr number, an unserved area, or an unknown dish ID) returns 422. Missing resources return 404, and invalid order-status transitions return 409. Unexpected server errors return a generic 500 response and are logged.

Order phone numbers are normalised before validation; for example, `+251 911 223344` is stored as `0911223344`. Order requests require a served area, between 1 and 50 unique dish IDs, and a valid Ethiopian mobile number.

## Middleware

Requests pass through panic recovery, request ID assignment, access logging, security headers, CORS, and then routing. Each response includes an `X-Request-Id`; request logs include the method, path, status, duration, and request ID.

Set `CORS_ALLOWED_ORIGINS` to a comma-separated list of exact origins, for example `http://localhost:3000,https://addiseats.et`. Origins not on the list receive no `Access-Control-Allow-Origin` header. Allowed preflight requests return 204.

## Logging and API docs

Logs are written to stdout with `log/slog`. `APP_ENV=development` uses readable text logs at Debug level; other environments use JSON logs at Info level. Request logs include the request ID, method, path, status, duration, and response size. Health-check requests are omitted. Error responses include the matching `request_id`; server errors include structured error details and a stack trace in logs only.

Swagger UI is available at `http://localhost:8080/swagger/`, and its generated specification at `/swagger/doc.json`. Regenerate the committed docs after changing annotations with:

```bash
go install github.com/swaggo/swag/cmd/swag@v1.16.6
swag init -g cmd/api/main.go -o docs --parseInternal
```

## Run

```bash
go run ./cmd/api
```

The server listens on `http://localhost:8080`. Order storage is in memory and resets when the process restarts.