//go:build windows

package beside

import "syscall"

// detachedProcess is DETACHED_PROCESS: the child gets no console, so closing kiln's terminal does not end it.
const detachedProcess = 0x00000008

// Detached starts a process, such as kiln-preview, without kiln's console and outside its process group, so Ctrl+C in the terminal does not reach it.
func Detached() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | detachedProcess}
}
