FROM --platform=$BUILDPLATFORM node:22-bookworm-slim AS frontend

WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --ignore-scripts
COPY frontend/ ./
COPY web/index.html /src/web/index.html
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.26-bookworm AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY *.go ./
COPY web/ ./web/
COPY --from=frontend /src/web/dist/ ./web/dist/
COPY fonts/ ./fonts/
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
    go build -trimpath -ldflags="-s -w" -o /rootfs/farshore .
RUN install -d -m 0700 -o 65532 -g 65532 /rootfs/data \
    && install -d -m 1777 /rootfs/tmp

FROM scratch

LABEL org.opencontainers.image.source="https://github.com/zuoban/farshore"
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /rootfs/ /
COPY --from=build /src/fonts/*-OFL.txt /licenses/

ENV ADDR=0.0.0.0:8080 \
    DB_PATH=/data/farshore.sqlite
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/farshore"]
