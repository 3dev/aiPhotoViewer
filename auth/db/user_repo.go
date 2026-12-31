package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/3dev/auth/model"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// UserRepo persists and queries users in auth_db.users.
type UserRepo struct {
	coll Collection
}

// NewUserRepo creates a new UserRepo.
func NewUserRepo(coll Collection) *UserRepo {
	return &UserRepo{coll: coll}
}

// Create inserts a new user document, mapping duplicate key errors to ErrDuplicate.
func (r *UserRepo) Create(ctx context.Context, user *model.User) error {
	if _, err := r.coll.InsertOne(ctx, user); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return ErrDuplicate
		}
		return fmt.Errorf("insert user failed: %w", err)
	}
	return nil
}

// FindByID fetches a user by primary ID.
func (r *UserRepo) FindByID(ctx context.Context, id string) (*model.User, error) {
	var user model.User
	err := r.coll.FindOne(ctx, bson.M{"_id": id}).Decode(&user)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("find user by id failed: %w", err)
	}
	return &user, nil
}

// FindByIdentifier fetches a user by normalized email or username.
func (r *UserRepo) FindByIdentifier(ctx context.Context, normalized string) (*model.User, error) {
	filter := bson.M{
		"$or": []bson.M{
			{"email_normalized": normalized},
			{"username_normalized": normalized},
		},
	}
	var user model.User
	err := r.coll.FindOne(ctx, filter).Decode(&user)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("find user by identifier failed: %w", err)
	}
	return &user, nil
}
