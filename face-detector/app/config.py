import os
from dataclasses import dataclass


@dataclass(frozen=True)
class Settings:
    model_path: str = os.getenv("MODEL_PATH", "/app/models/face_detection_yunet_2023mar.onnx")
    recognizer_model_path: str = os.getenv(
        "RECOGNIZER_MODEL_PATH",
        "/app/models/face_recognition_sface_2021dec.onnx",
    )
    score_threshold: float = float(os.getenv("SCORE_THRESHOLD", "0.75"))
    nms_threshold: float = float(os.getenv("NMS_THRESHOLD", "0.3"))
    top_k: int = int(os.getenv("TOP_K", "5000"))
    max_edge: int = int(os.getenv("MAX_EDGE", "1280"))
    log_level: str = os.getenv("LOG_LEVEL", "info")
