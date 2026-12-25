# API

Every call but `GET /health` needs the header `X-Api-Key`. Bodies are JSON. An
error is `{"error": "..."}`.

| Call | What it does |
|---|---|
| `GET /parcels?state=&courier=&before=&limit=` | Parcels, the newest first. `before` is the `id` of the last parcel of the page before |
| `POST /parcels` | A new parcel: `number`, `recipient`, `address`, `grams` |
| `GET /parcels/{number}` | One parcel with its `events` |
| `POST /parcels/{number}/state` | The next state: `state`, and `courier_id` for `on_the_way` |
| `GET /couriers` | Couriers, with the number of parcels each has with them |
| `POST /couriers` | A new courier: `name`, `phone` |

## States

`accepted` → `sorted` → `on_the_way` → `delivered`. A parcel that was not
delivered goes back to `sorted`, or to `returned`.

## Webhook

When a parcel changes, its shop gets a `POST` with `number`, `state` and `at`.
Any answer below 300 is taken as received; otherwise it is sent up to two more
times.
