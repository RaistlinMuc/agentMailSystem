//go:build darwin || linux

package main

import (
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

func runMainWithSignals(mainCmd *exec.Cmd, notificationProcs []*exec.Cmd) (exitCode int, err error) {
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)

	if err := mainCmd.Start(); err != nil {
		return 1, err
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- mainCmd.Wait()
	}()

	for {
		select {
		case waitErr := <-waitCh:
			return exitCodeFromWaitErr(waitErr), nil
		case sig := <-signals:
			if sig == os.Interrupt {
				continue
			}
			if mainCmd.Process != nil {
				_ = mainCmd.Process.Signal(sig)
			}
			stopNotifications(notificationProcs, 500*time.Millisecond)
			select {
			case <-time.After(50 * time.Millisecond):
			case waitErr := <-waitCh:
				return exitCodeFromWaitErr(waitErr), nil
			}
		}
	}
}
