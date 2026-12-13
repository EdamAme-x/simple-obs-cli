// Package httpget performs bounded HTTPS downloads.
package httpget

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"

	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

// UserAgent identifies obs-cli without personal details.
const UserAgent = "obs-cli"

// CheckURL requires https, except for loopback hosts (tests, local mirrors).
func CheckURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		h := u.Hostname()
		if ip := net.ParseIP(h); h == "localhost" || (ip != nil && ip.IsLoopback()) {
			return nil
		}
	}
	return fmt.Errorf("refusing non-https URL %q", raw)
}

// Get downloads raw (at most limit bytes). 404 maps to usecase.ErrNotFound.
func Get(ctx context.Context, c *http.Client, raw string, limit int64) ([]byte, error) {
	if err := CheckURL(raw); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	res, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("GET %s: %w", raw, usecase.ErrNotFound)
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("GET %s: %s", raw, res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("GET %s: response larger than %d bytes", raw, limit)
	}
	return b, nil
}
