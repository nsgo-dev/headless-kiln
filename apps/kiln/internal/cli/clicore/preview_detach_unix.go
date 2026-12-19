//go:build unix

package clicore

import (
	"syscall"
)

// detachedProcAttr starts kiln-preview in its own session, so closing kiln's terminal does not end the window.
func detachedProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
