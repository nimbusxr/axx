# The customs service. Build context: this directory.
FROM golang:1.27-trixie@sha256:0265811751813d84b20ece57dc7af6c2f9832595c5e8dc3d138f05aca9f9bf28 AS build
ARG TARGETARCH
# OpenVINO, which runs the inspections' contents check: its release for the platform, pinned,
# whose C library the service links in. A download that fails is tried again, three times
# (--retry).
ARG OPENVINO_VERSION=2026.4.1
ARG OPENVINO_BUILD=22982.07f9c262b05
RUN set -eu; \
    case "$TARGETARCH" in \
      amd64) arch=x86_64; lib=intel64; sum=e2541afe65a81d5aabe981f9a86ad2c7efe557922b71e5649b6aafffec7c982b ;; \
      arm64) arch=arm64; lib=aarch64; sum=09712347aa8c14f1c7f9cbf05150ccc0057c67b6c80762b330b4be23cadc8cf1 ;; \
      *) echo "no OpenVINO for $TARGETARCH" >&2; exit 1 ;; \
    esac; \
    name="openvino_toolkit_ubuntu22_${OPENVINO_VERSION}.${OPENVINO_BUILD}_${arch}"; \
    curl -fsSL --retry 3 --retry-all-errors -o /tmp/openvino.tgz "https://storage.openvinotoolkit.org/repositories/openvino/packages/${OPENVINO_VERSION}/linux/${name}.tgz"; \
    echo "$sum  /tmp/openvino.tgz" | sha256sum -c -; \
    tar xzf /tmp/openvino.tgz -C /tmp; \
    mkdir -p /opt/openvino/lib; \
    cp -a "/tmp/${name}/runtime/include" /opt/openvino/include; \
    cp -a "/tmp/${name}/runtime/lib/${lib}/." "/tmp/${name}/runtime/3rdparty/tbb/lib/." /opt/openvino/lib/; \
    rm -rf /opt/openvino/lib/cmake /opt/openvino/lib/pkgconfig /tmp/openvino.tgz "/tmp/${name}"
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# OpenVINO's C library is linked in (-tags openvino), from where the image keeps it.
RUN CGO_ENABLED=1 go build -tags openvino -trimpath -ldflags="-s -w" -o /out/customs .

FROM gcr.io/distroless/cc-debian13:nonroot@sha256:29ee70762214fe8190cea04ef1c0a84a8365879e047ce8f911ae5a5ab2355fa2
COPY --from=build /opt/openvino/lib /opt/openvino/lib
COPY --from=build /out/customs /usr/local/bin/customs
EXPOSE 8700
ENTRYPOINT ["/usr/local/bin/customs"]
