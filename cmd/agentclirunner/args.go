package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func parseArgs(argv []string) (command string, shell string, notifications []notificationSpec, exitCode int, err error) {
	if len(argv) < 2 {
		printUsage(os.Stderr, argv)
		return "", "", nil, 2, fmt.Errorf("missing command")
	}

	args := argv[1:]
	if args[0] == "-h" || args[0] == "--help" {
		printUsage(os.Stdout, argv)
		return "", "", nil, 0, nil
	}

	mainEnd := len(args)
	for i := range args {
		if isWrapperToken(args[i]) {
			mainEnd = i
			break
		}
	}

	mainTokens := args[:mainEnd]
	if len(mainTokens) == 0 {
		printUsage(os.Stderr, argv)
		return "", "", nil, 2, fmt.Errorf("missing command")
	}
	if len(mainTokens) == 1 {
		command = mainTokens[0]
	} else {
		command = shellQuoteCommand(mainTokens)
	}

	shell = os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}

	rest := args[mainEnd:]
	for i := 0; i < len(rest); {
		switch rest[i] {
		case "-h", "--help":
			printUsage(os.Stdout, argv)
			return "", "", nil, 0, nil
		case "--shell":
			if i+1 >= len(rest) {
				printUsage(os.Stderr, argv)
				return "", "", nil, 2, fmt.Errorf("missing value for --shell")
			}
			shell = rest[i+1]
			i += 2
		case "--add-Notification", "--add-notification":
			if i+1 >= len(rest) {
				printUsage(os.Stderr, argv)
				return "", "", nil, 2, fmt.Errorf("missing notification command after %s", rest[i])
			}
			start := i + 1
			j := start
			for j < len(rest) && rest[j] != "--add-Notification" && rest[j] != "--add-notification" {
				j++
			}
			spec := notificationSpec{argv: rest[start:j]}
			if len(spec.argv) == 0 {
				printUsage(os.Stderr, argv)
				return "", "", nil, 2, fmt.Errorf("missing notification command after %s", rest[i])
			}
			notifications = append(notifications, spec)
			i = j
		default:
			printUsage(os.Stderr, argv)
			return "", "", nil, 2, fmt.Errorf("unknown argument: %s", rest[i])
		}
	}

	return command, shell, notifications, 0, nil
}

func isWrapperToken(arg string) bool {
	switch arg {
	case "-h", "--help", "--shell", "--add-Notification", "--add-notification":
		return true
	default:
		return false
	}
}

func shellQuoteCommand(args []string) string {
	quoted := make([]string, 0, len(args))
	for _, a := range args {
		quoted = append(quoted, shellQuoteArg(a))
	}
	return strings.Join(quoted, " ")
}

func shellQuoteArg(s string) string {
	if s == "" {
		return "''"
	}
	// Safe POSIX-ish single-quote escaping: 'foo'"'"'bar'
	return "'" + strings.ReplaceAll(s, "'", `'\'"\'"\''`) + "'"
}

func printUsage(w io.Writer, argv []string) {
	prog := "agentClirunner"
	if len(argv) > 0 && argv[0] != "" {
		prog = filepath.Base(argv[0])
	}

	fmt.Fprintf(w, "version: %s\n", version)
	fmt.Fprintf(w, "usage: %s <command...> [--shell /path/to/shell] [--add-Notification <bin> [args...]]...\n", prog)
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "examples:")
	fmt.Fprintf(w, "  %s \"codex resume\" --add-Notification ./build/agentRepeatPrompt --repeat 60 \"Tell me a joke\"\n", prog)
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "notes:")
	fmt.Fprintln(w, "  - <command...> is everything up to the first wrapper flag")
	fmt.Fprintln(w, "  - each --add-Notification consumes args until the next --add-Notification (or end)")
}
