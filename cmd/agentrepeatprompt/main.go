package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

var version = "dev"

func main() {
	repeatSeconds := flag.Int("repeat", 60, "Repeat interval in seconds between prompts")
	flag.IntVar(repeatSeconds, "delay", 60, "DEPRECATED: use --repeat")
	immediate := flag.Bool("immediate", false, "Send once immediately (then every repeat)")
	newline := flag.Bool("newline", true, "Append enter/return after the prompt")
	stdoutMode := flag.Bool("stdout", false, "Write to stdout instead of injecting into the terminal input")
	enterDelayMS := flag.Int("enter-delay-ms", 250, "Delay in milliseconds before sending enter/return (TTY injection mode; helps with paste-burst Enter suppression)")
	showVersion := flag.Bool("version", false, "Print version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		fmt.Fprintf(os.Stderr, "usage: %s [--repeat seconds] [--immediate] [--stdout] <prompt>\n", filepath.Base(os.Args[0]))
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return
	}

	prompt := strings.Join(flag.Args(), " ")
	if strings.TrimSpace(prompt) == "" {
		flag.Usage()
		os.Exit(2)
	}

	if *repeatSeconds <= 0 {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		fmt.Fprintln(os.Stderr, "--repeat must be > 0")
		os.Exit(2)
	}

	writer, err := newPromptWriter(*stdoutMode)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer writer.Close()

	signals := make(chan os.Signal, 1)
	if os.Getenv("AGENTCLIRUNNER_NOTIFICATION") == "1" {
		signal.Ignore(os.Interrupt)
	}
	signal.Notify(signals, syscall.SIGTERM)
	defer signal.Stop(signals)

	sendOnce := func() error {
		text := strings.TrimRight(prompt, "\r\n")
		if !*newline {
			return writer.Write(text)
		}

		if *stdoutMode {
			return writer.Write(text + "\n")
		}

		if err := writer.Write(text); err != nil {
			return err
		}
		if *enterDelayMS > 0 {
			time.Sleep(time.Duration(*enterDelayMS) * time.Millisecond)
		}
		return writer.Write("\r")
	}

	if *immediate {
		if err := sendOnce(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}

	ticker := time.NewTicker(time.Duration(*repeatSeconds) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if err := sendOnce(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		case <-signals:
			return
		}
	}
}
