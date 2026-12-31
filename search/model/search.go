package model

import (
	"strings"
	"time"
)

// NormalizeName trims, collapses whitespace runs, and lowercases a person name.
func NormalizeName(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(s)), " "))
}

// IndexedPhoto is the search read-model document in search_db.indexed_photos.
type IndexedPhoto struct {
	ID               string    `bson:"_id" json:"id"`
	UserID           string    `bson:"user_id" json:"-"`
	OriginalFilename string    `bson:"original_filename" json:"original_filename"`
	Width            int       `bson:"width" json:"width"`
	Height           int       `bson:"height" json:"height"`
	UploadedAt       time.Time `bson:"uploaded_at" json:"uploaded_at"`
	PersonIDs        []string  `bson:"person_ids" json:"-"`
	DisplayNames     []string  `bson:"display_names" json:"tagged_names"`
	NormalizedNames  []string  `bson:"normalized_names" json:"-"`
	EventVersion     int64     `bson:"event_version" json:"-"`
	UpdatedAt        time.Time `bson:"updated_at" json:"-"`
}

// PersonStat is the autocomplete & count read-model in search_db.person_stats.
type PersonStat struct {
	ID             string    `bson:"_id" json:"id"`
	UserID         string    `bson:"user_id" json:"-"`
	DisplayName    string    `bson:"display_name" json:"display_name"`
	NormalizedName string    `bson:"normalized_name" json:"normalized_name"`
	PhotoCount     int64     `bson:"photo_count" json:"photo_count"`
	UpdatedAt      time.Time `bson:"updated_at" json:"-"`
}

// PhotoSummaryDTO matches the photo service summary shape returned to the UI.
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

// ToSummary maps an IndexedPhoto to a PhotoSummaryDTO.
func (p *IndexedPhoto) ToSummary() PhotoSummaryDTO {
	names := p.DisplayNames
	if names == nil {
		names = []string{}
	}
	return PhotoSummaryDTO{
		ID:               p.ID,
		OriginalFilename: p.OriginalFilename,
		Width:            p.Width,
		Height:           p.Height,
		Status:           "ready",
		FaceCount:        len(names),
		UntaggedCount:    0,
		TaggedNames:      names,
		UploadedAt:       p.UploadedAt,
	}
}

// SearchResponse defines GET /api/search output.
type SearchResponse struct {
	Query         string            `json:"query"`
	ParsedNames   []string          `json:"parsed_names"`
	MatchedPeople []PersonStat      `json:"matched_people"`
	Items         []PhotoSummaryDTO `json:"items"`
	Total         int64             `json:"total"`
	Page          int               `json:"page"`
	Limit         int               `json:"limit"`
}

// PersonRef matches the person reference in photos.tagged events.
type PersonRef struct {
	PersonID       string `json:"person_id"`
	DisplayName    string `json:"display_name"`
	NormalizedName string `json:"normalized_name"`
}

// PhotoTaggedEvent is consumed from photos.tagged.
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

// PhotoDeletedEvent is consumed from photos.deleted.
type PhotoDeletedEvent struct {
	EventID      string    `json:"event_id"`
	OccurredAt   time.Time `json:"occurred_at"`
	PhotoID      string    `json:"photo_id"`
	UserID       string    `json:"user_id"`
	EventVersion int64     `json:"event_version"`
}

// PersonRenamedEvent is consumed from photos.person.renamed.
type PersonRenamedEvent struct {
	EventID           string    `json:"event_id"`
	OccurredAt        time.Time `json:"occurred_at"`
	UserID            string    `json:"user_id"`
	PersonID          string    `json:"person_id"`
	OldNormalizedName string    `json:"old_normalized_name"`
	NewDisplayName    string    `json:"new_display_name"`
	NewNormalizedName string    `json:"new_normalized_name"`
}

// PersonMergedEvent is consumed from photos.person.merged.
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

// PersonDeletedEvent is consumed from photos.person.deleted.
type PersonDeletedEvent struct {
	EventID        string    `json:"event_id"`
	OccurredAt     time.Time `json:"occurred_at"`
	UserID         string    `json:"user_id"`
	PersonID       string    `json:"person_id"`
	NormalizedName string    `json:"normalized_name"`
}

// ErrorDetail matches the shared API error envelope.
type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ErrorResponse wraps ErrorDetail.
type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}
