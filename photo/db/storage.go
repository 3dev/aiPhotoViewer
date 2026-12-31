package db

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// LocalStorage handles atomic reads/writes of photo binaries under a root directory.
type LocalStorage struct {
	root string
}

// NewLocalStorage constructs a LocalStorage rooted at root.
func NewLocalStorage(root string) *LocalStorage {
	return &LocalStorage{root: filepath.Clean(root)}
}

// Save atomically writes data to root/<relPath>.
func (s *LocalStorage) Save(relPath string, data []byte) error {
	full, err := s.safeJoin(relPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return fmt.Errorf("create photo dir failed: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(full), ".upload-*")
	if err != nil {
		return fmt.Errorf("create temp file failed: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("write temp file failed: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("close temp file failed: %w", err)
	}
	if err := os.Rename(tmpName, full); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("atomic rename failed: %w", err)
	}
	return nil
}

// Open opens a stored photo file for streaming.
func (s *LocalStorage) Open(relPath string) (io.ReadCloser, int64, error) {
	full, err := s.safeJoin(relPath)
	if err != nil {
		return nil, 0, err
	}
	f, err := os.Open(full)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, 0, ErrNotFound
		}
		return nil, 0, fmt.Errorf("open media file failed: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, fmt.Errorf("stat media file failed: %w", err)
	}
	return f, info.Size(), nil
}

// Delete removes a single stored file under root. Missing files are ignored.
func (s *LocalStorage) Delete(relPath string) error {
	full, err := s.safeJoin(relPath)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("delete media file failed: %w", err)
	}
	return nil
}

// DeleteDir removes a photo's storage directory recursively.
func (s *LocalStorage) DeleteDir(relDir string) error {
	full, err := s.safeJoin(relDir)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(full); err != nil {
		return fmt.Errorf("delete photo dir failed: %w", err)
	}
	return nil
}

func (s *LocalStorage) safeJoin(rel string) (string, error) {
	cleaned := filepath.Clean(rel)
	if filepath.IsAbs(cleaned) || strings.HasPrefix(cleaned, "..") {
		return "", errors.New("invalid storage path traversal")
	}
	full := filepath.Join(s.root, cleaned)
	if !strings.HasPrefix(full, s.root+string(filepath.Separator)) {
		return "", errors.New("path escapes storage root")
	}
	return full, nil
}
