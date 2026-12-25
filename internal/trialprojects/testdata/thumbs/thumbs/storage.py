"""Pictures and their copies in a folder."""

import os
import re
import tempfile
import uuid
from pathlib import Path

_ID = re.compile(r"^[0-9a-f]{32}$")


class NotFound(Exception):
    """There is no such picture."""


class Storage:
    def __init__(self, root: Path) -> None:
        self._root = root

    def add(self, data: bytes) -> str:
        """Keeps a new picture and gives its id."""
        picture_id = uuid.uuid4().hex
        folder = self._folder(picture_id)
        folder.mkdir(parents=True)
        self._write(folder / "original", data)
        return picture_id

    def original(self, picture_id: str) -> Path:
        path = self._folder(picture_id) / "original"
        if not path.is_file():
            raise NotFound(picture_id)
        return path

    def save_copy(self, picture_id: str, size: str, data: bytes) -> None:
        self._write(self._folder(picture_id) / f"{size}.webp", data)

    def copy(self, picture_id: str, size: str) -> Path:
        path = self._folder(picture_id) / f"{size}.webp"
        if not path.is_file():
            raise NotFound(f"{picture_id}/{size}")
        return path

    def copies(self, picture_id: str) -> list[str]:
        """Names of the sizes that are ready."""
        folder = self.original(picture_id).parent
        return sorted(p.stem for p in folder.glob("*.webp"))

    def ids(self) -> list[str]:
        return sorted(p.parent.name for p in self._root.glob("*/*/original"))

    def _folder(self, picture_id: str) -> Path:
        if not _ID.match(picture_id):
            raise NotFound(picture_id)
        return self._root / picture_id[:2] / picture_id

    @staticmethod
    def _write(path: Path, data: bytes) -> None:
        # A reader must never see half a file.
        handle, temporary = tempfile.mkstemp(dir=path.parent)
        try:
            with os.fdopen(handle, "wb") as file:
                file.write(data)
            os.replace(temporary, path)
        except BaseException:
            os.unlink(temporary)
            raise
