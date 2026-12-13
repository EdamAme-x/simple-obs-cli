// Package binreplace swaps an executable in place, including the running one on Windows.
package binreplace

import (
	"bytes"
	"fmt"

	"github.com/minio/selfupdate"
)

// Replacer implements usecase.BinaryReplacer.
type Replacer struct{}

func (Replacer) Replace(target string, binary []byte) error {
	err := selfupdate.Apply(bytes.NewReader(binary), selfupdate.Options{TargetPath: target})
	if rerr := selfupdate.RollbackError(err); rerr != nil {
		return fmt.Errorf("update failed and rollback failed: %w (original: %w)", rerr, err)
	}
	return err
}
