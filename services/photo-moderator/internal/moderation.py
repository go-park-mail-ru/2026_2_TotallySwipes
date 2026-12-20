import io
import os
import threading
import time
from contextlib import asynccontextmanager
from pathlib import Path

import cv2
import imagehash
import numpy as np
from fastapi import FastAPI, HTTPException, Request
from nudenet import NudeDetector
from PIL import Image, ImageOps, UnidentifiedImageError
from starlette.concurrency import run_in_threadpool

from internal.animal_detector import AnimalDetector


MAX_BYTES = 5 * 1024 * 1024
MAX_PIXELS = 12_000_000
HASH_SIZE = 8
BLOCKED_CLASSES = {
    "FEMALE_BREAST_EXPOSED",
    "FEMALE_GENITALIA_EXPOSED",
    "MALE_GENITALIA_EXPOSED",
    "ANUS_EXPOSED",
    "BUTTOCKS_EXPOSED",
}
Image.MAX_IMAGE_PIXELS = MAX_PIXELS


def load_image(data):
    try:
        with Image.open(io.BytesIO(data)) as original:
            if original.format not in {"JPEG", "PNG", "WEBP"}:
                raise HTTPException(415, "unsupported image format")

            if original.width * original.height > MAX_PIXELS:
                raise HTTPException(413, "image dimensions exceed limit")

            original.load()
            return ImageOps.exif_transpose(original).convert("RGB")
    except (UnidentifiedImageError, OSError, ValueError):
        raise HTTPException(400, "invalid image") from None
    except (Image.DecompressionBombError, Image.DecompressionBombWarning):
        raise HTTPException(413, "image dimensions exceed limit") from None


@asynccontextmanager
async def lifespan(app):
    cv2.setNumThreads(1)
    app.state.detector = NudeDetector(inference_resolution=320)
    app.state.slot = threading.BoundedSemaphore(1)
    app.state.threshold = float(os.getenv("NUDITY_THRESHOLD", "0.6"))
    app.state.hash_distance = int(os.getenv("PHASH_MAX_DISTANCE", "6"))
    app.state.animal_threshold = float(os.getenv("ANIMAL_THRESHOLD", "0.35"))

    if not 0 < app.state.animal_threshold <= 1:
        raise ValueError("ANIMAL_THRESHOLD must be greater than 0 and at most 1")

    model_path = os.getenv("ANIMAL_MODEL_PATH", str(Path(__file__).resolve().parents[1] / "models" / "nanodet.onnx"))
    app.state.animals = AnimalDetector(model_path, app.state.animal_threshold)

    if not 0 <= app.state.threshold <= 1:
        raise ValueError("NUDITY_THRESHOLD must be between 0 and 1")
    if not 0 <= app.state.hash_distance <= HASH_SIZE * HASH_SIZE:
        raise ValueError("PHASH_MAX_DISTANCE must be between 0 and 64")

    app.state.reference_hash = None
    reference = os.getenv("BLOCKED_IMAGE_PATH", "")
    if reference:
        with open(reference, "rb") as source:
            image = load_image(source.read(MAX_BYTES + 1))
        app.state.reference_hash = imagehash.phash(image, hash_size=HASH_SIZE)

    yield


app = FastAPI(lifespan=lifespan)


@app.get("/health")
def health():
    return {"status": "ok"}


def analyze(data):
    if not app.state.slot.acquire(blocking=False):
        raise HTTPException(503, "moderator is busy")

    try:
        started = time.perf_counter()
        image = load_image(data)
        animals = app.state.animals.detect(image)
        if animals:
            return {
                "allowed": False,
                "animal_detected": True,
                "animal_detections": animals,
                "animal_threshold": app.state.animal_threshold,
                "nudity_checked": False,
                "nudity_detected": False,
                "blocked_image_match": False,
                "phash_distance": None,
                "detections": [],
                "blocked_detections": [],
                "elapsed_ms": round((time.perf_counter() - started) * 1000, 2),
            }

        distance = None
        if app.state.reference_hash is not None:
            distance = int(imagehash.phash(image, hash_size=HASH_SIZE) - app.state.reference_hash)

        image.thumbnail((1280, 1280))
        pixels = cv2.cvtColor(np.asarray(image), cv2.COLOR_RGB2BGR)
        detections = app.state.detector.detect(pixels)
        blocked = [
            detection for detection in detections
            if detection["class"] in BLOCKED_CLASSES
            and detection["score"] >= app.state.threshold
        ]
        similar = distance is not None and distance <= app.state.hash_distance

        return {
            "allowed": not blocked and not similar,
            "animal_detected": False,
            "animal_detections": [],
            "animal_threshold": app.state.animal_threshold,
            "nudity_checked": True,
            "nudity_detected": bool(blocked),
            "blocked_image_match": similar,
            "phash_distance": distance,
            "nudity_threshold": app.state.threshold,
            "phash_max_distance": app.state.hash_distance,
            "blocked_detections": blocked,
            "detections": detections,
            "elapsed_ms": round((time.perf_counter() - started) * 1000, 2),
        }
    finally:
        app.state.slot.release()


@app.post("/analyze")
async def analyze_photo(request: Request):
    data = bytearray()
    async for chunk in request.stream():
        data.extend(chunk)
        if len(data) > MAX_BYTES:
            raise HTTPException(413, "image exceeds size limit")

    if not data:
        raise HTTPException(400, "empty image")

    return await run_in_threadpool(analyze, bytes(data))
