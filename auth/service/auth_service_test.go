package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/3dev/auth/db"
	"github.com/3dev/auth/model"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

type mockUserRepo struct{ mock.Mock }

func (m *mockUserRepo) Create(ctx context.Context, user *model.User) error {
	return m.Called(ctx, user).Error(0)
}

func (m *mockUserRepo) FindByID(ctx context.Context, id string) (*model.User, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.User), args.Error(1)
}

func (m *mockUserRepo) FindByIdentifier(ctx context.Context, normalized string) (*model.User, error) {
	args := m.Called(ctx, normalized)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.User), args.Error(1)
}

type mockTokenRepo struct{ mock.Mock }

func (m *mockTokenRepo) Create(ctx context.Context, token *model.RefreshToken) error {
	return m.Called(ctx, token).Error(0)
}

func (m *mockTokenRepo) FindByHash(ctx context.Context, hash string) (*model.RefreshToken, error) {
	args := m.Called(ctx, hash)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.RefreshToken), args.Error(1)
}

func (m *mockTokenRepo) MarkRotated(ctx context.Context, hash, replacedByHash string, revokedAt time.Time) error {
	return m.Called(ctx, hash, replacedByHash, revokedAt).Error(0)
}

func (m *mockTokenRepo) RevokeFamily(ctx context.Context, familyID string, revokedAt time.Time) error {
	return m.Called(ctx, familyID, revokedAt).Error(0)
}

func TestAuthService_Register(t *testing.T) {
	secret := "test-secret-key-at-least-32-bytes-long"
	tests := []struct {
		name    string
		req     model.RegisterRequest
		setup   func(u *mockUserRepo, tr *mockTokenRepo)
		wantErr error
		anyErr  bool
	}{
		{
			name: "success",
			req:  model.RegisterRequest{Email: "Alice@Example.com", Username: "Alice", Password: "password123"},
			setup: func(u *mockUserRepo, tr *mockTokenRepo) {
				u.On("Create", mock.Anything, mock.MatchedBy(func(user *model.User) bool {
					return user.EmailNormalized == "alice@example.com" && user.UsernameNormalized == "alice"
				})).Return(nil)
				tr.On("Create", mock.Anything, mock.Anything).Return(nil)
			},
		},
		{
			name:    "invalid email",
			req:     model.RegisterRequest{Email: "not-an-email", Username: "Alice", Password: "password123"},
			wantErr: ErrInvalidInput,
		},
		{
			name:    "short username",
			req:     model.RegisterRequest{Email: "a@b.com", Username: "a", Password: "password123"},
			wantErr: ErrInvalidInput,
		},
		{
			name:    "short password",
			req:     model.RegisterRequest{Email: "a@b.com", Username: "Alice", Password: "short"},
			wantErr: ErrInvalidInput,
		},
		{
			name: "duplicate user",
			req:  model.RegisterRequest{Email: "a@b.com", Username: "Alice", Password: "password123"},
			setup: func(u *mockUserRepo, tr *mockTokenRepo) {
				u.On("Create", mock.Anything, mock.Anything).Return(db.ErrDuplicate)
			},
			wantErr: ErrConflict,
		},
		{
			name: "db error on create",
			req:  model.RegisterRequest{Email: "a@b.com", Username: "Alice", Password: "password123"},
			setup: func(u *mockUserRepo, tr *mockTokenRepo) {
				u.On("Create", mock.Anything, mock.Anything).Return(errors.New("db down"))
			},
			anyErr: true,
		},
		{
			name: "db error on token store",
			req:  model.RegisterRequest{Email: "a@b.com", Username: "Alice", Password: "password123"},
			setup: func(u *mockUserRepo, tr *mockTokenRepo) {
				u.On("Create", mock.Anything, mock.Anything).Return(nil)
				tr.On("Create", mock.Anything, mock.Anything).Return(errors.New("token fail"))
			},
			anyErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ur := new(mockUserRepo)
			tr := new(mockTokenRepo)
			if tc.setup != nil {
				tc.setup(ur, tr)
			}
			svc := NewAuthService(ur, tr, secret, 15*time.Minute, 24*time.Hour, bcrypt.MinCost)
			pair, err := svc.Register(context.Background(), tc.req)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			if tc.anyErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.NotEmpty(t, pair.AccessToken)
			assert.NotEmpty(t, pair.RefreshToken)
			parsed, parseErr := jwt.ParseWithClaims(pair.AccessToken, &model.Claims{}, func(token *jwt.Token) (any, error) {
				return []byte(secret), nil
			})
			require.NoError(t, parseErr)
			claims := parsed.Claims.(*model.Claims)
			assert.Equal(t, "Alice", claims.Username)
		})
	}
}

