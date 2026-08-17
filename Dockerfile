# syntax=docker/dockerfile:1

# Build stage: use a pinned Go 1.26 image (never :latest). Building on the
# BUILDPLATFORM and cross-compiling via TARGETARCH keeps amd64/arm64 builds fast
# and produces a fully static binary (CGO disabled).
FROM --platform=$BUILDPLATFORM golang:1.26 AS build
WORKDIR /src

COPY go.mod ./
RUN go mod download

COPY . .

ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/goldcalc ./cmd/goldcalc

# Runtime stage: scratch keeps only the executable and nothing else.
FROM scratch
COPY --from=build /out/goldcalc /goldcalc
ENTRYPOINT ["/goldcalc"]
