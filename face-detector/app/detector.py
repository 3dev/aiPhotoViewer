import logging
import os
import threading
import time
from typing import Any, Dict, List, Optional, Tuple

import cv2
import numpy as np

from app.config import Settings

logger = logging.getLogger("face-detector")


def l2_normalize(vec: np.ndarray) -> List[float]:
    """Returns an L2-normalized 1D float list rounded to 6 decimal places."""
    arr = np.asarray(vec, dtype=np.float32).reshape(-1)
    if arr.size == 0:
        return []
    norm = float(np.linalg.norm(arr))
    if norm == 0.0:
        return []
    return [round(float(v / norm), 6) for v in arr]


def normalize_and_sort_faces(
    raw_faces: Any,
    img_width: int,
    img_height: int,
    embeddings: Optional[List[List[float]]] = None,
) -> List[Dict[str, Any]]:
    """Clamps pixel bboxes to image bounds, normalizes to [0..1], preserves aligned embeddings, and sorts deterministically."""
    if raw_faces is None or img_width <= 0 or img_height <= 0:
        return []

    results: List[Dict[str, Any]] = []
    for idx, row in enumerate(raw_faces):
        x, y, w, h = float(row[0]), float(row[1]), float(row[2]), float(row[3])
        confidence = float(row[14])

        x1 = max(0.0, min(float(img_width), x))
        y1 = max(0.0, min(float(img_height), y))
        x2 = max(0.0, min(float(img_width), x + w))
        y2 = max(0.0, min(float(img_height), y + h))
        clamped_w = x2 - x1
        clamped_h = y2 - y1
        if clamped_w <= 0.0 or clamped_h <= 0.0:
            continue

        entry: Dict[str, Any] = {
            "bbox": {
                "x": round(x1 / img_width, 6),
                "y": round(y1 / img_height, 6),
                "w": round(clamped_w / img_width, 6),
                "h": round(clamped_h / img_height, 6),
            },
            "confidence": round(max(0.0, min(1.0, confidence)), 6),
        }
        if embeddings is not None and idx < len(embeddings) and embeddings[idx]:
            entry["embedding"] = embeddings[idx]
        results.append(entry)

    # Sort left-to-right, grouping faces on roughly the same vertical row together.
    results.sort(key=lambda f: (round(f["bbox"]["y"], 1), f["bbox"]["x"]))
    return results


def downscale_image(image: np.ndarray, max_edge: int) -> Tuple[np.ndarray, int, int]:
    """Proportionally downscales image when its longest edge exceeds max_edge."""
    h, w = image.shape[:2]
    longest = max(w, h)
    if max_edge <= 0 or longest <= max_edge:
        return image, w, h
    scale = max_edge / float(longest)
    new_w = max(1, int(round(w * scale)))
    new_h = max(1, int(round(h * scale)))
    resized = cv2.resize(image, (new_w, new_h), interpolation=cv2.INTER_AREA)
    return resized, new_w, new_h


class YuNetDetector:
    """Thread-safe wrapper around OpenCV FaceDetectorYN (YuNet) + FaceRecognizerSF (SFace)."""

    def __init__(self, settings: Settings) -> None:
        self._settings = settings
        self._lock = threading.Lock()
        self._detector = cv2.FaceDetectorYN.create(
            model=settings.model_path,
            config="",
            input_size=(320, 320),
            score_threshold=settings.score_threshold,
            nms_threshold=settings.nms_threshold,
            top_k=settings.top_k,
        )
        self._recognizer = None
        if settings.recognizer_model_path and os.path.exists(settings.recognizer_model_path):
            self._recognizer = cv2.FaceRecognizerSF.create(
                model=settings.recognizer_model_path,
                config="",
            )
            logger.info("SFace recognizer loaded from %s", settings.recognizer_model_path)
        else:
            logger.warning(
                "SFace model not found at %s; face embeddings disabled",
                settings.recognizer_model_path,
            )

    @property
    def recognizer_loaded(self) -> bool:
        return self._recognizer is not None

    def detect_bytes(self, payload: bytes) -> Dict[str, Any]:
        if not payload:
            raise ValueError("empty image payload")
        arr = np.frombuffer(payload, dtype=np.uint8)
        image = cv2.imdecode(arr, cv2.IMREAD_COLOR)
        if image is None:
            raise ValueError("unable to decode image")
        return self.detect_image(image)

    def detect_image(self, image: np.ndarray) -> Dict[str, Any]:
        orig_h, orig_w = image.shape[:2]
        scaled, scaled_w, scaled_h = downscale_image(image, self._settings.max_edge)

        start = time.perf_counter()
        embeddings: Optional[List[List[float]]] = None
        with self._lock:
            self._detector.setInputSize((scaled_w, scaled_h))
            _, raw_faces = self._detector.detect(scaled)
            if raw_faces is not None and self._recognizer is not None:
                embeddings = []
                for row in raw_faces:
                    aligned = self._recognizer.alignCrop(scaled, row)
                    feat = self._recognizer.feature(aligned)
                    embeddings.append(l2_normalize(feat))
        elapsed_ms = int((time.perf_counter() - start) * 1000)

        faces = normalize_and_sort_faces(raw_faces, scaled_w, scaled_h, embeddings=embeddings)
        return {
            "width": orig_w,
            "height": orig_h,
            "inference_ms": elapsed_ms,
            "faces": faces,
        }
