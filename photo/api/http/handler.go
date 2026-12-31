package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/3dev/photo/model"
	"github.com/3dev/photo/service"
	"github.com/labstack/echo/v5"
)

// PhotoService defines the service interface consumed by HTTP handlers.
type PhotoService interface {
	UploadBatch(ctx context.Context, userID string, files []service.UploadFile) (*model.BatchUploadResponse, error)
	ListPhotos(ctx context.Context, userID, status string, page, limit int) (*model.PhotoListResponse, error)
	GetPhoto(ctx context.Context, userID, photoID string) (*model.Photo, error)
	OpenMedia(ctx context.Context, userID, photoID string, thumbnail bool) (io.ReadCloser, int64, string, error)
	TagFace(ctx context.Context, userID, photoID, faceID string, req model.TagFaceRequest) (*model.Photo, error)
	AddManualFace(ctx context.Context, userID, photoID string, req model.AddManualFaceRequest) (*model.Photo, error)
	DeleteOrResetFace(ctx context.Context, userID, photoID, faceID string) (*model.Photo, error)
	CompleteTagging(ctx context.Context, userID, photoID string) (*model.Photo, error)
	DeletePhoto(ctx context.Context, userID, photoID string) error
	ListPeople(ctx context.Context, userID, prefix string) ([]model.Person, error)
	RenamePerson(ctx context.Context, userID, personID string, req model.RenamePersonRequest) (*model.Person, error)
	MergePerson(ctx context.Context, userID, sourceID, targetID string) (*model.Person, error)
	DeletePerson(ctx context.Context, userID, personID string) error
}

// SSEProvider defines subscription methods for real-time scan updates.
type SSEProvider interface {
	Subscribe(userID string) chan model.SSEEvent
	Unsubscribe(userID string, ch chan model.SSEEvent)
}

// Handler registers all Echo v5 HTTP routes for photo & people management.
type Handler struct {
	svc         PhotoService
	sse         SSEProvider
	maxFileSize int64
}

// NewHandler creates a new HTTP Handler.
func NewHandler(svc PhotoService, sse SSEProvider, maxFileSize int64) *Handler {
	return &Handler{svc: svc, sse: sse, maxFileSize: maxFileSize}
}

// RegisterRoutes wires photo, face, people, and SSE routes.
func (h *Handler) RegisterRoutes(e *echo.Echo) {
	e.Add(http.MethodGet, "/healthz", h.Health)
	e.Add(http.MethodPost, "/api/photos", h.UploadBatch)
	e.Add(http.MethodGet, "/api/photos", h.ListPhotos)
	e.Add(http.MethodGet, "/api/photos/events", h.Events)
	e.Add(http.MethodGet, "/api/photos/:id", h.GetPhoto)
	e.Add(http.MethodGet, "/api/photos/:id/thumbnail", h.Thumbnail)
	e.Add(http.MethodGet, "/api/photos/:id/original", h.Original)
	e.Add(http.MethodDelete, "/api/photos/:id", h.DeletePhoto)
	e.Add(http.MethodPut, "/api/photos/:id/faces/:faceId", h.TagFace)
	e.Add(http.MethodPost, "/api/photos/:id/faces", h.AddManualFace)
	e.Add(http.MethodDelete, "/api/photos/:id/faces/:faceId", h.DeleteOrResetFace)
	e.Add(http.MethodPost, "/api/photos/:id/complete-tagging", h.CompleteTagging)
	e.Add(http.MethodGet, "/api/people", h.ListPeople)
	e.Add(http.MethodPatch, "/api/people/:personId", h.RenamePerson)
	e.Add(http.MethodPost, "/api/people/:personId/merge", h.MergePerson)
	e.Add(http.MethodDelete, "/api/people/:personId", h.DeletePerson)
}

func (h *Handler) Health(c *echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"status": "ok", "service": "photo"})
}

