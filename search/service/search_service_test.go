package service

import (
	"context"
	"testing"
	"time"

	"github.com/3dev/search/db"
	"github.com/3dev/search/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type mockSearchRepo struct{ mock.Mock }

func (m *mockSearchRepo) SearchPhotos(ctx context.Context, userID string, names []string, page, limit int) ([]model.IndexedPhoto, int64, error) {
	a := m.Called(ctx, userID, names, page, limit)
	return a.Get(0).([]model.IndexedPhoto), a.Get(1).(int64), a.Error(2)
}
func (m *mockSearchRepo) FindPeopleByNames(ctx context.Context, userID string, names []string) ([]model.PersonStat, error) {
	a := m.Called(ctx, userID, names)
	return a.Get(0).([]model.PersonStat), a.Error(1)
}
func (m *mockSearchRepo) AutocompletePeople(ctx context.Context, userID, prefix string, limit int) ([]model.PersonStat, error) {
	a := m.Called(ctx, userID, prefix, limit)
	return a.Get(0).([]model.PersonStat), a.Error(1)
}
func (m *mockSearchRepo) FindPhoto(ctx context.Context, userID, photoID string) (*model.IndexedPhoto, error) {
	a := m.Called(ctx, userID, photoID)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*model.IndexedPhoto), a.Error(1)
}
func (m *mockSearchRepo) UpsertPhoto(ctx context.Context, p *model.IndexedPhoto) error {
	return m.Called(ctx, p).Error(0)
}
func (m *mockSearchRepo) DeletePhoto(ctx context.Context, userID, photoID string) error {
	return m.Called(ctx, userID, photoID).Error(0)
}
func (m *mockSearchRepo) FindPhotosByPersonID(ctx context.Context, userID, personID string) ([]model.IndexedPhoto, error) {
	a := m.Called(ctx, userID, personID)
	return a.Get(0).([]model.IndexedPhoto), a.Error(1)
}
func (m *mockSearchRepo) RecomputePersonStat(ctx context.Context, userID, personID, displayName, normalizedName string, now time.Time) error {
	return m.Called(ctx, userID, personID, displayName, normalizedName, now).Error(0)
}
func (m *mockSearchRepo) DeletePersonStat(ctx context.Context, userID, personID string) error {
	return m.Called(ctx, userID, personID).Error(0)
}

func TestSearchService_SearchAndAutocomplete(t *testing.T) {
	ctx := context.Background()
	mr := new(mockSearchRepo)
	svc := NewSearchService(mr)

	mr.On("SearchPhotos", ctx, "u1", []string{"mary", "paul"}, 1, 24).
		Return([]model.IndexedPhoto{{ID: "p1", DisplayNames: []string{"Mary", "Paul"}}}, int64(1), nil).Once()
	mr.On("FindPeopleByNames", ctx, "u1", []string{"mary", "paul"}).
		Return([]model.PersonStat{{ID: "per1", DisplayName: "Mary"}}, nil).Once()

	res, err := svc.SearchPhotos(ctx, "u1", "Mary and Paul", 0, 500)
	require.NoError(t, err)
	assert.Equal(t, []string{"mary", "paul"}, res.ParsedNames)
	assert.Len(t, res.Items, 1)

	mr.On("AutocompletePeople", ctx, "u1", "ma", 10).
		Return([]model.PersonStat{{ID: "per1", DisplayName: "Mary"}}, nil).Once()
	auto, err := svc.AutocompletePeople(ctx, "u1", "ma", 0)
	require.NoError(t, err)
	assert.Len(t, auto, 1)
}

