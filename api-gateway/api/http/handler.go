package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"

	"github.com/3dev/api-gateway/model"
	"github.com/3dev/api-gateway/service"
	"github.com/labstack/echo/v5"
)

const (
	AccessCookieName = "access_token"
	IdentityKey      = "verified_identity"
)

// TokenVerifier defines JWT verification required by auth middleware.
type TokenVerifier interface {
	Verify(tokenString string) (*model.Identity, error)
}

// ProxyClient defines the upstream proxy interface required by HTTP handlers.
type ProxyClient interface {
	ForwardAuth(ctx context.Context, method, pathWithQuery string, body io.Reader, headers http.Header, identity *model.Identity) (*service.UpstreamResponse, error)
	ForwardPhoto(ctx context.Context, method, pathWithQuery string, body io.Reader, headers http.Header, identity *model.Identity, isUpload, isStream bool) (*service.UpstreamResponse, error)
	ForwardSearch(ctx context.Context, method, pathWithQuery string, body io.Reader, headers http.Header, identity *model.Identity) (*service.UpstreamResponse, error)
}

// StripIdentityHeadersMiddleware removes any client-supplied X-User-* headers on every request.
func StripIdentityHeadersMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			h := c.Request().Header
			h.Del("X-User-ID")
			h.Del("X-User-Email")
			h.Del("X-User-Name")
			return next(c)
		}
	}
}

// RequireAuthMiddleware verifies the HttpOnly access_token cookie and stores Identity in Echo context.
func RequireAuthMiddleware(verifier TokenVerifier) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			cookie, err := c.Request().Cookie(AccessCookieName)
			if err != nil || cookie.Value == "" {
				return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
			}
			id, err := verifier.Verify(cookie.Value)
			if err != nil {
				return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or expired session")
			}
			c.Set(IdentityKey, id)
			return next(c)
		}
	}
}

// Handler wires all public gateway routes and unbuffered streaming proxies.
type Handler struct {
	proxy    ProxyClient
	verifier TokenVerifier
}

// NewHandler creates a new gateway Handler.
func NewHandler(proxy ProxyClient, verifier TokenVerifier) *Handler {
	return &Handler{proxy: proxy, verifier: verifier}
}

// RegisterRoutes registers public auth, protected auth/me, photo/SSE/media, people, and search routes.
func (h *Handler) RegisterRoutes(e *echo.Echo) {
	e.Add(http.MethodGet, "/healthz", h.Health)

	// Public auth routes
	e.Add(http.MethodPost, "/api/auth/register", h.proxyAuthPublic)
	e.Add(http.MethodPost, "/api/auth/login", h.proxyAuthPublic)
	e.Add(http.MethodPost, "/api/auth/refresh", h.proxyAuthPublic)
	e.Add(http.MethodPost, "/api/auth/logout", h.proxyAuthPublic)

	authMW := RequireAuthMiddleware(h.verifier)
	protected := e.Group("", authMW)

	protected.Add(http.MethodGet, "/api/auth/me", h.proxyAuthProtected)

	// Photos, media, faces, SSE
	protected.Add(http.MethodPost, "/api/photos", h.proxyPhotoUpload)
	protected.Add(http.MethodGet, "/api/photos", h.proxyPhoto)
	protected.Add(http.MethodGet, "/api/photos/events", h.proxyPhotoSSE)
	protected.Add(http.MethodGet, "/api/photos/:id", h.proxyPhoto)
	protected.Add(http.MethodGet, "/api/photos/:id/thumbnail", h.proxyPhotoStream)
	protected.Add(http.MethodGet, "/api/photos/:id/original", h.proxyPhotoStream)
	protected.Add(http.MethodDelete, "/api/photos/:id", h.proxyPhoto)
	protected.Add(http.MethodPut, "/api/photos/:id/faces/:faceId", h.proxyPhoto)
	protected.Add(http.MethodPost, "/api/photos/:id/faces", h.proxyPhoto)
	protected.Add(http.MethodDelete, "/api/photos/:id/faces/:faceId", h.proxyPhoto)
	protected.Add(http.MethodPost, "/api/photos/:id/complete-tagging", h.proxyPhoto)

	// People
	protected.Add(http.MethodGet, "/api/people", h.proxyPhoto)
	protected.Add(http.MethodPatch, "/api/people/:personId", h.proxyPhoto)
	protected.Add(http.MethodPost, "/api/people/:personId/merge", h.proxyPhoto)
	protected.Add(http.MethodDelete, "/api/people/:personId", h.proxyPhoto)

	// Search
	protected.Add(http.MethodGet, "/api/search", h.proxySearch)
	protected.Add(http.MethodGet, "/api/search/people", h.proxySearch)
}

