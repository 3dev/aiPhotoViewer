package model

import (
	"strings"
	"time"
)

const (
	PhotoStatusScanning     = "scanning"
	PhotoStatusNeedsTagging = "needs_tagging"
	PhotoStatusReady        = "ready"
	PhotoStatusScanFailed   = "scan_failed"

	FaceStatusUntagged = "untagged"
	FaceStatusTagged   = "tagged"
	FaceStatusIgnored  = "ignored"

	FaceSourceDetected = "detected"
	FaceSourceManual   = "manual"
)

// NormalizeName trims, collapses whitespace runs, and lowercases a person name.
func NormalizeName(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(name)), " "))
}

// CleanDisplayName trims outer whitespace and collapses internal runs.
func CleanDisplayName(name string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(name)), " ")
}

// BBox represents a normalized face rectangle in [0.0, 1.0].
type BBox struct {
	X float64 `bson:"x" json:"x"`
	Y float64 `bson:"y" json:"y"`
	W float64 `bson:"w" json:"w"`
	H float64 `bson:"h" json:"h"`
}

// FaceSuggestion holds a visual face-recognition suggestion for an untagged face.
type FaceSuggestion struct {
	PersonID   string  `bson:"person_id" json:"person_id"`
	PersonName string  `bson:"person_name" json:"person_name"`
	Score      float64 `bson:"score" json:"score"`
}

// FaceVectorPoint represents a tagged face embedding indexed in Qdrant.
type FaceVectorPoint struct {
	FaceID     string
	UserID     string
	PhotoID    string
	PersonID   string
	PersonName string
	Embedding  []float64
}

// VectorMatch represents a single nearest-neighbor hit returned by the vector store.
type VectorMatch struct {
	FaceID     string
	PersonID   string
	PersonName string
	Score      float64
}

// Face represents a detected or manually drawn face region on a photo.
type Face struct {
	FaceID               string          `bson:"face_id" json:"face_id"`
	BBox                 BBox            `bson:"bbox" json:"bbox"`
	Confidence           float64         `bson:"confidence" json:"confidence"`
	Source               string          `bson:"source" json:"source"`
	Status               string          `bson:"status" json:"status"`
	PersonID             string          `bson:"person_id,omitempty" json:"person_id,omitempty"`
	PersonName           string          `bson:"person_name,omitempty" json:"person_name,omitempty"`
	PersonNameNormalized string          `bson:"person_name_normalized,omitempty" json:"person_name_normalized,omitempty"`
	Embedding            []float64       `bson:"embedding,omitempty" json:"-"`
	SuggestedPerson      *FaceSuggestion `bson:"suggested_person,omitempty" json:"suggested_person,omitempty"`
	UpdatedAt            time.Time       `bson:"updated_at" json:"updated_at"`
}

// Photo represents a user-owned photo document in photo_db.photos.
type Photo struct {
	ID               string     `bson:"_id" json:"id"`
	UserID           string     `bson:"user_id" json:"-"`
	OriginalFilename string     `bson:"original_filename" json:"original_filename"`
	StoragePath      string     `bson:"storage_path" json:"-"`
	ThumbnailPath    string     `bson:"thumbnail_path" json:"-"`
	ContentType      string     `bson:"content_type" json:"content_type"`
	FileSize         int64      `bson:"file_size" json:"file_size"`
	Width            int        `bson:"width" json:"width"`
	Height           int        `bson:"height" json:"height"`
	Status           string     `bson:"status" json:"status"`
	ScanError        *string    `bson:"scan_error,omitempty" json:"scan_error,omitempty"`
	Faces            []Face     `bson:"faces" json:"faces"`
	UntaggedCount    int        `bson:"untagged_count" json:"untagged_count"`
	Version          int64      `bson:"version" json:"version"`
	UploadedAt       time.Time  `bson:"uploaded_at" json:"uploaded_at"`
	ScannedAt        *time.Time `bson:"scanned_at,omitempty" json:"scanned_at,omitempty"`
	UpdatedAt        time.Time  `bson:"updated_at" json:"updated_at"`
}

