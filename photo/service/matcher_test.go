package service

import (
	"testing"

	"github.com/3dev/photo/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCosineSimilarity(t *testing.T) {
	tests := []struct {
		name string
		a, b []float64
		want float64
	}{
		{name: "identical unit vectors", a: []float64{0.6, 0.8}, b: []float64{0.6, 0.8}, want: 1.0},
		{name: "orthogonal vectors", a: []float64{1, 0}, b: []float64{0, 1}, want: 0.0},
		{name: "opposite vectors", a: []float64{1, 0}, b: []float64{-1, 0}, want: -1.0},
		{name: "empty vector", a: nil, b: []float64{1, 0}, want: 0.0},
		{name: "mismatched lengths", a: []float64{1, 0}, b: []float64{1, 0, 0}, want: 0.0},
		{name: "zero norm", a: []float64{0, 0}, b: []float64{1, 0}, want: 0.0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.InDelta(t, tc.want, CosineSimilarity(tc.a, tc.b), 1e-6)
		})
	}
}

func TestMatchEmbedding(t *testing.T) {
	samples := []model.FaceSample{
		{PersonID: "per_mary", PersonName: "Mary", Embedding: []float64{1, 0, 0}},
		{PersonID: "per_mary", PersonName: "Mary", Embedding: []float64{0.9, 0.43589, 0}},
		{PersonID: "per_paul", PersonName: "Paul", Embedding: []float64{0, 1, 0}},
		{PersonID: "", PersonName: "Invalid", Embedding: []float64{1, 0, 0}},
	}

	tests := []struct {
		name      string
		query     []float64
		samples   []model.FaceSample
		threshold float64
		wantID    string
		wantNil   bool
	}{
		{name: "matches best sample for Mary", query: []float64{0.92, 0.39, 0}, samples: samples, threshold: 0.38, wantID: "per_mary"},
		{name: "matches Paul", query: []float64{0.1, 0.99, 0}, samples: samples, threshold: 0.38, wantID: "per_paul"},
		{name: "below threshold returns nil", query: []float64{0, 0, 1}, samples: samples, threshold: 0.38, wantNil: true},
		{name: "empty query returns nil", query: nil, samples: samples, threshold: 0.38, wantNil: true},
		{name: "empty samples returns nil", query: []float64{1, 0, 0}, samples: nil, threshold: 0.38, wantNil: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := MatchEmbedding(tc.query, tc.samples, tc.threshold)
			if tc.wantNil {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.Equal(t, tc.wantID, got.PersonID)
			assert.GreaterOrEqual(t, got.Score, tc.threshold)
		})
	}
}
