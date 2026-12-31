package db

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/3dev/photo/model"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// PersonRepo persists normalized per-user Person records in photo_db.people.
type PersonRepo struct {
	coll Collection
}

// NewPersonRepo creates a new PersonRepo.
func NewPersonRepo(coll Collection) *PersonRepo {
	return &PersonRepo{coll: coll}
}

// Create inserts a new Person document.
func (r *PersonRepo) Create(ctx context.Context, person *model.Person) error {
	if _, err := r.coll.InsertOne(ctx, person); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return ErrDuplicate
		}
		return fmt.Errorf("insert person failed: %w", err)
	}
	return nil
}

// FindByID fetches a person owned by userID.
func (r *PersonRepo) FindByID(ctx context.Context, userID, personID string) (*model.Person, error) {
	var p model.Person
	err := r.coll.FindOne(ctx, bson.M{"_id": personID, "user_id": userID}).Decode(&p)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("find person by id failed: %w", err)
	}
	return &p, nil
}

// FindByNormalizedName fetches a person by userID and normalized name.
func (r *PersonRepo) FindByNormalizedName(ctx context.Context, userID, normalized string) (*model.Person, error) {
	var p model.Person
	err := r.coll.FindOne(ctx, bson.M{"user_id": userID, "normalized_name": normalized}).Decode(&p)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("find person by name failed: %w", err)
	}
	return &p, nil
}

// List returns people for userID optionally filtered by name prefix.
func (r *PersonRepo) List(ctx context.Context, userID, prefix string) ([]model.Person, error) {
	filter := bson.M{"user_id": userID}
	if norm := model.NormalizeName(prefix); norm != "" {
		filter["normalized_name"] = bson.M{"$regex": "^" + regexp.QuoteMeta(norm)}
	}
	opts := options.Find().SetSort(bson.D{{Key: "photo_count", Value: -1}, {Key: "display_name", Value: 1}})
	cur, err := r.coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, fmt.Errorf("list people failed: %w", err)
	}
	defer func() { _ = cur.Close(ctx) }()

	var items []model.Person
	if err := cur.All(ctx, &items); err != nil {
		return nil, fmt.Errorf("decode people failed: %w", err)
	}
	if items == nil {
		items = []model.Person{}
	}
	return items, nil
}

// SetPhotoCount updates a person's photo_count.
func (r *PersonRepo) SetPhotoCount(ctx context.Context, userID, personID string, count int64, now time.Time) error {
	_, err := r.coll.UpdateOne(
		ctx,
		bson.M{"_id": personID, "user_id": userID},
		bson.M{"$set": bson.M{"photo_count": count, "updated_at": now}},
	)
	if err != nil {
		return fmt.Errorf("update person count failed: %w", err)
	}
	return nil
}

// Rename updates display_name and normalized_name for a person.
func (r *PersonRepo) Rename(ctx context.Context, userID, personID, newDisplay, newNormalized string, now time.Time) error {
	res, err := r.coll.UpdateOne(
		ctx,
		bson.M{"_id": personID, "user_id": userID},
		bson.M{"$set": bson.M{
			"display_name":    newDisplay,
			"normalized_name": newNormalized,
			"updated_at":      now,
		}},
	)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return ErrDuplicate
		}
		return fmt.Errorf("rename person failed: %w", err)
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete removes a person record.
func (r *PersonRepo) Delete(ctx context.Context, userID, personID string) error {
	res, err := r.coll.DeleteOne(ctx, bson.M{"_id": personID, "user_id": userID})
	if err != nil {
		return fmt.Errorf("delete person failed: %w", err)
	}
	if res.DeletedCount == 0 {
		return ErrNotFound
	}
	return nil
}
