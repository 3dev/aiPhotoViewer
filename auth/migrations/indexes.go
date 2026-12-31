package migrations

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// IndexCreator abstracts MongoDB collection index creation for testability.
type IndexCreator interface {
	CreateMany(ctx context.Context, models []mongo.IndexModel, opts ...options.Lister[options.CreateIndexesOptions]) ([]string, error)
}

// CollectionProvider resolves a named collection's IndexCreator.
type CollectionProvider func(name string) IndexCreator

// EnsureIndexes idempotently creates required indexes for auth_db.
func EnsureIndexes(ctx context.Context, getCollection CollectionProvider) error {
	usersIndexes := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "email_normalized", Value: 1}},
			Options: options.Index().SetName("ux_users_email_normalized").SetUnique(true),
		},
		{
			Keys:    bson.D{{Key: "username_normalized", Value: 1}},
			Options: options.Index().SetName("ux_users_username_normalized").SetUnique(true),
		},
	}
	if _, err := getCollection("users").CreateMany(ctx, usersIndexes); err != nil {
		return fmt.Errorf("create users indexes failed: %w", err)
	}

	tokensIndexes := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "token_hash", Value: 1}},
			Options: options.Index().SetName("ux_refresh_tokens_hash").SetUnique(true),
		},
		{
			Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "family_id", Value: 1}},
			Options: options.Index().SetName("ix_refresh_tokens_user_family"),
		},
		{
			Keys:    bson.D{{Key: "expires_at", Value: 1}},
			Options: options.Index().SetName("ttl_refresh_tokens_expires").SetExpireAfterSeconds(0),
		},
	}
	if _, err := getCollection("refresh_tokens").CreateMany(ctx, tokensIndexes); err != nil {
		return fmt.Errorf("create refresh_tokens indexes failed: %w", err)
	}
	return nil
}
