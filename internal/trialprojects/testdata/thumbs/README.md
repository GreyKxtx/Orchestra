# thumbs

Takes a picture and makes small copies of it for a web page. The web part puts
the picture into storage and a job into Redis; a worker makes the copies.

```
POST /pictures            the picture as the body, answers {"id": "..."}
GET  /pictures/<id>       which copies are ready
GET  /pictures/<id>/<size>.webp
GET  /health
```

Sizes are `small` (160 px), `medium` (480 px) and `large` (1280 px), by the
longer side.

## Run

```
docker compose up --build
curl --data-binary @photo.jpg http://localhost:8000/pictures
```

## Develop

```
pip install -e ".[dev]"
pytest
ruff check .
```

## Settings

| Variable | Default | |
|---|---|---|
| `THUMBS_STORAGE` | `./data` | the folder with pictures |
| `THUMBS_REDIS_URL` | `redis://localhost:6379/0` | where jobs are kept |
| `THUMBS_MAX_BYTES` | `20000000` | the largest picture that is taken |
| `THUMBS_QUALITY` | `82` | quality of the copies, 1 to 100 |
