package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/3dev/api-gateway/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProxyService_Forwarding(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "usr_1", r.Header.Get("X-User-ID"))
		assert.Equal(t, "a@b.com", r.Header.Get("X-User-Email"))
		assert.Equal(t, "Alice", r.Header.Get("X-User-Name"))
		assert.Equal(t, "access_token=xyz", r.Header.Get("Cookie"))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"path":"` + r.URL.Path + `"}`))
	}))
	defer srv.Close()

	ps := NewProxyService(srv.URL, srv.URL, srv.URL, 5*time.Second, 10*time.Second)
	hdr := http.Header{
		"Content-Type": []string{"application/json"},
		"Accept":       []string{"application/json"},
		"Cookie":       []string{"access_token=xyz"},
	}
	id := &model.Identity{UserID: "usr_1", Email: "a@b.com", Username: "Alice"}

	r1, err := ps.ForwardAuth(context.Background(), http.MethodPost, "/api/auth/me", strings.NewReader("{}"), hdr, id)
	require.NoError(t, err)
	b1, _ := io.ReadAll(r1.Body)
	_ = r1.Body.Close()
	assert.Equal(t, http.StatusOK, r1.StatusCode)
	assert.Contains(t, string(b1), "/api/auth/me")

	r2, err := ps.ForwardPhoto(context.Background(), http.MethodGet, "/api/photos/events", nil, hdr, id, false, true)
	require.NoError(t, err)
	_ = r2.Body.Close()
	assert.Equal(t, http.StatusOK, r2.StatusCode)

	r3, err := ps.ForwardPhoto(context.Background(), http.MethodPost, "/api/photos", strings.NewReader("data"), hdr, id, true, false)
	require.NoError(t, err)
	_ = r3.Body.Close()
	assert.Equal(t, http.StatusOK, r3.StatusCode)

	r4, err := ps.ForwardSearch(context.Background(), http.MethodGet, "/api/search?q=john", nil, hdr, id)
	require.NoError(t, err)
	b4, _ := io.ReadAll(r4.Body)
	_ = r4.Body.Close()
	assert.Contains(t, string(b4), "/api/search")

	bad := NewProxyService("http://127.0.0.1:1", "http://127.0.0.1:1", "http://127.0.0.1:1", time.Second, time.Second)
	_, err = bad.ForwardAuth(context.Background(), http.MethodGet, "/x", nil, hdr, id)
	require.Error(t, err)
}
