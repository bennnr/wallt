FROM alpine:3.22 AS whisper

ARG WHISPER_COMMIT=4da27c41cebadb3cbbcd2563e9c7cbc8d84bdcad
ARG WHISPER_MODEL_SHA256=422f1ae452ade6f30a004d7e5c6a43195e4433bc370bf23fac9cc591f01a8898

RUN apk add --no-cache ca-certificates git cmake make g++ \
    && git clone https://github.com/ggml-org/whisper.cpp /whisper \
    && cd /whisper \
    && git checkout ${WHISPER_COMMIT} \
    && cmake -B build -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF \
         -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_SERVER=OFF \
    && cmake --build build -j2 --target whisper-cli \
    && wget -qO /whisper/ggml-base-q5_1.bin \
         "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-base-q5_1.bin" \
    && echo "${WHISPER_MODEL_SHA256}  /whisper/ggml-base-q5_1.bin" | sha256sum -c -

FROM golang:1.26-alpine AS build

WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/wallt-bot .

FROM alpine:3.22

RUN apk add --no-cache \
        ca-certificates \
        tzdata \
        tesseract-ocr \
        tesseract-ocr-data-eng \
        tesseract-ocr-data-ind \
        ffmpeg \
        libstdc++ \
        libgomp \
    && addgroup -S wallt \
    && adduser -S -G wallt wallt

ENV TZ=Asia/Jakarta \
    HOME=/tmp

COPY --from=build /out/wallt-bot /usr/local/bin/wallt-bot
COPY --from=whisper /whisper/build/bin/whisper-cli /usr/local/bin/whisper-cli
COPY --from=whisper /whisper/ggml-base-q5_1.bin /opt/whisper/ggml-base-q5_1.bin

USER wallt
ENTRYPOINT ["/usr/local/bin/wallt-bot"]
