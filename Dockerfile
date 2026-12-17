FROM --platform=$BUILDPLATFORM node:26.13.1-bookworm-slim AS web
WORKDIR /src/web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.4-bookworm AS build
WORKDIR /src
COPY go.mod *.go ./
COPY internal/ internal/
COPY --from=web /src/web/dist web/dist
ARG TARGETOS=linux
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -tags production -trimpath -ldflags="-s -w" -o /serverselect . && mkdir /data && chown 65532:65532 /data

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build --chown=65532:65532 /data /data
COPY --from=build /serverselect /serverselect
USER 65532:65532
ENV DATA_DIR=/data
EXPOSE 8090
ENTRYPOINT ["/serverselect"]
