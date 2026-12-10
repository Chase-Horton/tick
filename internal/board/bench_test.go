package board_test

import (
	"os"
	"testing"
	"time"

	"github.com/Chase-Horton/tick/internal/board"
	"github.com/Chase-Horton/tick/internal/store"
	"github.com/Chase-Horton/tick/internal/theme"
)

// BenchmarkBoard renders the perf data set: TK_PERF_DIR=bin/perf-data (make perf writes it).
func BenchmarkBoard(b *testing.B) {
	dir := os.Getenv("TK_PERF_DIR")
	if dir == "" {
		b.Skip("TK_PERF_DIR not set")
	}
	s, err := store.Open(dir)
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.Local)
	th := theme.New("rich", "nerd", true)
	sn, err := s.Load()
	if err != nil {
		b.Fatal(err)
	}
	d := board.Build(sn, now, s.HasText)
	p := board.Painter{T: th, D: d}
	b.Run("load", func(b *testing.B) {
		for b.Loop() {
			s.Load()
		}
	})
	b.Run("build", func(b *testing.B) {
		for b.Loop() {
			board.Build(sn, now, s.HasText)
		}
	})
	b.Run("tree", func(b *testing.B) {
		for b.Loop() {
			p.Tree(board.Scope{}, 100)
		}
	})
	b.Run("agenda", func(b *testing.B) {
		for b.Loop() {
			p.Agenda(board.Scope{}, 100)
		}
	})
}
