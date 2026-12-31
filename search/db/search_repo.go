package db

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/3dev/search/model"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ErrNotFound indicates a document does not exist.
var ErrNotFound = errors.New("document not found")

// Decoder abstracts mongo.SingleResult.
type Decoder interface{ Decode(v any) error }

// Cursor abstracts mongo.Cursor.
type Cursor interface {
	All(ctx context.Context, results any) error
	Close(ctx context.Context) error
}

// Collection abstracts MongoDB collection methods for unit testing.
type Collection interface {
	FindOne(ctx context.Context, filter any, opts ...options.Lister[options.FindOneOptions]) Decoder
	Find(ctx context.Context, filter any, opts ...options.Lister[options.FindOptions]) (Cursor, error)
	UpdateOne(ctx context.Context, filter any, update any, opts ...options.Lister[options.UpdateOneOptions]) (*mongo.UpdateResult, error)
	DeleteOne(ctx context.Context, filter any, opts ...options.Lister[options.DeleteOneOptions]) (*mongo.DeleteResult, error)
	CountDocuments(ctx context.Context, filter any, opts ...options.Lister[options.CountOptions]) (int64, error)
}

// MongoCollectionAdapter adapts *mongo.Collection.
type MongoCollectionAdapter struct{ coll *mongo.Collection }

func NewMongoCollectionAdapter(coll *mongo.Collection) *MongoCollectionAdapter {
	return &MongoCollectionAdapter{coll: coll}
}

func (a *MongoCollectionAdapter) FindOne(ctx context.Context, filter any, opts ...options.Lister[options.FindOneOptions]) Decoder {
	return a.coll.FindOne(ctx, filter, opts...)
}
func (a *MongoCollectionAdapter) Find(ctx context.Context, filter any, opts ...options.Lister[options.FindOptions]) (Cursor, error) {
	return a.coll.Find(ctx, filter, opts...)
}
func (a *MongoCollectionAdapter) UpdateOne(ctx context.Context, filter, update any, opts ...options.Lister[options.UpdateOneOptions]) (*mongo.UpdateResult, error) {
	return a.coll.UpdateOne(ctx, filter, update, opts...)
}
func (a *MongoCollectionAdapter) DeleteOne(ctx context.Context, filter any, opts ...options.Lister[options.DeleteOneOptions]) (*mongo.DeleteResult, error) {
	return a.coll.DeleteOne(ctx, filter, opts...)
}
func (a *MongoCollectionAdapter) CountDocuments(ctx context.Context, filter any, opts ...options.Lister[options.CountOptions]) (int64, error) {
	return a.coll.CountDocuments(ctx, filter, opts...)
}

// SearchRepo manages search_db.indexed_photos and search_db.person_stats.
type SearchRepo struct {
	photos Collection
	stats  Collection
}

// NewSearchRepo constructs a SearchRepo.
func NewSearchRepo(photos, stats Collection) *SearchRepo {
	return &SearchRepo{photos: photos, stats: stats}
}

// SearchPhotos queries indexed_photos matching ALL normalized names for userID (AND-intersection).
func (r *SearchRepo) SearchPhotos(ctx context.Context, userID string, normalizedNames []string, page, limit int) ([]model.IndexedPhoto, int64, error) {
	filter := bson.M{"user_id": userID}
	if len(normalizedNames) > 0 {
		filter["normalized_names"] = bson.M{"$all": normalizedNames}
	}

	total, err := r.photos.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("count search photos failed: %w", err)
	}

	opts := options.Find().
		SetSort(bson.D{{Key: "uploaded_at", Value: -1}}).
		SetSkip(int64((page - 1) * limit)).
		SetLimit(int64(limit))
	cur, err := r.photos.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, fmt.Errorf("find search photos failed: %w", err)
	}
	defer func() { _ = cur.Close(ctx) }()

	var items []model.IndexedPhoto
	if err := cur.All(ctx, &items); err != nil {
		return nil, 0, fmt.Errorf("decode search photos failed: %w", err)
	}
	if items == nil {
		items = []model.IndexedPhoto{}
	}
	return items, total, nil
}

// FindPeopleByNames returns person_stats matching exact normalized names for userID.
func (r *SearchRepo) FindPeopleByNames(ctx context.Context, userID string, normalizedNames []string) ([]model.PersonStat, error) {
	if len(normalizedNames) == 0 {
		return []model.PersonStat{}, nil
	}
	cur, err := r.stats.Find(ctx, bson.M{"user_id": userID, "normalized_name": bson.M{"$in": normalizedNames}})
	if err != nil {
		return nil, fmt.Errorf("find people by names failed: %w", err)
	}
	defer func() { _ = cur.Close(ctx) }()

	var items []model.PersonStat
	if err := cur.All(ctx, &items); err != nil {
		return nil, fmt.Errorf("decode people by names failed: %w", err)
	}
	if items == nil {
		items = []model.PersonStat{}
	}
	return items, nil
}

