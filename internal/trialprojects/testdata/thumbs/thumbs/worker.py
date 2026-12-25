"""Takes jobs one by one and makes the copies."""

import logging
import signal
import time

import redis

from .config import Config
from .jobs import Jobs
from .resize import SIZES, BadPicture, shrink
from .storage import NotFound, Storage

log = logging.getLogger(__name__)


class Worker:
    def __init__(self, storage: Storage, jobs: Jobs, quality: int) -> None:
        self._storage = storage
        self._jobs = jobs
        self._quality = quality
        self._stopping = False

    def stop(self, *_args) -> None:
        self._stopping = True

    def run(self) -> None:
        if count := self._jobs.recover():
            log.info("%d jobs were not finished last time", count)
        while not self._stopping:
            try:
                picture_id = self._jobs.take()
                if picture_id:
                    self.work(picture_id)
                    self._jobs.done(picture_id)
            except redis.ConnectionError:
                log.warning("no connection to Redis, trying again in 5 seconds")
                time.sleep(5)

    def work(self, picture_id: str) -> None:
        start = time.monotonic()
        try:
            path = self._storage.original(picture_id)
            for size, longest in SIZES.items():
                with path.open("rb") as source:
                    copy = shrink(source, longest, self._quality)
                self._storage.save_copy(picture_id, size, copy)
        except NotFound:
            log.warning("picture %s is gone", picture_id)
        except BadPicture as error:
            log.warning("picture %s cannot be read: %s", picture_id, error)
        else:
            log.info("picture %s done in %.2f s", picture_id, time.monotonic() - start)


def main() -> None:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    config = Config.from_env()
    worker = Worker(Storage(config.storage), Jobs.connect(config.redis_url), config.quality)
    signal.signal(signal.SIGTERM, worker.stop)
    signal.signal(signal.SIGINT, worker.stop)
    worker.run()


if __name__ == "__main__":
    main()
