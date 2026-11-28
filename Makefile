.PHONY: test build release

test:
	go test -race ./...
	node --check web/app.js
	node --test web/invitation.test.cjs

build:
	mkdir -p dist
	CGO_ENABLED=0 go build -trimpath -o dist/mute-sync-server ./server

release:
	./deploy/package.sh
