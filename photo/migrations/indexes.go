package migrations

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// IndexCreator abstracts MongoDB index creation for unit testing.
type IndexCreator interface {
	CreateMany(ctx context.Context, models []mongo.IndexModel, opts ...options.Lister[options.CreateIndexesOptions]) ([]string, error)
}

// CollectionProvider returns an IndexCreator for a collection name.
type CollectionProvider func(name string) IndexCreator

// EnsureIndexes idempotently creates indexes for photo_db.
func EnsureIndexes(ctx context.Context, getCollection CollectionProvider) error {
	photoIndexes := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "uploaded_at", Value: -1}},
			Options: options.Index().SetName("ix_photos_user_uploaded"),
		},
		{
			Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "status", Value: 1}, {Key: "uploaded_at", Value: -1}},
			Options: options.Index().SetName("ix_photos_user_status_uploaded"),
		},
		{
			Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "faces.person_id", Value: 1}},
			Options: options.Index().SetName("ix_photos_user_faces_person"),
		},
	}
	if _, err := getCollection("photos").CreateMany(ctx, photoIndexes); err != nil {
		return fmt.Errorf("create photos indexes failed: %w", err)
	}

	peopleIndexes := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "normalized_name", Value: 1}},
			Options: options.Index().SetName("ux_people_user_normalized").SetUnique(true),
		},
		{
			Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "display_name", Value: 1}},
			Options: options.Index().SetName("ix_people_user_display"),
		},
	}
	if _, err := getCollection("people").CreateMany(ctx, peopleIndexes); err != nil {
		return fmt.Errorf("create people indexes failed: %w", err)
	}
	return nil
}
