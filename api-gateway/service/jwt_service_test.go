package service

import (
	"testing"
	"time"

	"github.com/3dev/api-gateway/model"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func signToken(t *testing.T, secret, sub string, exp time.Time) string {
	t.Helper()
	claims := model.Claims{
		Email:    "a@b.com",
		Username: "Alice",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   sub,
			ExpiresAt: jwt.NewNumericDate(exp),
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
		},
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	require.NoError(t, err)
	return tok
}

func TestJWTService_Verify(t *testing.T) {
	const secret = "test-secret-key-at-least-32-bytes"
	svc := NewJWTService(secret)

	tests := []struct {
		name    string
		token   string
		wantErr bool
		wantID  string
	}{
		{name: "valid token", token: signToken(t, secret, "usr_1", time.Now().Add(time.Hour)), wantID: "usr_1"},
		{name: "empty token", token: "", wantErr: true},
		{name: "wrong secret", token: signToken(t, "other-secret-key-32-bytes-minimum", "usr_1", time.Now().Add(time.Hour)), wantErr: true},
		{name: "expired token", token: signToken(t, secret, "usr_1", time.Now().Add(-time.Hour)), wantErr: true},
		{name: "missing subject", token: signToken(t, secret, "", time.Now().Add(time.Hour)), wantErr: true},
		{name: "garbage string", token: "not-a-jwt", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id, err := svc.Verify(tc.token)
			if tc.wantErr {
				require.ErrorIs(t, err, ErrInvalidToken)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantID, id.UserID)
			assert.Equal(t, "Alice", id.Username)
		})
	}
}
