FROM golang:1.27.5-alpine AS builder
RUN apk add --no-cache git ca-certificates tzdata
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go run github.com/swaggo/swag/cmd/swag@v1.8.12 init -g cmd/main.go -o docs
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /app/equipment-service ./cmd

FROM alpine:3.24
RUN apk add --no-cache ca-certificates tzdata && addgroup -S appgroup && adduser -S appuser -G appgroup
WORKDIR /app
COPY --from=builder /app/equipment-service /app/equipment-service
USER appuser
EXPOSE 8082
HEALTHCHECK --interval=30s --timeout=5s --retries=3 CMD wget -q --spider http://localhost:8082/health || exit 1
ENTRYPOINT ["/app/equipment-service"]