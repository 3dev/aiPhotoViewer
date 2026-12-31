package db

import (
	"context"
	"errors"
	"testing"

	"github.com/3dev/photo/model"
	"github.com/google/uuid"
	"github.com/qdrant/go-client/qdrant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type mockQdrantClient struct{ mock.Mock }

func (m *mockQdrantClient) CollectionExists(ctx context.Context, name string) (bool, error) {
	a := m.Called(ctx, name)
	return a.Bool(0), a.Error(1)
}
func (m *mockQdrantClient) CreateCollection(ctx context.Context, req *qdrant.CreateCollection) error {
	return m.Called(ctx, req).Error(0)
}
func (m *mockQdrantClient) CreateFieldIndex(ctx context.Context, req *qdrant.CreateFieldIndexCollection) (*qdrant.UpdateResult, error) {
	a := m.Called(ctx, req)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*qdrant.UpdateResult), a.Error(1)
}
func (m *mockQdrantClient) Count(ctx context.Context, req *qdrant.CountPoints) (uint64, error) {
	a := m.Called(ctx, req)
	return a.Get(0).(uint64), a.Error(1)
}
func (m *mockQdrantClient) Upsert(ctx context.Context, req *qdrant.UpsertPoints) (*qdrant.UpdateResult, error) {
	a := m.Called(ctx, req)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*qdrant.UpdateResult), a.Error(1)
}
func (m *mockQdrantClient) Delete(ctx context.Context, req *qdrant.DeletePoints) (*qdrant.UpdateResult, error) {
	a := m.Called(ctx, req)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*qdrant.UpdateResult), a.Error(1)
}
func (m *mockQdrantClient) SetPayload(ctx context.Context, req *qdrant.SetPayloadPoints) (*qdrant.UpdateResult, error) {
	a := m.Called(ctx, req)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*qdrant.UpdateResult), a.Error(1)
}
func (m *mockQdrantClient) Query(ctx context.Context, req *qdrant.QueryPoints) ([]*qdrant.ScoredPoint, error) {
	a := m.Called(ctx, req)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).([]*qdrant.ScoredPoint), a.Error(1)
}
func (m *mockQdrantClient) Close() error {
	return m.Called().Error(0)
}

func TestFacePointUUID(t *testing.T) {
	rawUUID := "123e4567-e89b-12d3-a456-426614174000"
	tests := []struct {
		name  string
		input string
		check func(t *testing.T, got string)
	}{
		{
			name:  "strips fac_ prefix from valid uuid",
			input: "fac_" + rawUUID,
			check: func(t *testing.T, got string) { assert.Equal(t, rawUUID, got) },
		},
		{
			name:  "non-uuid produces deterministic valid uuid",
			input: "custom-face-id",
			check: func(t *testing.T, got string) {
				_, err := uuid.Parse(got)
				require.NoError(t, err)
				assert.Equal(t, got, FacePointUUID("custom-face-id"))
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.check(t, FacePointUUID(tc.input))
		})
	}
}

func TestQdrantStore_EnsureAndCount(t *testing.T) {
	ctx := context.Background()

	t.Run("creates collection and indexes when missing", func(t *testing.T) {
		mc := new(mockQdrantClient)
		st := NewQdrantStore(mc, "face_embeddings")
		mc.On("CollectionExists", ctx, "face_embeddings").Return(false, nil).Once()
		mc.On("CreateCollection", ctx, mock.MatchedBy(func(r *qdrant.CreateCollection) bool {
			p := r.GetVectorsConfig().GetParams()
			return r.CollectionName == "face_embeddings" && p.GetSize() == 128 && p.GetDistance() == qdrant.Distance_Cosine
		})).Return(nil).Once()
		mc.On("CreateFieldIndex", ctx, mock.Anything).Return(&qdrant.UpdateResult{}, nil).Times(3)
		require.NoError(t, st.EnsureCollection(ctx))
		mc.AssertExpectations(t)
	})

	t.Run("skips create when collection exists", func(t *testing.T) {
		mc := new(mockQdrantClient)
		st := NewQdrantStore(mc, "face_embeddings")
		mc.On("CollectionExists", ctx, "face_embeddings").Return(true, nil).Once()
		mc.On("CreateFieldIndex", ctx, mock.Anything).Return(&qdrant.UpdateResult{}, nil).Times(3)
		require.NoError(t, st.EnsureCollection(ctx))
	})

	t.Run("propagates errors", func(t *testing.T) {
		mc := new(mockQdrantClient)
		st := NewQdrantStore(mc, "face_embeddings")
		mc.On("CollectionExists", ctx, "face_embeddings").Return(false, errors.New("boom")).Once()
		require.Error(t, st.EnsureCollection(ctx))

		mc.On("CollectionExists", ctx, "face_embeddings").Return(false, nil).Once()
		mc.On("CreateCollection", ctx, mock.Anything).Return(errors.New("boom")).Once()
		require.Error(t, st.EnsureCollection(ctx))

		mc.On("CollectionExists", ctx, "face_embeddings").Return(true, nil).Once()
		mc.On("CreateFieldIndex", ctx, mock.Anything).Return(nil, errors.New("boom")).Once()
		require.Error(t, st.EnsureCollection(ctx))
	})

	t.Run("count points", func(t *testing.T) {
		mc := new(mockQdrantClient)
		st := NewQdrantStore(mc, "face_embeddings")
		mc.On("Count", ctx, mock.Anything).Return(uint64(42), nil).Once()
		got, err := st.CountPoints(ctx)
		require.NoError(t, err)
		assert.Equal(t, uint64(42), got)

		mc.On("Count", ctx, mock.Anything).Return(uint64(0), errors.New("down")).Once()
		_, err = st.CountPoints(ctx)
		require.Error(t, err)
	})
}

