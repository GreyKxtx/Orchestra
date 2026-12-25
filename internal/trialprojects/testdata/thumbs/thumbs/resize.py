"""The work on one picture."""

import io
from typing import BinaryIO

from PIL import Image, ImageOps, UnidentifiedImageError

SIZES = {"small": 160, "medium": 480, "large": 1280}

FORMATS = ("JPEG", "PNG", "WEBP", "GIF")


class BadPicture(Exception):
    """The file is not a picture that can be read."""


def check(data: bytes) -> None:
    """Raises BadPicture for what is not a picture of a known format."""
    try:
        with Image.open(io.BytesIO(data), formats=FORMATS) as image:
            image.verify()
    except (UnidentifiedImageError, OSError, SyntaxError, Image.DecompressionBombError) as error:
        raise BadPicture(str(error)) from error


def shrink(source: BinaryIO, longest: int, quality: int) -> bytes:
    """Gives the picture as WebP, its longer side at most `longest` pixels."""
    try:
        with Image.open(source, formats=FORMATS) as image:
            # Cameras write how the picture was held instead of turning it.
            upright = ImageOps.exif_transpose(image)
            upright.thumbnail((longest, longest), Image.Resampling.LANCZOS)
            if upright.mode not in ("RGB", "RGBA"):
                upright = upright.convert("RGBA" if "transparency" in upright.info else "RGB")
            out = io.BytesIO()
            upright.save(out, "WEBP", quality=quality)
            return out.getvalue()
    except (OSError, Image.DecompressionBombError) as error:
        raise BadPicture(str(error)) from error
