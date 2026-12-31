package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/3dev/auth/db"
	"github.com/3dev/auth/model"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

var (
	// ErrInvalidInput indicates request validation failure.
	ErrInvalidInput = errors.New("invalid input")
	// ErrConflict indicates email or username already exists.
	ErrConflict = errors.New("user already exists")
	// ErrInvalidCredentials indicates authentication failure.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrInvalidToken indicates an expired, revoked, or unknown refresh token.
	ErrInvalidToken = errors.New("invalid or expired token")
	// ErrUserNotFound indicates the requested user does not exist.
	ErrUserNotFound = errors.New("user not found")
)

// UserRepository defines the persistence contract needed by AuthService.
type UserRepository interface {
	Create(ctx context.Context, user *model.User) error
	FindByID(ctx context.Context, id string) (*model.User, error)
	FindByIdentifier(ctx context.Context, normalized string) (*model.User, error)
}

// TokenRepository defines the refresh token persistence contract needed by AuthService.
type TokenRepository interface {
	Create(ctx context.Context, token *model.RefreshToken) error
	FindByHash(ctx context.Context, hash string) (*model.RefreshToken, error)
	MarkRotated(ctx context.Context, hash, replacedByHash string, revokedAt time.Time) error
	RevokeFamily(ctx context.Context, familyID string, revokedAt time.Time) error
}

// AuthService implements user registration, login, token rotation, logout, and profile lookup.
type AuthService struct {
	users           UserRepository
	tokens          TokenRepository
	jwtSecret       []byte
	accessTokenTTL  time.Duration
	refreshTokenTTL time.Duration
	bcryptCost      int
	nowFn           func() time.Time
}

// NewAuthService constructs an AuthService instance.
func NewAuthService(
	users UserRepository,
	tokens TokenRepository,
	jwtSecret string,
	accessTokenTTL time.Duration,
	refreshTokenTTL time.Duration,
	bcryptCost int,
) *AuthService {
	return &AuthService{
		users:           users,
		tokens:          tokens,
		jwtSecret:       []byte(jwtSecret),
		accessTokenTTL:  accessTokenTTL,
		refreshTokenTTL: refreshTokenTTL,
		bcryptCost:      bcryptCost,
		nowFn:           func() time.Time { return time.Now().UTC() },
	}
}

// Register creates a new user account and issues initial access & refresh tokens.
func (s *AuthService) Register(ctx context.Context, req model.RegisterRequest) (*model.TokenPair, error) {
	email := strings.TrimSpace(req.Email)
	username := strings.TrimSpace(req.Username)
	if _, err := mail.ParseAddress(email); err != nil {
		return nil, fmt.Errorf("%w: valid email is required", ErrInvalidInput)
	}
	if len(username) < 2 || len(username) > 40 {
		return nil, fmt.Errorf("%w: username must be 2-40 characters", ErrInvalidInput)
	}
	if len(req.Password) < 8 {
		return nil, fmt.Errorf("%w: password must be at least 8 characters", ErrInvalidInput)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), s.bcryptCost)
	if err != nil {
		return nil, fmt.Errorf("hash password failed: %w", err)
	}

	now := s.nowFn()
	user := &model.User{
		ID:                 "usr_" + uuid.NewString(),
		Email:              email,
		EmailNormalized:    strings.ToLower(email),
		Username:           username,
		UsernameNormalized: strings.ToLower(username),
		PasswordHash:       string(hash),
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	if err := s.users.Create(ctx, user); err != nil {
		if errors.Is(err, db.ErrDuplicate) {
			return nil, ErrConflict
		}
		return nil, fmt.Errorf("create user failed: %w", err)
	}

	return s.issueTokenPair(ctx, user, "fam_"+uuid.NewString(), now)
}

// Login authenticates a user by email or username and issues a new token pair.
func (s *AuthService) Login(ctx context.Context, req model.LoginRequest) (*model.TokenPair, error) {
	identifier := strings.ToLower(strings.TrimSpace(req.Identifier))
	if identifier == "" || req.Password == "" {
		return nil, fmt.Errorf("%w: identifier and password are required", ErrInvalidInput)
	}

	user, err := s.users.FindByIdentifier(ctx, identifier)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, fmt.Errorf("lookup user failed: %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		return nil, ErrInvalidCredentials
	}

	return s.issueTokenPair(ctx, user, "fam_"+uuid.NewString(), s.nowFn())
}

