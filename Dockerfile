FROM golang:1.22-alpine AS build
WORKDIR /src
RUN apk add --no-cache git
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/api ./cmd/api

FROM alpine:3.20
WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata
COPY --from=build /out/api ./api
COPY configs ./configs
COPY migrations ./migrations
ENV CONFIG_PATH=/app/configs/config.yaml
EXPOSE 8080
ENTRYPOINT ["/app/api"]
