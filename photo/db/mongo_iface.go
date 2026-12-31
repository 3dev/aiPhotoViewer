package db

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ErrNotFound is returned when a document does not exist.
var ErrNotFound = errors.New("document not found")

// ErrDuplicate is returned on unique index violations.
var ErrDuplicate = errors.New("duplicate document")

// Decoder abstracts mongo.SingleResult.
type Decoder interface {
	Decode(v any) error
}

// Cursor abstracts mongo.Cursor.
type Cursor interface {
	All(ctx context.Context, results any) error
	Close(ctx context.Context) error
}

// Collection abstracts MongoDB collection methods for unit testing.
type Collection interface {
	InsertOne(ctx context.Context, document any, opts ...options.Lister[options.InsertOneOptions]) (*mongo.InsertOneResult, error)
	FindOne(ctx context.Context, filter any, opts ...options.Lister[options.FindOneOptions]) Decoder
	Find(ctx context.Context, filter any, opts ...options.Lister[options.FindOptions]) (Cursor, error)
	UpdateOne(ctx context.Context, filter any, update any, opts ...options.Lister[options.UpdateOneOptions]) (*mongo.UpdateResult, error)
	UpdateMany(ctx context.Context, filter any, update any, opts ...options.Lister[options.UpdateManyOptions]) (*mongo.UpdateResult, error)
	DeleteOne(ctx context.Context, filter any, opts ...options.Lister[options.DeleteOneOptions]) (*mongo.DeleteResult, error)
	CountDocuments(ctx context.Context, filter any, opts ...options.Lister[options.CountOptions]) (int64, error)
}

// MongoCollectionAdapter wraps *mongo.Collection.
type MongoCollectionAdapter struct{ coll *mongo.Collection }

// NewMongoCollectionAdapter constructs an adapter for *mongo.Collection.
func NewMongoCollectionAdapter(coll *mongo.Collection) *MongoCollectionAdapter {
	return &MongoCollectionAdapter{coll: coll}
}

func (a *MongoCollectionAdapter) InsertOne(ctx context.Context, doc any, opts ...options.Lister[options.InsertOneOptions]) (*mongo.InsertOneResult, error) {
	return a.coll.InsertOne(ctx, doc, opts...)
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
func (a *MongoCollectionAdapter) UpdateMany(ctx context.Context, filter, update any, opts ...options.Lister[options.UpdateManyOptions]) (*mongo.UpdateResult, error) {
	return a.coll.UpdateMany(ctx, filter, update, opts...)
}
func (a *MongoCollectionAdapter) DeleteOne(ctx context.Context, filter any, opts ...options.Lister[options.DeleteOneOptions]) (*mongo.DeleteResult, error) {
	return a.coll.DeleteOne(ctx, filter, opts...)
}
func (a *MongoCollectionAdapter) CountDocuments(ctx context.Context, filter any, opts ...options.Lister[options.CountOptions]) (int64, error) {
	return a.coll.CountDocuments(ctx, filter, opts...)
}
