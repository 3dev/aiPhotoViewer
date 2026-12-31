package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/3dev/photo/db"
	"github.com/3dev/photo/model"
	"github.com/google/uuid"
)

var (
	// ErrInvalidInput indicates request validation failure.
	ErrInvalidInput = errors.New("invalid input")
	// ErrNotFound indicates the requested photo, face, or person was not found.
	ErrNotFound = errors.New("not found")
)

// PersonExistsError is returned when renaming a person onto an existing normalized name without merge=true.
type PersonExistsError struct {
	Existing *model.Person
}

func (e *PersonExistsError) Error() string {
	return fmt.Sprintf("person %q already exists", e.Existing.DisplayName)
}

// PhotoRepository defines the persistence contract for photos.
type PhotoRepository interface {
	Create(ctx context.Context, p *model.Photo) error
	FindByID(ctx context.Context, userID, photoID string) (*model.Photo, error)
	List(ctx context.Context, userID, status string, page, limit int) ([]model.Photo, int64, int64, error)
	Save(ctx context.Context, p *model.Photo) error
	Delete(ctx context.Context, userID, photoID string) error
	CountPhotosWithPerson(ctx context.Context, userID, personID string) (int64, error)
	FindAllTaggedFacePoints(ctx context.Context) ([]model.FaceVectorPoint, error)
	RenamePersonInFaces(ctx context.Context, userID, personID, newDisplay, newNormalized string, now time.Time) error
	MergePersonInFaces(ctx context.Context, userID, sourceID, targetID, targetDisplay, targetNormalized string, now time.Time) error
	ClearPersonFromFaces(ctx context.Context, userID, personID string, now time.Time) error
}

// PersonRepository defines the persistence contract for people.
type PersonRepository interface {
	Create(ctx context.Context, person *model.Person) error
	FindByID(ctx context.Context, userID, personID string) (*model.Person, error)
	FindByNormalizedName(ctx context.Context, userID, normalized string) (*model.Person, error)
	List(ctx context.Context, userID, prefix string) ([]model.Person, error)
	SetPhotoCount(ctx context.Context, userID, personID string, count int64, now time.Time) error
	Rename(ctx context.Context, userID, personID, newDisplay, newNormalized string, now time.Time) error
	Delete(ctx context.Context, userID, personID string) error
}

// FileStorage defines the binary storage contract.
type FileStorage interface {
	Save(relPath string, data []byte) error
	Open(relPath string) (io.ReadCloser, int64, error)
	Delete(relPath string) error
	DeleteDir(relDir string) error
}

// EventPublisher defines outbound JetStream event publishing.
type EventPublisher interface {
	PublishUploaded(ctx context.Context, ev *model.PhotoUploadedEvent) error
	PublishTagged(ctx context.Context, ev *model.PhotoTaggedEvent) error
	PublishDeleted(ctx context.Context, ev *model.PhotoDeletedEvent) error
	PublishPersonRenamed(ctx context.Context, ev *model.PersonRenamedEvent) error
	PublishPersonMerged(ctx context.Context, ev *model.PersonMergedEvent) error
	PublishPersonDeleted(ctx context.Context, ev *model.PersonDeletedEvent) error
}

// UploadFile carries raw bytes and filename for one uploaded image in a batch.
type UploadFile struct {
	Filename string
	Data     []byte
}

// FaceVectorStore defines the vector index contract backed by Qdrant.
type FaceVectorStore interface {
	CountPoints(ctx context.Context) (uint64, error)
	UpsertFace(ctx context.Context, pt model.FaceVectorPoint) error
	UpsertBatch(ctx context.Context, pts []model.FaceVectorPoint) error
	DeleteFace(ctx context.Context, faceID string) error
	DeleteByPhoto(ctx context.Context, userID, photoID string) error
	DeleteByPerson(ctx context.Context, userID, personID string) error
	UpdatePersonPayload(ctx context.Context, userID, oldPersonID, newPersonID, newPersonName string) error
	SearchSimilar(ctx context.Context, userID string, embedding []float64, limit int, scoreThreshold float64) ([]model.VectorMatch, error)
}