// AutocompletePeople returns people whose normalized_name starts with prefix, sorted by photo_count desc.
func (r *SearchRepo) AutocompletePeople(ctx context.Context, userID, prefix string, limit int) ([]model.PersonStat, error) {
	filter := bson.M{"user_id": userID}
	if norm := model.NormalizeName(prefix); norm != "" {
		filter["normalized_name"] = bson.M{"$regex": "^" + regexp.QuoteMeta(norm)}
	}
	opts := options.Find().
		SetSort(bson.D{{Key: "photo_count", Value: -1}, {Key: "display_name", Value: 1}}).
		SetLimit(int64(limit))
	cur, err := r.stats.Find(ctx, filter, opts)
	if err != nil {
		return nil, fmt.Errorf("autocomplete people failed: %w", err)
	}
	defer func() { _ = cur.Close(ctx) }()

	var items []model.PersonStat
	if err := cur.All(ctx, &items); err != nil {
		return nil, fmt.Errorf("decode autocomplete people failed: %w", err)
	}
	if items == nil {
		items = []model.PersonStat{}
	}
	return items, nil
}

// FindPhoto returns an indexed photo document or ErrNotFound.
func (r *SearchRepo) FindPhoto(ctx context.Context, userID, photoID string) (*model.IndexedPhoto, error) {
	var p model.IndexedPhoto
	err := r.photos.FindOne(ctx, bson.M{"_id": photoID, "user_id": userID}).Decode(&p)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("find indexed photo failed: %w", err)
	}
	return &p, nil
}

// UpsertPhoto upserts an indexed photo document.
func (r *SearchRepo) UpsertPhoto(ctx context.Context, p *model.IndexedPhoto) error {
	_, err := r.photos.UpdateOne(
		ctx,
		bson.M{"_id": p.ID, "user_id": p.UserID},
		bson.M{"$set": p},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return fmt.Errorf("upsert indexed photo failed: %w", err)
	}
	return nil
}

// DeletePhoto removes an indexed photo document.
func (r *SearchRepo) DeletePhoto(ctx context.Context, userID, photoID string) error {
	if _, err := r.photos.DeleteOne(ctx, bson.M{"_id": photoID, "user_id": userID}); err != nil {
		return fmt.Errorf("delete indexed photo failed: %w", err)
	}
	return nil
}

// FindPhotosByPersonID returns all indexed photos referencing personID for userID.
func (r *SearchRepo) FindPhotosByPersonID(ctx context.Context, userID, personID string) ([]model.IndexedPhoto, error) {
	cur, err := r.photos.Find(ctx, bson.M{"user_id": userID, "person_ids": personID})
	if err != nil {
		return nil, fmt.Errorf("find photos by person failed: %w", err)
	}
	defer func() { _ = cur.Close(ctx) }()

	var items []model.IndexedPhoto
	if err := cur.All(ctx, &items); err != nil {
		return nil, fmt.Errorf("decode photos by person failed: %w", err)
	}
	return items, nil
}

// RecomputePersonStat counts distinct indexed photos containing personID and upserts or deletes person_stats.
func (r *SearchRepo) RecomputePersonStat(ctx context.Context, userID, personID, displayName, normalizedName string, now time.Time) error {
	count, err := r.photos.CountDocuments(ctx, bson.M{"user_id": userID, "person_ids": personID})
	if err != nil {
		return fmt.Errorf("count photos for person stat failed: %w", err)
	}
	if count == 0 {
		if _, err := r.stats.DeleteOne(ctx, bson.M{"_id": personID, "user_id": userID}); err != nil {
			return fmt.Errorf("delete zero-count person stat failed: %w", err)
		}
		return nil
	}
	update := bson.M{
		"$set": bson.M{
			"user_id":         userID,
			"display_name":    displayName,
			"normalized_name": normalizedName,
			"photo_count":     count,
			"updated_at":      now,
		},
	}
	if _, err := r.stats.UpdateOne(ctx, bson.M{"_id": personID, "user_id": userID}, update, options.UpdateOne().SetUpsert(true)); err != nil {
		return fmt.Errorf("upsert person stat failed: %w", err)
	}
	return nil
}

// DeletePersonStat removes a person_stats document.
func (r *SearchRepo) DeletePersonStat(ctx context.Context, userID, personID string) error {
	if _, err := r.stats.DeleteOne(ctx, bson.M{"_id": personID, "user_id": userID}); err != nil {
		return fmt.Errorf("delete person stat failed: %w", err)
	}
	return nil
}
