package db

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/3dev/search/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type stubDec struct {
	err    error
	assign func(any)
}

func (s stubDec) Decode(v any) error {
	if s.err != nil {
		return s.err
	}
	if s.assign != nil {
		s.assign(v)
	}
	return nil
}

type stubCur struct {
	err    error
	assign func(any)
}

func (c stubCur) All(ctx context.Context, r any) error {
	if c.err != nil {
		return c.err
	}
	if c.assign != nil {
		c.assign(r)
	}
	return nil
}
func (c stubCur) Close(ctx context.Context) error { return nil }

type mockColl struct{ mock.Mock }

func (m *mockColl) FindOne(ctx context.Context, filter any, opts ...options.Lister[options.FindOneOptions]) Decoder {
	return m.Called(ctx, filter).Get(0).(Decoder)
}
func (m *mockColl) Find(ctx context.Context, filter any, opts ...options.Lister[options.FindOptions]) (Cursor, error) {
	a := m.Called(ctx, filter)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(Cursor), a.Error(1)
}
func (m *mockColl) UpdateOne(ctx context.Context, filter, update any, opts ...options.Lister[options.UpdateOneOptions]) (*mongo.UpdateResult, error) {
	a := m.Called(ctx, filter, update)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*mongo.UpdateResult), a.Error(1)
}
func (m *mockColl) DeleteOne(ctx context.Context, filter any, opts ...options.Lister[options.DeleteOneOptions]) (*mongo.DeleteResult, error) {
	a := m.Called(ctx, filter)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*mongo.DeleteResult), a.Error(1)
}
func (m *mockColl) CountDocuments(ctx context.Context, filter any, opts ...options.Lister[options.CountOptions]) (int64, error) {
	a := m.Called(ctx, filter)
	return a.Get(0).(int64), a.Error(1)
}

func TestSearchRepo(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	mp, ms := new(mockColl), new(mockColl)
	repo := NewSearchRepo(mp, ms)

	// SearchPhotos
	mp.On("CountDocuments", mock.Anything, mock.Anything).Return(int64(1), nil).Once()
	mp.On("Find", mock.Anything, mock.Anything).Return(stubCur{assign: func(v any) {
		*v.(*[]model.IndexedPhoto) = []model.IndexedPhoto{{ID: "p1", DisplayNames: []string{"Mary", "Paul"}}}
	}}, nil).Once()
	items, total, err := repo.SearchPhotos(ctx, "u1", []string{"mary", "paul"}, 1, 24)
	require.NoError(t, err)
	assert.Len(t, items, 1)
	assert.Equal(t, int64(1), total)

	// FindPeopleByNames empty & ok
	empty, err := repo.FindPeopleByNames(ctx, "u1", nil)
	require.NoError(t, err)
	assert.Empty(t, empty)
	ms.On("Find", mock.Anything, mock.Anything).Return(stubCur{assign: func(v any) {
		*v.(*[]model.PersonStat) = []model.PersonStat{{ID: "per1", DisplayName: "Mary"}}
	}}, nil).Once()
	people, err := repo.FindPeopleByNames(ctx, "u1", []string{"mary"})
	require.NoError(t, err)
	assert.Len(t, people, 1)

	// Autocomplete
	ms.On("Find", mock.Anything, mock.Anything).Return(stubCur{assign: func(v any) {
		*v.(*[]model.PersonStat) = []model.PersonStat{{ID: "per1", DisplayName: "Mary"}}
	}}, nil).Once()
	auto, err := repo.AutocompletePeople(ctx, "u1", "ma", 10)
	require.NoError(t, err)
	assert.Len(t, auto, 1)

	// FindPhoto ok & not found
	mp.On("FindOne", mock.Anything, mock.Anything).Return(stubDec{assign: func(v any) {
		v.(*model.IndexedPhoto).ID = "p1"
	}}).Once()
	p, err := repo.FindPhoto(ctx, "u1", "p1")
	require.NoError(t, err)
	assert.Equal(t, "p1", p.ID)

	mp.On("FindOne", mock.Anything, mock.Anything).Return(stubDec{err: mongo.ErrNoDocuments}).Once()
	_, err = repo.FindPhoto(ctx, "u1", "missing")
	require.ErrorIs(t, err, ErrNotFound)

	// Upsert / Delete / FindPhotosByPersonID
	mp.On("UpdateOne", mock.Anything, mock.Anything, mock.Anything).Return(&mongo.UpdateResult{}, nil).Once()
	require.NoError(t, repo.UpsertPhoto(ctx, &model.IndexedPhoto{ID: "p1", UserID: "u1"}))
	mp.On("DeleteOne", mock.Anything, mock.Anything).Return(&mongo.DeleteResult{}, nil).Once()
	require.NoError(t, repo.DeletePhoto(ctx, "u1", "p1"))
	mp.On("Find", mock.Anything, mock.Anything).Return(stubCur{assign: func(v any) {
		*v.(*[]model.IndexedPhoto) = []model.IndexedPhoto{{ID: "p1"}}
	}}, nil).Once()
	byP, err := repo.FindPhotosByPersonID(ctx, "u1", "per1")
	require.NoError(t, err)
	assert.Len(t, byP, 1)

	// RecomputePersonStat zero & non-zero
	mp.On("CountDocuments", mock.Anything, mock.Anything).Return(int64(0), nil).Once()
	ms.On("DeleteOne", mock.Anything, mock.Anything).Return(&mongo.DeleteResult{}, nil).Once()
	require.NoError(t, repo.RecomputePersonStat(ctx, "u1", "per1", "Mary", "mary", now))

	mp.On("CountDocuments", mock.Anything, mock.Anything).Return(int64(2), nil).Once()
	ms.On("UpdateOne", mock.Anything, mock.Anything, mock.Anything).Return(&mongo.UpdateResult{}, nil).Once()
	require.NoError(t, repo.RecomputePersonStat(ctx, "u1", "per1", "Mary", "mary", now))

	ms.On("DeleteOne", mock.Anything, mock.Anything).Return(&mongo.DeleteResult{}, nil).Once()
	require.NoError(t, repo.DeletePersonStat(ctx, "u1", "per1"))

	// Error paths
	mp.On("CountDocuments", mock.Anything, mock.Anything).Return(int64(0), errors.New("io")).Times(2)
	_, _, err = repo.SearchPhotos(ctx, "u1", nil, 1, 10)
	require.Error(t, err)
	require.Error(t, repo.RecomputePersonStat(ctx, "u1", "per1", "Mary", "mary", now))
	mp.On("UpdateOne", mock.Anything, mock.Anything, mock.Anything).Return(nil, errors.New("io")).Once()
	require.Error(t, repo.UpsertPhoto(ctx, &model.IndexedPhoto{ID: "p1", UserID: "u1"}))
	mp.On("DeleteOne", mock.Anything, mock.Anything).Return(nil, errors.New("io")).Once()
	require.Error(t, repo.DeletePhoto(ctx, "u1", "p1"))
	ms.On("Find", mock.Anything, mock.Anything).Return(nil, errors.New("io")).Twice()
	_, err = repo.FindPeopleByNames(ctx, "u1", []string{"a"})
	require.Error(t, err)
	_, err = repo.AutocompletePeople(ctx, "u1", "a", 5)
	require.Error(t, err)
	ms.On("DeleteOne", mock.Anything, mock.Anything).Return(nil, errors.New("io")).Once()
	require.Error(t, repo.DeletePersonStat(ctx, "u1", "per1"))
}
