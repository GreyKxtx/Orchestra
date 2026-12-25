"""Puts pictures that lack a copy back into the queue, after a new size was added."""

import argparse

from thumbs.config import Config
from thumbs.jobs import Jobs
from thumbs.resize import SIZES
from thumbs.storage import Storage


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dry-run", action="store_true", help="only say how many")
    args = parser.parse_args()

    config = Config.from_env()
    storage = Storage(config.storage)
    missing = [i for i in storage.ids() if set(storage.copies(i)) != set(SIZES)]
    print(f"{len(missing)} pictures lack a copy")
    if args.dry_run:
        return
    jobs = Jobs.connect(config.redis_url)
    for picture_id in missing:
        jobs.add(picture_id)


if __name__ == "__main__":
    main()
