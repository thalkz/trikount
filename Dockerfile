FROM golang:1.27-alpine3.25 AS builder
RUN apk add --no-cache build-base
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go build -o /main .

FROM alpine:3.25 AS runner
RUN apk add --no-cache ca-certificates && mkdir -p /home/data
WORKDIR /home
COPY ./www ./www
COPY ./assets ./assets
COPY ./migrations ./migrations
COPY --from=builder /main ./main
ENTRYPOINT ["./main"]
