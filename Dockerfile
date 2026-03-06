FROM golang:1.24-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o psim-core ./cmd/server/

FROM alpine:3.20
RUN apk --no-cache add ca-certificates curl
WORKDIR /app
COPY --from=builder /app/psim-core .
COPY --from=builder /app/migrations ./migrations

EXPOSE 3400
HEALTHCHECK --interval=15s --timeout=5s --retries=3 CMD curl -sf http://localhost:3400/health || exit 1

CMD ["./psim-core"]
