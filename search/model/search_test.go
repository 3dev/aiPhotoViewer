package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeAndToSummary(t *testing.T) {
	assert.Equal(t, "mary jane", NormalizeName("  Mary   Jane "))
	assert.Equal(t, "", NormalizeName("   "))

	p := &IndexedPhoto{ID: "p1", OriginalFilename: "a.jpg"}
	sum := p.ToSummary()
	assert.Equal(t, "ready", sum.Status)
	assert.NotNil(t, sum.TaggedNames)
	assert.Empty(t, sum.TaggedNames)

	p2 := &IndexedPhoto{ID: "p2", DisplayNames: []string{"Mary", "Paul"}}
	assert.Equal(t, []string{"Mary", "Paul"}, p2.ToSummary().TaggedNames)
	assert.Equal(t, 2, p2.ToSummary().FaceCount)
}