func (h *Handler) Health(c *echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"status": "ok", "service": "api-gateway"})
}

func (h *Handler) proxyAuthPublic(c *echo.Context) error {
	r := c.Request()
	resp, err := h.proxy.ForwardAuth(r.Context(), r.Method, r.URL.RequestURI(), r.Body, r.Header, nil)
	if err != nil {
		return h.writeUpstreamErr(c, err)
	}
	return writeStreamedResponse(c, resp, false)
}

func (h *Handler) proxyAuthProtected(c *echo.Context) error {
	r := c.Request()
	resp, err := h.proxy.ForwardAuth(r.Context(), r.Method, r.URL.RequestURI(), r.Body, r.Header, getIdentity(c))
	if err != nil {
		return h.writeUpstreamErr(c, err)
	}
	return writeStreamedResponse(c, resp, false)
}

func (h *Handler) proxyPhoto(c *echo.Context) error {
	r := c.Request()
	resp, err := h.proxy.ForwardPhoto(r.Context(), r.Method, r.URL.RequestURI(), r.Body, r.Header, getIdentity(c), false, false)
	if err != nil {
		return h.writeUpstreamErr(c, err)
	}
	return writeStreamedResponse(c, resp, false)
}

func (h *Handler) proxyPhotoUpload(c *echo.Context) error {
	r := c.Request()
	resp, err := h.proxy.ForwardPhoto(r.Context(), r.Method, r.URL.RequestURI(), r.Body, r.Header, getIdentity(c), true, false)
	if err != nil {
		return h.writeUpstreamErr(c, err)
	}
	return writeStreamedResponse(c, resp, false)
}

func (h *Handler) proxyPhotoStream(c *echo.Context) error {
	r := c.Request()
	resp, err := h.proxy.ForwardPhoto(r.Context(), r.Method, r.URL.RequestURI(), nil, r.Header, getIdentity(c), false, true)
	if err != nil {
		return h.writeUpstreamErr(c, err)
	}
	return writeStreamedResponse(c, resp, false)
}

func (h *Handler) proxyPhotoSSE(c *echo.Context) error {
	r := c.Request()
	resp, err := h.proxy.ForwardPhoto(r.Context(), r.Method, r.URL.RequestURI(), nil, r.Header, getIdentity(c), false, true)
	if err != nil {
		return h.writeUpstreamErr(c, err)
	}
	return writeStreamedResponse(c, resp, true)
}

func (h *Handler) proxySearch(c *echo.Context) error {
	r := c.Request()
	resp, err := h.proxy.ForwardSearch(r.Context(), r.Method, r.URL.RequestURI(), nil, r.Header, getIdentity(c))
	if err != nil {
		return h.writeUpstreamErr(c, err)
	}
	return writeStreamedResponse(c, resp, false)
}

func (h *Handler) writeUpstreamErr(c *echo.Context, err error) error {
	slog.ErrorContext(c.Request().Context(), "upstream proxy error", "error", err)
	return writeError(c, http.StatusBadGateway, "BAD_GATEWAY", "upstream service unavailable")
}

func writeStreamedResponse(c *echo.Context, resp *service.UpstreamResponse, flushChunks bool) error {
	defer func() { _ = resp.Body.Close() }()

	w := c.Response()
	dst := w.Header()
	for _, key := range []string{"Content-Type", "Content-Length", "Cache-Control", "ETag", "X-Accel-Buffering", "Connection"} {
		if val := resp.Headers.Get(key); val != "" {
			dst.Set(key, val)
		}
	}
	for _, sc := range resp.Headers.Values("Set-Cookie") {
		dst.Add("Set-Cookie", sc)
	}
	w.WriteHeader(resp.StatusCode)

	if !flushChunks {
		_, _ = io.Copy(w, resp.Body)
		return nil
	}

	rc := http.NewResponseController(w)
	_ = rc.Flush()
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := w.Write(buf[:n]); wErr != nil {
				return nil
			}
			_ = rc.Flush()
		}
		if err != nil {
			return nil
		}
	}
}

func getIdentity(c *echo.Context) *model.Identity {
	id, err := echo.ContextGet[*model.Identity](c, IdentityKey)
	if err != nil {
		return nil
	}
	return id
}

func writeError(c *echo.Context, status int, code, msg string) error {
	return c.JSON(status, model.ErrorResponse{
		Error: model.ErrorDetail{Code: code, Message: msg},
	})
}
