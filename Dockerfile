FROM golang:1.27.5-bookworm AS golang

# gocv のバージョンに対応する OpenCV を使う (gocv v0.43.0 -> OpenCV 4.13.0)
FROM gocv/opencv:4.13.0 AS deps
# 同梱の Go は更新が遅いため差し替える
RUN rm -rf /usr/local/go
COPY --from=golang /usr/local/go /usr/local/go
WORKDIR /go/src/github.com/Fukkatsuso/sudoku-solver-app
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
    tesseract-ocr \
    tesseract-ocr-eng \
    libtesseract-dev \
    && rm -rf /var/lib/apt/lists/*
COPY go.* ./
RUN go mod download
ENV PORT=8080
EXPOSE 8080

FROM deps AS dev
RUN go install github.com/air-verse/air@v1.68.0
CMD [ "air", "--build.cmd", "go build -o ./tmp/main .", "--build.entrypoint", "./tmp/main" ]

FROM deps AS release
COPY . .
RUN go build -o server main.go
CMD [ "./server" ]
