package main

import "os"

type stdoutPromptWriter struct{}

func newStdoutPromptWriter() promptWriter {
	return stdoutPromptWriter{}
}

func (stdoutPromptWriter) Write(text string) error {
	_, err := os.Stdout.WriteString(text)
	return err
}

func (stdoutPromptWriter) Close() error {
	return nil
}

