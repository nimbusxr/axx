# The claims service. Build context: this directory.
FROM golang:1.27-trixie@sha256:0265811751813d84b20ece57dc7af6c2f9832595c5e8dc3d138f05aca9f9bf28 AS build
ARG TARGETARCH
# ONNX Runtime, which runs the evidence photo check: the platform's library from its release's
# jar on Maven Central, where Microsoft publishes it, pinned by the jar's SHA-256 and the
# library's. Its GitHub repository, where its releases' archives were, has been offline since
# 2026-11-17. 1.31 is the release the Go binding (onnxruntime_go 1.38) is made for. A download
# that the network or the server (a 5xx) fails is tried again, three times (--retry).
ARG ORT_VERSION=1.31.1
ARG ORT_JAR_SHA256=854b4fae9b5202371eb8cd978d2e872eafb75664ef2db2f3c91f2b095b518b62
RUN set -eu; \
    case "$TARGETARCH" in \
      amd64) arch=x64; lib=78621541a41caf25fd0462389e352e9cefca7f3903b9ca04106c2b22ad9f4371 ;; \
      arm64) arch=aarch64; lib=152fb7d2f4f06acc5a38627fbca3e56ba2a9b984cb060d2ac500ac272afbb9ba ;; \
      *) echo "no ONNX Runtime for $TARGETARCH" >&2; exit 1 ;; \
    esac; \
    mkdir -p /opt/onnxruntime; \
    curl -fsSL --retry 3 --retry-all-errors -o /tmp/ort.jar "https://repo1.maven.org/maven2/com/microsoft/onnxruntime/onnxruntime/${ORT_VERSION}/onnxruntime-${ORT_VERSION}.jar"; \
    echo "$ORT_JAR_SHA256  /tmp/ort.jar" | sha256sum -c -; \
    apt-get update; apt-get install -y --no-install-recommends unzip; rm -rf /var/lib/apt/lists/*; \
    unzip -p /tmp/ort.jar "ai/onnxruntime/native/linux-${arch}/libonnxruntime.so" > /opt/onnxruntime/libonnxruntime.so; \
    echo "$lib  /opt/onnxruntime/libonnxruntime.so" | sha256sum -c -; \
    rm -f /tmp/ort.jar
# llama.cpp, which runs the description triage: built from its release's commit, pinned, as
# static libraries the service links in (the CPU's code for any of the platform's CPUs). Its
# ggml is whisper.cpp's too: the release's ggml headers are whisper.cpp's release's below.
ARG LLAMA_VERSION=b11435
ARG LLAMA_COMMIT=43fe9c64281ef735046adc025e9e7559a1f659a5
RUN set -eu; \
    apt-get update; apt-get install -y --no-install-recommends cmake; rm -rf /var/lib/apt/lists/*; \
    git clone --quiet --depth 1 --branch "$LLAMA_VERSION" https://github.com/ggml-org/llama.cpp /tmp/llama.cpp; \
    test "$(git -C /tmp/llama.cpp rev-parse HEAD)" = "$LLAMA_COMMIT"; \
    cmake -S /tmp/llama.cpp -B /tmp/llama.cpp/build -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF \
      -DGGML_NATIVE=OFF -DGGML_OPENMP=OFF -DLLAMA_BUILD_COMMON=OFF -DLLAMA_BUILD_TESTS=OFF \
      -DLLAMA_BUILD_TOOLS=OFF -DLLAMA_BUILD_EXAMPLES=OFF -DLLAMA_BUILD_SERVER=OFF -DLLAMA_BUILD_APP=OFF > /dev/null; \
    cmake --build /tmp/llama.cpp/build -j "$(nproc)" > /dev/null; \
    cmake --install /tmp/llama.cpp/build --prefix /opt/llama > /dev/null; \
    rm -rf /tmp/llama.cpp
# whisper.cpp, which runs the voice notes' speech recognizer: built from its release's commit,
# pinned, as a static library the service links in, on llama.cpp's ggml (two copies of ggml
# cannot be linked into one program).
ARG WHISPER_VERSION=v1.9.5
ARG WHISPER_COMMIT=d1be6fde11ac6e0407606b4e42fe72d34add8037
RUN set -eu; \
    git clone --quiet --depth 1 --branch "$WHISPER_VERSION" https://github.com/ggml-org/whisper.cpp /tmp/whisper.cpp; \
    test "$(git -C /tmp/whisper.cpp rev-parse HEAD)" = "$WHISPER_COMMIT"; \
    cmake -S /tmp/whisper.cpp -B /tmp/whisper.cpp/build -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF \
      -DCMAKE_PREFIX_PATH=/opt/llama -DWHISPER_USE_SYSTEM_GGML=ON \
      -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_EXAMPLES=OFF -DWHISPER_BUILD_SERVER=OFF > /dev/null; \
    cmake --build /tmp/whisper.cpp/build -j "$(nproc)" > /dev/null; \
    cmake --install /tmp/whisper.cpp/build --prefix /opt/whisper > /dev/null; \
    rm -rf /tmp/whisper.cpp
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# The ONNX Runtime binding is cgo, its library loaded when the service starts; llama.cpp and
# whisper.cpp are linked in (-tags llama,whisper).
RUN CGO_ENABLED=1 go build -tags llama,whisper -trimpath -ldflags="-s -w" -o /out/claims .

FROM gcr.io/distroless/cc-debian13:nonroot@sha256:29ee70762214fe8190cea04ef1c0a84a8365879e047ce8f911ae5a5ab2355fa2
COPY --from=build /opt/onnxruntime/libonnxruntime.so /usr/local/lib/libonnxruntime.so
COPY --from=build /out/claims /usr/local/bin/claims
EXPOSE 8500
ENTRYPOINT ["/usr/local/bin/claims"]