func TestSearchService_EventProjections(t *testing.T) {
	ctx := context.Background()
	mr := new(mockSearchRepo)
	svc := NewSearchService(mr)

	// Stale event ignored
	mr.On("FindPhoto", ctx, "u1", "p1").Return(&model.IndexedPhoto{ID: "p1", EventVersion: 5}, nil).Once()
	require.NoError(t, svc.HandlePhotoTagged(ctx, model.PhotoTaggedEvent{UserID: "u1", PhotoID: "p1", EventVersion: 3}))

	// Fresh event upserts & recomputes stats
	mr.On("FindPhoto", ctx, "u1", "p1").Return(nil, db.ErrNotFound).Once()
	mr.On("UpsertPhoto", ctx, mock.MatchedBy(func(p *model.IndexedPhoto) bool {
		return len(p.NormalizedNames) == 2 && p.EventVersion == 1
	})).Return(nil).Once()
	mr.On("RecomputePersonStat", ctx, "u1", "per1", "Mary", "mary", mock.Anything).Return(nil).Once()
	mr.On("RecomputePersonStat", ctx, "u1", "per2", "Paul", "paul", mock.Anything).Return(nil).Once()
	require.NoError(t, svc.HandlePhotoTagged(ctx, model.PhotoTaggedEvent{
		UserID: "u1", PhotoID: "p1", EventVersion: 1,
		People: []model.PersonRef{
			{PersonID: "per1", DisplayName: "Mary", NormalizedName: "mary"},
			{PersonID: "per2", DisplayName: "Paul", NormalizedName: "paul"},
			{PersonID: "per1", DisplayName: "Mary", NormalizedName: "mary"}, // duplicate deduplicated
		},
	}))

	// Empty people list deletes photo from index
	mr.On("FindPhoto", ctx, "u1", "p1").Return(&model.IndexedPhoto{
		ID: "p1", EventVersion: 1, PersonIDs: []string{"per1"}, DisplayNames: []string{"Mary"}, NormalizedNames: []string{"mary"},
	}, nil).Once()
	mr.On("DeletePhoto", ctx, "u1", "p1").Return(nil).Once()
	mr.On("RecomputePersonStat", ctx, "u1", "per1", "Mary", "mary", mock.Anything).Return(nil).Once()
	require.NoError(t, svc.HandlePhotoTagged(ctx, model.PhotoTaggedEvent{UserID: "u1", PhotoID: "p1", EventVersion: 2}))

	// HandlePhotoDeleted missing & present
	mr.On("FindPhoto", ctx, "u1", "gone").Return(nil, db.ErrNotFound).Once()
	require.NoError(t, svc.HandlePhotoDeleted(ctx, model.PhotoDeletedEvent{UserID: "u1", PhotoID: "gone"}))

	mr.On("FindPhoto", ctx, "u1", "p2").Return(&model.IndexedPhoto{
		ID: "p2", PersonIDs: []string{"per1"}, DisplayNames: []string{"Mary"}, NormalizedNames: []string{"mary"},
	}, nil).Once()
	mr.On("DeletePhoto", ctx, "u1", "p2").Return(nil).Once()
	mr.On("RecomputePersonStat", ctx, "u1", "per1", "Mary", "mary", mock.Anything).Return(nil).Once()
	require.NoError(t, svc.HandlePhotoDeleted(ctx, model.PhotoDeletedEvent{UserID: "u1", PhotoID: "p2"}))

	// HandlePersonRenamed
	mr.On("FindPhotosByPersonID", ctx, "u1", "per1").Return([]model.IndexedPhoto{
		{ID: "p3", PersonIDs: []string{"per1"}, DisplayNames: []string{"Mary"}, NormalizedNames: []string{"mary"}},
	}, nil).Once()
	mr.On("UpsertPhoto", ctx, mock.MatchedBy(func(p *model.IndexedPhoto) bool {
		return p.DisplayNames[0] == "Mary Jane" && p.NormalizedNames[0] == "mary jane"
	})).Return(nil).Once()
	mr.On("RecomputePersonStat", ctx, "u1", "per1", "Mary Jane", "mary jane", mock.Anything).Return(nil).Once()
	require.NoError(t, svc.HandlePersonRenamed(ctx, model.PersonRenamedEvent{
		UserID: "u1", PersonID: "per1", NewDisplayName: "Mary Jane", NewNormalizedName: "mary jane",
	}))

	// HandlePersonMerged deduplicates when both source and target exist on the same photo
	mr.On("FindPhotosByPersonID", ctx, "u1", "src").Return([]model.IndexedPhoto{
		{
			ID:              "p4",
			PersonIDs:       []string{"src", "tgt"},
			DisplayNames:    []string{"Mary J", "Mary Jane"},
			NormalizedNames: []string{"mary j", "mary jane"},
		},
	}, nil).Once()
	mr.On("UpsertPhoto", ctx, mock.MatchedBy(func(p *model.IndexedPhoto) bool {
		return len(p.PersonIDs) == 1 && p.PersonIDs[0] == "tgt"
	})).Return(nil).Once()
	mr.On("DeletePersonStat", ctx, "u1", "src").Return(nil).Once()
	mr.On("RecomputePersonStat", ctx, "u1", "tgt", "Mary Jane", "mary jane", mock.Anything).Return(nil).Once()
	require.NoError(t, svc.HandlePersonMerged(ctx, model.PersonMergedEvent{
		UserID: "u1", SourcePersonID: "src", TargetPersonID: "tgt",
		TargetDisplayName: "Mary Jane", TargetNormalizedName: "mary jane",
	}))

	// HandlePersonDeleted strips person from multi-person photo and deletes single-person photo from index
	mr.On("FindPhotosByPersonID", ctx, "u1", "del_p").Return([]model.IndexedPhoto{
		{ID: "p5", PersonIDs: []string{"del_p", "keep_p"}, DisplayNames: []string{"Del", "Keep"}, NormalizedNames: []string{"del", "keep"}},
		{ID: "p6", PersonIDs: []string{"del_p"}, DisplayNames: []string{"Del"}, NormalizedNames: []string{"del"}},
	}, nil).Once()
	mr.On("UpsertPhoto", ctx, mock.MatchedBy(func(p *model.IndexedPhoto) bool {
		return p.ID == "p5" && len(p.PersonIDs) == 1 && p.PersonIDs[0] == "keep_p"
	})).Return(nil).Once()
	mr.On("DeletePhoto", ctx, "u1", "p6").Return(nil).Once()
	mr.On("DeletePersonStat", ctx, "u1", "del_p").Return(nil).Once()
	require.NoError(t, svc.HandlePersonDeleted(ctx, model.PersonDeletedEvent{
		UserID: "u1", PersonID: "del_p", NormalizedName: "del",
	}))
}
