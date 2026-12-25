"""The HTTP side: takes pictures and gives their copies."""

import logging

from flask import Flask, abort, jsonify, request, send_file

from .config import Config
from .jobs import Jobs
from .resize import SIZES, BadPicture, check
from .storage import NotFound, Storage

log = logging.getLogger(__name__)


def create_app(config: Config | None = None, jobs: Jobs | None = None) -> Flask:
    config = config or Config.from_env()
    storage = Storage(config.storage)
    jobs = jobs or Jobs.connect(config.redis_url)

    app = Flask(__name__)
    app.config["MAX_CONTENT_LENGTH"] = config.max_bytes

    @app.get("/health")
    def health():
        return jsonify(status="ok", waiting=jobs.waiting())

    @app.post("/pictures")
    def add_picture():
        data = request.get_data()
        try:
            check(data)
        except BadPicture as error:
            log.info("refused a picture of %d bytes: %s", len(data), error)
            return jsonify(error="this is not a JPEG, PNG, WebP or GIF"), 415
        picture_id = storage.add(data)
        jobs.add(picture_id)
        return jsonify(id=picture_id), 202

    @app.get("/pictures/<picture_id>")
    def show_picture(picture_id: str):
        ready = storage.copies(picture_id)
        return jsonify(id=picture_id, ready=ready, done=len(ready) == len(SIZES))

    @app.get("/pictures/<picture_id>/<size>.webp")
    def show_copy(picture_id: str, size: str):
        if size not in SIZES:
            abort(404)
        path = storage.copy(picture_id, size)
        return send_file(path.resolve(), mimetype="image/webp", max_age=31536000)

    @app.errorhandler(NotFound)
    def not_found(_error):
        return jsonify(error="there is no such picture"), 404

    return app
