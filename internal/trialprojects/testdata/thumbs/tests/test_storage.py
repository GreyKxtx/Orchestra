import pytest

from thumbs.storage import NotFound


def test_add_and_read(storage):
    picture_id = storage.add(b"data")
    assert storage.original(picture_id).read_bytes() == b"data"
    assert storage.copies(picture_id) == []
    assert storage.ids() == [picture_id]


def test_copies(storage):
    picture_id = storage.add(b"data")
    storage.save_copy(picture_id, "small", b"1")
    storage.save_copy(picture_id, "small", b"2")
    assert storage.copies(picture_id) == ["small"]
    assert storage.copy(picture_id, "small").read_bytes() == b"2"


@pytest.mark.parametrize("picture_id", ["", "../../etc", "0" * 31, "0" * 32])
def test_unknown_ids(storage, picture_id):
    with pytest.raises(NotFound):
        storage.original(picture_id)