func (h *Handler) UploadBatch(c *echo.Context) error {
	userID, ok := requireUserID(c)
	if !ok {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}

	if err := c.Request().ParseMultipartForm(32 << 20); err != nil {
		return writeError(c, http.StatusBadRequest, "INVALID_INPUT", "invalid multipart upload")
	}
	form := c.Request().MultipartForm
	if form == nil {
		return writeError(c, http.StatusBadRequest, "INVALID_INPUT", "no files uploaded")
	}
	headers := append(form.File["files"], form.File["files[]"]...)
	if len(headers) == 0 {
		return writeError(c, http.StatusBadRequest, "INVALID_INPUT", "no files provided in 'files' field")
	}

	uploads := make([]service.UploadFile, 0, len(headers))
	for _, fh := range headers {
		f, err := fh.Open()
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(f, h.maxFileSize+1))
		_ = f.Close()
		if err != nil {
			continue
		}
		uploads = append(uploads, service.UploadFile{Filename: fh.Filename, Data: data})
	}

	res, err := h.svc.UploadBatch(c.Request().Context(), userID, uploads)
	if err != nil {
		return h.mapError(c, err)
	}
	return c.JSON(http.StatusAccepted, res)
}

func (h *Handler) ListPhotos(c *echo.Context) error {
	userID, ok := requireUserID(c)
	if !ok {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}
	status, _ := echo.QueryParamOr[string](c, "status", "all")
	page, _ := echo.QueryParamOr[int](c, "page", 1)
	limit, _ := echo.QueryParamOr[int](c, "limit", 24)

	res, err := h.svc.ListPhotos(c.Request().Context(), userID, status, page, limit)
	if err != nil {
		return h.mapError(c, err)
	}
	return c.JSON(http.StatusOK, res)
}

func (h *Handler) GetPhoto(c *echo.Context) error {
	userID, ok := requireUserID(c)
	if !ok {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}
	id, err := echo.PathParam[string](c, "id")
	if err != nil || id == "" {
		return writeError(c, http.StatusBadRequest, "INVALID_INPUT", "invalid photo id")
	}
	p, err := h.svc.GetPhoto(c.Request().Context(), userID, id)
	if err != nil {
		return h.mapError(c, err)
	}
	return c.JSON(http.StatusOK, p)
}

func (h *Handler) Thumbnail(c *echo.Context) error {
	return h.serveMedia(c, true)
}

func (h *Handler) Original(c *echo.Context) error {
	return h.serveMedia(c, false)
}

func (h *Handler) serveMedia(c *echo.Context, thumbnail bool) error {
	userID, ok := requireUserID(c)
	if !ok {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}
	id, err := echo.PathParam[string](c, "id")
	if err != nil || id == "" {
		return writeError(c, http.StatusBadRequest, "INVALID_INPUT", "invalid photo id")
	}
	rc, size, contentType, err := h.svc.OpenMedia(c.Request().Context(), userID, id, thumbnail)
	if err != nil {
		return h.mapError(c, err)
	}
	defer func() { _ = rc.Close() }()

	w := c.Response()
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
	return nil
}

