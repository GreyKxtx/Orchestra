import io

import pytest
from PIL import Image

from thumbs.storage import Storage


class FakeJobs:
    """The queue without Redis."""

    def __init__(self):
        self.added = []

    def add(self, picture_id):
        self.added.append(picture_id)

    def waiting(self):
        return len(self.added)


@pytest.fixture
def jobs():
    return FakeJobs()


@pytest.fixture
def storage(tmp_path):
    return Storage(tmp_path)


@pytest.fixture
def picture():
    """Makes a picture of the given size and format."""

    def make(width=800, height=600, kind="JPEG", mode="RGB", **options):
        out = io.BytesIO()
        Image.new(mode, (width, height), 128).save(out, kind, **options)
        return out.getvalue()

    return make
