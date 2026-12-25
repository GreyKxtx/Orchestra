"""Settings from the environment."""

import os
from dataclasses import dataclass
from pathlib import Path


@dataclass(frozen=True)
class Config:
    storage: Path
    redis_url: str
    max_bytes: int
    quality: int

    @classmethod
    def from_env(cls) -> "Config":
        config = cls(
            storage=Path(os.environ.get("THUMBS_STORAGE", "data")),
            redis_url=os.environ.get("THUMBS_REDIS_URL", "redis://localhost:6379/0"),
            max_bytes=int(os.environ.get("THUMBS_MAX_BYTES", "20000000")),
            quality=int(os.environ.get("THUMBS_QUALITY", "82")),
        )
        if not 1 <= config.quality <= 100:
            raise ValueError("THUMBS_QUALITY must be between 1 and 100")
        return config
