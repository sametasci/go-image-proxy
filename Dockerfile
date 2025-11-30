# Build stage
FROM golang:1.25.4-alpine AS builder

RUN apk add --no-cache build-base vips-dev

WORKDIR /app

ENV GOTOOLCHAIN=auto

COPY go.mod ./
RUN go mod download

COPY . .

RUN go build -o go-image-proxy .

# Runtime stage
FROM alpine:3.20

RUN apk add --no-cache vips

WORKDIR /app

COPY --from=builder /app/go-image-proxy .
COPY --from=builder /app/config.yml .

EXPOSE 8080

CMD ["./go-image-proxy"]