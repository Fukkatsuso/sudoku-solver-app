package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const puzzle = "530070000600195000098000060800060003400803001700020006060000280000419005000080079"

func uploadRequest(t *testing.T, data []byte) *http.Request {
	t.Helper()
	body := new(bytes.Buffer)
	mw := multipart.NewWriter(body)
	part, err := mw.CreateFormFile("sudokuImage", "image")
	if err != nil {
		t.Fatal(err)
	}
	part.Write(data)
	mw.Close()
	r := httptest.NewRequest(http.MethodPost, "/api/analyze/image", body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	return r
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	buf := new(bytes.Buffer)
	if err := png.Encode(buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func whiteImage(w, h int) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	return img
}

func TestAnalyzeImage(t *testing.T) {
	data, err := os.ReadFile("testdata/sudoku.png")
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	imageToSudoku(w, uploadRequest(t, data))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body)
	}
	var res AnalyzeResponse
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	match := 0
	for i, c := range puzzle {
		if res.Table[i/9][i%9] == int(c-'0') {
			match++
		}
	}
	// OCRの結果は環境によってわずかに変わる
	if match < 70 {
		t.Errorf("matched %d/81 cells", match)
	}
}

func TestAnalyzeImageRejectsInvalidInput(t *testing.T) {
	line := whiteImage(300, 300)
	for x := 50; x < 250; x++ {
		line.SetGray(x, 150, color.Gray{})
	}
	valid := encodePNG(t, whiteImage(300, 300))

	tests := []struct {
		name string
		data []byte
		want int
	}{
		{"blank", valid, http.StatusUnprocessableEntity},
		{"1x1", encodePNG(t, whiteImage(1, 1)), http.StatusUnprocessableEntity},
		{"line", encodePNG(t, line), http.StatusUnprocessableEntity},
		{"too many pixels", encodePNG(t, whiteImage(6000, 6000)), http.StatusBadRequest},
		{"too long", encodePNG(t, whiteImage(maxImageSide+1, 1)), http.StatusBadRequest},
		{"truncated", valid[:len(valid)/2], http.StatusBadRequest},
		{"not an image", []byte("GIF89a"), http.StatusBadRequest},
		{"empty", nil, http.StatusBadRequest},
		{"too large", make([]byte, maxImageBytes+1), http.StatusRequestEntityTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			imageToSudoku(w, uploadRequest(t, tt.data))
			if w.Code != tt.want {
				t.Errorf("status = %d, want %d, body = %s", w.Code, tt.want, w.Body)
			}
		})
	}
}

func TestSolveSudoku(t *testing.T) {
	table := func(edit func([][]int)) string {
		tbl := table9x9()
		for i, c := range puzzle {
			tbl[i/9][i%9] = int(c - '0')
		}
		if edit != nil {
			edit(tbl)
		}
		b, err := json.Marshal(SolveRequest{Table: tbl})
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	tests := []struct {
		name string
		body string
		want int
	}{
		{"valid", table(nil), http.StatusOK},
		{"empty object", `{}`, http.StatusBadRequest},
		{"short table", `{"table":[[1]]}`, http.StatusBadRequest},
		{"short row", table(func(t [][]int) { t[8] = t[8][:8] }), http.StatusBadRequest},
		{"too big number", table(func(t [][]int) { t[0][2] = 10 }), http.StatusBadRequest},
		{"negative number", table(func(t [][]int) { t[0][2] = -1 }), http.StatusBadRequest},
		{"duplicated", table(func(t [][]int) { t[0][2] = 5 }), http.StatusBadRequest},
		// 重複はないが解が存在しない
		{"no solution", table(func(t [][]int) { t[0][2] = 1 }), http.StatusBadRequest},
		{"broken json", `{`, http.StatusBadRequest},
		{"too large", strings.Repeat(" ", maxJSONBytes+1), http.StatusRequestEntityTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			solveSudoku(w, httptest.NewRequest(http.MethodPost, "/api/solve/sudoku", strings.NewReader(tt.body)))
			if w.Code != tt.want {
				t.Errorf("status = %d, want %d, body = %s", w.Code, tt.want, w.Body)
			}
		})
	}
}

func TestSolveSudokuCanceled(t *testing.T) {
	b, err := json.Marshal(SolveRequest{Table: table9x9()})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/solve/sudoku", bytes.NewReader(b))
	solveSudoku(w, r.WithContext(ctx))
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, body = %s", w.Code, w.Body)
	}
}