func TestAuthService_Login(t *testing.T) {
	pwHash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	validUser := &model.User{ID: "usr_1", Email: "a@b.com", Username: "Alice", PasswordHash: string(pwHash)}

	tests := []struct {
		name    string
		req     model.LoginRequest
		setup   func(u *mockUserRepo, tr *mockTokenRepo)
		wantErr error
		anyErr  bool
	}{
		{
			name: "success",
			req:  model.LoginRequest{Identifier: "A@B.COM", Password: "password123"},
			setup: func(u *mockUserRepo, tr *mockTokenRepo) {
				u.On("FindByIdentifier", mock.Anything, "a@b.com").Return(validUser, nil)
				tr.On("Create", mock.Anything, mock.Anything).Return(nil)
			},
		},
		{name: "empty fields", req: model.LoginRequest{}, wantErr: ErrInvalidInput},
		{
			name: "user not found",
			req:  model.LoginRequest{Identifier: "nope", Password: "password123"},
			setup: func(u *mockUserRepo, tr *mockTokenRepo) {
				u.On("FindByIdentifier", mock.Anything, "nope").Return(nil, db.ErrNotFound)
			},
			wantErr: ErrInvalidCredentials,
		},
		{
			name: "wrong password",
			req:  model.LoginRequest{Identifier: "a@b.com", Password: "wrong"},
			setup: func(u *mockUserRepo, tr *mockTokenRepo) {
				u.On("FindByIdentifier", mock.Anything, "a@b.com").Return(validUser, nil)
			},
			wantErr: ErrInvalidCredentials,
		},
		{
			name: "db lookup error",
			req:  model.LoginRequest{Identifier: "a@b.com", Password: "password123"},
			setup: func(u *mockUserRepo, tr *mockTokenRepo) {
				u.On("FindByIdentifier", mock.Anything, "a@b.com").Return(nil, errors.New("boom"))
			},
			anyErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ur := new(mockUserRepo)
			tr := new(mockTokenRepo)
			if tc.setup != nil {
				tc.setup(ur, tr)
			}
			svc := NewAuthService(ur, tr, "secret-key-32-bytes-minimum-1234", 15*time.Minute, 24*time.Hour, bcrypt.MinCost)
			pair, err := svc.Login(context.Background(), tc.req)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else if tc.anyErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, "usr_1", pair.User.ID)
			}
		})
	}
}

