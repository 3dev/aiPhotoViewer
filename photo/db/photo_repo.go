package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/3dev/photo/model"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// PhotoRepo persists and queries photo documents in photo_db.photos.
type PhotoRepo struct {
	coll Collection
}

// NewPhotoRepo creates a new PhotoRepo.
func NewPhotoRepo(coll Collection) *PhotoRepo {
	return &PhotoRepo{coll: coll}
}

// Create inserts a new Photo document.
func (r *PhotoRepo) Create(ctx context.Context, p *model.Photo) error {
	if _, err := r.coll.InsertOne(ctx, p); err != nil {
		return fmt.Errorf("insert photo failed: %w", err)
	}
	return nil
}

// FindByID fetches a photo owned by userID.
func (r *PhotoRepo) FindByID(ctx context.Context, userID, photoID string) (*model.Photo, error) {
	var p model.Photo
	err := r.coll.FindOne(ctx, bson.M{"_id": photoID, "user_id": userID}).Decode(&p)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("find photo failed: %w", err)
	}
	return &p, nil
}

// List returns paginated photos for a user optionally filtered by status.
func (r *PhotoRepo) List(ctx context.Context, userID, status string, page, limit int) ([]model.Photo, int64, int64, error) {
	filter := bson.M{"user_id": userID}
	if status != "" && status != "all" {
		filter["status"] = status
	}

	total, err := r.coll.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("count photos failed: %w", err)
	}
	needsTagging, err := r.coll.CountDocuments(ctx, bson.M{"user_id": userID, "status": model.PhotoStatusNeedsTagging})
	if err != nil {
		return nil, 0, 0, fmt.Errorf("count needs_tagging photos failed: %w", err)
	}

	skip := int64((page - 1) * limit)
	opts := options.Find().
		SetSort(bson.D{{Key: "uploaded_at", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(limit))

	cur, err := r.coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("list photos failed: %w", err)
	}
	defer func() { _ = cur.Close(ctx) }()

	var items []model.Photo
	if err := cur.All(ctx, &items); err != nil {
		return nil, 0, 0, fmt.Errorf("decode photos failed: %w", err)
	}
	if items == nil {
		items = []model.Photo{}
	}
	return items, total, needsTagging, nil
}

