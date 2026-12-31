package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestUser_ToDTO(t *testing.T) {
	now := time.Now().UTC()
	u := &User{
		ID:                 "usr_1",
		Email:              "Alice@Example.com",
		EmailNormalized:    "alice@example.com",
		Username:           "Alice",
		UsernameNormalized: "alice",
		PasswordHash:       "secret-hash",
		CreatedAt:          now,
	}
	dto := u.ToDTO()
	assert.Equal(t, UserDTO{
		ID:        "usr_1",
		Email:     "Alice@Example.com",
		Username:  "Alice",
		CreatedAt: now,
	}, dto)
}
