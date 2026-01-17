package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/RaistlinMuc/agentMailSystem/internal/agentnats"
	"github.com/RaistlinMuc/agentMailSystem/internal/natsconfig"
	"github.com/RaistlinMuc/agentMailSystem/internal/natsutil"
	nats "github.com/nats-io/nats.go"
)

var version = "dev"

func main() {
	timeoutMS := flag.Int("timeout-ms", 800, "How long to wait for presence replies")
	natsURL := flag.String("nats-url", "", "NATS URL override (optional)")
	natsCreds := flag.String("nats-creds", "", "NATS creds file path (optional)")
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

	if *timeoutMS < 1 {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		fmt.Fprintln(os.Stderr, "--timeout-ms must be >= 1")
		os.Exit(2)
	}

	cwd, _ := os.Getwd()
	resolved, err := natsconfig.Resolve(cwd, *natsURL, *natsCreds)
	if err != nil {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	nc, err := natsutil.Connect(resolved.URL, resolved.Creds, "agentGetNATSAgents")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer nc.Close()

	inbox := nats.NewInbox()
	seen := map[string]agentnats.Presence{}

	sub, err := nc.SubscribeSync(inbox)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer sub.Unsubscribe()

	if err := nc.PublishRequest(agentnats.PresenceReqSubject, inbox, []byte("ping")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_ = nc.FlushTimeout(2 * time.Second)

	deadline := time.Now().Add(time.Duration(*timeoutMS) * time.Millisecond)
	for time.Now().Before(deadline) {
		msg, err := sub.NextMsg(deadline.Sub(time.Now()))
		if err != nil {
			break
		}
		var p agentnats.Presence
		if json.Unmarshal(msg.Data, &p) != nil {
			continue
		}
		p.Agent = strings.TrimSpace(p.Agent)
		if p.Agent == "" {
			continue
		}
		seen[p.Agent] = p
	}

	agents := make([]string, 0, len(seen))
	for id := range seen {
		agents = append(agents, id)
	}
	sort.Strings(agents)

	for _, id := range agents {
		p := seen[id]
		desc := strings.TrimSpace(p.Description)
		if desc == "" {
			fmt.Println(id)
			continue
		}
		fmt.Printf("%s\t%s\n", id, desc)
	}
}
