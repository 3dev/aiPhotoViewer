package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/3dev/face-scan/model"
	"github.com/go-resty/resty/v2"
	"github.com/google/uuid"
)

// ErrPermanentScan marks errors that should not be retried indefinitely by JetStream.
var ErrPermanentScan = errors.New("permanent scan error")

// FileReader abstracts reading image files from the shared volume.
type FileReader func(path string) ([]byte, error)

// ScanService reads normalized images from shared storage and invokes the Python face-detector via Resty.
type ScanService struct {
	storageRoot string
	detectorURL string
	client      *resty.Client
	readFile    FileReader
}

// NewScanService creates a new ScanService.
func NewScanService(storageRoot, detectorURL string, timeout time.Duration) *ScanService {
	client := resty.New().SetTimeout(timeout)
	return &ScanService{
		storageRoot: filepath.Clean(storageRoot),
		detectorURL: strings.TrimRight(detectorURL, "/"),
		client:      client,
		readFile:    os.ReadFile,
	}
}

// ScanPhoto reads the image referenced by event.StoragePath and calls POST /detect on face-detector.
func (s *ScanService) ScanPhoto(ctx context.Context, ev model.PhotoUploadedEvent) (*model.PhotoScannedEvent, error) {
	if ev.PhotoID == "" || ev.UserID == "" || ev.StoragePath == "" {
		return nil, fmt.Errorf("%w: missing required fields in uploaded event", ErrPermanentScan)
	}

	fullPath, err := s.safeJoin(ev.StoragePath)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPermanentScan, err)
	}

	imgBytes, err := s.readFile(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: image file not found: %v", ErrPermanentScan, err)
		}
		return nil, fmt.Errorf("read image failed: %w", err)
	}

	var detResp model.DetectorResponse
	req := s.client.R().
		SetContext(ctx).
		SetFileReader("image", filepath.Base(fullPath), bytes.NewReader(imgBytes)).
		SetResult(&detResp)

	resp, err := req.Post(s.detectorURL + "/detect")
	if err != nil {
		return nil, fmt.Errorf("face-detector request failed: %w", err)
	}
	if resp.StatusCode() == http.StatusBadRequest {
		return nil, fmt.Errorf("%w: detector rejected image: %s", ErrPermanentScan, resp.String())
	}
	if resp.IsError() {
		return nil, fmt.Errorf("face-detector returned status %d: %s", resp.StatusCode(), resp.String())
	}

	faces := detResp.Faces
	if faces == nil {
		faces = []model.DetectedFace{}
	}

	return &model.PhotoScannedEvent{
		EventID:     "evt_" + uuid.NewString(),
		OccurredAt:  time.Now().UTC(),
		PhotoID:     ev.PhotoID,
		UserID:      ev.UserID,
		Status:      "ok",
		InferenceMS: detResp.InferenceMS,
		Faces:       faces,
	}, nil
}

// BuildFailedEvent constructs a failed PhotoScannedEvent for permanent errors.
func BuildFailedEvent(ev model.PhotoUploadedEvent, reason string) *model.PhotoScannedEvent {
	return &model.PhotoScannedEvent{
		EventID:    "evt_" + uuid.NewString(),
		OccurredAt: time.Now().UTC(),
		PhotoID:    ev.PhotoID,
		UserID:     ev.UserID,
		Status:     "failed",
		Error:      &reason,
		Faces:      []model.DetectedFace{},
	}
}

func (s *ScanService) safeJoin(rel string) (string, error) {
	cleaned := filepath.Clean(rel)
	if filepath.IsAbs(cleaned) || strings.HasPrefix(cleaned, "..") {
		return "", errors.New("invalid storage path traversal")
	}
	full := filepath.Join(s.storageRoot, cleaned)
	if !strings.HasPrefix(full, s.storageRoot+string(filepath.Separator)) {
		return "", errors.New("resolved path escapes storage root")
	}
	return full, nil
}
