FROM golang:1.22-alpine AS build

ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w -X github.com/project-mission/project-mission/server/internal/buildinfo.Version=${VERSION}" -o /out/gateway ./server/cmd/gateway

FROM alpine:3.20
RUN apk add --no-cache ca-certificates && addgroup -S mission && adduser -S -G mission mission
USER mission
WORKDIR /app
COPY --from=build /src/content/world.json /app/content/world.json
COPY --from=build /out/gateway /usr/local/bin/gateway
EXPOSE 8080
ENTRYPOINT ["gateway"]
