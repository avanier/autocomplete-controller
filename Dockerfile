# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm AS build

ARG TARGETOS=linux
ARG TARGETARCH
ARG VERSION=dev
ARG REVISION=unknown
ARG BUILDTIME=unknown

WORKDIR /src
COPY go.mod go.sum ./
COPY third_party/structured-merge-diff-v6 ./third_party/structured-merge-diff-v6
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/autocomplete-controller ./cmd/autocomplete-controller

FROM scratch

ARG VERSION=dev
ARG REVISION=unknown
ARG BUILDTIME=unknown
ARG TARGETOS
ARG TARGETARCH

LABEL org.opencontainers.image.title="autocomplete-controller" \
      org.opencontainers.image.description="Kubernetes hostname OpenSearch autocomplete controller" \
      org.opencontainers.image.url="https://github.com/avanier/autocomplete-controller" \
      org.opencontainers.image.source="https://github.com/avanier/autocomplete-controller" \
      org.opencontainers.image.documentation="https://github.com/avanier/autocomplete-controller#readme" \
      org.opencontainers.image.vendor="avanier" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}" \
      org.opencontainers.image.created="${BUILDTIME}" \
      org.opencontainers.image.base.name="scratch"

COPY --from=build /out/autocomplete-controller /autocomplete-controller

USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/autocomplete-controller"]
