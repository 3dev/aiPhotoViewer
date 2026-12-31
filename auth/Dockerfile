FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /auth-service ./main.go

FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget
WORKDIR /app
COPY --from=builder /auth-service /app/auth-service
COPY config/config.yaml /app/config/config.yaml
EXPOSE 8081
CMD ["/app/auth-service"]
