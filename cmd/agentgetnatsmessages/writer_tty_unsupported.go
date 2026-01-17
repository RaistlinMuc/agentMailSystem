//go:build !(darwin || linux)

package main

import "fmt"

func newTTYPromptWriter() (promptWriter, error) {
	return nil, fmt.Errorf("tty injection not supported on this OS; use --stdout")
}

