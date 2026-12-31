package db

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/3dev/photo/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type stubDecoder struct {
	err    error
	assign func(v any)
}

func (s stubDecoder) Decode(v any) error {
	if s.err != nil {
		return s.err
	}
	if s.assign != nil {
		s.assign(v)
	}
	return nil
}

type stubCursor struct {
	err    error
	assign func(v any)
}

func (c stubCursor) All(ctx context.Context, results any) error {
	if c.err != nil {
		return c.err
	}
	if c.assign != nil {
		c.assign(results)
	}
	return nil
}
func (c stubCursor) Close(ctx context.Context) error { return nil }

type mockColl struct{ mock.Mock }

func (m *mockColl) InsertOne(ctx context.Context, doc any, opts ...options.Lister[options.InsertOneOptions]) (*mongo.InsertOneResult, error) {
	a := m.Called(ctx, doc)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*mongo.InsertOneResult), a.Error(1)
}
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
func (m *mockColl) UpdateMany(ctx context.Context, filter, update any, opts ...options.Lister[options.UpdateManyOptions]) (*mongo.UpdateResult, error) {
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

func TestLocalStorage(t *testing.T) {
	st := NewLocalStorage(t.TempDir())
	require.NoError(t, st.Save("u1/p1/normalized.jpg", []byte("hello")))

	rc, size, err := st.Open("u1/p1/normalized.jpg")
	require.NoError(t, err)
	assert.Equal(t, int64(5), size)
	data, err := io.ReadAll(rc)
	require.NoError(t, err)
	_ = rc.Close()
	assert.Equal(t, "hello", string(data))

	_, _, err = st.Open("u1/missing.jpg")
	require.ErrorIs(t, err, ErrNotFound)

	require.Error(t, st.Save("../../evil.jpg", []byte("x")))
	_, _, err = st.Open("/etc/passwd")
	require.Error(t, err)
	require.Error(t, st.Delete("../escape"))
	require.Error(t, st.DeleteDir(".."))

	require.NoError(t, st.Delete("u1/p1/missing.jpg"))
	require.NoError(t, st.Delete("u1/p1/normalized.jpg"))
	_, _, err = st.Open("u1/p1/normalized.jpg")
	require.ErrorIs(t, err, ErrNotFound)

	require.NoError(t, st.DeleteDir("u1/p1"))
	_, _, err = st.Open("u1/p1/normalized.jpg")
	require.ErrorIs(t, err, ErrNotFound)
}

func TestPhotoRepo(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()

	t.Run("create and find", func(t *testing.T) {
		mc := new(mockColl)
		r := NewPhotoRepo(mc)
		mc.On("InsertOne", mock.Anything, mock.Anything).Return(&mongo.InsertOneResult{}, nil).Once()
		require.NoError(t, r.Create(ctx, &model.Photo{ID: "p1"}))

		mc.On("InsertOne", mock.Anything, mock.Anything).Return(nil, errors.New("fail")).Once()
		require.Error(t, r.Create(ctx, &model.Photo{ID: "p2"}))

		mc.On("FindOne", mock.Anything, mock.Anything).Return(stubDecoder{assign: func(v any) {
			v.(*model.Photo).ID = "p1"
		}}).Once()
		p, err := r.FindByID(ctx, "u1", "p1")
		require.NoError(t, err)
		assert.Equal(t, "p1", p.ID)

		mc.On("FindOne", mock.Anything, mock.Anything).Return(stubDecoder{err: mongo.ErrNoDocuments}).Once()
		_, err = r.FindByID(ctx, "u1", "missing")
		require.ErrorIs(t, err, ErrNotFound)
	})

	t.Run("list save delete count face updates", func(t *testing.T) {
		mc := new(mockColl)
		r := NewPhotoRepo(mc)

		mc.On("CountDocuments", mock.Anything, mock.Anything).Return(int64(1), nil).Times(2)
		mc.On("Find", mock.Anything, mock.Anything).Return(stubCursor{assign: func(v any) {
			*v.(*[]model.Photo) = []model.Photo{{ID: "p1"}}
		}}, nil).Once()
		items, total, nt, err := r.List(ctx, "u1", "needs_tagging", 1, 20)
		require.NoError(t, err)
		assert.Len(t, items, 1)
		assert.Equal(t, int64(1), total)
		assert.Equal(t, int64(1), nt)

		mc.On("UpdateOne", mock.Anything, mock.Anything, mock.Anything).Return(&mongo.UpdateResult{MatchedCount: 1}, nil).Once()
		require.NoError(t, r.Save(ctx, &model.Photo{ID: "p1", UserID: "u1"}))

		mc.On("UpdateOne", mock.Anything, mock.Anything, mock.Anything).Return(&mongo.UpdateResult{MatchedCount: 0}, nil).Once()
		require.ErrorIs(t, r.Save(ctx, &model.Photo{ID: "p1", UserID: "u1"}), ErrNotFound)

		mc.On("DeleteOne", mock.Anything, mock.Anything).Return(&mongo.DeleteResult{DeletedCount: 1}, nil).Once()
		require.NoError(t, r.Delete(ctx, "u1", "p1"))

		mc.On("DeleteOne", mock.Anything, mock.Anything).Return(&mongo.DeleteResult{DeletedCount: 0}, nil).Once()
		require.ErrorIs(t, r.Delete(ctx, "u1", "p1"), ErrNotFound)

		mc.On("CountDocuments", mock.Anything, mock.Anything).Return(int64(3), nil).Once()
		c, err := r.CountPhotosWithPerson(ctx, "u1", "per1")
		require.NoError(t, err)
		assert.Equal(t, int64(3), c)

		mc.On("UpdateMany", mock.Anything, mock.Anything, mock.Anything).Return(&mongo.UpdateResult{}, nil).Times(2)
		require.NoError(t, r.RenamePersonInFaces(ctx, "u1", "per1", "Mary", "mary", now))
		require.NoError(t, r.MergePersonInFaces(ctx, "u1", "per1", "per2", "Mary", "mary", now))
	})
}

func TestPersonRepo(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	dupErr := mongo.WriteException{WriteErrors: []mongo.WriteError{{Code: 11000}}}

	mc := new(mockColl)
	r := NewPersonRepo(mc)

	mc.On("InsertOne", mock.Anything, mock.Anything).Return(&mongo.InsertOneResult{}, nil).Once()
	require.NoError(t, r.Create(ctx, &model.Person{ID: "per1"}))
	mc.On("InsertOne", mock.Anything, mock.Anything).Return(nil, dupErr).Once()
	require.ErrorIs(t, r.Create(ctx, &model.Person{ID: "per1"}), ErrDuplicate)

	mc.On("FindOne", mock.Anything, mock.Anything).Return(stubDecoder{assign: func(v any) {
		v.(*model.Person).ID = "per1"
	}}).Times(2)
	p, err := r.FindByID(ctx, "u1", "per1")
	require.NoError(t, err)
	assert.Equal(t, "per1", p.ID)
	p, err = r.FindByNormalizedName(ctx, "u1", "mary")
	require.NoError(t, err)
	assert.Equal(t, "per1", p.ID)

	mc.On("FindOne", mock.Anything, mock.Anything).Return(stubDecoder{err: mongo.ErrNoDocuments}).Times(2)
	_, err = r.FindByID(ctx, "u1", "x")
	require.ErrorIs(t, err, ErrNotFound)
	_, err = r.FindByNormalizedName(ctx, "u1", "x")
	require.ErrorIs(t, err, ErrNotFound)

	mc.On("Find", mock.Anything, mock.Anything).Return(stubCursor{assign: func(v any) {
		*v.(*[]model.Person) = []model.Person{{ID: "per1"}}
	}}, nil).Once()
	list, err := r.List(ctx, "u1", "ma")
	require.NoError(t, err)
	assert.Len(t, list, 1)

	mc.On("UpdateOne", mock.Anything, mock.Anything, mock.Anything).Return(&mongo.UpdateResult{MatchedCount: 1}, nil).Times(2)
	require.NoError(t, r.SetPhotoCount(ctx, "u1", "per1", 5, now))
	require.NoError(t, r.Rename(ctx, "u1", "per1", "Mary J", "mary j", now))

	mc.On("UpdateOne", mock.Anything, mock.Anything, mock.Anything).Return(nil, dupErr).Once()
	require.ErrorIs(t, r.Rename(ctx, "u1", "per1", "Dup", "dup", now), ErrDuplicate)

	mc.On("UpdateOne", mock.Anything, mock.Anything, mock.Anything).Return(&mongo.UpdateResult{MatchedCount: 0}, nil).Once()
	require.ErrorIs(t, r.Rename(ctx, "u1", "missing", "Dup", "dup", now), ErrNotFound)

	mc.On("DeleteOne", mock.Anything, mock.Anything).Return(&mongo.DeleteResult{DeletedCount: 1}, nil).Once()
	require.NoError(t, r.Delete(ctx, "u1", "per1"))
	mc.On("DeleteOne", mock.Anything, mock.Anything).Return(&mongo.DeleteResult{DeletedCount: 0}, nil).Once()
	require.ErrorIs(t, r.Delete(ctx, "u1", "per1"), ErrNotFound)

	// Extra error paths for coverage
	mc.On("InsertOne", mock.Anything, mock.Anything).Return(nil, errors.New("io")).Once()
	require.Error(t, r.Create(ctx, &model.Person{ID: "e"}))
	mc.On("FindOne", mock.Anything, mock.Anything).Return(stubDecoder{err: errors.New("io")}).Times(2)
	_, err = r.FindByID(ctx, "u1", "e")
	require.Error(t, err)
	_, err = r.FindByNormalizedName(ctx, "u1", "e")
	require.Error(t, err)
	mc.On("Find", mock.Anything, mock.Anything).Return(nil, errors.New("io")).Once()
	_, err = r.List(ctx, "u1", "")
	require.Error(t, err)
	mc.On("UpdateOne", mock.Anything, mock.Anything, mock.Anything).Return(nil, errors.New("io")).Times(2)
	require.Error(t, r.SetPhotoCount(ctx, "u1", "e", 1, now))
	require.Error(t, r.Rename(ctx, "u1", "e", "A", "a", now))
	mc.On("DeleteOne", mock.Anything, mock.Anything).Return(nil, errors.New("io")).Once()
	require.Error(t, r.Delete(ctx, "u1", "e"))

	// Extra PhotoRepo error paths
	pr := NewPhotoRepo(mc)
	mc.On("CountDocuments", mock.Anything, mock.Anything).Return(int64(0), errors.New("io")).Times(2)
	_, _, _, err = pr.List(ctx, "u1", "all", 1, 10)
	require.Error(t, err)
	_, err = pr.CountPhotosWithPerson(ctx, "u1", "p")
	require.Error(t, err)
	mc.On("UpdateOne", mock.Anything, mock.Anything, mock.Anything).Return(nil, errors.New("io")).Once()
	require.Error(t, pr.Save(ctx, &model.Photo{ID: "p1", UserID: "u1"}))
	mc.On("DeleteOne", mock.Anything, mock.Anything).Return(nil, errors.New("io")).Once()
	require.Error(t, pr.Delete(ctx, "u1", "p1"))
	mc.On("UpdateMany", mock.Anything, mock.Anything, mock.Anything).Return(nil, errors.New("io")).Times(2)
	require.Error(t, pr.RenamePersonInFaces(ctx, "u1", "p", "a", "a", now))
	require.Error(t, pr.MergePersonInFaces(ctx, "u1", "p", "q", "a", "a", now))

	mc.On("UpdateMany", mock.Anything, mock.Anything, mock.Anything).Return(&mongo.UpdateResult{}, nil).Once()
	require.NoError(t, pr.ClearPersonFromFaces(ctx, "u1", "p", now))
	mc.On("UpdateMany", mock.Anything, mock.Anything, mock.Anything).Return(nil, errors.New("io")).Once()
	require.Error(t, pr.ClearPersonFromFaces(ctx, "u1", "p", now))

	mc.On("Find", mock.Anything, mock.Anything).Return(stubCursor{assign: func(v any) {
		*v.(*[]model.Photo) = []model.Photo{
			{
				ID:     "p1",
				UserID: "u1",
				Faces: []model.Face{
					{FaceID: "fac_1", Status: model.FaceStatusTagged, PersonID: "per1", PersonName: "Mary", Embedding: []float64{0.6, 0.8}},
					{FaceID: "fac_2", Status: model.FaceStatusIgnored, Embedding: []float64{0.1, 0.2}},
				},
			},
		}
	}}, nil).Once()
	points, err := pr.FindAllTaggedFacePoints(ctx)
	require.NoError(t, err)
	require.Len(t, points, 1)
	assert.Equal(t, "u1", points[0].UserID)
	assert.Equal(t, "p1", points[0].PhotoID)
	assert.Equal(t, "fac_1", points[0].FaceID)
	assert.Equal(t, "Mary", points[0].PersonName)

	mc.On("Find", mock.Anything, mock.Anything).Return(nil, errors.New("io")).Once()
	_, err = pr.FindAllTaggedFacePoints(ctx)
	require.Error(t, err)
}