// Save replaces the mutable state fields of a photo document (faces, status, counts, version).
func (r *PhotoRepo) Save(ctx context.Context, p *model.Photo) error {
	update := bson.M{
		"$set": bson.M{
			"status":         p.Status,
			"scan_error":     p.ScanError,
			"faces":          p.Faces,
			"untagged_count": p.UntaggedCount,
			"version":        p.Version,
			"scanned_at":     p.ScannedAt,
			"updated_at":     p.UpdatedAt,
		},
	}
	res, err := r.coll.UpdateOne(ctx, bson.M{"_id": p.ID, "user_id": p.UserID}, update)
	if err != nil {
		return fmt.Errorf("save photo failed: %w", err)
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete removes a photo document owned by userID.
func (r *PhotoRepo) Delete(ctx context.Context, userID, photoID string) error {
	res, err := r.coll.DeleteOne(ctx, bson.M{"_id": photoID, "user_id": userID})
	if err != nil {
		return fmt.Errorf("delete photo failed: %w", err)
	}
	if res.DeletedCount == 0 {
		return ErrNotFound
	}
	return nil
}

// CountPhotosWithPerson returns the number of distinct photos containing personID.
func (r *PhotoRepo) CountPhotosWithPerson(ctx context.Context, userID, personID string) (int64, error) {
	count, err := r.coll.CountDocuments(ctx, bson.M{"user_id": userID, "faces.person_id": personID})
	if err != nil {
		return 0, fmt.Errorf("count photos for person failed: %w", err)
	}
	return count, nil
}

// FindAllTaggedFacePoints returns all tagged face embeddings across all users for Qdrant index backfill.
func (r *PhotoRepo) FindAllTaggedFacePoints(ctx context.Context) ([]model.FaceVectorPoint, error) {
	filter := bson.M{
		"faces": bson.M{
			"$elemMatch": bson.M{
				"status":      model.FaceStatusTagged,
				"embedding.0": bson.M{"$exists": true},
			},
		},
	}
	opts := options.Find().SetProjection(bson.M{"user_id": 1, "faces": 1})
	cur, err := r.coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, fmt.Errorf("find tagged face points failed: %w", err)
	}
	defer func() { _ = cur.Close(ctx) }()

	var docs []model.Photo
	if err := cur.All(ctx, &docs); err != nil {
		return nil, fmt.Errorf("decode tagged face points failed: %w", err)
	}
	points := make([]model.FaceVectorPoint, 0)
	for _, doc := range docs {
		for _, f := range doc.Faces {
			if f.Status == model.FaceStatusTagged && f.PersonID != "" && len(f.Embedding) > 0 {
				points = append(points, model.FaceVectorPoint{
					FaceID:     f.FaceID,
					UserID:     doc.UserID,
					PhotoID:    doc.ID,
					PersonID:   f.PersonID,
					PersonName: f.PersonName,
					Embedding:  f.Embedding,
				})
			}
		}
	}
	return points, nil
}

// RenamePersonInFaces updates all face references matching personID across a user's photos.
func (r *PhotoRepo) RenamePersonInFaces(ctx context.Context, userID, personID, newDisplay, newNormalized string, now time.Time) error {
	filter := bson.M{"user_id": userID, "faces.person_id": personID}
	update := bson.M{
		"$set": bson.M{
			"faces.$[elem].person_name":            newDisplay,
			"faces.$[elem].person_name_normalized": newNormalized,
			"faces.$[elem].updated_at":             now,
			"updated_at":                           now,
		},
		"$inc": bson.M{"version": int64(1)},
	}
	opts := options.UpdateMany().SetArrayFilters([]any{bson.M{"elem.person_id": personID}})
	if _, err := r.coll.UpdateMany(ctx, filter, update, opts); err != nil {
		return fmt.Errorf("rename person in faces failed: %w", err)
	}
	return nil
}

// MergePersonInFaces replaces sourcePersonID references with target person fields across a user's photos.
func (r *PhotoRepo) MergePersonInFaces(ctx context.Context, userID, sourceID, targetID, targetDisplay, targetNormalized string, now time.Time) error {
	filter := bson.M{"user_id": userID, "faces.person_id": sourceID}
	update := bson.M{
		"$set": bson.M{
			"faces.$[elem].person_id":              targetID,
			"faces.$[elem].person_name":            targetDisplay,
			"faces.$[elem].person_name_normalized": targetNormalized,
			"faces.$[elem].updated_at":             now,
			"updated_at":                           now,
		},
		"$inc": bson.M{"version": int64(1)},
	}
	opts := options.UpdateMany().SetArrayFilters([]any{bson.M{"elem.person_id": sourceID}})
	if _, err := r.coll.UpdateMany(ctx, filter, update, opts); err != nil {
		return fmt.Errorf("merge person in faces failed: %w", err)
	}
	return nil
}

// ClearPersonFromFaces removes a deleted person's mapping from all faces across a user's photos.
func (r *PhotoRepo) ClearPersonFromFaces(ctx context.Context, userID, personID string, now time.Time) error {
	filter := bson.M{"user_id": userID, "faces.person_id": personID}
	update := bson.M{
		"$set": bson.M{
			"faces.$[elem].person_id":              "",
			"faces.$[elem].person_name":            "",
			"faces.$[elem].person_name_normalized": "",
			"faces.$[elem].status":                 model.FaceStatusIgnored,
			"faces.$[elem].updated_at":             now,
			"updated_at":                           now,
		},
		"$inc": bson.M{"version": int64(1)},
	}
	opts := options.UpdateMany().SetArrayFilters([]any{bson.M{"elem.person_id": personID}})
	if _, err := r.coll.UpdateMany(ctx, filter, update, opts); err != nil {
		return fmt.Errorf("clear person from faces failed: %w", err)
	}
	return nil
}
