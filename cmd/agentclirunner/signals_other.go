//go:build !(darwin || linux)

package main

import "os/exec"

func runMainWithSignals(mainCmd *exec.Cmd, _ []*exec.Cmd) (exitCode int, err error) {
	if err := mainCmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode(), nil
		}
		return 1, err
	}
	return 0, nil
}

