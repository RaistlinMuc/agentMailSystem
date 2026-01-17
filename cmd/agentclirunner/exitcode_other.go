//go:build !(darwin || linux)

package main

import "os/exec"

func exitCodeFromWaitErr(waitErr error) int {
	if waitErr == nil {
		return 0
	}
	if exitErr, ok := waitErr.(*exec.ExitError); ok {
		code := exitErr.ExitCode()
		if code >= 0 {
			return code
		}
	}
	return 1
}

