# Shooterslog Logbook: build the window for each platform, run it and package it for self-deployment.
#   make run     build macOS arm64 and start it with ./run.sh
#   make arm64   macOS Apple silicon (darwin/arm64)
#   make linux   Linux amd64 (native on Linux; in Docker on macOS/Windows)
#   make win     Windows amd64
#   make deploy  build all three and write the deployment packages to deploy/
VERSION ?= 0.21.0
LDFLAGS := -s -w -X main.version=$(VERSION)
LINUX_IMAGE ?= shooterslog-linux-builder

.PHONY: run arm64 linux win deploy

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
	./packaging/package.sh
