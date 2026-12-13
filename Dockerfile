FROM golang:1.27-alpine AS builder

ENV GOTOOLCHAIN=auto

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /nicklibrary .

FROM alpine:latest

RUN apk --no-cache add ca-certificates

WORKDIR /app

COPY --from=builder /nicklibrary /app/nicklibrary
COPY templates /app/templates
COPY init.sql /app/init.sql

EXPOSE 3000

CMD ["/app/nicklibrary"]
