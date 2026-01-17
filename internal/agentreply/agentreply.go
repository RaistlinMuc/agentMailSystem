package agentreply

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type ReplyMarker struct {
	InReplyTo string    `json:"inReplyTo"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	At        time.Time `json:"at"`
}

type AlreadyRepliedError struct {
	Marker ReplyMarker
	Path   string
}

func (e AlreadyRepliedError) Error() string {
	id := strings.TrimSpace(e.Marker.InReplyTo)
	if id == "" {
		id = "unknown"
	}
	return fmt.Sprintf("already replied to inReplyTo=%s", id)
}

func dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".agentMailSystem", "state", "replied"), nil
}

func safePart(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "unknown"
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.' || r == '-' || r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	if len(out) > 40 {
		out = out[:40]
	}
	return out
}

func shortHash(parts ...string) string {
	h := sha256.New()
	for i, p := range parts {
		if i > 0 {
			_, _ = h.Write([]byte("|"))
		}
		_, _ = h.Write([]byte(p))
	}
	sum := h.Sum(nil)
	return hex.EncodeToString(sum[:8])
}

func pathFor(from, to, inReplyTo string) (string, error) {
	d, err := dir()
	if err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s__%s__%s__%s.json", safePart(from), safePart(to), safePart(inReplyTo), shortHash(from, to, inReplyTo))
	return filepath.Join(d, name), nil
}

func Load(from, to, inReplyTo string) (ReplyMarker, bool, error) {
	p, err := pathFor(from, to, inReplyTo)
	if err != nil {
		return ReplyMarker{}, false, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ReplyMarker{}, false, nil
		}
		return ReplyMarker{}, false, err
	}
	var m ReplyMarker
	if err := json.Unmarshal(b, &m); err != nil {
		return ReplyMarker{}, false, err
	}
	return m, true, nil
}

func Mark(from, to, inReplyTo string, at time.Time) error {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	inReplyTo = strings.TrimSpace(inReplyTo)
	if from == "" || to == "" || inReplyTo == "" {
		return fmt.Errorf("reply marker: from/to/inReplyTo must be set")
	}

	d, err := dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d, 0o700); err != nil {
		return err
	}
	p, err := pathFor(from, to, inReplyTo)
	if err != nil {
		return err
	}
	if existing, ok, err := Load(from, to, inReplyTo); err == nil && ok {
		return AlreadyRepliedError{Marker: existing, Path: p}
	}

	m := ReplyMarker{
		InReplyTo: inReplyTo,
		From:      from,
		To:        to,
		At:        at.UTC(),
	}
	b, _ := json.Marshal(m)

	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			existing, ok, loadErr := Load(from, to, inReplyTo)
			if loadErr != nil {
				return loadErr
			}
			if ok {
				return AlreadyRepliedError{Marker: existing, Path: p}
			}
			return fmt.Errorf("reply marker: already exists: %s", p)
		}
		return err
	}
	_, werr := f.Write(b)
	cerr := f.Close()
	if werr != nil {
		_ = os.Remove(p)
		return werr
	}
	if cerr != nil {
		_ = os.Remove(p)
		return cerr
	}
	return nil
}
