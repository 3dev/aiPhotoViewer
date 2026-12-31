package httpapi

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/3dev/photo/model"
	"github.com/3dev/photo/service"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type mockPhotoSvc struct{ mock.Mock }

func (m *mockPhotoSvc) UploadBatch(ctx context.Context, userID string, files []service.UploadFile) (*model.BatchUploadResponse, error) {
	a := m.Called(ctx, userID, files)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*model.BatchUploadResponse), a.Error(1)
}
func (m *mockPhotoSvc) ListPhotos(ctx context.Context, userID, status string, page, limit int) (*model.PhotoListResponse, error) {
	a := m.Called(ctx, userID, status, page, limit)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*model.PhotoListResponse), a.Error(1)
}
func (m *mockPhotoSvc) GetPhoto(ctx context.Context, userID, photoID string) (*model.Photo, error) {
	a := m.Called(ctx, userID, photoID)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*model.Photo), a.Error(1)
}
func (m *mockPhotoSvc) OpenMedia(ctx context.Context, userID, photoID string, thumbnail bool) (io.ReadCloser, int64, string, error) {
	a := m.Called(ctx, userID, photoID, thumbnail)
	if a.Get(0) == nil {
		return nil, 0, "", a.Error(3)
	}
	return a.Get(0).(io.ReadCloser), a.Get(1).(int64), a.Get(2).(string), a.Error(3)
}
func (m *mockPhotoSvc) TagFace(ctx context.Context, userID, photoID, faceID string, req model.TagFaceRequest) (*model.Photo, error) {
	a := m.Called(ctx, userID, photoID, faceID, req)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*model.Photo), a.Error(1)
}
func (m *mockPhotoSvc) AddManualFace(ctx context.Context, userID, photoID string, req model.AddManualFaceRequest) (*model.Photo, error) {
	a := m.Called(ctx, userID, photoID, req)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*model.Photo), a.Error(1)
}
func (m *mockPhotoSvc) DeleteOrResetFace(ctx context.Context, userID, photoID, faceID string) (*model.Photo, error) {
	a := m.Called(ctx, userID, photoID, faceID)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*model.Photo), a.Error(1)
}
func (m *mockPhotoSvc) CompleteTagging(ctx context.Context, userID, photoID string) (*model.Photo, error) {
	a := m.Called(ctx, userID, photoID)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*model.Photo), a.Error(1)
}
func (m *mockPhotoSvc) DeletePhoto(ctx context.Context, userID, photoID string) error {
	return m.Called(ctx, userID, photoID).Error(0)
}
func (m *mockPhotoSvc) ListPeople(ctx context.Context, userID, prefix string) ([]model.Person, error) {
	a := m.Called(ctx, userID, prefix)
	return a.Get(0).([]model.Person), a.Error(1)
}
func (m *mockPhotoSvc) RenamePerson(ctx context.Context, userID, personID string, req model.RenamePersonRequest) (*model.Person, error) {
	a := m.Called(ctx, userID, personID, req)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*model.Person), a.Error(1)
}
func (m *mockPhotoSvc) MergePerson(ctx context.Context, userID, sourceID, targetID string) (*model.Person, error) {
	a := m.Called(ctx, userID, sourceID, targetID)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*model.Person), a.Error(1)
}
func (m *mockPhotoSvc) DeletePerson(ctx context.Context, userID, personID string) error {
	return m.Called(ctx, userID, personID).Error(0)
}

