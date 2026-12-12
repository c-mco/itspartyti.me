.PHONY: run build test logs-setup deploy deploy-status

VERSION := $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)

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

# Production deploys itself: stewart's me.itspartyti.deploy job runs scripts/deploy.sh every minute
# and deploys main when it moves. These are for doing it by hand on stewart.
deploy:
	scripts/deploy.sh --force

deploy-status:
	scripts/deploy.sh --status
