FROM golang:1.27-alpine AS builder
WORKDIR /app
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /api-gateway ./main.go

FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget
WORKDIR /app
COPY --from=builder /api-gateway /app/api-gateway
COPY config/config.yaml /app/config/config.yaml
EXPOSE 8080
CMD ["/app/api-gateway"]
