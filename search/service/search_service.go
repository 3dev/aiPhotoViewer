package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/3dev/search/db"
	"github.com/3dev/search/model"
)

// SearchRepository defines the persistence contract consumed by SearchService.
type SearchRepository interface {
	SearchPhotos(ctx context.Context, userID string, normalizedNames []string, page, limit int) ([]model.IndexedPhoto, int64, error)
	FindPeopleByNames(ctx context.Context, userID string, normalizedNames []string) ([]model.PersonStat, error)
	AutocompletePeople(ctx context.Context, userID, prefix string, limit int) ([]model.PersonStat, error)
	FindPhoto(ctx context.Context, userID, photoID string) (*model.IndexedPhoto, error)
	UpsertPhoto(ctx context.Context, p *model.IndexedPhoto) error
	DeletePhoto(ctx context.Context, userID, photoID string) error
	FindPhotosByPersonID(ctx context.Context, userID, personID string) ([]model.IndexedPhoto, error)
	RecomputePersonStat(ctx context.Context, userID, personID, displayName, normalizedName string, now time.Time) error
	DeletePersonStat(ctx context.Context, userID, personID string) error
}

// SearchService implements exact-person AND-intersection search and idempotent NATS event projections.
type SearchService struct {
	repo  SearchRepository
	nowFn func() time.Time
}

// NewSearchService constructs a SearchService.
func NewSearchService(repo SearchRepository) *SearchService {
	return &SearchService{
		repo:  repo,
		nowFn: func() time.Time { return time.Now().UTC() },
	}
}

// SearchPhotos parses query q and returns photos containing ALL specified people.
func (s *SearchService) SearchPhotos(ctx context.Context, userID, q string, page, limit int) (*model.SearchResponse, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 24
	}
	parsed := ParseSearchQuery(q)
	items, total, err := s.repo.SearchPhotos(ctx, userID, parsed, page, limit)
	if err != nil {
		return nil, err
	}
	matched, err := s.repo.FindPeopleByNames(ctx, userID, parsed)
	if err != nil {
		return nil, err
	}
	dtos := make([]model.PhotoSummaryDTO, 0, len(items))
	for i := range items {
		dtos = append(dtos, items[i].ToSummary())
	}
	return &model.SearchResponse{
		Query:         q,
		ParsedNames:   parsed,
		MatchedPeople: matched,
		Items:         dtos,
		Total:         total,
		Page:          page,
		Limit:         limit,
	}, nil
}

// AutocompletePeople returns prefix-matched people sorted by photo count.
func (s *SearchService) AutocompletePeople(ctx context.Context, userID, prefix string, limit int) ([]model.PersonStat, error) {
	if limit < 1 || limit > 50 {
		limit = 10
	}
	return s.repo.AutocompletePeople(ctx, userID, prefix, limit)
}

// HandlePhotoTagged idempotently updates indexed_photos (guarded by event_version) and refreshes person_stats.
func (s *SearchService) HandlePhotoTagged(ctx context.Context, ev model.PhotoTaggedEvent) error {
	existing, err := s.repo.FindPhoto(ctx, ev.UserID, ev.PhotoID)
	if err != nil && !errors.Is(err, db.ErrNotFound) {
		return fmt.Errorf("lookup existing indexed photo failed: %w", err)
	}
	if existing != nil && ev.EventVersion <= existing.EventVersion {
		return nil // Stale or duplicate event.
	}

	now := s.nowFn()
	affected := make(map[string]model.PersonRef)
	if existing != nil {
		for i, id := range existing.PersonIDs {
			ref := model.PersonRef{PersonID: id}
			if i < len(existing.DisplayNames) {
				ref.DisplayName = existing.DisplayNames[i]
			}
			if i < len(existing.NormalizedNames) {
				ref.NormalizedName = existing.NormalizedNames[i]
			}
			affected[id] = ref
		}
	}

	personIDs := make([]string, 0, len(ev.People))
	displayNames := make([]string, 0, len(ev.People))
	normalizedNames := make([]string, 0, len(ev.People))
	seen := make(map[string]struct{}, len(ev.People))
	for _, ref := range ev.People {
		if _, dup := seen[ref.PersonID]; dup || ref.PersonID == "" {
			continue
		}
		seen[ref.PersonID] = struct{}{}
		personIDs = append(personIDs, ref.PersonID)
		displayNames = append(displayNames, ref.DisplayName)
		normalizedNames = append(normalizedNames, ref.NormalizedName)
		affected[ref.PersonID] = ref
	}

	if len(personIDs) == 0 {
		if existing != nil {
			if err := s.repo.DeletePhoto(ctx, ev.UserID, ev.PhotoID); err != nil {
				return err
			}
		}
	} else {
		doc := &model.IndexedPhoto{
			ID:               ev.PhotoID,
			UserID:           ev.UserID,
			OriginalFilename: ev.OriginalFilename,
			Width:            ev.Width,
			Height:           ev.Height,
			UploadedAt:       ev.UploadedAt,
			PersonIDs:        personIDs,
			DisplayNames:     displayNames,
			NormalizedNames:  normalizedNames,
			EventVersion:     ev.EventVersion,
			UpdatedAt:        now,
		}
		if err := s.repo.UpsertPhoto(ctx, doc); err != nil {
			return err
		}
	}

	for _, ref := range affected {
		if err := s.repo.RecomputePersonStat(ctx, ev.UserID, ref.PersonID, ref.DisplayName, ref.NormalizedName, now); err != nil {
			return err
		}
	}
	return nil
}