// PhotoSummaryDTO is used for gallery grids and batch upload responses.
type PhotoSummaryDTO struct {
	ID               string    `json:"id"`
	OriginalFilename string    `json:"original_filename"`
	Width            int       `json:"width"`
	Height           int       `json:"height"`
	Status           string    `json:"status"`
	FaceCount        int       `json:"face_count"`
	UntaggedCount    int       `json:"untagged_count"`
	TaggedNames      []string  `json:"tagged_names"`
	UploadedAt       time.Time `json:"uploaded_at"`
}

// ToSummary maps a Photo document to PhotoSummaryDTO.
func (p *Photo) ToSummary() PhotoSummaryDTO {
	seen := make(map[string]struct{})
	names := make([]string, 0)
	for _, f := range p.Faces {
		if f.Status == FaceStatusTagged && f.PersonName != "" {
			if _, ok := seen[f.PersonNameNormalized]; !ok {
				seen[f.PersonNameNormalized] = struct{}{}
				names = append(names, f.PersonName)
			}
		}
	}
	return PhotoSummaryDTO{
		ID:               p.ID,
		OriginalFilename: p.OriginalFilename,
		Width:            p.Width,
		Height:           p.Height,
		Status:           p.Status,
		FaceCount:        len(p.Faces),
		UntaggedCount:    p.UntaggedCount,
		TaggedNames:      names,
		UploadedAt:       p.UploadedAt,
	}
}

// Person represents a normalized per-user identity in photo_db.people.
type Person struct {
	ID             string    `bson:"_id" json:"id"`
	UserID         string    `bson:"user_id" json:"-"`
	DisplayName    string    `bson:"display_name" json:"display_name"`
	NormalizedName string    `bson:"normalized_name" json:"normalized_name"`
	PhotoCount     int64     `bson:"photo_count" json:"photo_count"`
	CreatedAt      time.Time `bson:"created_at" json:"created_at"`
	UpdatedAt      time.Time `bson:"updated_at" json:"updated_at"`
}

// PersonRef is a lightweight person snapshot embedded in NATS events.
type PersonRef struct {
	PersonID       string `json:"person_id"`
	DisplayName    string `json:"display_name"`
	NormalizedName string `json:"normalized_name"`
}

// RejectedUpload reports a file rejected during batch upload.
type RejectedUpload struct {
	Filename string `json:"filename"`
	Reason   string `json:"reason"`
}

// BatchUploadResponse defines the response for POST /api/photos.
type BatchUploadResponse struct {
	Uploaded []PhotoSummaryDTO `json:"uploaded"`
	Rejected []RejectedUpload  `json:"rejected"`
}

// PhotoListResponse defines the response for GET /api/photos.
type PhotoListResponse struct {
	Items             []PhotoSummaryDTO `json:"items"`
	Total             int64             `json:"total"`
	NeedsTaggingCount int64             `json:"needs_tagging_count"`
	Page              int               `json:"page"`
	Limit             int               `json:"limit"`
}

// TagFaceRequest defines the payload for PUT /api/photos/:id/faces/:faceId.
type TagFaceRequest struct {
	Action string `json:"action"` // "tag" or "ignore"
	Name   string `json:"name,omitempty"`
}

// AddManualFaceRequest defines the payload for POST /api/photos/:id/faces.
type AddManualFaceRequest struct {
	BBox BBox   `json:"bbox"`
	Name string `json:"name,omitempty"`
}

// RenamePersonRequest defines the payload for PATCH /api/people/:personId.
type RenamePersonRequest struct {
	DisplayName string `json:"display_name"`
	Merge       bool   `json:"merge"`
}

// MergePersonRequest defines the payload for POST /api/people/:personId/merge.
type MergePersonRequest struct {
	TargetPersonID string `json:"target_person_id"`
}

