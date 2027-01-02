//go:build unix

package beside

import (
	"syscall"
)

// Detached starts a process, such as kiln-preview, in its own session, so closing kiln's terminal does not end it.
func Detached() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
