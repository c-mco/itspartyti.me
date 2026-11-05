.PHONY: run build test logs-setup deploy

VERSION := $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)

PROD_BINARY := /Users/cam/itspartyti.me/server

# Local dev has no Authelia in front: act as this user (refused when ENV=production).
DEV_USER_EMAIL ?= cam@camcamcam.cam

run:
	DEV_USER_EMAIL=$(DEV_USER_EMAIL) go run ./cmd/server

build:
	go build -ldflags "-X main.version=$(VERSION)" -o server ./cmd/server

test:
	go test ./...

logs-setup:
	sudo cp deploy/newsyslog.conf /etc/newsyslog.d/itspartyti.me.conf
	sudo newsyslog -v

# Run from main branch to deploy production.
deploy:
	@[ "$$(git rev-parse --abbrev-ref HEAD 2>/dev/null)" = "main" ] || \
		{ echo "error: deploy must run from the main branch"; exit 1; }
	go build -ldflags "-X main.version=$(VERSION)" -o $(PROD_BINARY).new ./cmd/server
	cp $(PROD_BINARY) $(PROD_BINARY).prev 2>/dev/null || true
	mv $(PROD_BINARY).new $(PROD_BINARY)
	launchctl kickstart -k gui/$$(id -u)/me.itspartyti.server