func (h *Handler) DeletePhoto(c *echo.Context) error {
	userID, ok := requireUserID(c)
	if !ok {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}
	id, _ := echo.PathParam[string](c, "id")
	if err := h.svc.DeletePhoto(c.Request().Context(), userID, id); err != nil {
		return h.mapError(c, err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *Handler) TagFace(c *echo.Context) error {
	userID, ok := requireUserID(c)
	if !ok {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}
	id, _ := echo.PathParam[string](c, "id")
	faceID, _ := echo.PathParam[string](c, "faceId")
	var req model.TagFaceRequest
	if err := c.Bind(&req); err != nil {
		return writeError(c, http.StatusBadRequest, "INVALID_INPUT", "invalid JSON payload")
	}
	p, err := h.svc.TagFace(c.Request().Context(), userID, id, faceID, req)
	if err != nil {
		return h.mapError(c, err)
	}
	return c.JSON(http.StatusOK, p)
}

func (h *Handler) AddManualFace(c *echo.Context) error {
	userID, ok := requireUserID(c)
	if !ok {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}
	id, _ := echo.PathParam[string](c, "id")
	var req model.AddManualFaceRequest
	if err := c.Bind(&req); err != nil {
		return writeError(c, http.StatusBadRequest, "INVALID_INPUT", "invalid JSON payload")
	}
	p, err := h.svc.AddManualFace(c.Request().Context(), userID, id, req)
	if err != nil {
		return h.mapError(c, err)
	}
	return c.JSON(http.StatusCreated, p)
}

func (h *Handler) DeleteOrResetFace(c *echo.Context) error {
	userID, ok := requireUserID(c)
	if !ok {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}
	id, _ := echo.PathParam[string](c, "id")
	faceID, _ := echo.PathParam[string](c, "faceId")
	p, err := h.svc.DeleteOrResetFace(c.Request().Context(), userID, id, faceID)
	if err != nil {
		return h.mapError(c, err)
	}
	return c.JSON(http.StatusOK, p)
}

func (h *Handler) CompleteTagging(c *echo.Context) error {
	userID, ok := requireUserID(c)
	if !ok {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}
	id, _ := echo.PathParam[string](c, "id")
	p, err := h.svc.CompleteTagging(c.Request().Context(), userID, id)
	if err != nil {
		return h.mapError(c, err)
	}
	return c.JSON(http.StatusOK, p)
}

func (h *Handler) ListPeople(c *echo.Context) error {
	userID, ok := requireUserID(c)
	if !ok {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}
	prefix, _ := echo.QueryParamOr[string](c, "prefix", "")
	items, err := h.svc.ListPeople(c.Request().Context(), userID, prefix)
	if err != nil {
		return h.mapError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) RenamePerson(c *echo.Context) error {
	userID, ok := requireUserID(c)
	if !ok {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}
	personID, _ := echo.PathParam[string](c, "personId")
	var req model.RenamePersonRequest
	if err := c.Bind(&req); err != nil {
		return writeError(c, http.StatusBadRequest, "INVALID_INPUT", "invalid JSON payload")
	}
	p, err := h.svc.RenamePerson(c.Request().Context(), userID, personID, req)
	if err != nil {
		return h.mapError(c, err)
	}
	return c.JSON(http.StatusOK, p)
}

func (h *Handler) MergePerson(c *echo.Context) error {
	userID, ok := requireUserID(c)
	if !ok {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}
	sourceID, _ := echo.PathParam[string](c, "personId")
	var req model.MergePersonRequest
	if err := c.Bind(&req); err != nil {
		return writeError(c, http.StatusBadRequest, "INVALID_INPUT", "invalid JSON payload")
	}
	target, err := h.svc.MergePerson(c.Request().Context(), userID, sourceID, req.TargetPersonID)
	if err != nil {
		return h.mapError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]any{"target_person": target})
}

func (h *Handler) DeletePerson(c *echo.Context) error {
	userID, ok := requireUserID(c)
	if !ok {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}
	personID, _ := echo.PathParam[string](c, "personId")
	if err := h.svc.DeletePerson(c.Request().Context(), userID, personID); err != nil {
		return h.mapError(c, err)
	}
	return c.NoContent(http.StatusNoContent)
}

// Events serves Server-Sent Events pushing real-time scan & update notifications for the authenticated user.
func (h *Handler) Events(c *echo.Context) error {
	userID, ok := requireUserID(c)
	if !ok {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}
	w := c.Response()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	rc := http.NewResponseController(w)
	_, _ = fmt.Fprint(w, ": connected\n\n")
	_ = rc.Flush()

	ch := h.sse.Subscribe(userID)
	defer h.sse.Unsubscribe(userID, ch)

	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()

	ctx := c.Request().Context()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return nil
			}
			_ = rc.Flush()
		case ev, open := <-ch:
			if !open {
				return nil
			}
			data, err := json.Marshal(ev.Data)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, string(data)); err != nil {
				return nil
			}
			_ = rc.Flush()
		}
	}
}

func (h *Handler) mapError(c *echo.Context, err error) error {
	var existsErr *service.PersonExistsError
	switch {
	case errors.As(err, &existsErr):
		return c.JSON(http.StatusConflict, model.ErrorResponse{
			Error: model.ErrorDetail{
				Code:           "PERSON_EXISTS",
				Message:        existsErr.Error(),
				ExistingPerson: existsErr.Existing,
			},
		})
	case errors.Is(err, service.ErrInvalidInput):
		return writeError(c, http.StatusBadRequest, "INVALID_INPUT", err.Error())
	case errors.Is(err, service.ErrNotFound):
		return writeError(c, http.StatusNotFound, "NOT_FOUND", "resource not found")
	default:
		slog.ErrorContext(c.Request().Context(), "photo service internal error", "error", err)
		return writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
	}
}

func requireUserID(c *echo.Context) (string, bool) {
	id := c.Request().Header.Get("X-User-ID")
	return id, id != ""
}

func writeError(c *echo.Context, status int, code, msg string) error {
	return c.JSON(status, model.ErrorResponse{
		Error: model.ErrorDetail{Code: code, Message: msg},
	})
}
