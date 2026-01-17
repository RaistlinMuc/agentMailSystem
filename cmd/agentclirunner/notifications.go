package main

import (
	"os/exec"
	"time"
)

func stopNotifications(cmds []*exec.Cmd, grace time.Duration) {
	for _, cmd := range cmds {
		stopOneNotification(cmd, grace)
	}
}

func stopOneNotification(cmd *exec.Cmd, grace time.Duration) {
	if cmd == nil || cmd.Process == nil || cmd.ProcessState != nil {
		return
	}

	waitCh := make(chan struct{}, 1)
	go func() {
		_ = cmd.Wait()
		waitCh <- struct{}{}
	}()

	terminateNotificationProcess(cmd)
	select {
	case <-waitCh:
		return
	case <-time.After(grace):
	}

	killNotificationProcess(cmd)
	<-waitCh
}

