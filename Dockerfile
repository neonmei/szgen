# Used by goreleaser (dockers_v2): the build context contains prebuilt
# binaries laid out as <os>/<arch>/szgen.
FROM gcr.io/distroless/static-debian12:nonroot
ARG TARGETPLATFORM
COPY ${TARGETPLATFORM}/szgen /usr/bin/szgen
ENTRYPOINT ["/usr/bin/szgen"]
