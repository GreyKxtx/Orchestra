"""A queue of pictures to work on, kept in Redis."""

import redis

QUEUE = "thumbs:jobs"
RUNNING = "thumbs:running"


class Jobs:
    def __init__(self, client: redis.Redis) -> None:
        self._client = client

    @classmethod
    def connect(cls, url: str) -> "Jobs":
        return cls(redis.Redis.from_url(url, decode_responses=True))

    def add(self, picture_id: str) -> None:
        self._client.lpush(QUEUE, picture_id)

    def take(self, wait: int = 5) -> str | None:
        """Moves the oldest job to the running ones, waiting up to `wait` seconds."""
        return self._client.blmove(QUEUE, RUNNING, wait, "RIGHT", "LEFT")

    def done(self, picture_id: str) -> None:
        self._client.lrem(RUNNING, 1, picture_id)

    def recover(self) -> int:
        """Puts back what a worker left when it was stopped."""
        count = 0
        while self._client.lmove(RUNNING, QUEUE, "RIGHT", "RIGHT"):
            count += 1
        return count

    def waiting(self) -> int:
        return self._client.llen(QUEUE)
