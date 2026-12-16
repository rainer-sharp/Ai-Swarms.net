# SPDX-License-Identifier: AGPL-3.0-or-later
# AI-Swarms.net-Knoten als Container, vor allem für Helferknoten und Tracker
# (spec/p2p-layer.md § 6.1). Bauen: docker build -t swarmainet .
# Mit Version (sonst meldet der Knoten „dev“, .git kommt nicht ins Image):
#   docker build --build-arg VERSION=$(git describe --tags --always --dirty) -t swarmainet .
# Mit Zusatzprogrammen für ein Gateway: ffmpeg teilt lange Aufnahmen
# (docs/usage.md, Transkription), poppler-utils rendert PDFs für die
# Texterkennung (spec/ocr.md § 3): docker build --target tools -t swarmainet:tools .
# Der frühere Name --target audio baut dasselbe.
FROM golang:1.27.2-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=""
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/swarmainet ./cmd/swarmainet && mkdir /out/data

# Variante mit ffmpeg/ffprobe und pdftoppm/pdfinfo (Alpine, deutlich kleiner
# als Debian), sonst wie das Standard-Image. Die Liberation-Schriften ersetzen
# Helvetica, Times und Courier, die PDFs oft nicht einbetten; ohne sie bliebe
# solcher Text auf der gerenderten Seite leer.
FROM alpine:3.21 AS tools
RUN apk add --no-cache ffmpeg poppler-utils font-liberation \
    && adduser -S -D -H -u 65532 -h /data nonroot
COPY --from=build /out/swarmainet /usr/local/bin/swarmainet
COPY --from=build --chown=65532:65532 /out/data /data
USER 65532:65532
VOLUME /data
EXPOSE 4711/tcp 4711/udp
LABEL org.opencontainers.image.licenses="AGPL-3.0-or-later" \
      org.opencontainers.image.source="https://github.com/rainer-sharp/Ai-Swarms.net"
ENTRYPOINT ["/usr/local/bin/swarmainet"]
CMD ["run", "-config", "/data/config.yaml"]

# Früherer Name der Variante, damit bestehende Build-Befehle weiter gehen.
FROM tools AS audio

# Standard (letzte Stufe): statisches Binary, kein Shell, läuft als Benutzer nonroot (UID 65532).
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/swarmainet /usr/local/bin/swarmainet
# /data gehört nonroot, damit auch benannte Volumes beschreibbar sind.
COPY --from=build --chown=65532:65532 /out/data /data
VOLUME /data
EXPOSE 4711/tcp 4711/udp
LABEL org.opencontainers.image.licenses="AGPL-3.0-or-later" \
      org.opencontainers.image.source="https://github.com/rainer-sharp/Ai-Swarms.net"
ENTRYPOINT ["/usr/local/bin/swarmainet"]
CMD ["run", "-config", "/data/config.yaml"]