func doReq(e *echo.Echo, method, path, userID string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	if userID != "" {
		req.Header.Set("X-User-ID", userID)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestPhotoHandler_Routes(t *testing.T) {
	svc := new(mockPhotoSvc)
	hub := service.NewSSEHub()
	e := echo.New()
	NewHandler(svc, hub, 1024*1024).RegisterRoutes(e)

	assert.Equal(t, http.StatusOK, doReq(e, http.MethodGet, "/healthz", "", nil, "").Code)
	assert.Equal(t, http.StatusUnauthorized, doReq(e, http.MethodGet, "/api/photos", "", nil, "").Code)

	// Upload multipart
	var mp bytes.Buffer
	mw := multipart.NewWriter(&mp)
	fw, err := mw.CreateFormFile("files", "test.jpg")
	require.NoError(t, err)
	_, _ = fw.Write([]byte("imgbytes"))
	_ = mw.Close()
	svc.On("UploadBatch", mock.Anything, "u1", mock.Anything).Return(&model.BatchUploadResponse{
		Uploaded: []model.PhotoSummaryDTO{{ID: "p1"}},
		Rejected: []model.RejectedUpload{},
	}, nil).Once()
	assert.Equal(t, http.StatusAccepted, doReq(e, http.MethodPost, "/api/photos", "u1", &mp, mw.FormDataContentType()).Code)

	// List, Get, Media, Delete
	svc.On("ListPhotos", mock.Anything, "u1", "all", 1, 24).Return(&model.PhotoListResponse{Items: []model.PhotoSummaryDTO{}}, nil).Once()
	assert.Equal(t, http.StatusOK, doReq(e, http.MethodGet, "/api/photos", "u1", nil, "").Code)

	svc.On("GetPhoto", mock.Anything, "u1", "p1").Return(&model.Photo{ID: "p1"}, nil).Once()
	assert.Equal(t, http.StatusOK, doReq(e, http.MethodGet, "/api/photos/p1", "u1", nil, "").Code)

	svc.On("GetPhoto", mock.Anything, "u1", "missing").Return(nil, service.ErrNotFound).Once()
	assert.Equal(t, http.StatusNotFound, doReq(e, http.MethodGet, "/api/photos/missing", "u1", nil, "").Code)

	svc.On("OpenMedia", mock.Anything, "u1", "p1", true).Return(io.NopCloser(strings.NewReader("abc")), int64(3), "image/jpeg", nil).Once()
	rec := doReq(e, http.MethodGet, "/api/photos/p1/thumbnail", "u1", nil, "")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "abc", rec.Body.String())

	svc.On("OpenMedia", mock.Anything, "u1", "p1", false).Return(io.NopCloser(strings.NewReader("orig")), int64(4), "image/jpeg", nil).Once()
	assert.Equal(t, http.StatusOK, doReq(e, http.MethodGet, "/api/photos/p1/original", "u1", nil, "").Code)

	svc.On("DeletePhoto", mock.Anything, "u1", "p1").Return(nil).Once()
	assert.Equal(t, http.StatusNoContent, doReq(e, http.MethodDelete, "/api/photos/p1", "u1", nil, "").Code)

	// Faces
	svc.On("TagFace", mock.Anything, "u1", "p1", "f1", model.TagFaceRequest{Action: "tag", Name: "Mary"}).Return(&model.Photo{ID: "p1"}, nil).Once()
	assert.Equal(t, http.StatusOK, doReq(e, http.MethodPut, "/api/photos/p1/faces/f1", "u1", strings.NewReader(`{"action":"tag","name":"Mary"}`), "application/json").Code)

	svc.On("AddManualFace", mock.Anything, "u1", "p1", mock.Anything).Return(&model.Photo{ID: "p1"}, nil).Once()
	assert.Equal(t, http.StatusCreated, doReq(e, http.MethodPost, "/api/photos/p1/faces", "u1", strings.NewReader(`{"bbox":{"x":0.1,"y":0.1,"w":0.2,"h":0.2}}`), "application/json").Code)

	svc.On("DeleteOrResetFace", mock.Anything, "u1", "p1", "f1").Return(&model.Photo{ID: "p1"}, nil).Once()
	assert.Equal(t, http.StatusOK, doReq(e, http.MethodDelete, "/api/photos/p1/faces/f1", "u1", nil, "").Code)

	svc.On("CompleteTagging", mock.Anything, "u1", "p1").Return(&model.Photo{ID: "p1"}, nil).Once()
	assert.Equal(t, http.StatusOK, doReq(e, http.MethodPost, "/api/photos/p1/complete-tagging", "u1", nil, "").Code)

	// People
	svc.On("ListPeople", mock.Anything, "u1", "ma").Return([]model.Person{{ID: "per1", DisplayName: "Mary"}}, nil).Once()
	assert.Equal(t, http.StatusOK, doReq(e, http.MethodGet, "/api/people?prefix=ma", "u1", nil, "").Code)

	svc.On("RenamePerson", mock.Anything, "u1", "per1", model.RenamePersonRequest{DisplayName: "Mary"}).Return(nil, &service.PersonExistsError{Existing: &model.Person{ID: "per2", DisplayName: "Mary"}}).Once()
	assert.Equal(t, http.StatusConflict, doReq(e, http.MethodPatch, "/api/people/per1", "u1", strings.NewReader(`{"display_name":"Mary"}`), "application/json").Code)

	svc.On("RenamePerson", mock.Anything, "u1", "per1", model.RenamePersonRequest{DisplayName: "Maria"}).Return(&model.Person{ID: "per1", DisplayName: "Maria"}, nil).Once()
	assert.Equal(t, http.StatusOK, doReq(e, http.MethodPatch, "/api/people/per1", "u1", strings.NewReader(`{"display_name":"Maria"}`), "application/json").Code)

	svc.On("MergePerson", mock.Anything, "u1", "per1", "per2").Return(&model.Person{ID: "per2"}, nil).Once()
	assert.Equal(t, http.StatusOK, doReq(e, http.MethodPost, "/api/people/per1/merge", "u1", strings.NewReader(`{"target_person_id":"per2"}`), "application/json").Code)

	svc.On("DeletePerson", mock.Anything, "u1", "per1").Return(nil).Once()
	assert.Equal(t, http.StatusNoContent, doReq(e, http.MethodDelete, "/api/people/per1", "u1", nil, "").Code)
	assert.Equal(t, http.StatusUnauthorized, doReq(e, http.MethodDelete, "/api/people/per1", "", nil, "").Code)

	svc.On("ListPeople", mock.Anything, "u1", "err").Return([]model.Person{}, errors.New("boom")).Once()
	assert.Equal(t, http.StatusInternalServerError, doReq(e, http.MethodGet, "/api/people?prefix=err", "u1", nil, "").Code)

	// Unauthorized & invalid JSON error paths across endpoints
	assert.Equal(t, http.StatusUnauthorized, doReq(e, http.MethodPost, "/api/photos", "", nil, "").Code)
	assert.Equal(t, http.StatusUnauthorized, doReq(e, http.MethodGet, "/api/photos/p1", "", nil, "").Code)
	assert.Equal(t, http.StatusUnauthorized, doReq(e, http.MethodGet, "/api/photos/p1/thumbnail", "", nil, "").Code)
	assert.Equal(t, http.StatusUnauthorized, doReq(e, http.MethodDelete, "/api/photos/p1", "", nil, "").Code)
	assert.Equal(t, http.StatusUnauthorized, doReq(e, http.MethodPut, "/api/photos/p1/faces/f1", "", nil, "").Code)
	assert.Equal(t, http.StatusUnauthorized, doReq(e, http.MethodPost, "/api/photos/p1/faces", "", nil, "").Code)
	assert.Equal(t, http.StatusUnauthorized, doReq(e, http.MethodDelete, "/api/photos/p1/faces/f1", "", nil, "").Code)
	assert.Equal(t, http.StatusUnauthorized, doReq(e, http.MethodPost, "/api/photos/p1/complete-tagging", "", nil, "").Code)
	assert.Equal(t, http.StatusUnauthorized, doReq(e, http.MethodGet, "/api/people", "", nil, "").Code)
	assert.Equal(t, http.StatusUnauthorized, doReq(e, http.MethodPatch, "/api/people/per1", "", nil, "").Code)
	assert.Equal(t, http.StatusUnauthorized, doReq(e, http.MethodPost, "/api/people/per1/merge", "", nil, "").Code)
	assert.Equal(t, http.StatusUnauthorized, doReq(e, http.MethodGet, "/api/photos/events", "", nil, "").Code)

	assert.Equal(t, http.StatusBadRequest, doReq(e, http.MethodPost, "/api/photos", "u1", strings.NewReader("not multipart"), "application/json").Code)
	assert.Equal(t, http.StatusBadRequest, doReq(e, http.MethodPut, "/api/photos/p1/faces/f1", "u1", strings.NewReader("{bad"), "application/json").Code)
	assert.Equal(t, http.StatusBadRequest, doReq(e, http.MethodPost, "/api/photos/p1/faces", "u1", strings.NewReader("{bad"), "application/json").Code)
	assert.Equal(t, http.StatusBadRequest, doReq(e, http.MethodPatch, "/api/people/per1", "u1", strings.NewReader("{bad"), "application/json").Code)
	assert.Equal(t, http.StatusBadRequest, doReq(e, http.MethodPost, "/api/people/per1/merge", "u1", strings.NewReader("{bad"), "application/json").Code)

	svc.On("TagFace", mock.Anything, "u1", "p1", "f1", model.TagFaceRequest{Action: "bad"}).Return(nil, service.ErrInvalidInput).Once()
	assert.Equal(t, http.StatusBadRequest, doReq(e, http.MethodPut, "/api/photos/p1/faces/f1", "u1", strings.NewReader(`{"action":"bad"}`), "application/json").Code)

	// SSE stream receives event and cancels cleanly with context
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/api/photos/events", nil).WithContext(ctx)
	req.Header.Set("X-User-ID", "u1")
	sseRec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		e.ServeHTTP(sseRec, req)
		close(done)
	}()
	hub.Broadcast("u1", model.SSEEvent{Type: "photo.scanned", Data: map[string]string{"id": "p1"}})
	cancel()
	<-done
	assert.Equal(t, http.StatusOK, sseRec.Code)
	assert.Contains(t, sseRec.Header().Get("Content-Type"), "text/event-stream")
}
