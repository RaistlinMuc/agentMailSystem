package main

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

type injector struct {
	writer     promptWriter
	stdoutMode bool
	enterDelay time.Duration
	writeMu    sync.Mutex
}

func (i *injector) SendLine(text string) error {
	text = strings.TrimRight(text, "\r\n")
	if text == "" {
		return nil
	}

	i.writeMu.Lock()
	defer i.writeMu.Unlock()

	if i.stdoutMode {
		return i.writer.Write(text + "\n")
	}

	if err := i.writer.Write(text); err != nil {
		return err
	}
	if i.enterDelay > 0 {
		time.Sleep(i.enterDelay)
	}
	if err := i.writer.Write("\r"); err != nil {
		return fmt.Errorf("send enter: %w", err)
	}
	return nil
}