// PhotoService implements photo upload, scanning updates, face tagging, manual boxes, people management, and media access.
type PhotoService struct {
	photos              PhotoRepository
	people              PersonRepository
	storage             FileStorage
	processor           *ImageProcessor
	publisher           EventPublisher
	sse                 *SSEHub
	vectors             FaceVectorStore
	suggestionThreshold float64
	suggestionTopK      int
	nowFn               func() time.Time
}

// NewPhotoService creates a new PhotoService.
func NewPhotoService(
	photos PhotoRepository,
	people PersonRepository,
	storage FileStorage,
	processor *ImageProcessor,
	publisher EventPublisher,
	sse *SSEHub,
	vectors FaceVectorStore,
	suggestionThreshold float64,
	suggestionTopK int,
) *PhotoService {
	if suggestionThreshold <= 0 {
		suggestionThreshold = 0.38
	}
	if suggestionTopK <= 0 {
		suggestionTopK = 5
	}
	return &PhotoService{
		photos:              photos,
		people:              people,
		storage:             storage,
		processor:           processor,
		publisher:           publisher,
		sse:                 sse,
		vectors:             vectors,
		suggestionThreshold: suggestionThreshold,
		suggestionTopK:      suggestionTopK,
		nowFn:               func() time.Time { return time.Now().UTC() },
	}
}

// BackfillVectorsIfEmpty populates Qdrant from MongoDB when the vector collection is empty.
func (s *PhotoService) BackfillVectorsIfEmpty(ctx context.Context) (int, error) {
	if s.vectors == nil {
		return 0, nil
	}
	count, err := s.vectors.CountPoints(ctx)
	if err != nil {
		return 0, fmt.Errorf("count vectors failed: %w", err)
	}
	if count > 0 {
		return 0, nil
	}
	pts, err := s.photos.FindAllTaggedFacePoints(ctx)
	if err != nil {
		return 0, fmt.Errorf("load tagged face points failed: %w", err)
	}
	if len(pts) == 0 {
		return 0, nil
	}
	if err := s.vectors.UpsertBatch(ctx, pts); err != nil {
		return 0, fmt.Errorf("backfill vectors failed: %w", err)
	}
	return len(pts), nil
}

// UploadBatch validates, EXIF-normalizes, thumbnails, stores, and queues each image for async face scanning.
func (s *PhotoService) UploadBatch(ctx context.Context, userID string, files []UploadFile) (*model.BatchUploadResponse, error) {
	if len(files) == 0 {
		return nil, fmt.Errorf("%w: no files provided", ErrInvalidInput)
	}
	res := &model.BatchUploadResponse{
		Uploaded: make([]model.PhotoSummaryDTO, 0, len(files)),
		Rejected: make([]model.RejectedUpload, 0),
	}

	for _, f := range files {
		processed, err := s.processor.Process(f.Data)
		if err != nil {
			res.Rejected = append(res.Rejected, model.RejectedUpload{Filename: f.Filename, Reason: err.Error()})
			continue
		}

		photoID := "pho_" + uuid.NewString()
		relDir := filepath.Join(userID, photoID)
		storagePath := filepath.Join(relDir, "original"+processed.Extension)
		thumbPath := filepath.Join(relDir, "thumb.jpg")

		if err := s.storage.Save(storagePath, processed.OriginalBytes); err != nil {
			return nil, fmt.Errorf("store photo failed: %w", err)
		}
		if err := s.storage.Save(thumbPath, processed.ThumbnailBytes); err != nil {
			_ = s.storage.DeleteDir(relDir)
			return nil, fmt.Errorf("store thumbnail failed: %w", err)
		}
		scanPath := storagePath
		if len(processed.ScanBytes) > 0 {
			scanPath = filepath.Join(relDir, "scan.jpg")
			if err := s.storage.Save(scanPath, processed.ScanBytes); err != nil {
				_ = s.storage.DeleteDir(relDir)
				return nil, fmt.Errorf("store scan image failed: %w", err)
			}
		}

		now := s.nowFn()
		photo := &model.Photo{
			ID:               photoID,
			UserID:           userID,
			OriginalFilename: filepath.Base(f.Filename),
			StoragePath:      storagePath,
			ThumbnailPath:    thumbPath,
			ContentType:      processed.ContentType,
			FileSize:         int64(len(processed.OriginalBytes)),
			Width:            processed.Width,
			Height:           processed.Height,
			Status:           model.PhotoStatusScanning,
			Faces:            []model.Face{},
			UntaggedCount:    0,
			Version:          1,
			UploadedAt:       now,
			UpdatedAt:        now,
		}
		if err := s.photos.Create(ctx, photo); err != nil {
			_ = s.storage.DeleteDir(relDir)
			return nil, fmt.Errorf("persist photo failed: %w", err)
		}

		if err := s.publisher.PublishUploaded(ctx, &model.PhotoUploadedEvent{
			EventID:     "evt_" + uuid.NewString(),
			OccurredAt:  now,
			PhotoID:     photoID,
			UserID:      userID,
			StoragePath: scanPath,
			Width:       processed.Width,
			Height:      processed.Height,
		}); err != nil {
			return nil, fmt.Errorf("publish uploaded event failed: %w", err)
		}

		res.Uploaded = append(res.Uploaded, photo.ToSummary())
	}
	return res, nil
}

