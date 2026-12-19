package authorcore

import (
	"fmt"
)

// UsageError indicates invalid caller options or mismatched file arguments
// (which the CLI reports with ExitUsage).
type UsageError struct{ Msg string }

func (e *UsageError) Error() string { return e.Msg }

func UsageErrf(format string, args ...any) error {
	return &UsageError{Msg: fmt.Sprintf(format, args...)}
}
