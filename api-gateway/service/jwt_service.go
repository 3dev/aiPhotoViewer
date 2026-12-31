package service

import (
	"errors"
	"fmt"

	"github.com/3dev/api-gateway/model"
	"github.com/golang-jwt/jwt/v5"
)

// ErrInvalidToken indicates a missing, malformed, or expired JWT.
var ErrInvalidToken = errors.New("invalid token")

// JWTService verifies HS256 access tokens issued by auth-service.
type JWTService struct {
	secret []byte
}

// NewJWTService creates a JWTService.
func NewJWTService(secret string) *JWTService {
	return &JWTService{secret: []byte(secret)}
}

// Verify parses and validates an access token string and returns the caller's Identity.
func (s *JWTService) Verify(tokenString string) (*model.Identity, error) {
	if tokenString == "" {
		return nil, ErrInvalidToken
	}
	parsed, err := jwt.ParseWithClaims(tokenString, &model.Claims{}, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return s.secret, nil
	})
	if err != nil || !parsed.Valid {
		return nil, ErrInvalidToken
	}
	claims, ok := parsed.Claims.(*model.Claims)
	if !ok || claims.Subject == "" {
		return nil, ErrInvalidToken
	}
	return &model.Identity{
		UserID:   claims.Subject,
		Email:    claims.Email,
		Username: claims.Username,
	}, nil
}