// HandleScanned processes a photos.scanned event from face-scan and notifies connected SSE clients.
func (s *PhotoService) HandleScanned(ctx context.Context, ev model.PhotoScannedEvent) error {
	photo, err := s.photos.FindByID(ctx, ev.UserID, ev.PhotoID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return nil // Photo was deleted while scanning.
		}
		return fmt.Errorf("load photo for scan result failed: %w", err)
	}

	now := s.nowFn()
	photo.ScannedAt = &now
	photo.UpdatedAt = now
	photo.Version++

	if ev.Status != "ok" {
		photo.Status = model.PhotoStatusScanFailed
		photo.ScanError = ev.Error
	} else {
		// Preserve any manual boxes added before scan finished.
		kept := make([]model.Face, 0, len(photo.Faces)+len(ev.Faces))
		for _, f := range photo.Faces {
			if f.Source == model.FaceSourceManual {
				kept = append(kept, f)
			}
		}
		for _, df := range ev.Faces {
			kept = append(kept, model.Face{
				FaceID:          "fac_" + uuid.NewString(),
				BBox:            df.BBox,
				Confidence:      df.Confidence,
				Source:          model.FaceSourceDetected,
				Status:          model.FaceStatusUntagged,
				Embedding:       df.Embedding,
				SuggestedPerson: s.suggestFace(ctx, ev.UserID, df.Embedding),
				UpdatedAt:       now,
			})
		}
		photo.Faces = kept
		photo.ScanError = nil
		recalculatePhotoState(photo)
	}

	if err := s.photos.Save(ctx, photo); err != nil {
		return fmt.Errorf("save scanned photo failed: %w", err)
	}
	// Clean up temporary EXIF-normalized scan copy if one was created for orientation != 1.
	_ = s.storage.Delete(filepath.Join(ev.UserID, ev.PhotoID, "scan.jpg"))
	s.sse.Broadcast(ev.UserID, model.SSEEvent{Type: "photo.scanned", Data: photo.ToSummary()})
	return nil
}

// ListPhotos returns paginated photos for userID.
func (s *PhotoService) ListPhotos(ctx context.Context, userID, status string, page, limit int) (*model.PhotoListResponse, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 24
	}
	items, total, needsTagging, err := s.photos.List(ctx, userID, status, page, limit)
	if err != nil {
		return nil, err
	}
	summaries := make([]model.PhotoSummaryDTO, 0, len(items))
	for i := range items {
		summaries = append(summaries, items[i].ToSummary())
	}
	return &model.PhotoListResponse{
		Items:             summaries,
		Total:             total,
		NeedsTaggingCount: needsTagging,
		Page:              page,
		Limit:             limit,
	}, nil
}

