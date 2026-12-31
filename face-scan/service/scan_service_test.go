package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/3dev/face-scan/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScanService_ScanPhoto(t *testing.T) {
	dir := t.TempDir()
	rel := filepath.Join("usr_1", "pho_1", "normalized.jpg")
	full := filepath.Join(dir, rel)
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(t, os.WriteFile(full, []byte("fake-jpeg"), 0o600))

	status := http.StatusOK
	body := `{"width":100,"height":100,"inference_ms":25,"faces":[{"bbox":{"x":0.1,"y":0.2,"w":0.3,"h":0.4},"confidence":0.95,"embedding":[0.6,0.8]}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/detect", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	svc := NewScanService(dir, srv.URL, 5*time.Second)

	tests := []struct {
		name      string
		ev        model.PhotoUploadedEvent
		detStatus int
		detBody   string
		wantPerm  bool
		wantErr   bool
		wantFaces int
	}{
		{
			name:      "success with face",
			ev:        model.PhotoUploadedEvent{PhotoID: "pho_1", UserID: "usr_1", StoragePath: rel},
			detStatus: http.StatusOK,
			detBody:   body,
			wantFaces: 1,
		},
		{
			name:      "success with nil faces slice normalized to empty",
			ev:        model.PhotoUploadedEvent{PhotoID: "pho_1", UserID: "usr_1", StoragePath: rel},
			detStatus: http.StatusOK,
			detBody:   `{"width":100,"height":100,"inference_ms":5}`,
			wantFaces: 0,
		},
		{
			name:     "missing fields is permanent",
			ev:       model.PhotoUploadedEvent{PhotoID: "pho_1"},
			wantPerm: true,
			wantErr:  true,
		},
		{
			name:     "path traversal blocked",
			ev:       model.PhotoUploadedEvent{PhotoID: "pho_1", UserID: "usr_1", StoragePath: "../../etc/passwd"},
			wantPerm: true,
			wantErr:  true,
		},
		{
			name:     "missing file is permanent",
			ev:       model.PhotoUploadedEvent{PhotoID: "pho_1", UserID: "usr_1", StoragePath: "usr_1/missing.jpg"},
			wantPerm: true,
			wantErr:  true,
		},
		{
			name:      "detector 400 is permanent",
			ev:        model.PhotoUploadedEvent{PhotoID: "pho_1", UserID: "usr_1", StoragePath: rel},
			detStatus: http.StatusBadRequest,
			detBody:   `{"detail":"bad image"}`,
			wantPerm:  true,
			wantErr:   true,
		},
		{
			name:      "detector 500 is transient",
			ev:        model.PhotoUploadedEvent{PhotoID: "pho_1", UserID: "usr_1", StoragePath: rel},
			detStatus: http.StatusInternalServerError,
			detBody:   `boom`,
			wantErr:   true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.detStatus != 0 {
				status = tc.detStatus
				body = tc.detBody
			}
			res, err := svc.ScanPhoto(context.Background(), tc.ev)
			if tc.wantErr {
				require.Error(t, err)
				if tc.wantPerm {
					assert.ErrorIs(t, err, ErrPermanentScan)
				}
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "ok", res.Status)
			assert.Len(t, res.Faces, tc.wantFaces)
			if tc.wantFaces == 1 {
				assert.Equal(t, []float64{0.6, 0.8}, res.Faces[0].Embedding)
			}
			raw, mErr := json.Marshal(res)
			require.NoError(t, mErr)
			assert.Contains(t, string(raw), `"faces":`)
		})
	}

	failed := BuildFailedEvent(model.PhotoUploadedEvent{PhotoID: "p1", UserID: "u1"}, "missing")
	assert.Equal(t, "failed", failed.Status)
	assert.Equal(t, "missing", *failed.Error)
}
