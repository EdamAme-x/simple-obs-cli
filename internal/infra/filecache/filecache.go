// Package filecache stores small files under a cache directory.
package filecache

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Dir implements usecase.Cache. Keys are slash-separated relative paths.
type Dir struct{ Path string }

// DefaultPath is <user cache dir>/obs-cli.
func DefaultPath() string {
	d, err := os.UserCacheDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "obs-cli-cache")
	}
	return filepath.Join(d, "obs-cli")
}

func (d Dir) file(key string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(key))
	// Keys are portable slash paths: no root, drive, backslash, ".." or reserved names.
	if strings.HasPrefix(key, "/") || strings.ContainsAny(key, `\:`) || clean == "." || !filepath.IsLocal(clean) {
		return "", &os.PathError{Op: "cache", Path: key, Err: os.ErrInvalid}
	}
	return filepath.Join(d.Path, clean), nil
}

func (d Dir) Read(key string) ([]byte, time.Time, error) {
	p, err := d.file(key)
	if err != nil {
		return nil, time.Time{}, err
	}
	st, err := os.Stat(p)
	if err != nil {
		return nil, time.Time{}, err
	}
	b, err := os.ReadFile(p)
	return b, st.ModTime(), err
}

// Write replaces the file atomically so concurrent runs never see partial data.
func (d Dir) Write(key string, data []byte) error {
	p, err := d.file(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p)
}
