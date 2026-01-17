package natsutil

import (
	"errors"
	"os"
	"time"

	nats "github.com/nats-io/nats.go"
)

func Connect(url, credsPath, name string) (*nats.Conn, error) {
	return ConnectWithTimeout(url, credsPath, name, 10*time.Second)
}

func ConnectWithTimeout(url, credsPath, name string, timeout time.Duration) (*nats.Conn, error) {
	if os.Getenv("CODEX_SANDBOX_NETWORK_DISABLED") == "1" {
		return nil, errors.New("codex sandbox: outbound network access is disabled (CODEX_SANDBOX_NETWORK_DISABLED=1). Enable it via ~/.codex/config.toml: [sandbox_workspace_write] network_access = true")
	}
	opts := []nats.Option{
		nats.Name(name),
		nats.Timeout(timeout),
		nats.PingInterval(10 * time.Second),
		nats.MaxReconnects(-1),
		nats.ReconnectWait(2 * time.Second),
	}
	if credsPath != "" {
		opts = append(opts, nats.UserCredentials(credsPath))
	}
	return nats.Connect(url, opts...)
}
