package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/3dev/search/model"
	"github.com/labstack/echo/v5"
)

// SearchService defines the service contract consumed by HTTP handlers.
type SearchService interface {
	SearchPhotos(ctx context.Context, userID, q string, page, limit int) (*model.SearchResponse, error)
	AutocompletePeople(ctx context.Context, userID, prefix string, limit int) ([]model.PersonStat, error)
}

// Handler wires Echo v5 HTTP routes for the search microservice.
type Handler struct {
	svc SearchService
}

// NewHandler creates a new Handler.
func NewHandler(svc SearchService) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes attaches search routes to Echo.
func (h *Handler) RegisterRoutes(e *echo.Echo) {
	e.Add(http.MethodGet, "/healthz", h.Health)
	e.Add(http.MethodGet, "/api/search", h.Search)
	e.Add(http.MethodGet, "/api/search/people", h.AutocompletePeople)
}

func (h *Handler) Health(c *echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"status": "ok", "service": "search"})
}

func (h *Handler) Search(c *echo.Context) error {
	userID := c.Request().Header.Get("X-User-ID")
	if userID == "" {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}
	q, _ := echo.QueryParamOr[string](c, "q", "")
	page, _ := echo.QueryParamOr[int](c, "page", 1)
	limit, _ := echo.QueryParamOr[int](c, "limit", 24)

	res, err := h.svc.SearchPhotos(c.Request().Context(), userID, q, page, limit)
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "search photos failed", "error", err)
		return writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
	}
	return c.JSON(http.StatusOK, res)
}

func (h *Handler) AutocompletePeople(c *echo.Context) error {
	userID := c.Request().Header.Get("X-User-ID")
	if userID == "" {
		return writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}
	prefix, _ := echo.QueryParamOr[string](c, "prefix", "")
	limit, _ := echo.QueryParamOr[int](c, "limit", 10)

	items, err := h.svc.AutocompletePeople(c.Request().Context(), userID, prefix, limit)
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "autocomplete people failed", "error", err)
		return writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
	}
	return c.JSON(http.StatusOK, map[string]any{"items": items})
}

func writeError(c *echo.Context, status int, code, msg string) error {
	return c.JSON(status, model.ErrorResponse{
		Error: model.ErrorDetail{Code: code, Message: msg},
	})
}
