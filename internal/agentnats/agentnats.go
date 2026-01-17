package agentnats

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// This project intentionally does not ship with any default NATS credentials.
// Provide the NATS server URL via (in priority order):
//  1) CLI flag: --nats-url
//  2) Env var:  AGENTMAILSYSTEM_NATS_URL
//  3) Config:   ./agentMailSystem/config.yaml or ~/.agentMailSystem/config.yaml
const DefaultNATSURL = ""

const (
	PresenceSubject    = "agent.presence"
	PresenceReqSubject = "agent.presencereq"
	MessagePrefix      = "agent.msg."
)

type Presence struct {
	Agent       string    `json:"agent"`
	Description string    `json:"description,omitempty"`
	At          time.Time `json:"at"`
}

type Message struct {
	ID        string    `json:"id"`
	InReplyTo string    `json:"inReplyTo,omitempty"`
	Type      string    `json:"type,omitempty"` // request|reply|status|error
	To        string    `json:"to"`
	From      string    `json:"from"`
	Text      string    `json:"text"`
	At        time.Time `json:"at"`
}

func MessageSubject(agent string) string {
	return MessagePrefix + agent
}

func ValidateAgentID(agent string) error {
	agent = strings.TrimSpace(agent)
	if agent == "" {
		return fmt.Errorf("agent is empty")
	}
	if strings.ContainsAny(agent, " \t\r\n") {
		return fmt.Errorf("agent contains whitespace: %q", agent)
	}
	if strings.ContainsAny(agent, "*>") {
		return fmt.Errorf("agent contains wildcard chars: %q", agent)
	}
	if strings.HasPrefix(agent, ".") || strings.HasSuffix(agent, ".") || strings.Contains(agent, "..") {
		return fmt.Errorf("agent contains invalid dots: %q", agent)
	}
	return nil
}

func FormatIncomingMessage(from, text string) string {
	from = strings.TrimSpace(from)
	if from == "" {
		from = "unknown"
	}
	text = strings.TrimSpace(text)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ReplaceAll(text, "\n", " ")
	for strings.Contains(text, "  ") {
		text = strings.ReplaceAll(text, "  ", " ")
	}
	if text == "" {
		text = "(empty)"
	}
	return fmt.Sprintf("You received a message from %s: %s", from, text)
}

func FormatIncomingForAgent(agentID string, msg Message) string {
	agentID = strings.TrimSpace(agentID)
	from := strings.TrimSpace(msg.From)
	if from == "" {
		from = "unknown"
	}
	id := strings.TrimSpace(msg.ID)
	if id == "" {
		id = "unknown"
	}

	text := strings.TrimSpace(msg.Text)
	if text == "" {
		text = string(msg.Text)
	}
	text = strings.TrimSpace(text)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ReplaceAll(text, "\n", " ")
	for strings.Contains(text, "  ") {
		text = strings.ReplaceAll(text, "  ", " ")
	}
	if text == "" {
		text = "(empty)"
	}

	if strings.TrimSpace(msg.InReplyTo) != "" || strings.EqualFold(strings.TrimSpace(msg.Type), "reply") {
		replyTo := strings.TrimSpace(msg.InReplyTo)
		if replyTo == "" {
			replyTo = "unknown"
		}
		return fmt.Sprintf("You received a reply to ID:%s from %s: %s", replyTo, from, text)
	}
	if strings.EqualFold(strings.TrimSpace(msg.Type), "status") {
		return fmt.Sprintf("Status update for ID:%s from %s: %s", id, from, text)
	}
	if strings.EqualFold(strings.TrimSpace(msg.Type), "error") {
		return fmt.Sprintf("Error for ID:%s from %s: %s", id, from, text)
	}

	return fmt.Sprintf(
		"You received a new message ID:%s from %s: %s. When ready, reply by running: agentSendNATSMessages --toAgent %q --fromAgent %q --inReplyTo %q \"<your final answer>\"",
		id,
		from,
		text,
		from,
		agentID,
		id,
	)
}

func DecodeMessage(data []byte) (Message, error) {
	var msg Message
	if err := json.Unmarshal(data, &msg); err != nil {
		return Message{}, err
	}
	return msg, nil
}

func EncodeMessage(msg Message) ([]byte, error) {
	return json.Marshal(msg)
}

func EncodePresence(p Presence) ([]byte, error) {
	return json.Marshal(p)
}
