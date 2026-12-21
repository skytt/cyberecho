FROM golang:1.25-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /bin/collector ./cmd/collector
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /bin/api ./cmd/api

FROM alpine:3.21 AS collector
RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /bin/collector /usr/local/bin/collector
EXPOSE 8081
USER nobody:nobody
ENTRYPOINT ["collector"]

FROM alpine:3.21 AS api
RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /bin/api /usr/local/bin/api
EXPOSE 8080
USER nobody:nobody
ENTRYPOINT ["api"]
