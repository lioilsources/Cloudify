BINARY   := cloudify-vault
PKG      := ./cmd/vault

.PHONY: build build-linux run tidy

build:
	CGO_ENABLED=0 go build -o $(BINARY) $(PKG)

build-linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o $(BINARY)-linux-amd64 $(PKG)

run:
	go run $(PKG)

tidy:
	go mod tidy
