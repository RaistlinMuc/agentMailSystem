package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/RaistlinMuc/agentMailSystem/internal/agentnats"
	nats "github.com/nats-io/nats.go"
)

type agentInfo struct {
	ID          string
	Description string
}

type mailSystem struct {
	rootDir            string
	selfAgent          string
	mailRoot           string
	inboxDir           string
	inboxArchiveDir    string
	outboxDir          string
	outboxAgentsInfoMD string
	offlineArchiveDir  string
}

func newMailSystem(cwd string, selfAgent string) *mailSystem {
	mailRoot := filepath.Join(cwd, "agentMailSystem")
	return &mailSystem{
		rootDir:            cwd,
		selfAgent:          strings.TrimSpace(selfAgent),
		mailRoot:           mailRoot,
		inboxDir:           filepath.Join(mailRoot, "inBox"),
		inboxArchiveDir:    filepath.Join(mailRoot, "inBox", "archive"),
		outboxDir:          filepath.Join(mailRoot, "outBox"),
		outboxAgentsInfoMD: filepath.Join(mailRoot, "outBox", "availableAgentsInfos.md"),
		offlineArchiveDir:  filepath.Join(mailRoot, "archive"),
	}
}

func (ms *mailSystem) EnsureLayout() error {
	dirs := []string{
		ms.mailRoot,
		ms.inboxDir,
		ms.inboxArchiveDir,
		ms.outboxDir,
		ms.offlineArchiveDir,
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	if _, err := os.Stat(ms.outboxAgentsInfoMD); err != nil {
		if os.IsNotExist(err) {
			_ = os.WriteFile(ms.outboxAgentsInfoMD, []byte("# Available Agents\n\n"), 0o644)
		}
	}
	return nil
}

func (ms *mailSystem) NotificationPrompt(fromAgent, mailPath string) string {
	fromAgent = strings.TrimSpace(fromAgent)
	if fromAgent == "" {
		fromAgent = "unknown"
	}
	base := filepath.Base(mailPath)
	return fmt.Sprintf("You have mail from %s. Open ./agentMailSystem/inBox/%s, read it, handle it, then move it to ./agentMailSystem/inBox/archive/. Do NOT start any listener; messages arrive automatically.", fromAgent, base)
}

func (ms *mailSystem) WriteInboxMail(msg agentnats.Message) (string, error) {
	if err := ms.EnsureLayout(); err != nil {
		return "", err
	}

	now := time.Now()
	ts := now.Format("20060102-150405")
	id := strings.TrimSpace(msg.ID)
	if id == "" || id == "unknown" {
		id = fmt.Sprintf("%d", now.UnixNano())
	}
	filename := fmt.Sprintf("%s-%s.md", ts, id)
	path := filepath.Join(ms.inboxDir, filename)

	var buf bytes.Buffer
	buf.WriteString("# Agent Mail\n\n")
	buf.WriteString(fmt.Sprintf("From: %s\n", strings.TrimSpace(msg.From)))
	buf.WriteString(fmt.Sprintf("To: %s\n", ms.selfAgent))
	buf.WriteString(fmt.Sprintf("ReceivedAt: %s\n", now.Format(time.RFC3339)))
	buf.WriteString(fmt.Sprintf("MessageID: %s\n", id))
	if strings.TrimSpace(msg.InReplyTo) != "" {
		buf.WriteString(fmt.Sprintf("InReplyTo: %s\n", strings.TrimSpace(msg.InReplyTo)))
	}
	if strings.TrimSpace(msg.Type) != "" {
		buf.WriteString(fmt.Sprintf("Type: %s\n", strings.TrimSpace(msg.Type)))
	}
	buf.WriteString("\n---\n\n")
	buf.WriteString(msg.Text)
	buf.WriteString("\n")

	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func (ms *mailSystem) RefreshOnlineAgents(nc *nats.Conn, timeoutMS int) (map[string]agentInfo, error) {
	if timeoutMS < 1 {
		timeoutMS = 600
	}

	inbox := nats.NewInbox()
	sub, err := nc.SubscribeSync(inbox)
	if err != nil {
		return nil, err
	}
	defer sub.Unsubscribe()

	if err := nc.PublishRequest(agentnats.PresenceReqSubject, inbox, []byte("ping")); err != nil {
		return nil, err
	}
	_ = nc.FlushTimeout(2 * time.Second)

	seen := map[string]agentInfo{}
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	for time.Now().Before(deadline) {
		msg, err := sub.NextMsg(deadline.Sub(time.Now()))
		if err != nil {
			break
		}
		var p agentnats.Presence
		if json.Unmarshal(msg.Data, &p) != nil {
			continue
		}
		id := strings.TrimSpace(p.Agent)
		if id == "" {
			continue
		}
		if id == ms.selfAgent {
			continue
		}
		if agentnats.ValidateAgentID(id) != nil {
			continue
		}
		seen[id] = agentInfo{ID: id, Description: strings.TrimSpace(p.Description)}
	}
	return seen, nil
}

func (ms *mailSystem) ensureOutboxAgentDir(agentID string) error {
	if strings.TrimSpace(agentID) == "" || agentID == ms.selfAgent {
		return nil
	}
	if err := agentnats.ValidateAgentID(agentID); err != nil {
		return nil
	}
	dir := filepath.Join(ms.outboxDir, agentID)
	arch := filepath.Join(dir, "archive")
	return os.MkdirAll(arch, 0o755)
}

func (ms *mailSystem) SyncOutboxes(online map[string]agentInfo) error {
	if err := ms.EnsureLayout(); err != nil {
		return err
	}

	// Move online agents back from archive.
	for id := range online {
		src := filepath.Join(ms.offlineArchiveDir, id)
		dst := filepath.Join(ms.outboxDir, id)
		if _, err := os.Stat(src); err == nil {
			_ = os.RemoveAll(dst)
			_ = os.Rename(src, dst)
		}
		_ = ms.ensureOutboxAgentDir(id)
	}

	entries, err := os.ReadDir(ms.outboxDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		id := e.Name()
		if id == ms.selfAgent {
			_ = os.RemoveAll(filepath.Join(ms.outboxDir, id))
			continue
		}
		if err := agentnats.ValidateAgentID(id); err != nil {
			continue
		}
		if _, ok := online[id]; ok {
			_ = ms.ensureOutboxAgentDir(id)
			continue
		}
		src := filepath.Join(ms.outboxDir, id)
		dst := filepath.Join(ms.offlineArchiveDir, id)
		_ = os.RemoveAll(dst)
		_ = os.Rename(src, dst)
	}
	return nil
}

func (ms *mailSystem) WriteAvailableAgentsInfos(online map[string]agentInfo) error {
	var buf bytes.Buffer
	buf.WriteString("# Available Agents\n\n")
	buf.WriteString("UpdatedAt: " + time.Now().Format(time.RFC3339) + "\n\n")

	ids := make([]string, 0, len(online))
	for id := range online {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		info := online[id]
		desc := strings.TrimSpace(info.Description)
		if desc == "" {
			buf.WriteString("- " + id + "\n")
			continue
		}
		buf.WriteString("- " + id + " - " + desc + "\n")
	}

	newContent := buf.Bytes()
	oldContent, _ := os.ReadFile(ms.outboxAgentsInfoMD)
	if bytes.Equal(bytes.TrimSpace(oldContent), bytes.TrimSpace(newContent)) {
		return nil
	}
	return os.WriteFile(ms.outboxAgentsInfoMD, newContent, 0o644)
}

func (ms *mailSystem) ProcessOutbox(nc *nats.Conn, online map[string]agentInfo) error {
	for id := range online {
		_ = ms.processOneAgentOutbox(nc, id)
	}
	return nil
}

func (ms *mailSystem) processOneAgentOutbox(nc *nats.Conn, toAgent string) error {
	if toAgent == "" || toAgent == ms.selfAgent {
		return nil
	}
	if err := agentnats.ValidateAgentID(toAgent); err != nil {
		return nil
	}
	dir := filepath.Join(ms.outboxDir, toAgent)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	files := make([]string, 0, 8)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.EqualFold(name, "availableAgentsInfos.md") {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(name), ".md") {
			continue
		}
		files = append(files, name)
	}
	if len(files) == 0 {
		return nil
	}
	sort.Strings(files)

	// Send at most one mail per agent per cycle.
	name := files[0]
	src := filepath.Join(dir, name)
	bodyBytes, err := os.ReadFile(src)
	if err != nil {
		return nil
	}
	body := strings.TrimSpace(string(bodyBytes))
	if body == "" {
		return ms.archiveOutboxFile(toAgent, src, name, time.Now(), "empty")
	}

	now := time.Now().UTC()
	id := parseMailIDFromFilename(name)
	if id == "" {
		id = fmt.Sprintf("%d", now.UnixNano())
	}
	inReplyTo := extractHeaderValue(body, "InReplyTo")
	msgType := "request"
	if strings.TrimSpace(inReplyTo) != "" {
		msgType = "reply"
	}

	msg := agentnats.Message{
		ID:        id,
		InReplyTo: strings.TrimSpace(inReplyTo),
		Type:      msgType,
		To:        toAgent,
		From:      ms.selfAgent,
		Text:      body,
		At:        now,
	}
	payload, err := agentnats.EncodeMessage(msg)
	if err != nil {
		return nil
	}
	if err := nc.Publish(agentnats.MessageSubject(toAgent), payload); err != nil {
		return nil
	}
	_ = nc.FlushTimeout(2 * time.Second)

	return ms.archiveOutboxFile(toAgent, src, name, time.Now(), "")
}

func (ms *mailSystem) archiveOutboxFile(toAgent, srcPath, srcName string, now time.Time, suffix string) error {
	archDir := filepath.Join(ms.outboxDir, toAgent, "archive")
	_ = os.MkdirAll(archDir, 0o755)

	base := srcName
	if suffix != "" {
		ext := filepath.Ext(base)
		base = strings.TrimSuffix(base, ext) + "." + suffix + ext
	}
	dst := filepath.Join(archDir, base)
	if err := os.Rename(srcPath, dst); err == nil {
		return nil
	}

	ext := filepath.Ext(base)
	bn := strings.TrimSuffix(base, ext)
	dst = filepath.Join(archDir, fmt.Sprintf("%s.%s%s", bn, now.Format("20060102-150405"), ext))
	_ = os.Rename(srcPath, dst)
	return nil
}

func parseMailIDFromFilename(name string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	parts := strings.Split(base, "-")
	if len(parts) < 3 {
		return ""
	}
	return strings.Join(parts[2:], "-")
}

func extractHeaderValue(text, key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			return ""
		}
		if len(line) < len(key)+1 {
			continue
		}
		if strings.EqualFold(line[:len(key)], key) {
			rest := strings.TrimSpace(strings.TrimPrefix(line[len(key):], ":"))
			if rest != "" {
				return rest
			}
		}
	}
	return ""
}
