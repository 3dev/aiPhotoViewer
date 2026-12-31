package migrations

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type mockIdx struct{ mock.Mock }

func (m *mockIdx) CreateMany(ctx context.Context, models []mongo.IndexModel, opts ...options.Lister[options.CreateIndexesOptions]) ([]string, error) {
	args := m.Called(ctx, models)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]string), args.Error(1)
}

func TestEnsureIndexes(t *testing.T) {
	tests := []struct {
		name      string
		photosErr error
		peopleErr error
		wantErr   bool
	}{
		{name: "ok"},
		{name: "photos fail", photosErr: errors.New("boom"), wantErr: true},
		{name: "people fail", peopleErr: errors.New("boom"), wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pm, pp := new(mockIdx), new(mockIdx)
			pm.On("CreateMany", mock.Anything, mock.Anything).Return([]string{"1"}, tc.photosErr)
			if tc.photosErr == nil {
				pp.On("CreateMany", mock.Anything, mock.Anything).Return([]string{"2"}, tc.peopleErr)
			}
			err := EnsureIndexes(context.Background(), func(name string) IndexCreator {
				if name == "photos" {
					return pm
				}
				return pp
			})
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
