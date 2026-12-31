package model

import "time"

// BBox represents a normalized face bounding box in [0.0, 1.0].
type BBox struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// DetectedFace holds a detected face bounding box, confidence score, and optional SFace embedding.
type DetectedFace struct {
	BBox       BBox      `json:"bbox"`
	Confidence float64   `json:"confidence"`
	Embedding  []float64 `json:"embedding,omitempty"`
}

// PhotoUploadedEvent is consumed from NATS subject photos.uploaded.
type PhotoUploadedEvent struct {
	EventID     string    `json:"event_id"`
	OccurredAt  time.Time `json:"occurred_at"`
	PhotoID     string    `json:"photo_id"`
	UserID      string    `json:"user_id"`
	StoragePath string    `json:"storage_path"`
	Width       int       `json:"width"`
	Height      int       `json:"height"`
}

// PhotoScannedEvent is published to NATS subject photos.scanned.
type PhotoScannedEvent struct {
	EventID     string         `json:"event_id"`
	OccurredAt  time.Time      `json:"occurred_at"`
	PhotoID     string         `json:"photo_id"`
	UserID      string         `json:"user_id"`
	Status      string         `json:"status"` // "ok" or "failed"
	Error       *string        `json:"error,omitempty"`
	InferenceMS int            `json:"inference_ms"`
	Faces       []DetectedFace `json:"faces"`
}

// DetectorResponse matches the Python face-detector POST /detect JSON response.
type DetectorResponse struct {
	Width       int            `json:"width"`
	Height      int            `json:"height"`
	InferenceMS int            `json:"inference_ms"`
	Faces       []DetectedFace `json:"faces"`
}
