package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/3dev/search/model"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type mockSearchSvc struct{ mock.Mock }

func (m *mockSearchSvc) SearchPhotos(ctx context.Context, userID, q string, page, limit int) (*model.SearchResponse, error) {
	a := m.Called(ctx, userID, q, page, limit)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*model.SearchResponse), a.Error(1)
}
func (m *mockSearchSvc) AutocompletePeople(ctx context.Context, userID, prefix string, limit int) ([]model.PersonStat, error) {
	a := m.Called(ctx, userID, prefix, limit)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).([]model.PersonStat), a.Error(1)
}

func TestSearchHandler(t *testing.T) {
	ms := new(mockSearchSvc)
	e := echo.New()
	NewHandler(ms).RegisterRoutes(e)

	// Health
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	assert.Equal(t, http.StatusOK, rec.Code)

	// Unauthorized
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/search?q=john", nil))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/search/people?prefix=j", nil))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// Search ok & error
	ms.On("SearchPhotos", mock.Anything, "u1", "mary and paul", 1, 24).Return(&model.SearchResponse{
		Query: "mary and paul", ParsedNames: []string{"mary", "paul"}, Items: []model.PhotoSummaryDTO{},
	}, nil).Once()
	req := httptest.NewRequest(http.MethodGet, "/api/search?q=mary+and+paul", nil)
	req.Header.Set("X-User-ID", "u1")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	ms.On("SearchPhotos", mock.Anything, "u1", "boom", 1, 24).Return(nil, errors.New("fail")).Once()
	req = httptest.NewRequest(http.MethodGet, "/api/search?q=boom", nil)
	req.Header.Set("X-User-ID", "u1")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusInternalServerError, rec.Code)

	// Autocomplete ok & error
	ms.On("AutocompletePeople", mock.Anything, "u1", "ma", 10).Return([]model.PersonStat{{ID: "per1", DisplayName: "Mary"}}, nil).Once()
	req = httptest.NewRequest(http.MethodGet, "/api/search/people?prefix=ma", nil)
	req.Header.Set("X-User-ID", "u1")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	ms.On("AutocompletePeople", mock.Anything, "u1", "err", 10).Return(nil, errors.New("fail")).Once()
	req = httptest.NewRequest(http.MethodGet, "/api/search/people?prefix=err", nil)
	req.Header.Set("X-User-ID", "u1")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}
