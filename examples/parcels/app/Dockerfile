# The parcels service. Build context: this directory.
FROM golang:1.27@sha256:6c84d962396dfb090cedb41e7ec9e9f979888641bb159a317a2bcb11c4f99bd5 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# A run with coverage (axx run --coverage) builds it for coverage: -cover.
ARG GO_BUILD_FLAGS=""
RUN CGO_ENABLED=0 go build $GO_BUILD_FLAGS -trimpath -ldflags="-s -w" -o /out/parcels .

# What the portal's pages run their models with: transformers.js, and ONNX
# Runtime's WebAssembly; TensorFlow.js (its ES module, and the source map it
# names); WebLLM (and its source map, which it names index.js.map), as
# portal-vendor's lockfile pins them. And the model
# library WebLLM runs the return reasons' model with (SmolLM2-135M's, of
# float32s), of WebLLM's prebuilt libraries' commit.
FROM node:24-alpine@sha256:da569d43a16b0fb87cfd57abdbf55e8bf7175a19683ebca4328bbddb68061a4c AS portal-vendor
WORKDIR /vendor
COPY portal-vendor/package.json portal-vendor/package-lock.json ./
RUN npm ci --ignore-scripts --no-audit --no-fund \
 && mkdir /out \
 && cp node_modules/@huggingface/transformers/dist/transformers.min.js /out/ \
 && cp node_modules/onnxruntime-web/dist/ort-wasm-simd-threaded*.mjs node_modules/onnxruntime-web/dist/ort-wasm-simd-threaded*.wasm /out/ \
 && cp node_modules/@tensorflow/tfjs/dist/tf.fesm.min.js node_modules/@tensorflow/tfjs/dist/tf.fesm.min.js.map /out/ \
 && cp node_modules/@mlc-ai/web-llm/lib/index.js /out/web-llm.js \
 && cp node_modules/@mlc-ai/web-llm/lib/index.js.map /out/index.js.map
# The model library is downloaded, and held to its SHA-256: the library of WebLLM's own model
# version (modelVersion in web-llm's lib/index.js: v0_2_87 for 0.2.89), as WebLLM loads no
# other. A download that fails is tried again: an ADD of its address is not, and a connection
# that dropped while it was read failed the whole build (CI's, twice).
RUN lib=SmolLM2-135M-Instruct-q4f32_1_cs1k-webgpu.wasm \
 && for attempt in 1 2 3 4 5; do \
      wget -q -T 60 -O "/out/$lib" \
        "https://raw.githubusercontent.com/mlc-ai/binary-mlc-llm-libs/146ed9cd4b4062e967b017fd2291f7106b50599f/web-llm-models/v0_2_87/base/$lib" \
        && break; \
      echo "the download of $lib failed (attempt $attempt of 5)" >&2; \
      sleep $((attempt * 3)); \
    done \
 && echo "bf87efeadf5ed3abca57a2503a44221f0935ec589532186c5b328512eeb0d697  /out/$lib" | sha256sum -c - \
 && chmod 644 "/out/$lib"

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=build /out/parcels /usr/local/bin/parcels
COPY --from=portal-vendor /out /usr/share/parcels/portal-vendor
ENV PARCELS_PORTAL_VENDOR=/usr/share/parcels/portal-vendor
EXPOSE 8400
ENTRYPOINT ["/usr/local/bin/parcels"]
