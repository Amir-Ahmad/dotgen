# GoReleaser supplies the cross-compiled binaries in the build context.
FROM alpine:3.23
ARG TARGETPLATFORM
COPY ${TARGETPLATFORM}/dotgen /usr/local/bin/dotgen
ENV HOME=/tmp/dotgen
WORKDIR /work
USER 1000:1000
ENTRYPOINT ["/usr/local/bin/dotgen"]
