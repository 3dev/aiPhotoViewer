package httpapi

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

// RegisterRoutes attaches health endpoints for the face-scan worker.
func RegisterRoutes(e *echo.Echo) {
	e.Add(http.MethodGet, "/healthz", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok", "service": "face-scan"})
	})
}
