# ShootersLog: build the window for each platform, run it and package it for self-deployment.
#   make prepare install Go modules, the Wails CLI and the host's build prerequisites
#   make dev     run the development-only browser server (go run ./cmd/devserver)
#   make run     build macOS arm64 and start it with ./run.sh
#   make arm64   macOS Apple silicon (darwin/arm64)
#   make linux   Linux amd64 (native on Linux; in Docker on macOS/Windows)
#   make win     Windows amd64
#   make deploy  build all three and write the deployment packages to deploy/
VERSION ?= 0.22.7.1
LDFLAGS := -s -w -X main.version=$(VERSION)
LINUX_IMAGE ?= shooterslog-linux-builder
WAILS_VERSION ?= v2.17.2

.PHONY: prepare dev run arm64 linux win deploy

prepare:
	WAILS_VERSION="$(WAILS_VERSION)" sh packaging/prepare.sh

dev:
	cd app && go run ./cmd/devserver -root ..

run: arm64
	./run.sh

arm64:
	cd app && wails build -s -platform darwin/arm64 -ldflags "$(LDFLAGS)"

linux:
	@if [ "$$(uname -s)" = "Linux" ]; then \
		cd app && wails build -s -platform linux/amd64 -ldflags "$(LDFLAGS)"; \
	else \
		docker build --platform linux/amd64 -f packaging/Dockerfile.linux -t $(LINUX_IMAGE) packaging; \
		docker run --rm --platform linux/amd64 -v "$$(pwd)/app":/src -w /src $(LINUX_IMAGE) \
			wails build -s -m -skipbindings -platform linux/amd64 -ldflags "$(LDFLAGS)"; \
	fi

win:
	cd app && wails build -s -platform windows/amd64 -ldflags "$(LDFLAGS)"

deploy: arm64 linux win
	VERSION="$(VERSION)" ./packaging/package.sh
