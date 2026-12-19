//go:build windows

package clicore

import "syscall"

// detachedProcess is DETACHED_PROCESS: the child gets no console, so closing kiln's terminal does not end the window.
const detachedProcess = 0x00000008

// detachedProcAttr starts kiln-preview without kiln's console and outside its process group, so Ctrl+C in the terminal does not reach the window.
func detachedProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | detachedProcess}
}
