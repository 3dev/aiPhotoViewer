package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHelpersAndToSummary(t *testing.T) {
	tests := []struct {
		name      string
		in        string
		wantClean string
		wantNorm  string
	}{
		{name: "trims and collapses spaces", in: "  Mary   Jane  ", wantClean: "Mary Jane", wantNorm: "mary jane"},
		{name: "empty", in: "   ", wantClean: "", wantNorm: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.wantClean, CleanDisplayName(tc.in))
			assert.Equal(t, tc.wantNorm, NormalizeName(tc.in))
		})
	}

	p := &Photo{
		ID:               "pho_1",
		OriginalFilename: "pic.jpg",
		Status:           PhotoStatusReady,
		Faces: []Face{
			{Status: FaceStatusTagged, PersonName: "Mary", PersonNameNormalized: "mary"},
			{Status: FaceStatusTagged, PersonName: "Mary", PersonNameNormalized: "mary"},
			{Status: FaceStatusIgnored},
		},
	}
	sum := p.ToSummary()
	assert.Equal(t, []string{"Mary"}, sum.TaggedNames)
	assert.Equal(t, 3, sum.FaceCount)
}
