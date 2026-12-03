# The billing service. Build context: this directory.
FROM golang:1.27-trixie@sha256:0265811751813d84b20ece57dc7af6c2f9832595c5e8dc3d138f05aca9f9bf28 AS build
ARG TARGETARCH
# TensorFlow, which runs the repacks' photo check: its C library's release, pinned, which the
# service links in. TensorFlow publishes its C library for amd64 only. A download that fails is
# tried again, three times (--retry).
ARG TENSORFLOW_VERSION=2.18.0
RUN set -eu; \
    test "$TARGETARCH" = amd64 || { echo "TensorFlow's C library is built for amd64 only, not $TARGETARCH" >&2; exit 1; }; \
    curl -fsSL --retry 3 --retry-all-errors -o /tmp/libtensorflow.tgz "https://storage.googleapis.com/tensorflow/versions/${TENSORFLOW_VERSION}/libtensorflow-cpu-linux-x86_64.tar.gz"; \
    echo "605bfcb370c7e7ec981eabada880f60784e3de018395be95c95c3e5592c3d9a2  /tmp/libtensorflow.tgz" | sha256sum -c -; \
    mkdir -p /opt/tensorflow; \
    tar xzf /tmp/libtensorflow.tgz -C /opt/tensorflow; \
    rm /tmp/libtensorflow.tgz
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# TensorFlow's C library is linked in (-tags tensorflow), from where the image keeps it.
RUN CGO_ENABLED=1 go build -tags tensorflow -trimpath -ldflags="-s -w" -o /out/billing .

FROM gcr.io/distroless/cc-debian13:nonroot@sha256:29ee70762214fe8190cea04ef1c0a84a8365879e047ce8f911ae5a5ab2355fa2
COPY --from=build /opt/tensorflow/lib /opt/tensorflow/lib
COPY --from=build /out/billing /usr/local/bin/billing
EXPOSE 8600
ENTRYPOINT ["/usr/local/bin/billing"]
