import logging
from contextlib import asynccontextmanager
from typing import Optional

from fastapi import FastAPI, HTTPException, Request, UploadFile, File

from app.config import Settings
from app.detector import YuNetDetector

settings = Settings()
logging.basicConfig(
    level=getattr(logging, settings.log_level.upper(), logging.INFO),
    format="%(asctime)s %(levelname)s %(name)s %(message)s",
)
logger = logging.getLogger("face-detector")

detector_instance: Optional[YuNetDetector] = None


def get_detector() -> YuNetDetector:
    if detector_instance is None:
        raise HTTPException(status_code=503, detail="model not loaded")
    return detector_instance


@asynccontextmanager
async def lifespan(app: FastAPI):
    global detector_instance
    if detector_instance is None:
        logger.info("loading YuNet model from %s", settings.model_path)
        detector_instance = YuNetDetector(settings)
        logger.info("YuNet model loaded successfully")
    yield


app = FastAPI(title="AI Photo Viewer Face Detector", lifespan=lifespan)


@app.get("/health")
async def health():
    return {
        "status": "ok",
        "model_loaded": detector_instance is not None,
        "recognizer_loaded": bool(
            detector_instance is not None and getattr(detector_instance, "recognizer_loaded", False)
        ),
    }


@app.post("/detect")
async def detect(request: Request, image: Optional[UploadFile] = File(default=None)):
    det = get_detector()
    if image is not None:
        payload = await image.read()
    else:
        payload = await request.body()

    try:
        result = det.detect_bytes(payload)
    except ValueError as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc
    except Exception as exc:
        logger.exception("face detection error")
        raise HTTPException(status_code=500, detail="detection failed") from exc

    return result
