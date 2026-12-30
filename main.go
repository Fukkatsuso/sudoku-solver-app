package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"image"
	"io"
	"net/http"
	"os"
	"path"
	"time"

	"github.com/Fukkatsuso/sudoku-solver-app/lib/ocr"
	"github.com/Fukkatsuso/sudoku-solver-app/lib/solver"
)

const (
	maxImageBytes  = 16 << 20   // アップロードするリクエスト全体の上限
	maxImagePixels = 25_000_000 // スマートフォンの24MPの写真が収まる大きさ
	maxImageSide   = 10_000
	maxJSONBytes   = 16 << 10

	solveTimeout = 5 * time.Second
)

// 画像の展開とOCRはメモリを多く使うため，1件ずつ処理する
var analyzeSem = make(chan struct{}, 1)

func table9x9() [][]int {
	t := make([][]int, 9)
	for i := range t {
		t[i] = make([]int, 9)
	}
	return t
}

func index(w http.ResponseWriter, r *http.Request) {
	tmpl := template.Must(template.ParseFiles("web/index.html"))
	if err := tmpl.Execute(w, nil); err != nil {
		fmt.Println("[Error]", err)
	}
}

// 読み込みに失敗した理由に応じたステータスコードを返す
func readErrorStatus(err error) int {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return http.StatusRequestEntityTooLarge
	}
	return http.StatusBadRequest
}

// 画像全体を展開する前に，ヘッダーの情報だけで形式と大きさを確認する
func validateImage(r io.Reader) error {
	config, format, err := image.DecodeConfig(r)
	if err != nil {
		return err
	}
	switch format {
	case "png", "jpeg":
	default:
		return fmt.Errorf("File format error: %s cannot be used", format)
	}
	if config.Width <= 0 || config.Height <= 0 ||
		config.Width > maxImageSide || config.Height > maxImageSide ||
		config.Width*config.Height > maxImagePixels {
		return fmt.Errorf("Image size error: %dx%d cannot be used", config.Width, config.Height)
	}
	return nil
}

type AnalyzeResponse struct {
	Table [][]int `json:"table"`
}

func imageToSudoku(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		err := fmt.Errorf("Request must be POST method")
		fmt.Println("[Error]", err)
		http.Error(w, err.Error(), http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxImageBytes)
	defer func() {
		if r.MultipartForm != nil {
			r.MultipartForm.RemoveAll()
		}
	}()
	file, _, err := r.FormFile("sudokuImage")
	if err != nil {
		fmt.Println("[Error]", err)
		http.Error(w, err.Error(), readErrorStatus(err))
		return
	}
	defer file.Close()

	if err := validateImage(file); err != nil {
		fmt.Println("[Error]", err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		fmt.Println("[Error]", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	select {
	case analyzeSem <- struct{}{}:
		defer func() { <-analyzeSem }()
	case <-r.Context().Done():
		return
	}

	// 数独画像を解析する
	img, _, err := image.Decode(file)
	if err != nil {
		fmt.Println("[Error]", err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	table := table9x9()
	// OCR_DEBUG_DIRが設定されているときだけ途中経過の画像を保存する
	debugDir := os.Getenv("OCR_DEBUG_DIR")
	if debugDir != "" {
		debugDir = path.Join(debugDir, fmt.Sprintf("%d", time.Now().UnixNano()))
	}
	if err := ocr.ImageToSudoku(img, table, debugDir); err != nil {
		fmt.Println("[Error]", err)
		status := http.StatusInternalServerError
		if errors.Is(err, ocr.ErrTableNotFound) {
			status = http.StatusUnprocessableEntity
		}
		http.Error(w, err.Error(), status)
		return
	}
	// 数独データを返す
	analyzeRes := AnalyzeResponse{
		Table: table,
	}
	res, err := json.Marshal(analyzeRes)
	if err != nil {
		fmt.Println("[Error]", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	fmt.Println("[Response]", string(res))
	w.Header().Set("Content-Type", "application/json")
	w.Write(res)
}

type SolveRequest struct {
	Table [][]int `json:"table"`
}

func (req SolveRequest) validate() error {
	if len(req.Table) != 9 {
		return fmt.Errorf("Table must be 9x9")
	}
	for _, row := range req.Table {
		if len(row) != 9 {
			return fmt.Errorf("Table must be 9x9")
		}
		for _, num := range row {
			if num < 0 || num > 9 {
				return fmt.Errorf("Table must contain only 0 to 9")
			}
		}
	}
	return nil
}

type SolveResponse struct {
	// Problem string `json:"problem"`
	// Answer  string `json:"answer"`
	Problem [][]int `json:"problem"`
	Answer  [][]int `json:"answer"`
}

func solveSudoku(w http.ResponseWriter, r *http.Request) {
	// 数独のJSONデータがPOSTで送られてくる
	if r.Method != "POST" {
		err := fmt.Errorf("Request must be POST method")
		fmt.Println("[Error]", err)
		http.Error(w, err.Error(), http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxJSONBytes))
	if err != nil {
		fmt.Println("[Error]", err)
		http.Error(w, err.Error(), readErrorStatus(err))
		return
	}
	var req SolveRequest
	if err := json.Unmarshal(body, &req); err != nil {
		fmt.Println("[Error]", err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := req.validate(); err != nil {
		fmt.Println("[Error]", err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	fmt.Println("[Request]", req)

	// 時間切れになるか，クライアントが切断したら打ち切る
	ctx, cancel := context.WithTimeout(r.Context(), solveTimeout)
	defer cancel()
	answer, err := solver.Solve(ctx, req.Table)
	if err != nil {
		fmt.Println("[Error]", err)
		status := http.StatusBadRequest
		if ctx.Err() != nil {
			status = http.StatusServiceUnavailable
		}
		http.Error(w, err.Error(), status)
		return
	}

	// 解いた結果を返す
	solveRes := SolveResponse{
		Problem: req.Table,
		Answer:  answer,
	}
	res, err := json.Marshal(solveRes)
	if err != nil {
		fmt.Println("[Error]", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	fmt.Println("[Response]", string(res))
	w.Header().Set("Content-Type", "application/json")
	w.Write(res)
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	fmt.Println("[Info]", "listen and serve on port:", port)

	http.Handle("/web/", http.StripPrefix("/web/", http.FileServer(http.Dir("web/"))))

	http.HandleFunc("/", index)
	http.HandleFunc("/api/analyze/image", imageToSudoku)
	http.HandleFunc("/api/solve/sudoku", solveSudoku)

	server := &http.Server{
		Addr:              ":" + port,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	if err := server.ListenAndServe(); err != nil {
		fmt.Println("[Error]", err)
		os.Exit(1)
	}
}