// DetectedFace is received inside photos.scanned events.
type DetectedFace struct {
	BBox       BBox      `json:"bbox"`
	Confidence float64   `json:"confidence"`
	Embedding  []float64 `json:"embedding,omitempty"`
}

// PhotoUploadedEvent is published to photos.uploaded.
type PhotoUploadedEvent struct {
	EventID     string    `json:"event_id"`
	OccurredAt  time.Time `json:"occurred_at"`
	PhotoID     string    `json:"photo_id"`
	UserID      string    `json:"user_id"`
	StoragePath string    `json:"storage_path"`
	Width       int       `json:"width"`
	Height      int       `json:"height"`
}

// PhotoScannedEvent is consumed from photos.scanned.
type PhotoScannedEvent struct {
	EventID     string         `json:"event_id"`
	OccurredAt  time.Time      `json:"occurred_at"`
	PhotoID     string         `json:"photo_id"`
	UserID      string         `json:"user_id"`
	Status      string         `json:"status"`
	Error       *string        `json:"error,omitempty"`
	InferenceMS int            `json:"inference_ms"`
	Faces       []DetectedFace `json:"faces"`
}

// PhotoTaggedEvent is published to photos.tagged.
type PhotoTaggedEvent struct {
	EventID          string      `json:"event_id"`
	OccurredAt       time.Time   `json:"occurred_at"`
	PhotoID          string      `json:"photo_id"`
	UserID           string      `json:"user_id"`
	EventVersion     int64       `json:"event_version"`
	OriginalFilename string      `json:"original_filename"`
	Width            int         `json:"width"`
	Height           int         `json:"height"`
	UploadedAt       time.Time   `json:"uploaded_at"`
	People           []PersonRef `json:"people"`
}

// PhotoDeletedEvent is published to photos.deleted.
type PhotoDeletedEvent struct {
	EventID      string    `json:"event_id"`
	OccurredAt   time.Time `json:"occurred_at"`
	PhotoID      string    `json:"photo_id"`
	UserID       string    `json:"user_id"`
	EventVersion int64     `json:"event_version"`
}

// PersonRenamedEvent is published to photos.person.renamed.
type PersonRenamedEvent struct {
	EventID           string    `json:"event_id"`
	OccurredAt        time.Time `json:"occurred_at"`
	UserID            string    `json:"user_id"`
	PersonID          string    `json:"person_id"`
	OldNormalizedName string    `json:"old_normalized_name"`
	NewDisplayName    string    `json:"new_display_name"`
	NewNormalizedName string    `json:"new_normalized_name"`
}

// PersonMergedEvent is published to photos.person.merged.
type PersonMergedEvent struct {
	EventID              string    `json:"event_id"`
	OccurredAt           time.Time `json:"occurred_at"`
	UserID               string    `json:"user_id"`
	SourcePersonID       string    `json:"source_person_id"`
	SourceNormalizedName string    `json:"source_normalized_name"`
	TargetPersonID       string    `json:"target_person_id"`
	TargetDisplayName    string    `json:"target_display_name"`
	TargetNormalizedName string    `json:"target_normalized_name"`
}

// PersonDeletedEvent is published to photos.person.deleted.
type PersonDeletedEvent struct {
	EventID        string    `json:"event_id"`
	OccurredAt     time.Time `json:"occurred_at"`
	UserID         string    `json:"user_id"`
	PersonID       string    `json:"person_id"`
	NormalizedName string    `json:"normalized_name"`
}

// SSEEvent represents a server-sent event pushed to connected browsers.
type SSEEvent struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// ErrorDetail matches the shared API error envelope.
type ErrorDetail struct {
	Code           string  `json:"code"`
	Message        string  `json:"message"`
	ExistingPerson *Person `json:"existing_person,omitempty"`
}

// ErrorResponse wraps ErrorDetail.
type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}
