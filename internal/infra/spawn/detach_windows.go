//go:build windows

package spawn

import (
	"syscall"

	"golang.org/x/sys/windows"
)

func detach() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS,
		HideWindow:    true,
	}
}
