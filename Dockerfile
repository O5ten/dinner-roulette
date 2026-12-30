# --------------------------------------------------------------- build ----
FROM golang:1.22-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
ARG VERSION=dev
ARG TARGETOS=linux
ARG TARGETARCH=amd64

# Static binary: SQLite is the pure-Go modernc driver and the timezone database
# is embedded, so the runtime image needs nothing.
RUN --mount=type=cache,target=/go/pkg/mod \
	--mount=type=cache,target=/root/.cache/go-build \
	CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
	go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
	-o /out/roulette ./cmd/server

# An empty data directory owned by the runtime user, so a fresh named volume
# is writable.
RUN mkdir -p /out/data && chown -R 65532:65532 /out/data

# ------------------------------------------------------------- runtime ----
FROM gcr.io/distroless/static-debian12:nonroot

LABEL org.opencontainers.image.title="Middagsrouletten" \
      org.opencontainers.image.description="Plan the Saturday dinners: who comes, what they cannot eat, and a wheel of themes" \
      org.opencontainers.image.source="https://github.com/O5ten/dinner-roulette"

COPY --from=build /out/roulette /roulette
COPY --from=build /src/config.yaml /config.yaml
COPY --from=build --chown=nonroot:nonroot /out/data /data
VOLUME ["/data"]

ENV CONFIG_PATH=/config.yaml \
    DB_PATH=/data/roulette.db \
    LISTEN_ADDR=:8080

EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/roulette"]
