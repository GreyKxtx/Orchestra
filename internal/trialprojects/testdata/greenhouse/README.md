# Greenhouse

Small boards in a greenhouse send temperature and humidity. The server keeps
the last two days and says when something is out of its range; the page shows it.

- `main.go`, `internal/` — the server, Go without libraries;
- `web/` — the page, TypeScript and Vite.

## Run

```
make dev
```

starts the server on port 8090 and the page on port 5174. For a real
installation `make build` puts the page into `web/dist`, and the server gives it
out itself:

```
GREENHOUSE_TOKEN=... ./greenhouse -addr :8090 -web web/dist
```

Boards send readings with the same token:

```
curl -H "Authorization: Bearer $GREENHOUSE_TOKEN" \
     -d '{"sensor":"north","temperature":21.5,"humidity":60}' \
     http://localhost:8090/api/readings
```

## Test

```
make test
```
