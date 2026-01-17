package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"time"
)

var version = "dev"

func main() {
	exitCode, err := run(os.Args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(exitCode)
}

type notificationSpec struct {
	argv []string
}

func run(argv []string) (exitCode int, err error) {
	command, shell, notifications, exitCode, err := parseArgs(argv)
	if err != nil || command == "" {
		return exitCode, err
	}

	notificationProcs := make([]*exec.Cmd, 0, len(notifications))
	if len(notifications) > 0 {
		signal.Ignore(os.Interrupt)
	}
	for _, spec := range notifications {
		cmd := exec.Command(spec.argv[0], spec.argv[1:]...)
		cmd.Env = append(os.Environ(), "AGENTCLIRUNNER_NOTIFICATION=1")
		cmd.Stdout = os.Stderr
		cmd.Stderr = os.Stderr
		configureNotificationProcess(cmd)
		if startErr := cmd.Start(); startErr != nil {
			stopNotifications(notificationProcs, 500*time.Millisecond)
			return 1, fmt.Errorf("start notification %q: %w", strings.Join(spec.argv, " "), startErr)
		}
		notificationProcs = append(notificationProcs, cmd)
	}

	mainCmd := exec.Command(shell, "-c", command)
	mainCmd.Stdin = os.Stdin
	mainCmd.Stdout = os.Stdout
	mainCmd.Stderr = os.Stderr

	exitCode, err = runMainWithSignals(mainCmd, notificationProcs)
	stopNotifications(notificationProcs, 500*time.Millisecond)
	return exitCode, err
}
