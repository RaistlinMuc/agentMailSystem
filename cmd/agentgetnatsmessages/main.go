package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/RaistlinMuc/agentMailSystem/internal/agentnats"
	"github.com/RaistlinMuc/agentMailSystem/internal/agentpending"
	"github.com/RaistlinMuc/agentMailSystem/internal/natsconfig"
	"github.com/RaistlinMuc/agentMailSystem/internal/natsutil"
	nats "github.com/nats-io/nats.go"
)

var version = "dev"

func main() {
	agentID := flag.String("agent", "", "Agent id (node.agent)")
	description := flag.String("description", "", "What this agent does (shown in presence list)")
	natsURL := flag.String("nats-url", "", "NATS URL override (optional)")
	natsCreds := flag.String("nats-creds", "", "NATS creds file path (optional)")
	stdoutMode := flag.Bool("stdout", false, "Write to stdout instead of injecting into terminal input")
	enterDelayMS := flag.Int("enter-delay-ms", 250, "Delay in ms before sending enter/return (TTY injection mode)")
	showVersion := flag.Bool("version", false, "Print version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return
	}

	if strings.TrimSpace(*agentID) == "" {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		fmt.Fprintln(os.Stderr, "missing --agent")
		os.Exit(2)
	}
	if err := agentnats.ValidateAgentID(*agentID); err != nil {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	writer, err := newPromptWriter(*stdoutMode)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer writer.Close()

	inject := &injector{
		writer:     writer,
		stdoutMode: *stdoutMode,
		enterDelay: time.Duration(max(0, *enterDelayMS)) * time.Millisecond,
		writeMu:    sync.Mutex{},
	}

	cwd, _ := os.Getwd()
	ms := newMailSystem(cwd, *agentID)
	if err := ms.EnsureLayout(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	sigs := make(chan os.Signal, 1)
	if os.Getenv("AGENTCLIRUNNER_NOTIFICATION") == "1" {
		signal.Ignore(os.Interrupt)
		signal.Notify(sigs, syscall.SIGTERM)
	} else {
		signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	}
	defer signal.Stop(sigs)

	resolved, err := natsconfig.Resolve(cwd, *natsURL, *natsCreds)
	if err != nil {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	nc, err := natsutil.Connect(resolved.URL, resolved.Creds, "agentGetNATSMessages:"+*agentID)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer nc.Close()

	presencePayload := func() ([]byte, error) {
		p := agentnats.Presence{
			Agent:       *agentID,
			Description: strings.TrimSpace(*description),
			At:          time.Now().UTC(),
		}
		return agentnats.EncodePresence(p)
	}

	publishPresence := func() {
		b, err := presencePayload()
		if err != nil {
			return
		}
		_ = nc.Publish(agentnats.PresenceSubject, b)
	}

	_, _ = nc.Subscribe(agentnats.PresenceReqSubject, func(m *nats.Msg) {
		if m.Reply == "" {
			return
		}
		b, err := presencePayload()
		if err != nil {
			return
		}
		_ = nc.Publish(m.Reply, b)
	})

	_, err = nc.Subscribe(agentnats.MessageSubject(*agentID), func(m *nats.Msg) {
		parsed, parseErr := agentnats.DecodeMessage(m.Data)
		if parseErr != nil {
			parsed = agentnats.Message{
				ID:   "unknown",
				From: "unknown",
				Text: string(m.Data),
				At:   time.Now().UTC(),
			}
		}

		if strings.TrimSpace(parsed.InReplyTo) != "" && strings.TrimSpace(parsed.From) != "" {
			_, _ = agentpending.ClearIfMatches(*agentID, parsed.From, parsed.InReplyTo)
		}

		mailPath, err := ms.WriteInboxMail(parsed)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return
		}
		prompt := ms.NotificationPrompt(parsed.From, mailPath)
		if err := inject.SendLine(prompt); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	publishPresence()
	_ = nc.FlushTimeout(2 * time.Second)

	presenceTicker := time.NewTicker(3 * time.Second)
	defer presenceTicker.Stop()

	mailTicker := time.NewTicker(30 * time.Second)
	defer mailTicker.Stop()

	// Initial sync (online agents + outbox processing).
	if online, err := ms.RefreshOnlineAgents(nc, 600); err == nil {
		_ = ms.SyncOutboxes(online)
		_ = ms.WriteAvailableAgentsInfos(online)
		_ = ms.ProcessOutbox(nc, online)
	}

	for {
		select {
		case <-presenceTicker.C:
			publishPresence()
		case <-mailTicker.C:
			online, err := ms.RefreshOnlineAgents(nc, 600)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				continue
			}
			_ = ms.SyncOutboxes(online)
			_ = ms.WriteAvailableAgentsInfos(online)
			_ = ms.ProcessOutbox(nc, online)
		case <-sigs:
			return
		}
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
