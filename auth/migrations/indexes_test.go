package migrations

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type mockIndexCreator struct {
	mock.Mock
}

func (m *mockIndexCreator) CreateMany(ctx context.Context, models []mongo.IndexModel, opts ...options.Lister[options.CreateIndexesOptions]) ([]string, error) {
	args := m.Called(ctx, models)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]string), args.Error(1)
}

func TestEnsureIndexes(t *testing.T) {
	tests := []struct {
		name      string
		usersErr  error
		tokensErr error
		wantErr   bool
	}{
		{name: "creates all indexes successfully"},
		{name: "fails on users index error", usersErr: errors.New("boom"), wantErr: true},
		{name: "fails on tokens index error", tokensErr: errors.New("boom"), wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			usersMock := new(mockIndexCreator)
			tokensMock := new(mockIndexCreator)
			usersMock.On("CreateMany", mock.Anything, mock.MatchedBy(func(m []mongo.IndexModel) bool {
				return len(m) == 2
			})).Return([]string{"u1", "u2"}, tc.usersErr)
			if tc.usersErr == nil {
				tokensMock.On("CreateMany", mock.Anything, mock.MatchedBy(func(m []mongo.IndexModel) bool {
					return len(m) == 3
				})).Return([]string{"t1", "t2", "t3"}, tc.tokensErr)
			}

			err := EnsureIndexes(context.Background(), func(name string) IndexCreator {
				if name == "users" {
					return usersMock
				}
				return tokensMock
			})

			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.True(t, usersMock.AssertExpectations(t))
			assert.True(t, tokensMock.AssertExpectations(t))
		})
	}
}
