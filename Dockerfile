# Image of OpenEAM.
# Built here only, no registry. Build: docker build -t openeam:local .
# (with a version: --build-arg VERSION=<number>). With Caddy: deploy/compose.yaml.
ARG GO_IMAGE=golang:1.26

FROM ${GO_IMAGE} AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=
# Without a C compiler like dist/; time zones are embedded (time/tzdata).
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-X main.version=${VERSION}" -o /out/openeam . \
 && mkdir -p /out/data /out/tmp && chmod 1777 /out/tmp

# No operating system: only the program, the data folder and /tmp.
FROM scratch
COPY --from=build /out/openeam /openeam
COPY --from=build --chown=65532:65532 /out/data /data
COPY --from=build /out/tmp /tmp
# Licence, notice and the licence texts of all parts of other authors;
# they travel with the image.
COPY LICENSE NOTICE THIRD-PARTY-NOTICES.md /
USER 65532:65532
ENV EA_DATA=/data/openeam.db \
    TZ=Europe/Berlin
VOLUME /data
# The program asks its own status check (GET /api/v1/health); no curl needed.
HEALTHCHECK --interval=30s --timeout=10s --start-period=20s --retries=3 CMD ["/openeam", "-health"]
# SIGTERM ends the program cleanly within 8 seconds.
STOPSIGNAL SIGTERM
ENTRYPOINT ["/openeam"]
