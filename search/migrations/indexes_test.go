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
	a := m.Called(ctx, models)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).([]string), a.Error(1)
}

func TestEnsureIndexes(t *testing.T) {
	tests := []struct {
		name     string
		pErr     error
		sErr     error
		wantErr  bool
	}{
		{name: "ok"},
		{name: "photos fail", pErr: errors.New("boom"), wantErr: true},
		{name: "stats fail", sErr: errors.New("boom"), wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pm, sm := new(mockIdx), new(mockIdx)
			pm.On("CreateMany", mock.Anything, mock.Anything).Return([]string{"1"}, tc.pErr)
			if tc.pErr == nil {
				sm.On("CreateMany", mock.Anything, mock.Anything).Return([]string{"2"}, tc.sErr)
			}
			err := EnsureIndexes(context.Background(), func(name string) IndexCreator {
				if name == "indexed_photos" {
					return pm
				}
				return sm
			})
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
