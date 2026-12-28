# moosiq server image.
# Three stages: Svelte frontend build, static Go server + CLI build, and distroless non-root runtime.

FROM node:26.15.1-trixie-slim@sha256:a74d637856659a6f5bb7e8e815a0c9c0be1901711ae0d0279c1e8a53e8d0c27e AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --ignore-scripts
COPY web/ ./
RUN npm run check && npm run build

FROM golang:1.27.5-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50 AS server
ENV CGO_ENABLED=0 GOFLAGS=-mod=readonly GOTOOLCHAIN=local
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY --from=web /src/web/dist/ ./internal/webui/dist/
ARG MOOSIQ_BUILD_NUMBER=dev
ARG MOOSIQ_BUILD_COMMIT=unknown
RUN go build -trimpath \
      -ldflags "-s -w -X main.buildNumber=${MOOSIQ_BUILD_NUMBER} -X main.buildCommit=${MOOSIQ_BUILD_COMMIT}" \
      -o /out/moosiq-server ./cmd/moosiq-server \
    && mkdir -p /out/state/moosiq

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=server /out/moosiq-server /moosiq-server
COPY --from=server --chown=65532:65532 /out/state/moosiq /var/lib/moosiq
ENV MOOSIQ_DATA_DIR=/var/lib/moosiq MOOSIQ_LISTEN=:8080
VOLUME ["/var/lib/moosiq"]
USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 CMD ["/moosiq-server", "healthcheck"]
ENTRYPOINT ["/moosiq-server"]
CMD ["serve"]