func (s *PhotoService) findPhoto(ctx context.Context, userID, photoID string) (*model.Photo, error) {
	p, err := s.photos.FindByID(ctx, userID, photoID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return p, nil
}

func (s *PhotoService) suggestFace(ctx context.Context, userID string, embedding []float64) *model.FaceSuggestion {
	if s.vectors == nil || len(embedding) == 0 {
		return nil
	}
	hits, err := s.vectors.SearchSimilar(ctx, userID, embedding, s.suggestionTopK, s.suggestionThreshold)
	if err != nil {
		slog.WarnContext(ctx, "qdrant face search failed", "user_id", userID, "error", err)
		return nil
	}
	return PickSuggestionFromMatches(hits, s.suggestionThreshold)
}

// GetPhoto fetches a single photo owned by userID and refreshes suggestions for untagged faces with embeddings.
func (s *PhotoService) GetPhoto(ctx context.Context, userID, photoID string) (*model.Photo, error) {
	p, err := s.findPhoto(ctx, userID, photoID)
	if err != nil {
		return nil, err
	}
	for i := range p.Faces {
		if p.Faces[i].Status == model.FaceStatusUntagged && len(p.Faces[i].Embedding) > 0 {
			p.Faces[i].SuggestedPerson = s.suggestFace(ctx, userID, p.Faces[i].Embedding)
		}
	}
	return p, nil
}

// OpenMedia opens either the thumbnail or original image stream.
func (s *PhotoService) OpenMedia(ctx context.Context, userID, photoID string, thumbnail bool) (io.ReadCloser, int64, string, error) {
	p, err := s.findPhoto(ctx, userID, photoID)
	if err != nil {
		return nil, 0, "", err
	}
	path := p.StoragePath
	contentType := p.ContentType
	if thumbnail {
		path = p.ThumbnailPath
		contentType = "image/jpeg"
	}
	rc, size, err := s.storage.Open(path)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return nil, 0, "", ErrNotFound
		}
		return nil, 0, "", err
	}
	return rc, size, contentType, nil
}

// TagFace names or ignores a face on a photo and publishes photos.tagged when tagged mappings change.
func (s *PhotoService) TagFace(ctx context.Context, userID, photoID, faceID string, req model.TagFaceRequest) (*model.Photo, error) {
	photo, err := s.findPhoto(ctx, userID, photoID)
	if err != nil {
		return nil, err
	}
	idx := findFaceIndex(photo.Faces, faceID)
	if idx < 0 {
		return nil, ErrNotFound
	}

	now := s.nowFn()
	affected := make(map[string]struct{})
	if photo.Faces[idx].PersonID != "" {
		affected[photo.Faces[idx].PersonID] = struct{}{}
	}
	wasTagged := photo.Faces[idx].Status == model.FaceStatusTagged
	publishSearch := false
	vectorAction := ""

	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "tag":
		clean := model.CleanDisplayName(req.Name)
		norm := model.NormalizeName(req.Name)
		if norm == "" || len(clean) > 80 {
			return nil, fmt.Errorf("%w: valid person name is required", ErrInvalidInput)
		}
		person, err := s.ensurePerson(ctx, userID, clean, norm, now)
		if err != nil {
			return nil, err
		}
		photo.Faces[idx].Status = model.FaceStatusTagged
		photo.Faces[idx].PersonID = person.ID
		photo.Faces[idx].PersonName = person.DisplayName
		photo.Faces[idx].PersonNameNormalized = person.NormalizedName
		photo.Faces[idx].SuggestedPerson = nil
		photo.Faces[idx].UpdatedAt = now
		affected[person.ID] = struct{}{}
		publishSearch = true
		vectorAction = "upsert"
	case "ignore":
		if wasTagged {
			publishSearch = true
			vectorAction = "delete"
		}
		photo.Faces[idx].Status = model.FaceStatusIgnored
		photo.Faces[idx].PersonID = ""
		photo.Faces[idx].PersonName = ""
		photo.Faces[idx].PersonNameNormalized = ""
		photo.Faces[idx].SuggestedPerson = nil
		photo.Faces[idx].UpdatedAt = now
	default:
		return nil, fmt.Errorf("%w: action must be 'tag' or 'ignore'", ErrInvalidInput)
	}

	photo.Version++
	photo.UpdatedAt = now
	recalculatePhotoState(photo)

	if err := s.photos.Save(ctx, photo); err != nil {
		return nil, err
	}
	if s.vectors != nil && len(photo.Faces[idx].Embedding) > 0 {
		f := photo.Faces[idx]
		if vectorAction == "upsert" {
			if vErr := s.vectors.UpsertFace(ctx, model.FaceVectorPoint{
				FaceID:     f.FaceID,
				UserID:     userID,
				PhotoID:    photo.ID,
				PersonID:   f.PersonID,
				PersonName: f.PersonName,
				Embedding:  f.Embedding,
			}); vErr != nil {
				slog.WarnContext(ctx, "qdrant upsert face failed", "face_id", f.FaceID, "error", vErr)
			}
		} else if vectorAction == "delete" {
			if vErr := s.vectors.DeleteFace(ctx, f.FaceID); vErr != nil {
				slog.WarnContext(ctx, "qdrant delete face failed", "face_id", f.FaceID, "error", vErr)
			}
		}
	}
	if err := s.refreshPersonCounts(ctx, userID, affected, now); err != nil {
		return nil, err
	}
	if publishSearch {
		if err := s.publishTaggedSnapshot(ctx, photo, now); err != nil {
			return nil, err
		}
	}
	s.sse.Broadcast(userID, model.SSEEvent{Type: "photo.updated", Data: photo.ToSummary()})
	return photo, nil
}

