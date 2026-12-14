# moosiq server image.
# Three stages: Svelte frontend build, static Go server + CLI build, and distroless non-root runtime.

FROM node:26.13.1-trixie-slim@sha256:abe7e5a82b61a8ef67b315b85497c9e65173387ccf2f4a029248184b8e020be5 AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --ignore-scripts
COPY web/ ./
RUN npm run check && npm run build

FROM golang:1.27.4-trixie@sha256:430985542100b871e108ccc00e8dcc5eef08ca14ee5825e98ebf563d8ffec4ee AS server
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
