package db

import (
	"context"
	"fmt"
	"strings"

	"github.com/3dev/photo/model"
	"github.com/google/uuid"
	"github.com/qdrant/go-client/qdrant"
)

const (
	faceEmbeddingDim uint64 = 128
	qdrantBatchSize         = 200
)

var payloadIndexFields = []string{"user_id", "person_id", "photo_id"}

// qdrantAPI narrows *qdrant.Client for unit testing.
type qdrantAPI interface {
	CollectionExists(ctx context.Context, collectionName string) (bool, error)
	CreateCollection(ctx context.Context, request *qdrant.CreateCollection) error
	CreateFieldIndex(ctx context.Context, request *qdrant.CreateFieldIndexCollection) (*qdrant.UpdateResult, error)
	Count(ctx context.Context, request *qdrant.CountPoints) (uint64, error)
	Upsert(ctx context.Context, request *qdrant.UpsertPoints) (*qdrant.UpdateResult, error)
	Delete(ctx context.Context, request *qdrant.DeletePoints) (*qdrant.UpdateResult, error)
	SetPayload(ctx context.Context, request *qdrant.SetPayloadPoints) (*qdrant.UpdateResult, error)
	Query(ctx context.Context, request *qdrant.QueryPoints) ([]*qdrant.ScoredPoint, error)
	Close() error
}

// QdrantStore manages face embedding vectors in Qdrant using the official gRPC SDK.
type QdrantStore struct {
	client     qdrantAPI
	collection string
}

// NewQdrantStore wraps a qdrantAPI client for the given collection.
func NewQdrantStore(client qdrantAPI, collection string) *QdrantStore {
	return &QdrantStore{client: client, collection: collection}
}

// ConnectQdrant opens a gRPC connection to Qdrant and returns a QdrantStore.
func ConnectQdrant(host string, port int, apiKey, collection string) (*QdrantStore, error) {
	client, err := qdrant.NewClient(&qdrant.Config{
		Host:                   host,
		Port:                   port,
		APIKey:                 apiKey,
		SkipCompatibilityCheck: true,
	})
	if err != nil {
		return nil, fmt.Errorf("connect qdrant failed: %w", err)
	}
	return NewQdrantStore(client, collection), nil
}

// FacePointUUID maps a face ID (e.g. "fac_<uuid>") into a valid canonical UUID for Qdrant point IDs.
func FacePointUUID(faceID string) string {
	trimmed := strings.TrimPrefix(faceID, "fac_")
	if parsed, err := uuid.Parse(trimmed); err == nil {
		return parsed.String()
	}
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(faceID)).String()
}

// EnsureCollection creates the face embedding collection (if missing) and ensures keyword payload indexes.
func (s *QdrantStore) EnsureCollection(ctx context.Context) error {
	exists, err := s.client.CollectionExists(ctx, s.collection)
	if err != nil {
		return fmt.Errorf("check qdrant collection %q failed: %w", s.collection, err)
	}
	if !exists {
		err = s.client.CreateCollection(ctx, &qdrant.CreateCollection{
			CollectionName: s.collection,
			VectorsConfig: qdrant.NewVectorsConfig(&qdrant.VectorParams{
				Size:     faceEmbeddingDim,
				Distance: qdrant.Distance_Cosine,
			}),
		})
		if err != nil {
			return fmt.Errorf("create qdrant collection %q failed: %w", s.collection, err)
		}
	}

	fieldType := qdrant.FieldType_FieldTypeKeyword
	for _, field := range payloadIndexFields {
		_, err := s.client.CreateFieldIndex(ctx, &qdrant.CreateFieldIndexCollection{
			CollectionName: s.collection,
			FieldName:      field,
			FieldType:      &fieldType,
			Wait:           qdrant.PtrOf(true),
		})
		if err != nil {
			return fmt.Errorf("create qdrant index %q failed: %w", field, err)
		}
	}
	return nil
}

// CountPoints returns the exact number of points stored in the collection.
func (s *QdrantStore) CountPoints(ctx context.Context) (uint64, error) {
	count, err := s.client.Count(ctx, &qdrant.CountPoints{
		CollectionName: s.collection,
		Exact:          qdrant.PtrOf(true),
	})
	if err != nil {
		return 0, fmt.Errorf("count qdrant points failed: %w", err)
	}
	return count, nil
}

// UpsertFace inserts or updates a single tagged face embedding in Qdrant.
func (s *QdrantStore) UpsertFace(ctx context.Context, pt model.FaceVectorPoint) error {
	if len(pt.Embedding) == 0 {
		return nil
	}
	return s.upsertChunk(ctx, []*qdrant.PointStruct{toPointStruct(pt)})
}

// UpsertBatch inserts or updates tagged face embeddings in chunks of qdrantBatchSize.
func (s *QdrantStore) UpsertBatch(ctx context.Context, pts []model.FaceVectorPoint) error {
	chunk := make([]*qdrant.PointStruct, 0, qdrantBatchSize)
	for _, pt := range pts {
		if len(pt.Embedding) == 0 || pt.PersonID == "" {
			continue
		}
		chunk = append(chunk, toPointStruct(pt))
		if len(chunk) == qdrantBatchSize {
			if err := s.upsertChunk(ctx, chunk); err != nil {
				return err
			}
			chunk = make([]*qdrant.PointStruct, 0, qdrantBatchSize)
		}
	}
	if len(chunk) > 0 {
		return s.upsertChunk(ctx, chunk)
	}
	return nil
}

