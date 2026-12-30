// Package solver は9x9の数独を解く
package solver

import (
	"context"
	"errors"
	"math/bits"
)

const (
	size    = 9
	allBits = 1<<size - 1
	// コンテキストを確認する間隔(探索ノード数)
	checkInterval = 1 << 10
)

// ErrNoSolution は解が存在しないことを表す
var ErrNoSolution = errors.New("This puzzle is not solvable")

type state struct {
	ctx   context.Context
	table [size][size]int
	// 使用済みの数字をビットで表す(数字nはビットn-1)
	rows, cols, blocks [size]uint
	nodes              int
}

// Solve は空きマスを0とした9x9の盤面を解き，新しい盤面を返す
// 解が複数あるときは，そのうちの1つを返す
// ctxが終了したら探索を打ち切り，ctx.Err()を返す
func Solve(ctx context.Context, table [][]int) ([][]int, error) {
	s := &state{ctx: ctx}
	if len(table) != size {
		return nil, errors.New("Table must be 9x9")
	}
	for r, row := range table {
		if len(row) != size {
			return nil, errors.New("Table must be 9x9")
		}
		for c, num := range row {
			if num == 0 {
				continue
			}
			if num < 0 || num > size {
				return nil, errors.New("Table must contain only 0 to 9")
			}
			bit := uint(1) << (num - 1)
			if s.candidates(r, c)&bit == 0 {
				return nil, ErrNoSolution
			}
			s.place(r, c, bit)
		}
	}

	solved, err := s.search()
	if err != nil {
		return nil, err
	}
	if !solved {
		return nil, ErrNoSolution
	}

	answer := make([][]int, size)
	for r := range answer {
		answer[r] = append([]int(nil), s.table[r][:]...)
	}
	return answer, nil
}

func block(r, c int) int {
	return r/3*3 + c/3
}

func (s *state) candidates(r, c int) uint {
	return allBits &^ (s.rows[r] | s.cols[c] | s.blocks[block(r, c)])
}

func (s *state) place(r, c int, bit uint) {
	s.table[r][c] = bits.TrailingZeros(bit) + 1
	s.rows[r] |= bit
	s.cols[c] |= bit
	s.blocks[block(r, c)] |= bit
}

func (s *state) remove(r, c int, bit uint) {
	s.table[r][c] = 0
	s.rows[r] &^= bit
	s.cols[c] &^= bit
	s.blocks[block(r, c)] &^= bit
}

// 1手の候補(どのマスにどの数字を置くか)
type move struct {
	row, col int
	bit      uint
}

// 次に試す手の一覧を返す
// 「あるマスに置ける数字」と「行・列・ブロック内で，ある数字を置けるマス」のうち，
// 選択肢が最も少ないものを選ぶ．空なら，その盤面からは解けない
func (s *state) nextMoves() (moves []move, solved bool) {
	solved = true
	least := size + 1
	var cands [size][size]uint
	for r := range size {
		for c := range size {
			if s.table[r][c] != 0 {
				continue
			}
			solved = false
			cands[r][c] = s.candidates(r, c)
			if n := bits.OnesCount(cands[r][c]); n < least {
				least = n
				moves = moves[:0]
				for b := cands[r][c]; b != 0; b &= b - 1 {
					moves = append(moves, move{r, c, b & -b})
				}
			}
		}
	}
	if solved || least <= 1 {
		return moves, solved
	}

	for unit := range 3 * size {
		used := s.usedIn(unit)
		for b := uint(allBits) &^ used; b != 0; b &= b - 1 {
			bit := b & -b
			var places [size]move
			n := 0
			for i := range size {
				r, c := cellIn(unit, i)
				if cands[r][c]&bit != 0 {
					places[n] = move{r, c, bit}
					n++
				}
			}
			if n < least {
				least = n
				moves = append(moves[:0], places[:n]...)
				if n <= 1 {
					return moves, false
				}
			}
		}
	}
	return moves, false
}

// unitは0-8が行，9-17が列，18-26がブロックを表す
func (s *state) usedIn(unit int) uint {
	switch i := unit % size; unit / size {
	case 0:
		return s.rows[i]
	case 1:
		return s.cols[i]
	default:
		return s.blocks[i]
	}
}

func cellIn(unit, i int) (row, col int) {
	switch u := unit % size; unit / size {
	case 0:
		return u, i
	case 1:
		return i, u
	default:
		return u/3*3 + i/3, u%3*3 + i%3
	}
}

func (s *state) search() (bool, error) {
	if s.nodes%checkInterval == 0 {
		if err := s.ctx.Err(); err != nil {
			return false, err
		}
	}
	s.nodes++

	moves, solved := s.nextMoves()
	if solved {
		return true, nil
	}
	for _, m := range moves {
		s.place(m.row, m.col, m.bit)
		if solved, err := s.search(); solved || err != nil {
			return solved, err
		}
		s.remove(m.row, m.col, m.bit)
	}
	return false, nil
}
