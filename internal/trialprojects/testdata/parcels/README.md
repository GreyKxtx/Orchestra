# Parcels

A small service that a warehouse uses to follow its parcels: who took a parcel,
where it is now, and when it was handed over. Shops ask it over HTTP, and it
tells them about changes by a webhook.

## Run

```bash
cp config.example.env .env
make run
```

The service listens on `PARCELS_ADDR` (`:8080` when it is not set) and keeps its
data in one SQLite file, `PARCELS_DB`.

## Check

```bash
make test
```

The calls are described in [docs/api.md](docs/api.md).
