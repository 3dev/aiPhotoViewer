package model

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// User represents a persisted user document in auth_db.users.
type User struct {
	ID                 string    `bson:"_id" json:"id"`
	Email              string    `bson:"email" json:"email"`
	EmailNormalized    string    `bson:"email_normalized" json:"-"`
	Username           string    `bson:"username" json:"username"`
	UsernameNormalized string    `bson:"username_normalized" json:"-"`
	PasswordHash       string    `bson:"password_hash" json:"-"`
	CreatedAt          time.Time `bson:"created_at" json:"created_at"`
	UpdatedAt          time.Time `bson:"updated_at" json:"updated_at"`
}

// RefreshToken represents a persisted rotating refresh token in auth_db.refresh_tokens.
type RefreshToken struct {
	ID             string     `bson:"_id"`
	UserID         string     `bson:"user_id"`
	FamilyID       string     `bson:"family_id"`
	TokenHash      string     `bson:"token_hash"`
	ExpiresAt      time.Time  `bson:"expires_at"`
	RevokedAt      *time.Time `bson:"revoked_at,omitempty"`
	ReplacedByHash string     `bson:"replaced_by_hash,omitempty"`
	CreatedAt      time.Time  `bson:"created_at"`
}

// UserDTO is the public representation returned by auth endpoints.
type UserDTO struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Username  string    `json:"username"`
	CreatedAt time.Time `json:"created_at"`
}

// ToDTO converts a domain User to a public UserDTO.
func (u *User) ToDTO() UserDTO {
	return UserDTO{
		ID:        u.ID,
		Email:     u.Email,
		Username:  u.Username,
		CreatedAt: u.CreatedAt,
	}
}

// RegisterRequest defines POST /api/auth/register payload.
type RegisterRequest struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// LoginRequest defines POST /api/auth/login payload.
type LoginRequest struct {
	Identifier string `json:"identifier"`
	Password   string `json:"password"`
}

// AuthResponse defines the JSON body returned on register/login/refresh.
type AuthResponse struct {
	User UserDTO `json:"user"`
}

// TokenPair carries the minted access and refresh tokens internally between service and HTTP handler.
type TokenPair struct {
	AccessToken      string
	AccessExpiresAt  time.Time
	RefreshToken     string
	RefreshExpiresAt time.Time
	User             UserDTO
}

// Claims defines custom JWT claims signed by auth and verified by api-gateway.
type Claims struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	jwt.RegisteredClaims
}

// ErrorDetail matches the standard API error envelope.
type ErrorDetail struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id,omitempty"`
}

// ErrorResponse wraps ErrorDetail.
type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}
