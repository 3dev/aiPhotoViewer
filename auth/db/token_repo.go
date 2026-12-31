package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/3dev/auth/model"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// TokenRepo persists rotating refresh tokens in auth_db.refresh_tokens.
type TokenRepo struct {
	coll Collection
}

// NewTokenRepo creates a new TokenRepo.
func NewTokenRepo(coll Collection) *TokenRepo {
	return &TokenRepo{coll: coll}
}

// Create inserts a refresh token record.
func (r *TokenRepo) Create(ctx context.Context, token *model.RefreshToken) error {
	if _, err := r.coll.InsertOne(ctx, token); err != nil {
		return fmt.Errorf("insert refresh token failed: %w", err)
	}
	return nil
}

// FindByHash retrieves a refresh token by its SHA-256 hash.
func (r *TokenRepo) FindByHash(ctx context.Context, hash string) (*model.RefreshToken, error) {
	var token model.RefreshToken
	err := r.coll.FindOne(ctx, bson.M{"token_hash": hash}).Decode(&token)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("find refresh token failed: %w", err)
	}
	return &token, nil
}

// MarkRotated revokes a refresh token and records its replacement hash.
func (r *TokenRepo) MarkRotated(ctx context.Context, hash, replacedByHash string, revokedAt time.Time) error {
	_, err := r.coll.UpdateOne(
		ctx,
		bson.M{"token_hash": hash},
		bson.M{"$set": bson.M{
			"revoked_at":       revokedAt,
			"replaced_by_hash": replacedByHash,
		}},
	)
	if err != nil {
		return fmt.Errorf("mark refresh token rotated failed: %w", err)
	}
	return nil
}

// RevokeFamily revokes all active tokens belonging to a token family.
func (r *TokenRepo) RevokeFamily(ctx context.Context, familyID string, revokedAt time.Time) error {
	_, err := r.coll.UpdateMany(
		ctx,
		bson.M{"family_id": familyID, "revoked_at": nil},
		bson.M{"$set": bson.M{"revoked_at": revokedAt}},
	)
	if err != nil {
		return fmt.Errorf("revoke token family failed: %w", err)
	}
	return nil
}
