package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseSearchQuery(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{name: "single lowercase", in: "john", want: []string{"john"}},
		{name: "single capitalized", in: "John", want: []string{"john"}},
		{name: "and intersection", in: "mary and paul", want: []string{"mary", "paul"}},
		{name: "uppercase and extra whitespace", in: "MARY AND   PAUL", want: []string{"mary", "paul"}},
		{name: "comma separator", in: "mary, paul", want: []string{"mary", "paul"}},
		{name: "ampersand separator", in: "mary & paul", want: []string{"mary", "paul"}},
		{name: "three way mixed separators", in: "mary and paul, john", want: []string{"mary", "paul", "john"}},
		{name: "deduplicated", in: "mary and mary", want: []string{"mary"}},
		{name: "multi word names preserved", in: "Mary Jane and Paul", want: []string{"mary jane", "paul"}},
		{name: "word boundary protects andrew", in: "andrew and paul", want: []string{"andrew", "paul"}},
		{name: "empty whitespace", in: "   ", want: []string{}},
		{name: "trailing comma ignored", in: "mary, ", want: []string{"mary"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, ParseSearchQuery(tc.in))
		})
	}
}
