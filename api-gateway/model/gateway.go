package model

import "github.com/golang-jwt/jwt/v5"

// Claims matches the JWT structure minted by auth-service.
type Claims struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	jwt.RegisteredClaims
}

// Identity holds the verified caller identity extracted from the access JWT.
type Identity struct {
	UserID   string
	Email    string
	Username string
}

// ErrorDetail matches the shared API error envelope.
type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ErrorResponse wraps ErrorDetail.
type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}
