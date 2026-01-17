package natsconfig

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	NATS struct {
		URL   string `yaml:"url"`
		Creds string `yaml:"creds"`
	} `yaml:"nats"`
}

type Resolved struct {
	URL   string
	Creds string
	Source string
}

func Resolve(cwd string, flagURL string, flagCreds string) (Resolved, error) {
	flagURL = strings.TrimSpace(flagURL)
	flagCreds = strings.TrimSpace(flagCreds)

	if flagURL != "" {
		return Resolved{URL: flagURL, Creds: expandHome(flagCreds), Source: "flag"}, nil
	}

	if envURL := strings.TrimSpace(os.Getenv("AGENTMAILSYSTEM_NATS_URL")); envURL != "" {
		envCreds := strings.TrimSpace(os.Getenv("AGENTMAILSYSTEM_NATS_CREDS"))
		if flagCreds != "" {
			envCreds = flagCreds
		}
		return Resolved{URL: envURL, Creds: expandHome(envCreds), Source: "env"}, nil
	}

	cfg, src, err := loadConfig(cwd)
	if err != nil {
		return Resolved{}, err
	}
	if strings.TrimSpace(cfg.NATS.URL) != "" {
		creds := strings.TrimSpace(cfg.NATS.Creds)
		if flagCreds != "" {
			creds = flagCreds
		}
		return Resolved{URL: strings.TrimSpace(cfg.NATS.URL), Creds: expandHome(creds), Source: src}, nil
	}

	return Resolved{}, missingConfigErr()
}

func loadConfig(cwd string) (Config, string, error) {
	paths := []struct {
		path   string
		source string
	}{
		{path: filepath.Join(cwd, "agentMailSystem", "config.yaml"), source: "./agentMailSystem/config.yaml"},
		{path: filepath.Join(cwd, "agentMailSystem", "config.yml"), source: "./agentMailSystem/config.yml"},
	}

	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		paths = append(paths,
			struct {
				path   string
				source string
			}{path: filepath.Join(home, ".agentMailSystem", "config.yaml"), source: "~/.agentMailSystem/config.yaml"},
			struct {
				path   string
				source string
			}{path: filepath.Join(home, ".agentMailSystem", "config.yml"), source: "~/.agentMailSystem/config.yml"},
		)
	}

	for _, p := range paths {
		b, err := os.ReadFile(p.path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return Config{}, "", err
		}
		var cfg Config
		if err := yaml.Unmarshal(b, &cfg); err != nil {
			return Config{}, "", fmt.Errorf("%s: %w", p.source, err)
		}
		return cfg, p.source, nil
	}
	return Config{}, "", nil
}

func missingConfigErr() error {
	return errors.New(
		"missing NATS configuration. Set --nats-url, or AGENTMAILSYSTEM_NATS_URL, or create ./agentMailSystem/config.yaml (or ~/.agentMailSystem/config.yaml)",
	)
}

func expandHome(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if path == "~" {
		if h, err := os.UserHomeDir(); err == nil {
			return h
		}
		return path
	}
	if strings.HasPrefix(path, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, strings.TrimPrefix(path, "~/"))
		}
	}
	return path
}

