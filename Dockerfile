# syntax=docker/dockerfile:1

FROM golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS golang

# gocv のバージョンに対応する OpenCV を使う (gocv v0.43.0 -> OpenCV 4.13.0)
FROM gocv/opencv:4.13.0@sha256:aa3ff9b79b042385a208728ad92f562f1006f7af871de47d0297560a9654903f AS base
# ベースイメージに入っているライブラリも実行イメージへコピーするため，更新しておく
RUN apt-get update \
    && apt-get upgrade -y \
    && apt-get install -y --no-install-recommends \
    libleptonica-dev \
    tesseract-ocr-eng \
    && rm -rf /var/lib/apt/lists/*

# Debian のパッケージは，細工された画像に対する修正を含まないうえ，
# 使用しない libcurl 経由で多数のライブラリに依存するため，自前でビルドする
FROM base AS tesseract
# 5.5.6
ADD https://github.com/tesseract-ocr/tesseract.git#fd17c671c51d6f752f5497345b8cd789297042a6 /src
RUN cmake -S /src -B /build \
    -D CMAKE_BUILD_TYPE=Release \
    -D CMAKE_INSTALL_PREFIX=/usr/local \
    -D BUILD_SHARED_LIBS=ON \
    -D BUILD_TRAINING_TOOLS=OFF \
    -D DISABLE_ARCHIVE=ON \
    -D DISABLE_CURL=ON \
    -D ENABLE_NATIVE=OFF \
    -D GRAPHICS_DISABLED=ON \
    && cmake --build /build -j "$(nproc)" \
    && DESTDIR=/out cmake --install /build

FROM base AS deps
COPY --from=tesseract /out /
# 同梱の Go は更新が遅いため差し替える
RUN ldconfig && rm -rf /usr/local/go
COPY --from=golang /usr/local/go /usr/local/go
WORKDIR /go/src/github.com/Fukkatsuso/sudoku-solver-app
ENV TESSDATA_PREFIX=/usr/share/tesseract-ocr/5/tessdata
# 使用する OpenCV モジュールだけをリンクする
# (既定では highgui や videoio も対象になり，GTK や FFmpeg に依存してしまう)
ENV GOFLAGS="-tags=customenv,gocv_specific_modules" \
    CGO_CPPFLAGS="-I/usr/local/include/opencv4" \
    CGO_CXXFLAGS="-O2 --std=c++11 -DNDEBUG" \
    CGO_LDFLAGS="-L/usr/local/lib -lopencv_imgcodecs -lopencv_imgproc -lopencv_core"
COPY go.* ./
RUN go mod download

FROM deps AS dev
RUN go install github.com/air-verse/air@v1.68.0
ENV PORT=8080
EXPOSE 8080
CMD [ "air", "--build.cmd", "go build -o ./tmp/main .", "--build.entrypoint", "./tmp/main" ]

FROM deps AS build
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /rootfs/app/server . \
    && cp -r web /rootfs/app/web
# 実行に必要な共有ライブラリと，脆弱性スキャナーが参照するパッケージ情報を集める
RUN <<'EOF'
#!/bin/bash
set -euo pipefail
libdir="/usr/lib/$(gcc -print-multiarch)"
status=/rootfs/var/lib/dpkg/status.d
mkdir -p "/rootfs$libdir" "$status"

ldd /rootfs/app/server | tee /tmp/ldd.txt
if grep -q 'not found' /tmp/ldd.txt; then exit 1; fi

awk '$2 == "=>" { print $3 }' /tmp/ldd.txt | while read -r lib; do
    real=$(realpath "$lib")
    # OpenCV と Tesseract は /usr/local にあり，パッケージに属さない
    pkg=$({ dpkg -S "$real" || dpkg -S "${real#/usr}"; } 2>/dev/null | head -n1 | cut -d: -f1 || true)
    case "$pkg" in
        # distroless/cc に含まれる
        libc6 | libgcc-s1 | libgomp1 | libssl3 | libstdc++6) continue ;;
        "") ;;
        *) dpkg-query -s "$pkg" > "$status/$pkg" ;;
    esac
    cp -L "$lib" "/rootfs$libdir/"
done

mkdir -p /rootfs/usr/share/tessdata
cp /usr/share/tesseract-ocr/5/tessdata/eng.traineddata /rootfs/usr/share/tessdata/
EOF

FROM build AS test
RUN go vet ./... && go test ./...

FROM gcr.io/distroless/cc-debian12:nonroot@sha256:9dac0a79194e45a7da0158a9c6da57b217585af0786db3845d1f0ec1a0dd182f AS release
COPY --from=build /rootfs /
WORKDIR /app
ENV PORT=8080 \
    TESSDATA_PREFIX=/usr/share/tessdata
EXPOSE 8080
USER nonroot:nonroot
CMD [ "/app/server" ]
