import numpy as np
import pytest
from fastapi.testclient import TestClient

from app import main as app_main
from app.detector import downscale_image, l2_normalize, normalize_and_sort_faces


class FakeDetector:
    recognizer_loaded = True

    def detect_bytes(self, payload: bytes):
        if payload == b"bad":
            raise ValueError("unable to decode image")
        if not payload:
            raise ValueError("empty image payload")
        return {
            "width": 1000,
            "height": 800,
            "inference_ms": 12,
            "faces": [
                {
                    "bbox": {"x": 0.1, "y": 0.2, "w": 0.2, "h": 0.25},
                    "confidence": 0.95,
                    "embedding": [0.6, 0.8],
                }
            ],
        }


def test_l2_normalize():
    vec = l2_normalize(np.array([[3.0, 4.0]], dtype=np.float32))
    assert len(vec) == 2
    assert vec[0] == pytest.approx(0.6, rel=1e-5)
    assert vec[1] == pytest.approx(0.8, rel=1e-5)
    assert l2_normalize(np.zeros((1, 128), dtype=np.float32)) == []
    assert l2_normalize(np.array([], dtype=np.float32)) == []


def test_normalize_and_sort_faces_clamps_sorts_and_preserves_embeddings():
    raw = [
        # Out-of-bounds right face on row 0.1
        [500, 80, 200, 120, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0.99],
        # Negative origin left face on row 0.1
        [-10, 85, 110, 100, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0.88],
        # Degenerate zero-width box should be skipped
        [50, 50, 0, 100, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0.9],
    ]
    embeddings = [
        [0.0, 1.0],
        [1.0, 0.0],
        [0.5, 0.5],
    ]
    faces = normalize_and_sort_faces(raw, 600, 1000, embeddings=embeddings)
    assert len(faces) == 2
    # Sorted left-to-right: left face ([1.0, 0.0]) moves to index 0
    assert faces[0]["bbox"]["x"] == 0.0
    assert faces[0]["bbox"]["w"] == pytest.approx(100 / 600, rel=1e-5)
    assert faces[0]["embedding"] == [1.0, 0.0]
    assert faces[1]["bbox"]["x"] == pytest.approx(500 / 600, rel=1e-5)
    assert faces[1]["bbox"]["w"] == pytest.approx(100 / 600, rel=1e-5)
    assert faces[1]["embedding"] == [0.0, 1.0]
    assert normalize_and_sort_faces(None, 600, 1000) == []


def test_downscale_image_preserves_aspect_ratio():
    small = np.zeros((400, 600, 3), dtype=np.uint8)
    out, w, h = downscale_image(small, 1280)
    assert (w, h) == (600, 400)
    assert out.shape == small.shape

    large = np.zeros((2560, 1280, 3), dtype=np.uint8)
    out2, w2, h2 = downscale_image(large, 1280)
    assert (w2, h2) == (640, 1280)
    assert out2.shape[:2] == (1280, 640)


def test_api_endpoints_with_fake_detector():
    app_main.detector_instance = FakeDetector()
    client = TestClient(app_main.app)

    r = client.get("/health")
    assert r.status_code == 200
    assert r.json()["model_loaded"] is True
    assert r.json()["recognizer_loaded"] is True

    r = client.post("/detect", files={"image": ("test.jpg", b"valid-bytes", "image/jpeg")})
    assert r.status_code == 200
    body = r.json()
    assert len(body["faces"]) == 1
    assert body["faces"][0]["confidence"] == 0.95
    assert body["faces"][0]["embedding"] == [0.6, 0.8]

    r = client.post("/detect", content=b"valid-raw-bytes")
    assert r.status_code == 200

    r = client.post("/detect", files={"image": ("bad.jpg", b"bad", "image/jpeg")})
    assert r.status_code == 400

    app_main.detector_instance = None
    r = client.post("/detect", content=b"anything")
    assert r.status_code == 503