// AddManualFace adds a user-drawn bounding box for a missed face.
func (s *PhotoService) AddManualFace(ctx context.Context, userID, photoID string, req model.AddManualFaceRequest) (*model.Photo, error) {
	if err := validateBBox(req.BBox); err != nil {
		return nil, err
	}
	photo, err := s.findPhoto(ctx, userID, photoID)
	if err != nil {
		return nil, err
	}

	now := s.nowFn()
	face := model.Face{
		FaceID:     "fac_" + uuid.NewString(),
		BBox:       req.BBox,
		Confidence: 1.0,
		Source:     model.FaceSourceManual,
		Status:     model.FaceStatusUntagged,
		UpdatedAt:  now,
	}
	affected := make(map[string]struct{})
	publishSearch := false
	if norm := model.NormalizeName(req.Name); norm != "" {
		clean := model.CleanDisplayName(req.Name)
		person, err := s.ensurePerson(ctx, userID, clean, norm, now)
		if err != nil {
			return nil, err
		}
		face.Status = model.FaceStatusTagged
		face.PersonID = person.ID
		face.PersonName = person.DisplayName
		face.PersonNameNormalized = person.NormalizedName
		affected[person.ID] = struct{}{}
		publishSearch = true
	}

	photo.Faces = append(photo.Faces, face)
	photo.Version++
	photo.UpdatedAt = now
	recalculatePhotoState(photo)

	if err := s.photos.Save(ctx, photo); err != nil {
		return nil, err
	}
	if err := s.refreshPersonCounts(ctx, userID, affected, now); err != nil {
		return nil, err
	}
	if publishSearch {
		if err := s.publishTaggedSnapshot(ctx, photo, now); err != nil {
			return nil, err
		}
	}
	s.sse.Broadcast(userID, model.SSEEvent{Type: "photo.updated", Data: photo.ToSummary()})
	return photo, nil
}

