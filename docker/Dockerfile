# The image: one binary, git, and nothing else.
#
#   docker build -f docker/Dockerfile --build-arg VERSION=v1.2.3 .
#
# Three stages: the browser bundle (bun), the binary (Go, which embeds the
# bundle), and the runtime.

# ---- the browser bundle ----
# Runs on the builder's own architecture: the bundle is the same for every target.
FROM --platform=$BUILDPLATFORM oven/bun:1 AS ui
WORKDIR /src/frontend
# Dependencies first, in their own layer: the lockfile rarely changes.
COPY frontend/package.json frontend/bun.lock ./
RUN bun install --frozen-lockfile
COPY frontend/ ./
# `--bun` because this image has no node, and the prebuild step calls it.
# Vite writes to ../web/dist.
RUN bun --bun run build

# ---- the binary ----
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=ui /src/web/dist ./web/dist
# The version is passed by whoever builds. The repository does not travel
# inside the image, so the binary cannot work it out on its own.
ARG VERSION=dev
# Cross-compiled, not emulated: seconds instead of minutes under qemu.
ARG TARGETARCH
# bw for every target first: the server embeds it (internal/bwdist). Its
# version is its own (cmd/bw/VERSION), not VERSION.
RUN sh scripts/bwdist.sh
RUN CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-X main.version=${VERSION}" -o /out/bubble ./cmd/bubble

# ---- runtime ----
FROM alpine:3.21
# Real git, not a library: each workspace's markdown tree is a repository a
# person can clone, and the server writes it by calling the same program.
# tzdata because inventory renewal dates are read in the viewer's time zone.
RUN apk add --no-cache git ca-certificates tzdata

# Everything that is state lives under /data.
ENV BUBBLE_DATA=/data/pb_data \
    BUBBLE_REPOS=/data/repos \
    BUBBLE_HTTP=0.0.0.0:8090 \
    BUBBLE_BIN_DIR=/data/bin
VOLUME ["/data"]

COPY --from=build /out/bubble /usr/local/bin/bubble
EXPOSE 8090

# `boot`, not `serve`: this process serves nothing. It installs the version it
# carries if the volume has none, launches the current one as a child and
# watches it; if an update never answers, it goes back to the last one that did.
#
# Binaries live in /data/bin (the volume), so recreating the container does not
# silently return the instance to the image's version. The exception: an image
# carrying a NEWER version than the current one is an update arriving through
# the orchestrator, and `boot` adopts it after copying the database.
#
# Migrations run when the child starts and are one-way: going back restores the
# binary, not the schema. That is why an update copies the database first.
ENTRYPOINT ["/usr/local/bin/bubble"]
CMD ["boot", "--http", "0.0.0.0:8090", "--dir", "/data/pb_data"]
