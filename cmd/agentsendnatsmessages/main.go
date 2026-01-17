package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/RaistlinMuc/agentMailSystem/internal/agentnats"
	"github.com/RaistlinMuc/agentMailSystem/internal/agentpending"
	"github.com/RaistlinMuc/agentMailSystem/internal/agentreply"
	"github.com/RaistlinMuc/agentMailSystem/internal/natsconfig"
	"github.com/RaistlinMuc/agentMailSystem/internal/natsutil"
	nats "github.com/nats-io/nats.go"
)

var version = "dev"

func main() {
	toAgent := flag.String("toAgent", "", "Recipient agentId (node.agent)")
	fromAgent := flag.String("fromAgent", "", "Sender agentId (node.agent)")
	inReplyTo := flag.String("inReplyTo", "", "Reply to message id (optional)")
	msgType := flag.String("type", "", "Message type: request|reply|status|error (optional)")
	natsURL := flag.String("nats-url", "", "NATS URL override (optional)")
	natsCreds := flag.String("nats-creds", "", "NATS creds file path (optional)")
	presenceTimeoutMS := flag.Int("presence-timeout-ms", 500, "How long to wait for presence (online) check")
	pendingTTLMin := flag.Int("pending-ttl-min", 20, "How long a pending request blocks sending another request to the same agent")
	clearPending := flag.Bool("clear-pending", false, "Clear pending request state for this (fromAgent,toAgent) and exit")
	allowMultiReply := flag.Bool("allow-multi-reply", false, "Allow sending multiple replies for the same inReplyTo (not recommended)")
	waitReplyMS := flag.Int("wait-reply-ms", 0, "Wait for a reply to this request id (request only); prints reply to stdout")
	showVersion := flag.Bool("version", false, "Print version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		fmt.Fprintf(os.Stderr, "usage: %s --toAgent <agent> --fromAgent <agent> [--inReplyTo <id>] [--type request|reply|status|error] <message>\n", os.Args[0])
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return
	}

	if strings.TrimSpace(*toAgent) == "" || strings.TrimSpace(*fromAgent) == "" {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		fmt.Fprintln(os.Stderr, "missing --toAgent or --fromAgent")
		os.Exit(2)
	}
	if err := agentnats.ValidateAgentID(*toAgent); err != nil {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := agentnats.ValidateAgentID(*fromAgent); err != nil {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	if *clearPending {
		if err := agentpending.Clear(*fromAgent, *toAgent); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	text := strings.Join(flag.Args(), " ")
	if strings.TrimSpace(text) == "" {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		text = strings.TrimSpace(string(b))
	}
	if strings.TrimSpace(text) == "" {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		fmt.Fprintln(os.Stderr, "message is empty")
		os.Exit(2)
	}

	now := time.Now().UTC()
	replyTo := strings.TrimSpace(*inReplyTo)
	typ := strings.TrimSpace(*msgType)
	if typ == "" {
		if replyTo != "" {
			typ = "reply"
		} else {
			typ = "request"
		}
	}
	typ = strings.ToLower(typ)

	if typ != "request" && typ != "reply" && typ != "status" && typ != "error" {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		fmt.Fprintf(os.Stderr, "invalid --type %q (expected request|reply|status|error)\n", typ)
		os.Exit(2)
	}
	if typ == "request" && replyTo != "" {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		fmt.Fprintln(os.Stderr, "--type request must not use --inReplyTo")
		os.Exit(2)
	}
	if (typ == "reply" || typ == "status" || typ == "error") && replyTo == "" {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		fmt.Fprintln(os.Stderr, "--inReplyTo is required for --type reply|status|error")
		os.Exit(2)
	}

	isRequest := typ == "request"
	isReply := typ == "reply"
	if *waitReplyMS > 0 && !isRequest {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		fmt.Fprintln(os.Stderr, "--wait-reply-ms is only valid for --type request")
		os.Exit(2)
	}
	if isRequest {
		if existing, ok, err := agentpending.Load(*fromAgent, *toAgent); err == nil && ok && now.Before(existing.ExpiresAt) {
			fmt.Fprintf(os.Stderr, "already waiting for a reply from %s (pending id=%s). Only send one request at a time to an agent.\n", *toAgent, strings.TrimSpace(existing.ID))
			os.Exit(1)
		}
	}
	if replyTo != "" && !*allowMultiReply {
		if _, ok, err := agentreply.Load(*fromAgent, *toAgent, replyTo); err == nil && ok {
			if isReply {
				fmt.Fprintf(os.Stderr, "already replied to inReplyTo=%s. Only send one final reply per message id.\n", replyTo)
			} else {
				fmt.Fprintf(os.Stderr, "already replied to inReplyTo=%s. Do not send status/error messages after the final reply.\n", replyTo)
			}
			os.Exit(1)
		}
	}

	cwd, _ := os.Getwd()
	resolved, err := natsconfig.Resolve(cwd, *natsURL, *natsCreds)
	if err != nil {
		fmt.Fprintf(os.Stderr, "version: %s\n", version)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	nc, err := natsutil.Connect(resolved.URL, resolved.Creds, "agentSendNATSMessages:"+*fromAgent)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer nc.Close()

	var waitSub *nats.Subscription
	if *waitReplyMS > 0 {
		sub, err := nc.SubscribeSync(agentnats.MessageSubject(*fromAgent))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		waitSub = sub
		defer waitSub.Unsubscribe()
	}

	online, err := isAgentOnline(nc, *toAgent, time.Duration(max(1, *presenceTimeoutMS))*time.Millisecond)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if !online {
		fmt.Fprintf(os.Stderr, "agent offline: %s\n", *toAgent)
		os.Exit(1)
	}

	var pending agentpending.Pending
	if isRequest {
		id := newMessageID(now)
		ttl := time.Duration(max(1, *pendingTTLMin)) * time.Minute
		p, perr := agentpending.Acquire(*fromAgent, *toAgent, id, ttl, now)
		if perr != nil {
			var ape agentpending.AlreadyPendingError
			if errors.As(perr, &ape) {
				fmt.Fprintf(os.Stderr, "already waiting for a reply from %s (pending id=%s). Only send one request at a time to an agent.\n", *toAgent, strings.TrimSpace(ape.Pending.ID))
				os.Exit(1)
			}
			fmt.Fprintln(os.Stderr, perr)
			os.Exit(1)
		}
		pending = p
	}

	msg := agentnats.Message{
		ID:        newMessageID(now),
		InReplyTo: replyTo,
		Type:      typ,
		To:        *toAgent,
		From:      *fromAgent,
		Text:      text,
		At:        now,
	}
	if isRequest {
		msg.ID = pending.ID
	}
	payload, err := agentnats.EncodeMessage(msg)
	if err != nil {
		if isRequest {
			_ = agentpending.Clear(*fromAgent, *toAgent)
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if err := nc.Publish(agentnats.MessageSubject(*toAgent), payload); err != nil {
		if isRequest {
			_ = agentpending.Clear(*fromAgent, *toAgent)
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := nc.FlushTimeout(2 * time.Second); err != nil {
		if isRequest {
			_ = agentpending.Clear(*fromAgent, *toAgent)
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if isReply && !*allowMultiReply {
		if err := agentreply.Mark(*fromAgent, *toAgent, replyTo, now); err != nil {
			// Don't fail the send after it already succeeded; just surface as warning.
			fmt.Fprintln(os.Stderr, "warning:", err)
		}
	}

	if *waitReplyMS > 0 {
		deadline := time.Now().Add(time.Duration(*waitReplyMS) * time.Millisecond)
		for time.Now().Before(deadline) {
			m, err := waitSub.NextMsg(deadline.Sub(time.Now()))
			if err != nil {
				break
			}
			parsed, parseErr := agentnats.DecodeMessage(m.Data)
			if parseErr != nil {
				continue
			}
			if strings.TrimSpace(parsed.InReplyTo) != pending.ID {
				continue
			}
			if strings.TrimSpace(parsed.From) != strings.TrimSpace(*toAgent) {
				continue
			}

			_, _ = agentpending.ClearIfMatches(*fromAgent, *toAgent, pending.ID)

			out := strings.TrimSpace(parsed.Text)
			if out == "" {
				out = "(empty)"
			}
			fmt.Println(out)
			if strings.EqualFold(strings.TrimSpace(parsed.Type), "error") {
				os.Exit(1)
			}
			return
		}
		fmt.Fprintf(os.Stderr, "timeout waiting for reply to id=%s from %s\n", pending.ID, *toAgent)
		os.Exit(1)
	}
}

func isAgentOnline(nc *nats.Conn, agentID string, timeout time.Duration) (bool, error) {
	if timeout <= 0 {
		timeout = 500 * time.Millisecond
	}
	inbox := nats.NewInbox()
	sub, err := nc.SubscribeSync(inbox)
	if err != nil {
		return false, err
	}
	defer sub.Unsubscribe()

	if err := nc.PublishRequest(agentnats.PresenceReqSubject, inbox, []byte("ping")); err != nil {
		return false, err
	}
	_ = nc.FlushTimeout(2 * time.Second)

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		msg, err := sub.NextMsg(deadline.Sub(time.Now()))
		if err != nil {
			break
		}
		var p agentnats.Presence
		if json.Unmarshal(msg.Data, &p) != nil {
			continue
		}
		if strings.TrimSpace(p.Agent) == strings.TrimSpace(agentID) {
			return true, nil
		}
	}
	return false, nil
}

func newMessageID(now time.Time) string {
	const layout = "20060102150405.000"
	t := now.UTC().Format(layout)
	// 4 hex chars of randomness is enough to avoid collisions in practice.
	r := time.Now().UnixNano()
	return fmt.Sprintf("%s-%04x", strings.ReplaceAll(t, ".", ""), uint16(r))
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
