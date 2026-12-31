package db

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ErrNotFound is returned when a requested document does not exist.
var ErrNotFound = errors.New("document not found")

// ErrDuplicate is returned on unique index conflicts.
var ErrDuplicate = errors.New("duplicate document")

// Decoder abstracts mongo.SingleResult.Decode for unit testing.
type Decoder interface {
	Decode(v any) error
}

// Collection abstracts the MongoDB collection operations used by auth repositories.
type Collection interface {
	InsertOne(ctx context.Context, document any, opts ...options.Lister[options.InsertOneOptions]) (*mongo.InsertOneResult, error)
	FindOne(ctx context.Context, filter any, opts ...options.Lister[options.FindOneOptions]) Decoder
	UpdateOne(ctx context.Context, filter any, update any, opts ...options.Lister[options.UpdateOneOptions]) (*mongo.UpdateResult, error)
	UpdateMany(ctx context.Context, filter any, update any, opts ...options.Lister[options.UpdateManyOptions]) (*mongo.UpdateResult, error)
}

// MongoCollectionAdapter adapts *mongo.Collection to the Collection interface.
type MongoCollectionAdapter struct {
	coll *mongo.Collection
}

// NewMongoCollectionAdapter wraps a concrete *mongo.Collection.
func NewMongoCollectionAdapter(coll *mongo.Collection) *MongoCollectionAdapter {
	return &MongoCollectionAdapter{coll: coll}
}

func (a *MongoCollectionAdapter) InsertOne(ctx context.Context, document any, opts ...options.Lister[options.InsertOneOptions]) (*mongo.InsertOneResult, error) {
	return a.coll.InsertOne(ctx, document, opts...)
}

func (a *MongoCollectionAdapter) FindOne(ctx context.Context, filter any, opts ...options.Lister[options.FindOneOptions]) Decoder {
	return a.coll.FindOne(ctx, filter, opts...)
}

func (a *MongoCollectionAdapter) UpdateOne(ctx context.Context, filter any, update any, opts ...options.Lister[options.UpdateOneOptions]) (*mongo.UpdateResult, error) {
	return a.coll.UpdateOne(ctx, filter, update, opts...)
}

func (a *MongoCollectionAdapter) UpdateMany(ctx context.Context, filter any, update any, opts ...options.Lister[options.UpdateManyOptions]) (*mongo.UpdateResult, error) {
	return a.coll.UpdateMany(ctx, filter, update, opts...)
}