func TestAuthService_Refresh(t *testing.T) {
	now := time.Now().UTC()
	revoked := now.Add(-time.Minute)
	user := &model.User{ID: "usr_1", Email: "a@b.com", Username: "Alice"}

	tests := []struct {
		name    string
		token   string
		setup   func(u *mockUserRepo, tr *mockTokenRepo)
		wantErr error
		anyErr  bool
	}{
		{name: "empty token", token: "", wantErr: ErrInvalidToken},
		{
			name:  "unknown token",
			token: "missing",
			setup: func(u *mockUserRepo, tr *mockTokenRepo) {
				tr.On("FindByHash", mock.Anything, hashOpaqueToken("missing")).Return(nil, db.ErrNotFound)
			},
			wantErr: ErrInvalidToken,
		},
		{
			name:  "reused revoked token revokes family",
			token: "reused",
			setup: func(u *mockUserRepo, tr *mockTokenRepo) {
				tr.On("FindByHash", mock.Anything, hashOpaqueToken("reused")).Return(&model.RefreshToken{
					UserID: "usr_1", FamilyID: "fam_1", RevokedAt: &revoked, ExpiresAt: now.Add(time.Hour),
				}, nil)
				tr.On("RevokeFamily", mock.Anything, "fam_1", mock.Anything).Return(nil)
			},
			wantErr: ErrInvalidToken,
		},
		{
			name:  "expired token",
			token: "expired",
			setup: func(u *mockUserRepo, tr *mockTokenRepo) {
				tr.On("FindByHash", mock.Anything, hashOpaqueToken("expired")).Return(&model.RefreshToken{
					UserID: "usr_1", FamilyID: "fam_1", ExpiresAt: now.Add(-time.Hour),
				}, nil)
			},
			wantErr: ErrInvalidToken,
		},
		{
			name:  "user deleted",
			token: "orphan",
			setup: func(u *mockUserRepo, tr *mockTokenRepo) {
				tr.On("FindByHash", mock.Anything, hashOpaqueToken("orphan")).Return(&model.RefreshToken{
					UserID: "usr_1", FamilyID: "fam_1", ExpiresAt: now.Add(time.Hour),
				}, nil)
				u.On("FindByID", mock.Anything, "usr_1").Return(nil, db.ErrNotFound)
			},
			wantErr: ErrInvalidToken,
		},
		{
			name:  "rotates successfully",
			token: "valid",
			setup: func(u *mockUserRepo, tr *mockTokenRepo) {
				tr.On("FindByHash", mock.Anything, hashOpaqueToken("valid")).Return(&model.RefreshToken{
					UserID: "usr_1", FamilyID: "fam_1", ExpiresAt: now.Add(time.Hour),
				}, nil)
				u.On("FindByID", mock.Anything, "usr_1").Return(user, nil)
				tr.On("Create", mock.Anything, mock.Anything).Return(nil)
				tr.On("MarkRotated", mock.Anything, hashOpaqueToken("valid"), mock.Anything, mock.Anything).Return(nil)
			},
		},
		{
			name:  "rotate db failure",
			token: "rotfail",
			setup: func(u *mockUserRepo, tr *mockTokenRepo) {
				tr.On("FindByHash", mock.Anything, hashOpaqueToken("rotfail")).Return(&model.RefreshToken{
					UserID: "usr_1", FamilyID: "fam_1", ExpiresAt: now.Add(time.Hour),
				}, nil)
				u.On("FindByID", mock.Anything, "usr_1").Return(user, nil)
				tr.On("Create", mock.Anything, mock.Anything).Return(nil)
				tr.On("MarkRotated", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(errors.New("write fail"))
			},
			anyErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ur := new(mockUserRepo)
			tr := new(mockTokenRepo)
			if tc.setup != nil {
				tc.setup(ur, tr)
			}
			svc := NewAuthService(ur, tr, "secret-key-32-bytes-minimum-1234", 15*time.Minute, 24*time.Hour, bcrypt.MinCost)
			svc.nowFn = func() time.Time { return now }
			pair, err := svc.Refresh(context.Background(), tc.token)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else if tc.anyErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.NotEqual(t, tc.token, pair.RefreshToken)
			}
		})
	}
}

func TestAuthService_LogoutAndGetMe(t *testing.T) {
	t.Run("logout empty and missing", func(t *testing.T) {
		ur, tr := new(mockUserRepo), new(mockTokenRepo)
		svc := NewAuthService(ur, tr, "secret-key-32-bytes-minimum-1234", 15*time.Minute, 24*time.Hour, bcrypt.MinCost)
		require.NoError(t, svc.Logout(context.Background(), ""))
		tr.On("FindByHash", mock.Anything, mock.Anything).Return(nil, db.ErrNotFound).Once()
		require.NoError(t, svc.Logout(context.Background(), "unknown"))
	})

	t.Run("logout revokes family", func(t *testing.T) {
		ur, tr := new(mockUserRepo), new(mockTokenRepo)
		tr.On("FindByHash", mock.Anything, hashOpaqueToken("tok")).Return(&model.RefreshToken{FamilyID: "fam_1"}, nil).Once()
		tr.On("RevokeFamily", mock.Anything, "fam_1", mock.Anything).Return(nil).Once()
		svc := NewAuthService(ur, tr, "secret-key-32-bytes-minimum-1234", 15*time.Minute, 24*time.Hour, bcrypt.MinCost)
		require.NoError(t, svc.Logout(context.Background(), "tok"))
	})

	t.Run("get me cases", func(t *testing.T) {
		ur, tr := new(mockUserRepo), new(mockTokenRepo)
		svc := NewAuthService(ur, tr, "secret-key-32-bytes-minimum-1234", 15*time.Minute, 24*time.Hour, bcrypt.MinCost)

		_, err := svc.GetMe(context.Background(), "")
		require.ErrorIs(t, err, ErrInvalidCredentials)

		ur.On("FindByID", mock.Anything, "missing").Return(nil, db.ErrNotFound).Once()
		_, err = svc.GetMe(context.Background(), "missing")
		require.ErrorIs(t, err, ErrUserNotFound)

		ur.On("FindByID", mock.Anything, "usr_1").Return(&model.User{ID: "usr_1", Username: "Alice"}, nil).Once()
		dto, err := svc.GetMe(context.Background(), "usr_1")
		require.NoError(t, err)
		assert.Equal(t, "Alice", dto.Username)
	})
}
