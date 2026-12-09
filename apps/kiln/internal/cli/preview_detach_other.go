//go:build !unix && !windows

package cli

import "syscall"

// detachedProcAttr has nothing to detach on systems without sessions or consoles.
func detachedProcAttr() *syscall.SysProcAttr { return nil }
