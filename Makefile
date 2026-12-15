# Shotlog Logbook: build the window for each platform and run it.
#   make arm64   macOS Apple silicon (darwin/arm64)
#   make linux   Linux amd64
#   make win     Windows amd64 (run app/build/bin/shotlog.exe on Windows)
#   make run     build macOS arm64 and start it with ./run.sh
VERSION ?= 0.21.0
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: run arm64 linux win

run: arm64
	./run.sh

arm64:
	cd app && wails build -s -platform darwin/arm64 -ldflags "$(LDFLAGS)"

linux:
	cd app && wails build -s -platform linux/amd64 -ldflags "$(LDFLAGS)"

win:
	cd app && wails build -s -platform windows/amd64 -ldflags "$(LDFLAGS)"
