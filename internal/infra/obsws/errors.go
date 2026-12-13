package obsws

import (
	"errors"
	"fmt"

	"github.com/coder/websocket"
)

// RequestError is a request OBS rejected.
type RequestError struct {
	RequestType string
	Code        int
	Comment     string
}

func (e *RequestError) Error() string {
	msg := fmt.Sprintf("%s failed (code %d)", e.RequestType, e.Code)
	if e.Comment != "" {
		msg += ": " + e.Comment
	}
	return msg
}

// ErrPasswordRequired means the server asked for authentication but no password was set.
var ErrPasswordRequired = errors.New("OBS requires a password: set it with --password, OBS_PASSWORD or the config file (obs-cli config)")

// ErrAuthFailed means the password was wrong.
var ErrAuthFailed = errors.New("authentication failed: wrong password")

// closeErr turns obs-websocket close codes into readable errors.
func closeErr(err error) error {
	var ce websocket.CloseError
	if !errors.As(err, &ce) {
		return err
	}
	if ce.Code == 4009 {
		return ErrAuthFailed
	}
	return fmt.Errorf("OBS closed the connection (%d): %s", ce.Code, ce.Reason)
}
