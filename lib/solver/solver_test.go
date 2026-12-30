package solver

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func parse(p string) [][]int {
	t := make([][]int, size)
	for r := range t {
		t[r] = make([]int, size)
		for c := range t[r] {
			if ch := p[r*size+c]; ch != '.' {
				t[r][c] = int(ch - '0')
			}
		}
	}
	return t
}

func checkAnswer(t *testing.T, problem, answer [][]int) {
	t.Helper()
	var rows, cols, blocks [size]uint
	for r := range size {
		for c := range size {
			num := answer[r][c]
			if num < 1 || num > size {
				t.Fatalf("(%d,%d) = %d", r, c, num)
			}
			if problem[r][c] != 0 && problem[r][c] != num {
				t.Fatalf("(%d,%d) was changed from %d to %d", r, c, problem[r][c], num)
			}
			bit := uint(1) << (num - 1)
			rows[r] |= bit
			cols[c] |= bit
			blocks[block(r, c)] |= bit
		}
	}
	for i := range size {
		if rows[i] != allBits || cols[i] != allBits || blocks[i] != allBits {
			t.Fatalf("invalid answer: %v", answer)
		}
	}
}

func TestSolve(t *testing.T) {
	tests := map[string]string{
		"easy":  "53..7....6..195....98....6.8...6...34..8.3..17...2...6.6....28....419..5....8..79",
		"hard":  "4.....8.5.3..........7......2.....6.....8.4......1.......6.3.7.5..2.....1.4......",
		"empty": strings.Repeat(".", size*size),
		// 左上から順に埋める方法では時間がかかる
		"anti brute force": "..............3.85..1.2.......5.7.....4...1...9.......5......73..2.1........4...9",
	}
	for name, p := range tests {
		t.Run(name, func(t *testing.T) {
			problem := parse(p)
			answer, err := Solve(context.Background(), problem)
			if err != nil {
				t.Fatal(err)
			}
			checkAnswer(t, problem, answer)
			if !reflect.DeepEqual(problem, parse(p)) {
				t.Error("input was modified")
			}
		})
	}
}

func TestSolveNoSolution(t *testing.T) {
	tests := map[string]string{
		"duplicated in row":   "55" + strings.Repeat(".", 79),
		"duplicated in col":   "5........5" + strings.Repeat(".", 71),
		"duplicated in block": "5.........5" + strings.Repeat(".", 70),
		"no candidates":       "12345678.........9" + strings.Repeat(".", 63),
		// 重複はなく，左上から順に埋める方法では現実的な時間で終わらない
		"slow to detect": ".....5.8....6.1.43..........1.5........1.6...3.......553.....61........4.........",
	}
	for name, p := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Solve(context.Background(), parse(p)); !errors.Is(err, ErrNoSolution) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestSolveCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Solve(ctx, parse(strings.Repeat(".", size*size))); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}

func TestSolveInvalidTable(t *testing.T) {
	short := parse(strings.Repeat(".", size*size))
	short[3] = short[3][:8]
	big := parse(strings.Repeat(".", size*size))
	big[0][0] = 10
	for name, table := range map[string][][]int{"nil": nil, "short row": short, "big number": big} {
		if _, err := Solve(context.Background(), table); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
