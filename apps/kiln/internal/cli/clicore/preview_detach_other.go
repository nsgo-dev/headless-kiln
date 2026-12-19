//go:build !unix && !windows

package clicore

import "syscall"

// detachedProcAttr has nothing to detach on systems without sessions or consoles.
func detachedProcAttr() *syscall.SysProcAttr { return nil }
