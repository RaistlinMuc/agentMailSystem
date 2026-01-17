BIN_DIR ?= build
GO ?= go
VERSION ?= $(shell date -u '+%Y-%m-%dT%H:%M:%SZ')-$(shell git rev-parse --short HEAD 2>/dev/null || echo nogit)
LDFLAGS ?= -X main.version=$(VERSION)

.PHONY: all build test clean install uninstall

all: build

build:
	@mkdir -p $(BIN_DIR)
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/agentClirunner ./cmd/agentclirunner
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/agentRepeatPrompt ./cmd/agentrepeatprompt
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/agentGetNATSMessages ./cmd/agentgetnatsmessages
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/agentSendNATSMessages ./cmd/agentsendnatsmessages
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/agentGetNATSAgents ./cmd/agentgetnatsagents
	@cp scripts/install.sh $(BIN_DIR)/install.sh
	@chmod +x $(BIN_DIR)/install.sh
	@cp scripts/uninstall.sh $(BIN_DIR)/uninstall.sh
	@chmod +x $(BIN_DIR)/uninstall.sh

test:
	$(GO) test ./...

install: build
	@echo "Run: sudo ./$(BIN_DIR)/install.sh"

uninstall:
	@echo "Run: sudo ./$(BIN_DIR)/uninstall.sh"

clean:
	rm -rf $(BIN_DIR)