func (s *QdrantStore) upsertChunk(ctx context.Context, points []*qdrant.PointStruct) error {
	_, err := s.client.Upsert(ctx, &qdrant.UpsertPoints{
		CollectionName: s.collection,
		Wait:           qdrant.PtrOf(true),
		Points:         points,
	})
	if err != nil {
		return fmt.Errorf("upsert qdrant points failed: %w", err)
	}
	return nil
}

// DeleteFace deletes a single face point by face ID.
func (s *QdrantStore) DeleteFace(ctx context.Context, faceID string) error {
	_, err := s.client.Delete(ctx, &qdrant.DeletePoints{
		CollectionName: s.collection,
		Wait:           qdrant.PtrOf(true),
		Points:         qdrant.NewPointsSelector(qdrant.NewIDUUID(FacePointUUID(faceID))),
	})
	if err != nil {
		return fmt.Errorf("delete qdrant face %q failed: %w", faceID, err)
	}
	return nil
}

// DeleteByPhoto deletes all face points belonging to userID and photoID.
func (s *QdrantStore) DeleteByPhoto(ctx context.Context, userID, photoID string) error {
	_, err := s.client.Delete(ctx, &qdrant.DeletePoints{
		CollectionName: s.collection,
		Wait:           qdrant.PtrOf(true),
		Points: qdrant.NewPointsSelectorFilter(&qdrant.Filter{
			Must: []*qdrant.Condition{
				qdrant.NewMatchKeyword("user_id", userID),
				qdrant.NewMatchKeyword("photo_id", photoID),
			},
		}),
	})
	if err != nil {
		return fmt.Errorf("delete qdrant photo %q failed: %w", photoID, err)
	}
	return nil
}

// DeleteByPerson deletes all face points belonging to userID and personID.
func (s *QdrantStore) DeleteByPerson(ctx context.Context, userID, personID string) error {
	_, err := s.client.Delete(ctx, &qdrant.DeletePoints{
		CollectionName: s.collection,
		Wait:           qdrant.PtrOf(true),
		Points: qdrant.NewPointsSelectorFilter(&qdrant.Filter{
			Must: []*qdrant.Condition{
				qdrant.NewMatchKeyword("user_id", userID),
				qdrant.NewMatchKeyword("person_id", personID),
			},
		}),
	})
	if err != nil {
		return fmt.Errorf("delete qdrant person %q failed: %w", personID, err)
	}
	return nil
}

// UpdatePersonPayload rewrites person_id and person_name on all points for userID and oldPersonID.
// Handles both person renames (oldPersonID == newPersonID) and merges (oldPersonID != newPersonID).
func (s *QdrantStore) UpdatePersonPayload(ctx context.Context, userID, oldPersonID, newPersonID, newPersonName string) error {
	_, err := s.client.SetPayload(ctx, &qdrant.SetPayloadPoints{
		CollectionName: s.collection,
		Wait:           qdrant.PtrOf(true),
		Payload: qdrant.NewValueMap(map[string]any{
			"person_id":   newPersonID,
			"person_name": newPersonName,
		}),
		PointsSelector: qdrant.NewPointsSelectorFilter(&qdrant.Filter{
			Must: []*qdrant.Condition{
				qdrant.NewMatchKeyword("user_id", userID),
				qdrant.NewMatchKeyword("person_id", oldPersonID),
			},
		}),
	})
	if err != nil {
		return fmt.Errorf("update qdrant person payload failed: %w", err)
	}
	return nil
}

// SearchSimilar returns up to limit tagged faces belonging to userID clearing scoreThreshold.
func (s *QdrantStore) SearchSimilar(ctx context.Context, userID string, embedding []float64, limit int, scoreThreshold float64) ([]model.VectorMatch, error) {
	if len(embedding) == 0 || limit <= 0 {
		return []model.VectorMatch{}, nil
	}
	pts, err := s.client.Query(ctx, &qdrant.QueryPoints{
		CollectionName: s.collection,
		Query:          qdrant.NewQuery(toFloat32(embedding)...),
		Filter: &qdrant.Filter{
			Must: []*qdrant.Condition{
				qdrant.NewMatchKeyword("user_id", userID),
			},
		},
		Limit:          qdrant.PtrOf(uint64(limit)),
		ScoreThreshold: qdrant.PtrOf(float32(scoreThreshold)),
		WithPayload:    qdrant.NewWithPayload(true),
	})
	if err != nil {
		return nil, fmt.Errorf("search qdrant faces failed: %w", err)
	}
	matches := make([]model.VectorMatch, 0, len(pts))
	for _, p := range pts {
		payload := p.GetPayload()
		matches = append(matches, model.VectorMatch{
			FaceID:     payload["face_id"].GetStringValue(),
			PersonID:   payload["person_id"].GetStringValue(),
			PersonName: payload["person_name"].GetStringValue(),
			Score:      float64(p.GetScore()),
		})
	}
	return matches, nil
}

// Close shuts down the underlying gRPC connection.
func (s *QdrantStore) Close() error {
	return s.client.Close()
}

func toPointStruct(pt model.FaceVectorPoint) *qdrant.PointStruct {
	return &qdrant.PointStruct{
		Id:      qdrant.NewIDUUID(FacePointUUID(pt.FaceID)),
		Vectors: qdrant.NewVectors(toFloat32(pt.Embedding)...),
		Payload: qdrant.NewValueMap(map[string]any{
			"face_id":     pt.FaceID,
			"user_id":     pt.UserID,
			"photo_id":    pt.PhotoID,
			"person_id":   pt.PersonID,
			"person_name": pt.PersonName,
		}),
	}
}

func toFloat32(v []float64) []float32 {
	out := make([]float32, len(v))
	for i, x := range v {
		out[i] = float32(x)
	}
	return out
}