// HandlePhotoDeleted removes the photo from the index and recomputes affected person_stats.
func (s *SearchService) HandlePhotoDeleted(ctx context.Context, ev model.PhotoDeletedEvent) error {
	existing, err := s.repo.FindPhoto(ctx, ev.UserID, ev.PhotoID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return nil
		}
		return err
	}
	if err := s.repo.DeletePhoto(ctx, ev.UserID, ev.PhotoID); err != nil {
		return err
	}
	now := s.nowFn()
	for i, id := range existing.PersonIDs {
		disp, norm := "", ""
		if i < len(existing.DisplayNames) {
			disp = existing.DisplayNames[i]
		}
		if i < len(existing.NormalizedNames) {
			norm = existing.NormalizedNames[i]
		}
		if err := s.repo.RecomputePersonStat(ctx, ev.UserID, id, disp, norm, now); err != nil {
			return err
		}
	}
	return nil
}

// HandlePersonRenamed updates display & normalized names across all indexed photos and person_stats.
func (s *SearchService) HandlePersonRenamed(ctx context.Context, ev model.PersonRenamedEvent) error {
	photos, err := s.repo.FindPhotosByPersonID(ctx, ev.UserID, ev.PersonID)
	if err != nil {
		return err
	}
	now := s.nowFn()
	for i := range photos {
		for j, id := range photos[i].PersonIDs {
			if id == ev.PersonID {
				if j < len(photos[i].DisplayNames) {
					photos[i].DisplayNames[j] = ev.NewDisplayName
				}
				if j < len(photos[i].NormalizedNames) {
					photos[i].NormalizedNames[j] = ev.NewNormalizedName
				}
			}
		}
		photos[i].UpdatedAt = now
		if err := s.repo.UpsertPhoto(ctx, &photos[i]); err != nil {
			return err
		}
	}
	return s.repo.RecomputePersonStat(ctx, ev.UserID, ev.PersonID, ev.NewDisplayName, ev.NewNormalizedName, now)
}

// HandlePersonMerged replaces sourcePersonID with target person fields, deduplicates arrays, and updates stats.
func (s *SearchService) HandlePersonMerged(ctx context.Context, ev model.PersonMergedEvent) error {
	photos, err := s.repo.FindPhotosByPersonID(ctx, ev.UserID, ev.SourcePersonID)
	if err != nil {
		return err
	}
	now := s.nowFn()
	for i := range photos {
		p := photos[i]
		seen := make(map[string]struct{}, len(p.PersonIDs))
		newIDs := make([]string, 0, len(p.PersonIDs))
		newDisp := make([]string, 0, len(p.DisplayNames))
		newNorm := make([]string, 0, len(p.NormalizedNames))
		for j, id := range p.PersonIDs {
			disp, norm := "", ""
			if j < len(p.DisplayNames) {
				disp = p.DisplayNames[j]
			}
			if j < len(p.NormalizedNames) {
				norm = p.NormalizedNames[j]
			}
			if id == ev.SourcePersonID {
				id = ev.TargetPersonID
				disp = ev.TargetDisplayName
				norm = ev.TargetNormalizedName
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			newIDs = append(newIDs, id)
			newDisp = append(newDisp, disp)
			newNorm = append(newNorm, norm)
		}
		p.PersonIDs = newIDs
		p.DisplayNames = newDisp
		p.NormalizedNames = newNorm
		p.UpdatedAt = now
		if err := s.repo.UpsertPhoto(ctx, &p); err != nil {
			return err
		}
	}
	if err := s.repo.DeletePersonStat(ctx, ev.UserID, ev.SourcePersonID); err != nil {
		return err
	}
	return s.repo.RecomputePersonStat(ctx, ev.UserID, ev.TargetPersonID, ev.TargetDisplayName, ev.TargetNormalizedName, now)
}

// HandlePersonDeleted removes a deleted person from all indexed photos and person_stats.
func (s *SearchService) HandlePersonDeleted(ctx context.Context, ev model.PersonDeletedEvent) error {
	photos, err := s.repo.FindPhotosByPersonID(ctx, ev.UserID, ev.PersonID)
	if err != nil {
		return err
	}
	now := s.nowFn()
	for i := range photos {
		p := photos[i]
		newIDs := make([]string, 0, len(p.PersonIDs))
		newDisp := make([]string, 0, len(p.DisplayNames))
		newNorm := make([]string, 0, len(p.NormalizedNames))
		for j, id := range p.PersonIDs {
			if id == ev.PersonID {
				continue
			}
			newIDs = append(newIDs, id)
			if j < len(p.DisplayNames) {
				newDisp = append(newDisp, p.DisplayNames[j])
			}
			if j < len(p.NormalizedNames) {
				newNorm = append(newNorm, p.NormalizedNames[j])
			}
		}
		if len(newIDs) == 0 {
			if err := s.repo.DeletePhoto(ctx, ev.UserID, p.ID); err != nil {
				return err
			}
			continue
		}
		p.PersonIDs = newIDs
		p.DisplayNames = newDisp
		p.NormalizedNames = newNorm
		p.UpdatedAt = now
		if err := s.repo.UpsertPhoto(ctx, &p); err != nil {
			return err
		}
	}
	return s.repo.DeletePersonStat(ctx, ev.UserID, ev.PersonID)
}
