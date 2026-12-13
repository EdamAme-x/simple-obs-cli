//go:build !windows

package spawn

import "syscall"

func detach() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }
