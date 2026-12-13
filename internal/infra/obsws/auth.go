package obsws

import (
	"crypto/sha256"
	"encoding/base64"
)

// Auth computes the obs-websocket v5 authentication string:
// base64(sha256(base64(sha256(password + salt)) + challenge)).
func Auth(password, salt, challenge string) string {
	h := sha256.Sum256([]byte(password + salt))
	h = sha256.Sum256([]byte(base64.StdEncoding.EncodeToString(h[:]) + challenge))
	return base64.StdEncoding.EncodeToString(h[:])
}
