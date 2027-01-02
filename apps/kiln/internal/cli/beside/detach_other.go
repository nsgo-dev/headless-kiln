//go:build !unix && !windows

package beside

import "syscall"

// Detached has nothing to detach on systems without sessions or consoles.
func Detached() *syscall.SysProcAttr { return nil }
