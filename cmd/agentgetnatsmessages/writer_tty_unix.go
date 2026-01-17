//go:build darwin || linux

package main

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

type ttyPromptWriter struct {
	tty *os.File
	fd  int
}

func newTTYPromptWriter() (promptWriter, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open /dev/tty: %w (try --stdout)", err)
	}
	return &ttyPromptWriter{tty: tty, fd: int(tty.Fd())}, nil
}

func (w *ttyPromptWriter) Write(text string) error {
	b := []byte(text)
	for i := range b {
		ch := b[i]
		_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(w.fd), uintptr(unix.TIOCSTI), uintptr(unsafe.Pointer(&ch)))
		if errno != 0 {
			return fmt.Errorf("tty inject: %w (try --stdout)", errno)
		}
	}
	return nil
}

func (w *ttyPromptWriter) Close() error {
	return w.tty.Close()
}