// DeleteOrResetFace removes a manual face box completely or resets a detected face back to untagged.
func (s *PhotoService) DeleteOrResetFace(ctx context.Context, userID, photoID, faceID string) (*model.Photo, error) {
	photo, err := s.findPhoto(ctx, userID, photoID)
	if err != nil {
		return nil, err
	}
	idx := findFaceIndex(photo.Faces, faceID)
	if idx < 0 {
		return nil, ErrNotFound
	}

	now := s.nowFn()
	affected := make(map[string]struct{})
	publishSearch := photo.Faces[idx].Status == model.FaceStatusTagged
	hadEmbedding := len(photo.Faces[idx].Embedding) > 0
	if photo.Faces[idx].PersonID != "" {
		affected[photo.Faces[idx].PersonID] = struct{}{}
	}

	if photo.Faces[idx].Source == model.FaceSourceManual {
		photo.Faces = append(photo.Faces[:idx], photo.Faces[idx+1:]...)
	} else {
		photo.Faces[idx].Status = model.FaceStatusUntagged
		photo.Faces[idx].PersonID = ""
		photo.Faces[idx].PersonName = ""
		photo.Faces[idx].PersonNameNormalized = ""
		photo.Faces[idx].UpdatedAt = now
	}

	photo.Version++
	photo.UpdatedAt = now
	recalculatePhotoState(photo)

	if err := s.photos.Save(ctx, photo); err != nil {
		return nil, err
	}
	if publishSearch && hadEmbedding && s.vectors != nil {
		if vErr := s.vectors.DeleteFace(ctx, faceID); vErr != nil {
			slog.WarnContext(ctx, "qdrant delete face failed", "face_id", faceID, "error", vErr)
		}
	}
	if err := s.refreshPersonCounts(ctx, userID, affected, now); err != nil {
		return nil, err
	}
	if publishSearch {
		if err := s.publishTaggedSnapshot(ctx, photo, now); err != nil {
			return nil, err
		}
	}
	s.sse.Broadcast(userID, model.SSEEvent{Type: "photo.updated", Data: photo.ToSummary()})
	return photo, nil
}

// CompleteTagging marks any remaining untagged faces as ignored and transitions the photo to ready.
func (s *PhotoService) CompleteTagging(ctx context.Context, userID, photoID string) (*model.Photo, error) {
	photo, err := s.findPhoto(ctx, userID, photoID)
	if err != nil {
		return nil, err
	}
	now := s.nowFn()
	for i := range photo.Faces {
		if photo.Faces[i].Status == model.FaceStatusUntagged {
			photo.Faces[i].Status = model.FaceStatusIgnored
			photo.Faces[i].SuggestedPerson = nil
			photo.Faces[i].UpdatedAt = now
		}
	}
	photo.Version++
	photo.UpdatedAt = now
	recalculatePhotoState(photo)

	if err := s.photos.Save(ctx, photo); err != nil {
		return nil, err
	}
	s.sse.Broadcast(userID, model.SSEEvent{Type: "photo.updated", Data: photo.ToSummary()})
	return photo, nil
}

// DeletePhoto removes the photo record, disk files, updates person counts, and publishes photos.deleted.
func (s *PhotoService) DeletePhoto(ctx context.Context, userID, photoID string) error {
	photo, err := s.findPhoto(ctx, userID, photoID)
	if err != nil {
		return err
	}
	affected := make(map[string]struct{})
	for _, f := range photo.Faces {
		if f.PersonID != "" {
			affected[f.PersonID] = struct{}{}
		}
	}

	if err := s.photos.Delete(ctx, userID, photoID); err != nil {
		return err
	}
	_ = s.storage.DeleteDir(filepath.Join(userID, photoID))
	if s.vectors != nil {
		if vErr := s.vectors.DeleteByPhoto(ctx, userID, photoID); vErr != nil {
			slog.WarnContext(ctx, "qdrant delete by photo failed", "photo_id", photoID, "error", vErr)
		}
	}

	now := s.nowFn()
	if err := s.refreshPersonCounts(ctx, userID, affected, now); err != nil {
		return err
	}
	if err := s.publisher.PublishDeleted(ctx, &model.PhotoDeletedEvent{
		EventID:      "evt_" + uuid.NewString(),
		OccurredAt:   now,
		PhotoID:      photoID,
		UserID:       userID,
		EventVersion: photo.Version + 1,
	}); err != nil {
		return fmt.Errorf("publish deleted event failed: %w", err)
	}
	s.sse.Broadcast(userID, model.SSEEvent{Type: "photo.deleted", Data: map[string]string{"id": photoID}})
	return nil
}

// ListPeople returns normalized people for userID optionally filtered by prefix.
func (s *PhotoService) ListPeople(ctx context.Context, userID, prefix string) ([]model.Person, error) {
	return s.people.List(ctx, userID, prefix)
}

