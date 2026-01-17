package agentpending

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

type Pending struct {
	ID        string    `json:"id"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type AlreadyPendingError struct {
	Pending Pending
	Path    string
}

func (e AlreadyPendingError) Error() string {
	id := strings.TrimSpace(e.Pending.ID)
	if id == "" {
		id = "unknown"
	}
	if !e.Pending.ExpiresAt.IsZero() {
		return fmt.Sprintf("already pending (id=%s) until %s", id, e.Pending.ExpiresAt.Format(time.RFC3339))
	}
	return fmt.Sprintf("already pending (id=%s)", id)
}

func dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".agentMailSystem", "state", "pending"), nil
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
	if len(out) > 50 {
		out = out[:50]
	}
	return out
}

func shortHash(from, to string) string {
	sum := sha256.Sum256([]byte(from + "|" + to))
	return hex.EncodeToString(sum[:8])
}

func pathFor(from, to string) (string, error) {
	d, err := dir()
	if err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s__%s__%s.json", safePart(from), safePart(to), shortHash(from, to))
	return filepath.Join(d, name), nil
}

func Load(from, to string) (Pending, bool, error) {
	p, err := pathFor(from, to)
	if err != nil {
		return Pending{}, false, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Pending{}, false, nil
		}
		return Pending{}, false, err
	}
	var pending Pending
	if err := json.Unmarshal(b, &pending); err != nil {
		return Pending{}, false, err
	}
	return pending, true, nil
}

func Clear(from, to string) error {
	p, err := pathFor(from, to)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func ClearIfMatches(from, to, inReplyTo string) (bool, error) {
	inReplyTo = strings.TrimSpace(inReplyTo)
	if inReplyTo == "" {
		return false, nil
	}
	pending, ok, err := Load(from, to)
	if err != nil || !ok {
		return false, err
	}
	if strings.TrimSpace(pending.ID) != inReplyTo {
		return false, nil
	}
	return true, Clear(from, to)
}

func Acquire(from, to, id string, ttl time.Duration, now time.Time) (Pending, error) {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	id = strings.TrimSpace(id)
	if from == "" || to == "" {
		return Pending{}, fmt.Errorf("pending: from/to is empty")
	}
	if id == "" {
		return Pending{}, fmt.Errorf("pending: id is empty")
	}
	if ttl <= 0 {
		return Pending{}, fmt.Errorf("pending: ttl must be > 0")
	}

	d, err := dir()
	if err != nil {
		return Pending{}, err
	}
	if err := os.MkdirAll(d, 0o700); err != nil {
		return Pending{}, err
	}

	p, err := pathFor(from, to)
	if err != nil {
		return Pending{}, err
	}

	existing, ok, err := Load(from, to)
	if err != nil {
		return Pending{}, err
	}
	if ok && now.Before(existing.ExpiresAt) {
		return Pending{}, AlreadyPendingError{Pending: existing, Path: p}
	}
	if ok && !now.Before(existing.ExpiresAt) {
		_ = os.Remove(p)
	}

	pending := Pending{
		ID:        id,
		From:      from,
		To:        to,
		CreatedAt: now.UTC(),
		ExpiresAt: now.Add(ttl).UTC(),
	}
	b, _ := json.Marshal(pending)

	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			existing, ok, loadErr := Load(from, to)
			if loadErr != nil {
				return Pending{}, loadErr
			}
			if ok {
				return Pending{}, AlreadyPendingError{Pending: existing, Path: p}
			}
			return Pending{}, fmt.Errorf("pending: already exists: %s", p)
		}
		return Pending{}, err
	}
	_, werr := f.Write(b)
	cerr := f.Close()
	if werr != nil {
		_ = os.Remove(p)
		return Pending{}, werr
	}
	if cerr != nil {
		_ = os.Remove(p)
		return Pending{}, cerr
	}

	return pending, nil
}
