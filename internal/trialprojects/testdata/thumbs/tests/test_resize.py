import io

import pytest
from PIL import Image

from thumbs.resize import BadPicture, check, shrink


def size_of(data):
    with Image.open(io.BytesIO(data)) as image:
        assert image.format == "WEBP"
        return image.size


@pytest.mark.parametrize(
    ("width", "height", "want"),
    [(800, 600, (160, 120)), (600, 800, (120, 160)), (100, 50, (100, 50))],
)
def test_the_longer_side_is_cut(picture, width, height, want):
    assert size_of(shrink(io.BytesIO(picture(width, height)), 160, 80)) == want


def test_a_picture_held_sideways_is_turned(picture):
    exif = Image.Exif()
    exif[0x0112] = 6
    assert size_of(shrink(io.BytesIO(picture(800, 600, exif=exif)), 160, 80)) == (120, 160)


@pytest.mark.parametrize("mode", ["L", "P", "RGBA"])
def test_other_color_modes(picture, mode):
    assert size_of(shrink(io.BytesIO(picture(kind="PNG", mode=mode)), 160, 80)) == (160, 120)


def test_what_is_no_picture():
    with pytest.raises(BadPicture):
        check(b"hello")
    with pytest.raises(BadPicture):
        shrink(io.BytesIO(b"hello"), 160, 80)
