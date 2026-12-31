package migrations

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// IndexCreator abstracts MongoDB index creation for testing.
type IndexCreator interface {
	CreateMany(ctx context.Context, models []mongo.IndexModel, opts ...options.Lister[options.CreateIndexesOptions]) ([]string, error)
}

// CollectionProvider resolves a named collection's IndexCreator.
type CollectionProvider func(name string) IndexCreator

// EnsureIndexes idempotently creates indexes for search_db.
func EnsureIndexes(ctx context.Context, getCollection CollectionProvider) error {
	photoIndexes := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "normalized_names", Value: 1}, {Key: "uploaded_at", Value: -1}},
			Options: options.Index().SetName("ix_indexed_photos_user_names_uploaded"),
		},
		{
			Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "person_ids", Value: 1}},
			Options: options.Index().SetName("ix_indexed_photos_user_person_ids"),
		},
	}
	if _, err := getCollection("indexed_photos").CreateMany(ctx, photoIndexes); err != nil {
		return fmt.Errorf("create indexed_photos indexes failed: %w", err)
	}

	statsIndexes := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "normalized_name", Value: 1}},
			Options: options.Index().SetName("ux_person_stats_user_normalized").SetUnique(true),
		},
		{
			Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "normalized_name", Value: 1}, {Key: "photo_count", Value: -1}},
			Options: options.Index().SetName("ix_person_stats_user_prefix_count"),
		},
	}
	if _, err := getCollection("person_stats").CreateMany(ctx, statsIndexes); err != nil {
		return fmt.Errorf("create person_stats indexes failed: %w", err)
	}
	return nil
}
