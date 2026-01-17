package main

type promptWriter interface {
	Write(text string) error
	Close() error
}

func newPromptWriter(stdoutMode bool) (promptWriter, error) {
	if stdoutMode {
		return newStdoutPromptWriter(), nil
	}
	return newTTYPromptWriter()
}

