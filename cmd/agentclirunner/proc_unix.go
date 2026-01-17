//go:build darwin || linux

package main

import (
	"os/exec"
	"syscall"
)

func configureNotificationProcess(cmd *exec.Cmd) {
	_ = cmd
}

func terminateNotificationProcess(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
}

func killNotificationProcess(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
}
