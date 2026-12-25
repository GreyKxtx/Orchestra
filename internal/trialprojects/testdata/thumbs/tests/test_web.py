import pytest

from thumbs.config import Config
from thumbs.storage import Storage
from thumbs.web import create_app


@pytest.fixture
def client(tmp_path, jobs):
    config = Config(storage=tmp_path, redis_url="", max_bytes=100_000, quality=80)
    return create_app(config, jobs).test_client()


def test_a_picture_goes_into_the_queue(client, jobs, picture):
    answer = client.post("/pictures", data=picture())
    assert answer.status_code == 202
    assert jobs.added == [answer.json["id"]]

    shown = client.get(f"/pictures/{answer.json['id']}").json
    assert shown["ready"] == [] and not shown["done"]


def test_a_copy_is_given(client, tmp_path, picture):
    picture_id = client.post("/pictures", data=picture()).json["id"]
    assert client.get(f"/pictures/{picture_id}/small.webp").status_code == 404
    Storage(tmp_path).save_copy(picture_id, "small", b"copy")
    answer = client.get(f"/pictures/{picture_id}/small.webp")
    assert answer.data == b"copy" and answer.mimetype == "image/webp"


def test_refused(client, jobs):
    assert client.post("/pictures", data=b"hello").status_code == 415
    assert client.post("/pictures", data=b"0" * 100_001).status_code == 413
    assert client.get("/pictures/nothing").status_code == 404
    assert jobs.added == []
