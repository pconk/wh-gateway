# Stage 1: Build binary
FROM golang:1.26-alpine AS builder

WORKDIR /app

# Copy go.mod dan sum dulu agar cache layer efisien
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Build aplikasi
RUN CGO_ENABLED=0 GOOS=linux go build -o gateway ./cmd/api/main.go

# Stage 2: Run binary
FROM alpine:latest
RUN apk --no-cache add ca-certificates

WORKDIR /root/
COPY --from=builder /app/gateway .
COPY .env .env

EXPOSE 8082
CMD ["./gateway"]
