FROM golang:1.23-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /cloudify-vault ./cmd/vault

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
COPY --from=builder /cloudify-vault /cloudify-vault
VOLUME ["/data/vault"]
EXPOSE 8090
ENTRYPOINT ["/cloudify-vault"]
