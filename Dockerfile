FROM golang:1.26.12-alpine AS build

ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w -X github.com/project-mission/project-mission/server/internal/buildinfo.Version=${VERSION}" -o /out/gateway ./server/cmd/gateway

FROM alpine:3.24
RUN apk add --no-cache ca-certificates && addgroup -S mission && adduser -S -G mission mission
USER mission
WORKDIR /app
COPY --from=build /src/content/world.json /app/content/world.json
COPY --from=build /src/content/items.json /app/content/items.json
COPY --from=build /src/content/social.json /app/content/social.json
COPY --from=build /src/content/outfits.json /app/content/outfits.json
COPY --from=build /src/content/skills.json /app/content/skills.json
COPY --from=build /src/content/client_hub.json /app/content/client_hub.json
COPY --from=build /src/content/houses /app/content/houses
COPY --from=build /src/content/missions /app/content/missions
COPY --from=build /out/gateway /usr/local/bin/gateway
EXPOSE 8080
ENTRYPOINT ["gateway"]
