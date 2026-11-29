# ---------------------------------------------------------
# Estagio 1: Builder do Bot Go
# ---------------------------------------------------------
FROM docker.io/library/golang:1.24-bookworm AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY main.go ./
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o jill main.go

# ---------------------------------------------------------
# Estagio 2: Runtime Minimo
# ---------------------------------------------------------
FROM docker.io/library/alpine:latest AS runner
WORKDIR /data

RUN apk --no-cache add ca-certificates tzdata

COPY --from=builder /app/jill /usr/local/bin/jill
COPY config.json /data/config.json

ENTRYPOINT ["/usr/local/bin/jill"]
