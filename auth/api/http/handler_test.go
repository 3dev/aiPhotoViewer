package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/3dev/auth/model"
	"github.com/3dev/auth/service"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type mockAuthService struct{ mock.Mock }

func (m *mockAuthService) Register(ctx context.Context, req model.RegisterRequest) (*model.TokenPair, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.TokenPair), args.Error(1)
}

func (m *mockAuthService) Login(ctx context.Context, req model.LoginRequest) (*model.TokenPair, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.TokenPair), args.Error(1)
}

func (m *mockAuthService) Refresh(ctx context.Context, rawToken string) (*model.TokenPair, error) {
	args := m.Called(ctx, rawToken)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.TokenPair), args.Error(1)
}

func (m *mockAuthService) Logout(ctx context.Context, rawToken string) error {
	return m.Called(ctx, rawToken).Error(0)
}

func (m *mockAuthService) GetMe(ctx context.Context, userID string) (*model.UserDTO, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.UserDTO), args.Error(1)
}

func samplePair() *model.TokenPair {
	return &model.TokenPair{
		AccessToken:      "jwt-abc",
		AccessExpiresAt:  time.Now().UTC().Add(15 * time.Minute),
		RefreshToken:     "ref-xyz",
		RefreshExpiresAt: time.Now().UTC().Add(24 * time.Hour),
		User:             model.UserDTO{ID: "usr_1", Email: "a@b.com", Username: "Alice"},
	}
}

func newTestServer(svc AuthService) *echo.Echo {
	e := echo.New()
	NewHandler(svc, false).RegisterRoutes(e)
	return e
}

func TestHandler_RegisterAndLogin(t *testing.T) {
	t.Run("health", func(t *testing.T) {
		e := newTestServer(new(mockAuthService))
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
	})

	tests := []struct {
		name       string
		path       string
		body       string
		setup      func(m *mockAuthService)
		wantStatus int
		wantCookie bool
	}{
		{
			name: "register success",
			path: "/api/auth/register",
			body: `{"email":"a@b.com","username":"Alice","password":"password123"}`,
			setup: func(m *mockAuthService) {
				m.On("Register", mock.Anything, mock.Anything).Return(samplePair(), nil)
			},
			wantStatus: http.StatusCreated,
			wantCookie: true,
		},
		{
			name:       "register invalid json",
			path:       "/api/auth/register",
			body:       `{invalid`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "register conflict",
			path: "/api/auth/register",
			body: `{"email":"a@b.com","username":"Alice","password":"password123"}`,
			setup: func(m *mockAuthService) {
				m.On("Register", mock.Anything, mock.Anything).Return(nil, service.ErrConflict)
			},
			wantStatus: http.StatusConflict,
		},
		{
			name: "register bad input",
			path: "/api/auth/register",
			body: `{"email":"bad"}`,
			setup: func(m *mockAuthService) {
				m.On("Register", mock.Anything, mock.Anything).Return(nil, service.ErrInvalidInput)
			},
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "login success",
			path: "/api/auth/login",
			body: `{"identifier":"a@b.com","password":"password123"}`,
			setup: func(m *mockAuthService) {
				m.On("Login", mock.Anything, mock.Anything).Return(samplePair(), nil)
			},
			wantStatus: http.StatusOK,
			wantCookie: true,
		},
		{
			name: "login invalid creds",
			path: "/api/auth/login",
			body: `{"identifier":"a@b.com","password":"wrong"}`,
			setup: func(m *mockAuthService) {
				m.On("Login", mock.Anything, mock.Anything).Return(nil, service.ErrInvalidCredentials)
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "login invalid json",
			path:       "/api/auth/login",
			body:       `{bad`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "login internal error",
			path: "/api/auth/login",
			body: `{"identifier":"a@b.com","password":"pw"}`,
			setup: func(m *mockAuthService) {
				m.On("Login", mock.Anything, mock.Anything).Return(nil, errors.New("boom"))
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ms := new(mockAuthService)
			if tc.setup != nil {
				tc.setup(ms)
			}
			e := newTestServer(ms)
			req := httptest.NewRequest(http.MethodPost, tc.path, bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			assert.Equal(t, tc.wantStatus, rec.Code)
			if tc.wantCookie {
				cookies := rec.Result().Cookies()
				require.Len(t, cookies, 2)
				assert.True(t, cookies[0].HttpOnly)
				assert.Equal(t, http.SameSiteLaxMode, cookies[0].SameSite)
			}
		})
	}
}

func TestHandler_RefreshLogoutMe(t *testing.T) {
	t.Run("refresh missing cookie", func(t *testing.T) {
		e := newTestServer(new(mockAuthService))
		req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("refresh success and invalid", func(t *testing.T) {
		ms := new(mockAuthService)
		ms.On("Refresh", mock.Anything, "good").Return(samplePair(), nil).Once()
		e := newTestServer(ms)

		req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
		req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "good"})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		ms.On("Refresh", mock.Anything, "bad").Return(nil, service.ErrInvalidToken).Once()
		req2 := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
		req2.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "bad"})
		rec2 := httptest.NewRecorder()
		e.ServeHTTP(rec2, req2)
		assert.Equal(t, http.StatusUnauthorized, rec2.Code)
	})

	t.Run("logout clears cookies", func(t *testing.T) {
		ms := new(mockAuthService)
		ms.On("Logout", mock.Anything, "tok").Return(nil).Once()
		e := newTestServer(ms)
		req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
		req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "tok"})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNoContent, rec.Code)
		assert.Len(t, rec.Result().Cookies(), 2)
	})

	t.Run("me endpoint", func(t *testing.T) {
		ms := new(mockAuthService)
		e := newTestServer(ms)

		req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)

		ms.On("GetMe", mock.Anything, "usr_1").Return(&model.UserDTO{ID: "usr_1", Username: "Alice"}, nil).Once()
		req2 := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
		req2.Header.Set("X-User-ID", "usr_1")
		rec2 := httptest.NewRecorder()
		e.ServeHTTP(rec2, req2)
		assert.Equal(t, http.StatusOK, rec2.Code)
		var resp model.AuthResponse
		require.NoError(t, json.Unmarshal(rec2.Body.Bytes(), &resp))
		assert.Equal(t, "Alice", resp.User.Username)

		ms.On("GetMe", mock.Anything, "usr_2").Return(nil, service.ErrUserNotFound).Once()
		req3 := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
		req3.Header.Set("X-User-ID", "usr_2")
		rec3 := httptest.NewRecorder()
		e.ServeHTTP(rec3, req3)
		assert.Equal(t, http.StatusNotFound, rec3.Code)
	})
}
