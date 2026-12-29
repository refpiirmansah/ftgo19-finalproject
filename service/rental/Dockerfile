FROM golang:1-alpine AS build
WORKDIR /app
COPY . .
RUN go mod tidy && CGO_ENABLED=0 go build -o /server ./cmd

FROM alpine:3
WORKDIR /app
COPY --from=build /server ./server
COPY docs ./docs
ENV GIN_MODE=release
CMD ["./server"]
