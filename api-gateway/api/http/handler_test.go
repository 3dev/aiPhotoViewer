package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/3dev/api-gateway/model"
	"github.com/3dev/api-gateway/service"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type mockVerifier struct{ mock.Mock }

func (m *mockVerifier) Verify(tok string) (*model.Identity, error) {
	a := m.Called(tok)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*model.Identity), a.Error(1)
}

type mockProxy struct{ mock.Mock }

func (m *mockProxy) ForwardAuth(ctx context.Context, method, uri string, body io.Reader, h http.Header, id *model.Identity) (*service.UpstreamResponse, error) {
	a := m.Called(ctx, method, uri, id)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*service.UpstreamResponse), a.Error(1)
}
func (m *mockProxy) ForwardPhoto(ctx context.Context, method, uri string, body io.Reader, h http.Header, id *model.Identity, isUpload, isStream bool) (*service.UpstreamResponse, error) {
	a := m.Called(ctx, method, uri, id, isUpload, isStream)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*service.UpstreamResponse), a.Error(1)
}
func (m *mockProxy) ForwardSearch(ctx context.Context, method, uri string, body io.Reader, h http.Header, id *model.Identity) (*service.UpstreamResponse, error) {
	a := m.Called(ctx, method, uri, id)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*service.UpstreamResponse), a.Error(1)
}

func okResp(body, contentType string) *service.UpstreamResponse {
	hdr := http.Header{"Content-Type": []string{contentType}}
	hdr.Add("Set-Cookie", "access_token=new; HttpOnly; Path=/")
	return &service.UpstreamResponse{
		StatusCode: http.StatusOK,
		Headers:    hdr,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestGatewayHandler(t *testing.T) {
	mp := new(mockProxy)
	mv := new(mockVerifier)
	e := echo.New()
	e.Use(StripIdentityHeadersMiddleware())
	NewHandler(mp, mv).RegisterRoutes(e)

	// Health
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	assert.Equal(t, http.StatusOK, rec.Code)

	// Public login proxies and strips spoofed X-User-ID
	mp.On("ForwardAuth", mock.Anything, http.MethodPost, "/api/auth/login", (*model.Identity)(nil)).
		Return(okResp(`{"ok":true}`, "application/json"), nil).Once()
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{}`))
	req.Header.Set("X-User-ID", "spoofed")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.NotEmpty(t, rec.Header().Get("Set-Cookie"))

	// Protected route without cookie -> 401
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/photos", nil))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// Protected route with invalid cookie -> 401
	mv.On("Verify", "bad").Return(nil, service.ErrInvalidToken).Once()
	req = httptest.NewRequest(http.MethodGet, "/api/photos", nil)
	req.AddCookie(&http.Cookie{Name: AccessCookieName, Value: "bad"})
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// Valid user flows
	id := &model.Identity{UserID: "usr_1", Email: "a@b.com", Username: "Alice"}
	mv.On("Verify", "good").Return(id, nil)

	mp.On("ForwardAuth", mock.Anything, http.MethodGet, "/api/auth/me", id).
		Return(okResp(`{"user":{}}`, "application/json"), nil).Once()
	req = httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	req.AddCookie(&http.Cookie{Name: AccessCookieName, Value: "good"})
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	mp.On("ForwardPhoto", mock.Anything, http.MethodPost, "/api/photos", id, true, false).
		Return(okResp(`{"uploaded":[]}`, "application/json"), nil).Once()
	req = httptest.NewRequest(http.MethodPost, "/api/photos", nil)
	req.AddCookie(&http.Cookie{Name: AccessCookieName, Value: "good"})
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	mp.On("ForwardPhoto", mock.Anything, http.MethodGet, "/api/photos/p1/thumbnail", id, false, true).
		Return(okResp("jpeg-bytes", "image/jpeg"), nil).Once()
	req = httptest.NewRequest(http.MethodGet, "/api/photos/p1/thumbnail", nil)
	req.AddCookie(&http.Cookie{Name: AccessCookieName, Value: "good"})
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "jpeg-bytes", rec.Body.String())

	mp.On("ForwardPhoto", mock.Anything, http.MethodGet, "/api/photos/events", id, false, true).
		Return(okResp("event: photo.scanned\ndata: {}\n\n", "text/event-stream"), nil).Once()
	req = httptest.NewRequest(http.MethodGet, "/api/photos/events", nil)
	req.AddCookie(&http.Cookie{Name: AccessCookieName, Value: "good"})
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "photo.scanned")

	mp.On("ForwardPhoto", mock.Anything, http.MethodGet, "/api/photos", id, false, false).
		Return(nil, errors.New("down")).Once()
	req = httptest.NewRequest(http.MethodGet, "/api/photos", nil)
	req.AddCookie(&http.Cookie{Name: AccessCookieName, Value: "good"})
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusBadGateway, rec.Code)

	mp.On("ForwardSearch", mock.Anything, http.MethodGet, "/api/search?q=mary+and+paul", id).
		Return(okResp(`{"items":[]}`, "application/json"), nil).Once()
	req = httptest.NewRequest(http.MethodGet, "/api/search?q=mary+and+paul", nil)
	req.AddCookie(&http.Cookie{Name: AccessCookieName, Value: "good"})
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
}
