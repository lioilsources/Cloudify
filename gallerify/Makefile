BINARY  := gallerify
PKG     := ./cmd/gallerify

.PHONY: build build-all run tidy

build:
	CGO_ENABLED=0 go build -o $(BINARY) $(PKG)

build-all:
	CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -o dist/$(BINARY)-darwin-arm64   $(PKG)
	CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -o dist/$(BINARY)-darwin-amd64   $(PKG)
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o dist/$(BINARY)-linux-amd64    $(PKG)
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o dist/$(BINARY)-windows-amd64.exe $(PKG)

run:
	go run $(PKG) serve

tidy:
	go mod tidy