// Refresh rotates a valid refresh token and issues a fresh access/refresh token pair.
// Presenting an already-revoked token revokes the entire token family.
func (s *AuthService) Refresh(ctx context.Context, rawToken string) (*model.TokenPair, error) {
	if strings.TrimSpace(rawToken) == "" {
		return nil, ErrInvalidToken
	}

	now := s.nowFn()
	tokenHash := hashOpaqueToken(rawToken)
	existing, err := s.tokens.FindByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return nil, ErrInvalidToken
		}
		return nil, fmt.Errorf("lookup refresh token failed: %w", err)
	}

	if existing.RevokedAt != nil {
		// Possible token theft / replay: revoke entire family.
		_ = s.tokens.RevokeFamily(ctx, existing.FamilyID, now)
		return nil, ErrInvalidToken
	}
	if now.After(existing.ExpiresAt) {
		return nil, ErrInvalidToken
	}

	user, err := s.users.FindByID(ctx, existing.UserID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return nil, ErrInvalidToken
		}
		return nil, fmt.Errorf("lookup user for refresh failed: %w", err)
	}

	pair, err := s.issueTokenPair(ctx, user, existing.FamilyID, now)
	if err != nil {
		return nil, err
	}
	if err := s.tokens.MarkRotated(ctx, tokenHash, hashOpaqueToken(pair.RefreshToken), now); err != nil {
		return nil, fmt.Errorf("rotate refresh token failed: %w", err)
	}
	return pair, nil
}

// Logout revokes the token family associated with the supplied refresh token if found.
func (s *AuthService) Logout(ctx context.Context, rawToken string) error {
	if strings.TrimSpace(rawToken) == "" {
		return nil
	}
	existing, err := s.tokens.FindByHash(ctx, hashOpaqueToken(rawToken))
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return nil
		}
		return fmt.Errorf("lookup refresh token on logout failed: %w", err)
	}
	if err := s.tokens.RevokeFamily(ctx, existing.FamilyID, s.nowFn()); err != nil {
		return fmt.Errorf("revoke family on logout failed: %w", err)
	}
	return nil
}

// GetMe fetches the public profile for an authenticated user ID.
func (s *AuthService) GetMe(ctx context.Context, userID string) (*model.UserDTO, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, ErrInvalidCredentials
	}
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("get user failed: %w", err)
	}
	dto := user.ToDTO()
	return &dto, nil
}

func (s *AuthService) issueTokenPair(ctx context.Context, user *model.User, familyID string, now time.Time) (*model.TokenPair, error) {
	accessExp := now.Add(s.accessTokenTTL)
	claims := model.Claims{
		Email:    user.Email,
		Username: user.Username,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID,
			ID:        uuid.NewString(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(accessExp),
		},
	}
	signedAccess, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.jwtSecret)
	if err != nil {
		return nil, fmt.Errorf("sign access token failed: %w", err)
	}

	rawRefresh, err := generateOpaqueToken()
	if err != nil {
		return nil, fmt.Errorf("generate refresh token failed: %w", err)
	}
	refreshExp := now.Add(s.refreshTokenTTL)
	rt := &model.RefreshToken{
		ID:        "rt_" + uuid.NewString(),
		UserID:    user.ID,
		FamilyID:  familyID,
		TokenHash: hashOpaqueToken(rawRefresh),
		ExpiresAt: refreshExp,
		CreatedAt: now,
	}
	if err := s.tokens.Create(ctx, rt); err != nil {
		return nil, fmt.Errorf("persist refresh token failed: %w", err)
	}

	return &model.TokenPair{
		AccessToken:      signedAccess,
		AccessExpiresAt:  accessExp,
		RefreshToken:     rawRefresh,
		RefreshExpiresAt: refreshExp,
		User:             user.ToDTO(),
	}, nil
}

func generateOpaqueToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashOpaqueToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
