FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /face-scan-service ./main.go

FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget
WORKDIR /app
COPY --from=builder /face-scan-service /app/face-scan-service
COPY config/config.yaml /app/config/config.yaml
EXPOSE 8083
CMD ["/app/face-scan-service"]