func TestQdrantStore_CRUDAndSearch(t *testing.T) {
	ctx := context.Background()
	mc := new(mockQdrantClient)
	st := NewQdrantStore(mc, "face_embeddings")

	// Empty embedding skipped cleanly
	require.NoError(t, st.UpsertFace(ctx, model.FaceVectorPoint{FaceID: "f1"}))
	require.NoError(t, st.UpsertBatch(ctx, nil))

	// UpsertFace
	mc.On("Upsert", ctx, mock.MatchedBy(func(r *qdrant.UpsertPoints) bool {
		return len(r.Points) == 1 && r.Points[0].Payload["person_name"].GetStringValue() == "Mary"
	})).Return(&qdrant.UpdateResult{}, nil).Once()
	require.NoError(t, st.UpsertFace(ctx, model.FaceVectorPoint{
		FaceID: "fac_123e4567-e89b-12d3-a456-426614174000", UserID: "u1", PhotoID: "p1", PersonID: "per1", PersonName: "Mary", Embedding: []float64{0.6, 0.8},
	}))

	// UpsertBatch chunks over qdrantBatchSize and skips invalid entries
	batch := make([]model.FaceVectorPoint, 0, qdrantBatchSize+2)
	batch = append(batch, model.FaceVectorPoint{FaceID: "skip", PersonID: "", Embedding: []float64{1, 0}})
	for i := 0; i < qdrantBatchSize+1; i++ {
		batch = append(batch, model.FaceVectorPoint{FaceID: "fac_x", UserID: "u1", PhotoID: "p1", PersonID: "per1", PersonName: "Mary", Embedding: []float64{0.6, 0.8}})
	}
	mc.On("Upsert", ctx, mock.Anything).Return(&qdrant.UpdateResult{}, nil).Times(2)
	require.NoError(t, st.UpsertBatch(ctx, batch))

	mc.On("Upsert", ctx, mock.Anything).Return(nil, errors.New("fail")).Once()
	require.Error(t, st.UpsertFace(ctx, model.FaceVectorPoint{FaceID: "f1", PersonID: "per1", Embedding: []float64{1, 0}}))

	// DeleteFace, DeleteByPhoto, DeleteByPerson
	mc.On("Delete", ctx, mock.Anything).Return(&qdrant.UpdateResult{}, nil).Times(3)
	require.NoError(t, st.DeleteFace(ctx, "fac_123e4567-e89b-12d3-a456-426614174000"))
	require.NoError(t, st.DeleteByPhoto(ctx, "u1", "p1"))
	require.NoError(t, st.DeleteByPerson(ctx, "u1", "per1"))

	mc.On("Delete", ctx, mock.Anything).Return(nil, errors.New("fail")).Times(3)
	require.Error(t, st.DeleteFace(ctx, "f1"))
	require.Error(t, st.DeleteByPhoto(ctx, "u1", "p1"))
	require.Error(t, st.DeleteByPerson(ctx, "u1", "per1"))

	// UpdatePersonPayload
	mc.On("SetPayload", ctx, mock.MatchedBy(func(r *qdrant.SetPayloadPoints) bool {
		return r.Payload["person_id"].GetStringValue() == "per2" && r.Payload["person_name"].GetStringValue() == "Maria"
	})).Return(&qdrant.UpdateResult{}, nil).Once()
	require.NoError(t, st.UpdatePersonPayload(ctx, "u1", "per1", "per2", "Maria"))
	mc.On("SetPayload", ctx, mock.Anything).Return(nil, errors.New("fail")).Once()
	require.Error(t, st.UpdatePersonPayload(ctx, "u1", "per1", "per2", "Maria"))

	// SearchSimilar
	matches, err := st.SearchSimilar(ctx, "u1", nil, 5, 0.38)
	require.NoError(t, err)
	assert.Empty(t, matches)

	mc.On("Query", ctx, mock.Anything).Return([]*qdrant.ScoredPoint{
		{
			Score: 0.91,
			Payload: qdrant.NewValueMap(map[string]any{
				"face_id":     "fac_1",
				"person_id":   "per1",
				"person_name": "Mary",
			}),
		},
	}, nil).Once()
	matches, err = st.SearchSimilar(ctx, "u1", []float64{0.6, 0.8}, 5, 0.38)
	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Equal(t, "fac_1", matches[0].FaceID)
	assert.Equal(t, "per1", matches[0].PersonID)
	assert.Equal(t, "Mary", matches[0].PersonName)
	assert.InDelta(t, 0.91, matches[0].Score, 1e-5)

	mc.On("Query", ctx, mock.Anything).Return(nil, errors.New("boom")).Once()
	_, err = st.SearchSimilar(ctx, "u1", []float64{0.6, 0.8}, 5, 0.38)
	require.Error(t, err)

	// Close
	mc.On("Close").Return(nil).Once()
	require.NoError(t, st.Close())
}