// RenamePerson renames a person or merges it if merge=true and the target normalized name already exists.
func (s *PhotoService) RenamePerson(ctx context.Context, userID, personID string, req model.RenamePersonRequest) (*model.Person, error) {
	clean := model.CleanDisplayName(req.DisplayName)
	norm := model.NormalizeName(req.DisplayName)
	if norm == "" || len(clean) > 80 {
		return nil, fmt.Errorf("%w: valid display_name is required", ErrInvalidInput)
	}

	source, err := s.people.FindByID(ctx, userID, personID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	if existing, err := s.people.FindByNormalizedName(ctx, userID, norm); err == nil && existing.ID != source.ID {
		if !req.Merge {
			return nil, &PersonExistsError{Existing: existing}
		}
		return s.MergePerson(ctx, userID, source.ID, existing.ID)
	} else if err != nil && !errors.Is(err, db.ErrNotFound) {
		return nil, err
	}

	now := s.nowFn()
	if err := s.people.Rename(ctx, userID, source.ID, clean, norm, now); err != nil {
		return nil, err
	}
	if err := s.photos.RenamePersonInFaces(ctx, userID, source.ID, clean, norm, now); err != nil {
		return nil, err
	}
	if s.vectors != nil {
		if vErr := s.vectors.UpdatePersonPayload(ctx, userID, source.ID, source.ID, clean); vErr != nil {
			slog.WarnContext(ctx, "qdrant rename person payload failed", "person_id", source.ID, "error", vErr)
		}
	}
	if err := s.publisher.PublishPersonRenamed(ctx, &model.PersonRenamedEvent{
		EventID:           "evt_" + uuid.NewString(),
		OccurredAt:        now,
		UserID:            userID,
		PersonID:          source.ID,
		OldNormalizedName: source.NormalizedName,
		NewDisplayName:    clean,
		NewNormalizedName: norm,
	}); err != nil {
		return nil, fmt.Errorf("publish person renamed failed: %w", err)
	}
	source.DisplayName = clean
	source.NormalizedName = norm
	source.UpdatedAt = now
	return source, nil
}

// MergePerson merges sourcePersonID into targetPersonID across all photos and deletes the source record.
func (s *PhotoService) MergePerson(ctx context.Context, userID, sourceID, targetID string) (*model.Person, error) {
	if sourceID == targetID {
		return nil, fmt.Errorf("%w: cannot merge a person into themselves", ErrInvalidInput)
	}
	source, err := s.people.FindByID(ctx, userID, sourceID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	target, err := s.people.FindByID(ctx, userID, targetID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	now := s.nowFn()
	if err := s.photos.MergePersonInFaces(ctx, userID, source.ID, target.ID, target.DisplayName, target.NormalizedName, now); err != nil {
		return nil, err
	}
	if err := s.people.Delete(ctx, userID, source.ID); err != nil {
		return nil, err
	}
	count, err := s.photos.CountPhotosWithPerson(ctx, userID, target.ID)
	if err != nil {
		return nil, err
	}
	if err := s.people.SetPhotoCount(ctx, userID, target.ID, count, now); err != nil {
		return nil, err
	}
	if s.vectors != nil {
		if vErr := s.vectors.UpdatePersonPayload(ctx, userID, source.ID, target.ID, target.DisplayName); vErr != nil {
			slog.WarnContext(ctx, "qdrant merge person payload failed", "source_id", source.ID, "target_id", target.ID, "error", vErr)
		}
	}
	if err := s.publisher.PublishPersonMerged(ctx, &model.PersonMergedEvent{
		EventID:              "evt_" + uuid.NewString(),
		OccurredAt:           now,
		UserID:               userID,
		SourcePersonID:       source.ID,
		SourceNormalizedName: source.NormalizedName,
		TargetPersonID:       target.ID,
		TargetDisplayName:    target.DisplayName,
		TargetNormalizedName: target.NormalizedName,
	}); err != nil {
		return nil, fmt.Errorf("publish person merged failed: %w", err)
	}
	target.PhotoCount = count
	target.UpdatedAt = now
	return target, nil
}

// DeletePerson deletes a person record, clears their tag from all faces, and publishes photos.person.deleted.
func (s *PhotoService) DeletePerson(ctx context.Context, userID, personID string) error {
	person, err := s.people.FindByID(ctx, userID, personID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	now := s.nowFn()
	if err := s.photos.ClearPersonFromFaces(ctx, userID, person.ID, now); err != nil {
		return err
	}
	if err := s.people.Delete(ctx, userID, person.ID); err != nil {
		return err
	}
	if s.vectors != nil {
		if vErr := s.vectors.DeleteByPerson(ctx, userID, person.ID); vErr != nil {
			slog.WarnContext(ctx, "qdrant delete by person failed", "person_id", person.ID, "error", vErr)
		}
	}
	if err := s.publisher.PublishPersonDeleted(ctx, &model.PersonDeletedEvent{
		EventID:        "evt_" + uuid.NewString(),
		OccurredAt:     now,
		UserID:         userID,
		PersonID:       person.ID,
		NormalizedName: person.NormalizedName,
	}); err != nil {
		return fmt.Errorf("publish person deleted failed: %w", err)
	}
	return nil
}

func (s *PhotoService) ensurePerson(ctx context.Context, userID, displayName, normName string, now time.Time) (*model.Person, error) {
	p, err := s.people.FindByNormalizedName(ctx, userID, normName)
	if err == nil {
		return p, nil
	}
	if !errors.Is(err, db.ErrNotFound) {
		return nil, err
	}
	newPerson := &model.Person{
		ID:             "per_" + uuid.NewString(),
		UserID:         userID,
		DisplayName:    displayName,
		NormalizedName: normName,
		PhotoCount:     0,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.people.Create(ctx, newPerson); err != nil {
		if errors.Is(err, db.ErrDuplicate) {
			return s.people.FindByNormalizedName(ctx, userID, normName)
		}
		return nil, err
	}
	return newPerson, nil
}

func (s *PhotoService) refreshPersonCounts(ctx context.Context, userID string, personIDs map[string]struct{}, now time.Time) error {
	for id := range personIDs {
		count, err := s.photos.CountPhotosWithPerson(ctx, userID, id)
		if err != nil {
			return err
		}
		if err := s.people.SetPhotoCount(ctx, userID, id, count, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *PhotoService) publishTaggedSnapshot(ctx context.Context, photo *model.Photo, now time.Time) error {
	seen := make(map[string]struct{})
	refs := make([]model.PersonRef, 0)
	for _, f := range photo.Faces {
		if f.Status == model.FaceStatusTagged && f.PersonID != "" {
			if _, ok := seen[f.PersonID]; !ok {
				seen[f.PersonID] = struct{}{}
				refs = append(refs, model.PersonRef{
					PersonID:       f.PersonID,
					DisplayName:    f.PersonName,
					NormalizedName: f.PersonNameNormalized,
				})
			}
		}
	}
	return s.publisher.PublishTagged(ctx, &model.PhotoTaggedEvent{
		EventID:          "evt_" + uuid.NewString(),
		OccurredAt:       now,
		PhotoID:          photo.ID,
		UserID:           photo.UserID,
		EventVersion:     photo.Version,
		OriginalFilename: photo.OriginalFilename,
		Width:            photo.Width,
		Height:           photo.Height,
		UploadedAt:       photo.UploadedAt,
		People:           refs,
	})
}

func findFaceIndex(faces []model.Face, faceID string) int {
	for i := range faces {
		if faces[i].FaceID == faceID {
			return i
		}
	}
	return -1
}

func recalculatePhotoState(photo *model.Photo) {
	untagged := 0
	for _, f := range photo.Faces {
		if f.Status == model.FaceStatusUntagged {
			untagged++
		}
	}
	photo.UntaggedCount = untagged
	if untagged > 0 {
		photo.Status = model.PhotoStatusNeedsTagging
	} else {
		photo.Status = model.PhotoStatusReady
	}
}

func validateBBox(b model.BBox) error {
	if b.W < 0.01 || b.H < 0.01 {
		return fmt.Errorf("%w: bounding box must be at least 0.01 wide and tall", ErrInvalidInput)
	}
	if b.X < 0 || b.Y < 0 || b.X+b.W > 1.001 || b.Y+b.H > 1.001 {
		return fmt.Errorf("%w: bounding box must fit within [0, 1]", ErrInvalidInput)
	}
	return nil
}
