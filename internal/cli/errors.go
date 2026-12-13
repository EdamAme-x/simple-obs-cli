package cli

import (
	"errors"
	"fmt"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/valid"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/obsws"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

// Exit codes.
const (
	ExitOK       = 0
	ExitError    = 1 // anything else
	ExitUsage    = 2 // invalid command line
	ExitConnect  = 3 // could not connect to OBS
	ExitRejected = 4 // OBS rejected the request
)

// usageError marks invalid command lines.
type usageError struct{ error }

func usagef(format string, a ...any) error { return usageError{fmt.Errorf(format, a...)} }

// ExitCode maps an error to the process exit code.
func ExitCode(err error) int {
	var (
		ue usageError
		ve *valid.Error
		ce *usecase.ConnectError
		re *obsws.RequestError
		be *usecase.BatchFailure
	)
	switch {
	case err == nil:
		return ExitOK
	case errors.As(err, &ue), errors.As(err, &ve) && ve.What == "flag":
		return ExitUsage
	case errors.As(err, &ce):
		return ExitConnect
	case errors.As(err, &re), errors.As(err, &be):
		return ExitRejected
	default:
		return ExitError
	}
}

func errorKind(code int) string {
	switch code {
	case ExitUsage:
		return "usage"
	case ExitConnect:
		return "connect"
	case ExitRejected:
		return "rejected"
	}
	return "error"
}
