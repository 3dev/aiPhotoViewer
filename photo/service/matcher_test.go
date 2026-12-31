package service

import (
	"testing"

	"github.com/3dev/photo/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPickSuggestionFromMatches(t *testing.T) {
	tests := []struct {
		name      string
		matches   []model.VectorMatch
		threshold float64
		wantID    string
		wantName  string
		wantScore float64
		wantNil   bool
	}{
		{
			name:      "empty matches returns nil",
			matches:   nil,
			threshold: 0.38,
			wantNil:   true,
		},
		{
			name: "all below threshold returns nil",
			matches: []model.VectorMatch{
				{PersonID: "p1", PersonName: "Mary", Score: 0.30},
				{PersonID: "", PersonName: "Blank", Score: 0.99},
			},
			threshold: 0.38,
			wantNil:   true,
		},
		{
			name: "single strong match",
			matches: []model.VectorMatch{
				{PersonID: "p1", PersonName: "Mary", Score: 0.81234},
			},
			threshold: 0.38,
			wantID:    "p1",
			wantName:  "Mary",
			wantScore: 0.812,
		},
		{
			name: "consensus multi-neighbor beats single outlier",
			matches: []model.VectorMatch{
				{PersonID: "p_outlier", PersonName: "Paul", Score: 0.65},
				{PersonID: "p_mary", PersonName: "Mary", Score: 0.55},
				{PersonID: "p_mary", PersonName: "Mary", Score: 0.52},
			},
			threshold: 0.38,
			wantID:    "p_mary",
			wantName:  "Mary",
			wantScore: 0.55,
		},
		{
			name: "higher score on subsequent match updates bestScore and personName",
			matches: []model.VectorMatch{
				{PersonID: "p1", PersonName: "Mary Old", Score: 0.50},
				{PersonID: "p1", PersonName: "Mary New", Score: 0.62},
			},
			threshold: 0.38,
			wantID:    "p1",
			wantName:  "Mary New",
			wantScore: 0.62,
		},
		{
			name: "deterministic tie-breaking by personID",
			matches: []model.VectorMatch{
				{PersonID: "p_b", PersonName: "Bob", Score: 0.6},
				{PersonID: "p_a", PersonName: "Alice", Score: 0.6},
			},
			threshold: 0.38,
			wantID:    "p_a",
			wantName:  "Alice",
			wantScore: 0.6,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := PickSuggestionFromMatches(tc.matches, tc.threshold)
			if tc.wantNil {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.Equal(t, tc.wantID, got.PersonID)
			assert.Equal(t, tc.wantName, got.PersonName)
			assert.InDelta(t, tc.wantScore, got.Score, 1e-6)
		})
	}
}
