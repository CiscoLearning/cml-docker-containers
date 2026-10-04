FROM --platform=$BUILDPLATFORM golang:1.26-trixie AS service-provisioner-builder
WORKDIR /src
COPY --from=service-provisioner . .
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags='-s -w' -o /service-provisioner ./cmd/service-provisioner

FROM debian:trixie-slim
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get upgrade -y && apt-get install -y --no-install-recommends freeradius freeradius-utils eapoltest tini expect && apt-get clean && rm -rf /var/lib/apt/lists/*
COPY --from=service-provisioner-builder /service-provisioner /usr/local/bin/service-provisioner
EXPOSE 1812/udp
EXPOSE 1813/udp
COPY start.sh /usr/local/bin/start.sh
RUN chmod +x /usr/local/bin/start.sh
ENTRYPOINT ["/usr/bin/tini", "-g", "--"]
CMD ["/usr/local/bin/start.sh"]
