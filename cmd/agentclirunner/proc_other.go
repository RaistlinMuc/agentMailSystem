//go:build !(darwin || linux)

package main

import "os/exec"

func configureNotificationProcess(_ *exec.Cmd) {}

func terminateNotificationProcess(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
}

func killNotificationProcess(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
}

