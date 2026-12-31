package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/3dev/auth/model"
	"github.com/3dev/auth/service"
	"github.com/labstack/echo/v5"
)

const (
	AccessCookieName  = "access_token"
	RefreshCookieName = "refresh_token"
)

// AuthService defines the service contract consumed by HTTP handlers.
type AuthService interface {
	Register(ctx context.Context, req model.RegisterRequest) (*model.TokenPair, error)
	Login(ctx context.Context, req model.LoginRequest) (*model.TokenPair, error)
	Refresh(ctx context.Context, rawToken string) (*model.TokenPair, error)
	Logout(ctx context.Context, rawToken string) error
	GetMe(ctx context.Context, userID string) (*model.UserDTO, error)
}

// Handler wires Echo v5 HTTP routes for the auth microservice.
type Handler struct {
	svc          AuthService
	cookieSecure bool
}

// NewHandler creates a new HTTP Handler.
func NewHandler(svc AuthService, cookieSecure bool) *Handler {
	return &Handler{svc: svc, cookieSecure: cookieSecure}
}

// RegisterRoutes attaches all auth routes to the Echo v5 router.
func (h *Handler) RegisterRoutes(e *echo.Echo) {
	e.Add(http.MethodGet, "/healthz", h.Health)
	e.Add(http.MethodPost, "/api/auth/register", h.Register)
	e.Add(http.MethodPost, "/api/auth/login", h.Login)
	e.Add(http.MethodPost, "/api/auth/refresh", h.Refresh)
	e.Add(http.MethodPost, "/api/auth/logout", h.Logout)
	e.Add(http.MethodGet, "/api/auth/me", h.Me)
}

// Health handles GET /healthz.
func (h *Handler) Health(c *echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"status": "ok", "service": "auth"})
}

// Register handles POST /api/auth/register.
func (h *Handler) Register(c *echo.Context) error {
	ctx := c.Request().Context()
	var req model.RegisterRequest
	if err := c.Bind(&req); err != nil {
		return writeError(c, http.StatusBadRequest, "INVALID_INPUT", "invalid JSON payload")
	}

	pair, err := h.svc.Register(ctx, req)
	if err != nil {
		return h.mapServiceError(ctx, c, err)
	}

	h.setAuthCookies(c, pair)
	slog.InfoContext(ctx, "user registered", "user_id", pair.User.ID)
	return c.JSON(http.StatusCreated, model.AuthResponse{User: pair.User})
}

// Login handles POST /api/auth/login.
func (h *Handler) Login(c *echo.Context) error {
	ctx := c.Request().Context()
	var req model.LoginRequest
	if err := c.Bind(&req); err != nil {
		return writeError(c, http.StatusBadRequest, "INVALID_INPUT", "invalid JSON payload")
	}

	pair, err := h.svc.Login(ctx, req)
	if err != nil {
		return h.mapServiceError(ctx, c, err)
	}

	h.setAuthCookies(c, pair)
	slog.InfoContext(ctx, "user logged in", "user_id", pair.User.ID)
	return c.JSON(http.StatusOK, model.AuthResponse{User: pair.User})
}

// Refresh handles POST /api/auth/refresh.
func (h *Handler) Refresh(c *echo.Context) error {
	ctx := c.Request().Context()
	cookie, err := c.Request().Cookie(RefreshCookieName)
	if err != nil || cookie.Value == "" {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "missing refresh token")
	}

	pair, err := h.svc.Refresh(ctx, cookie.Value)
	if err != nil {
		h.clearAuthCookies(c)
		return h.mapServiceError(ctx, c, err)
	}

	h.setAuthCookies(c, pair)
	return c.JSON(http.StatusOK, model.AuthResponse{User: pair.User})
}

// Logout handles POST /api/auth/logout.
func (h *Handler) Logout(c *echo.Context) error {
	ctx := c.Request().Context()
	if cookie, err := c.Request().Cookie(RefreshCookieName); err == nil && cookie.Value != "" {
		if err := h.svc.Logout(ctx, cookie.Value); err != nil {
			slog.ErrorContext(ctx, "logout revocation failed", "error", err)
		}
	}
	h.clearAuthCookies(c)
	return c.NoContent(http.StatusNoContent)
}

// Me handles GET /api/auth/me using the trusted X-User-ID header injected by api-gateway.
func (h *Handler) Me(c *echo.Context) error {
	ctx := c.Request().Context()
	userID := c.Request().Header.Get("X-User-ID")
	if userID == "" {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}

	user, err := h.svc.GetMe(ctx, userID)
	if err != nil {
		return h.mapServiceError(ctx, c, err)
	}
	return c.JSON(http.StatusOK, model.AuthResponse{User: *user})
}

func (h *Handler) setAuthCookies(c *echo.Context, pair *model.TokenPair) {
	c.SetCookie(&http.Cookie{
		Name:     AccessCookieName,
		Value:    pair.AccessToken,
		Path:     "/",
		Expires:  pair.AccessExpiresAt,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	c.SetCookie(&http.Cookie{
		Name:     RefreshCookieName,
		Value:    pair.RefreshToken,
		Path:     "/api/auth",
		Expires:  pair.RefreshExpiresAt,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearAuthCookies(c *echo.Context) {
	expired := time.Unix(0, 0).UTC()
	c.SetCookie(&http.Cookie{
		Name:     AccessCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  expired,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	c.SetCookie(&http.Cookie{
		Name:     RefreshCookieName,
		Value:    "",
		Path:     "/api/auth",
		MaxAge:   -1,
		Expires:  expired,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) mapServiceError(ctx context.Context, c *echo.Context, err error) error {
	switch {
	case errors.Is(err, service.ErrInvalidInput):
		return writeError(c, http.StatusBadRequest, "INVALID_INPUT", err.Error())
	case errors.Is(err, service.ErrConflict):
		return writeError(c, http.StatusConflict, "USER_EXISTS", "email or username already registered")
	case errors.Is(err, service.ErrInvalidCredentials):
		return writeError(c, http.StatusUnauthorized, "INVALID_CREDENTIALS", "invalid credentials")
	case errors.Is(err, service.ErrInvalidToken):
		return writeError(c, http.StatusUnauthorized, "INVALID_TOKEN", "session expired or revoked")
	case errors.Is(err, service.ErrUserNotFound):
		return writeError(c, http.StatusNotFound, "NOT_FOUND", "user not found")
	default:
		slog.ErrorContext(ctx, "auth internal error", "error", err)
		return writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
	}
}

func writeError(c *echo.Context, status int, code, message string) error {
	return c.JSON(status, model.ErrorResponse{
		Error: model.ErrorDetail{
			Code:    code,
			Message: message,
		},
	})
}
