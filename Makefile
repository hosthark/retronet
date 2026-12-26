APP ?= build/RetroNet.app
.PHONY: app test
app:
	mkdir -p "$(APP)/Contents/MacOS"
	cp packaging/Info.plist "$(APP)/Contents/Info.plist"
	MACOSX_DEPLOYMENT_TARGET=13.0 CGO_ENABLED=1 go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$(APP)/Contents/MacOS/RetroNet" ./cmd/retronet
	codesign --force --sign - "$(APP)"

test:
	go test -race ./...
