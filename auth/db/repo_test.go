package db

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/3dev/auth/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type stubDecoder struct {
	err    error
	assign func(v any)
}

func (s stubDecoder) Decode(v any) error {
	if s.err != nil {
		return s.err
	}
	if s.assign != nil {
		s.assign(v)
	}
	return nil
}

type mockCollection struct {
	mock.Mock
}

func (m *mockCollection) InsertOne(ctx context.Context, doc any, opts ...options.Lister[options.InsertOneOptions]) (*mongo.InsertOneResult, error) {
	args := m.Called(ctx, doc)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*mongo.InsertOneResult), args.Error(1)
}

func (m *mockCollection) FindOne(ctx context.Context, filter any, opts ...options.Lister[options.FindOneOptions]) Decoder {
	args := m.Called(ctx, filter)
	return args.Get(0).(Decoder)
}

func (m *mockCollection) UpdateOne(ctx context.Context, filter any, update any, opts ...options.Lister[options.UpdateOneOptions]) (*mongo.UpdateResult, error) {
	args := m.Called(ctx, filter, update)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*mongo.UpdateResult), args.Error(1)
}

func (m *mockCollection) UpdateMany(ctx context.Context, filter any, update any, opts ...options.Lister[options.UpdateManyOptions]) (*mongo.UpdateResult, error) {
	args := m.Called(ctx, filter, update)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*mongo.UpdateResult), args.Error(1)
}

func TestUserRepo_Create(t *testing.T) {
	dupErr := mongo.WriteException{WriteErrors: []mongo.WriteError{{Code: 11000}}}
	tests := []struct {
		name    string
		retErr  error
		wantErr error
		anyErr  bool
	}{
		{name: "success"},
		{name: "duplicate key", retErr: dupErr, wantErr: ErrDuplicate},
		{name: "generic error", retErr: errors.New("io fail"), anyErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mc := new(mockCollection)
			mc.On("InsertOne", mock.Anything, mock.Anything).Return(&mongo.InsertOneResult{}, tc.retErr)
			repo := NewUserRepo(mc)
			err := repo.Create(context.Background(), &model.User{ID: "u1"})
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else if tc.anyErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestUserRepo_FindMethods(t *testing.T) {
	tests := []struct {
		name    string
		dec     Decoder
		wantErr error
		anyErr  bool
	}{
		{
			name: "found",
			dec: stubDecoder{assign: func(v any) {
				u := v.(*model.User)
				u.ID = "u1"
				u.Email = "a@b.com"
			}},
		},
		{name: "not found", dec: stubDecoder{err: mongo.ErrNoDocuments}, wantErr: ErrNotFound},
		{name: "db error", dec: stubDecoder{err: errors.New("conn reset")}, anyErr: true},
	}

	for _, tc := range tests {
		t.Run("byID_"+tc.name, func(t *testing.T) {
			mc := new(mockCollection)
			mc.On("FindOne", mock.Anything, mock.Anything).Return(tc.dec)
			u, err := NewUserRepo(mc).FindByID(context.Background(), "u1")
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, u)
			} else if tc.anyErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, "u1", u.ID)
			}
		})
		t.Run("byIdentifier_"+tc.name, func(t *testing.T) {
			mc := new(mockCollection)
			mc.On("FindOne", mock.Anything, mock.Anything).Return(tc.dec)
			u, err := NewUserRepo(mc).FindByIdentifier(context.Background(), "a@b.com")
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, u)
			} else if tc.anyErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, "a@b.com", u.Email)
			}
		})
	}
}

func TestTokenRepo(t *testing.T) {
	now := time.Now().UTC()
	t.Run("create ok and err", func(t *testing.T) {
		mc := new(mockCollection)
		mc.On("InsertOne", mock.Anything, mock.Anything).Return(&mongo.InsertOneResult{}, nil).Once()
		require.NoError(t, NewTokenRepo(mc).Create(context.Background(), &model.RefreshToken{ID: "t1"}))

		mc.On("InsertOne", mock.Anything, mock.Anything).Return(nil, errors.New("fail")).Once()
		require.Error(t, NewTokenRepo(mc).Create(context.Background(), &model.RefreshToken{ID: "t2"}))
	})

	t.Run("find by hash", func(t *testing.T) {
		mc := new(mockCollection)
		mc.On("FindOne", mock.Anything, mock.Anything).Return(stubDecoder{assign: func(v any) {
			rt := v.(*model.RefreshToken)
			rt.ID = "t1"
			rt.UserID = "u1"
		}}).Once()
		rt, err := NewTokenRepo(mc).FindByHash(context.Background(), "hash")
		require.NoError(t, err)
		assert.Equal(t, "u1", rt.UserID)

		mc.On("FindOne", mock.Anything, mock.Anything).Return(stubDecoder{err: mongo.ErrNoDocuments}).Once()
		_, err = NewTokenRepo(mc).FindByHash(context.Background(), "missing")
		require.ErrorIs(t, err, ErrNotFound)

		mc.On("FindOne", mock.Anything, mock.Anything).Return(stubDecoder{err: errors.New("boom")}).Once()
		_, err = NewTokenRepo(mc).FindByHash(context.Background(), "err")
		require.Error(t, err)
	})

	t.Run("mark rotated and revoke family", func(t *testing.T) {
		mc := new(mockCollection)
		mc.On("UpdateOne", mock.Anything, mock.Anything, mock.Anything).Return(&mongo.UpdateResult{}, nil).Once()
		require.NoError(t, NewTokenRepo(mc).MarkRotated(context.Background(), "old", "new", now))

		mc.On("UpdateOne", mock.Anything, mock.Anything, mock.Anything).Return(nil, errors.New("err")).Once()
		require.Error(t, NewTokenRepo(mc).MarkRotated(context.Background(), "old", "new", now))

		mc.On("UpdateMany", mock.Anything, mock.Anything, mock.Anything).Return(&mongo.UpdateResult{}, nil).Once()
		require.NoError(t, NewTokenRepo(mc).RevokeFamily(context.Background(), "fam1", now))

		mc.On("UpdateMany", mock.Anything, mock.Anything, mock.Anything).Return(nil, errors.New("err")).Once()
		require.Error(t, NewTokenRepo(mc).RevokeFamily(context.Background(), "fam1", now))
	})
}
