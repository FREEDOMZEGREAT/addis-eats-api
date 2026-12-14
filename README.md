## API Endpoints

| Method | Endpoint | Success Code |
|--------|----------|--------------|
| GET | /api/v1/health | 200 |
| GET | /api/v1/menu | 200 |
| GET | /api/v1/menu/{id} | 200 |
| POST | /api/v1/orders | 201 |
| GET | /api/v1/orders | 200 |
| GET | /api/v1/orders/{id} | 200 |

The health endpoint returns plain text `ok`. Other success responses use `{"data": ...}` and errors use `{"error":{"message":"..."}}`. The original unversioned endpoints are also supported.

## Run

```bash
go run ./cmd/api
```

The server listens on `http://localhost:8080`. Order storage is in memory and resets when the process restarts.