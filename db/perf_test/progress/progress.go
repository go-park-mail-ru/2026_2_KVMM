// Package progress отображает прогресс длительных нагрузочных сценариев
package progress

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

type Bar struct {
	mu               sync.Mutex
	label            string
	total, completed int
	started, last    time.Time
	out              io.Writer
	terminal         bool
}

// New создаёт индикатор, который пишет в stderr, не затрагивая JSON
func New(label string, total int) *Bar {
	terminal := false
	if info, err := os.Stderr.Stat(); err == nil {
		terminal = info.Mode()&os.ModeCharDevice != 0
	}
	now := time.Now()
	b := &Bar{label: label, total: total, started: now, last: now, out: os.Stderr, terminal: terminal}
	b.render(false)
	return b
}

// Add отмечает завершённую задачу, включая завершившиеся ошибкой
func (b *Bar) Add() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.completed++
	interval := time.Second
	if !b.terminal {
		interval = 10 * time.Second
	}
	if time.Since(b.last) >= interval {
		b.render(false)
		b.last = time.Now()
	}
}

// Finish выводит окончательный результат этапа
func (b *Bar) Finish() { b.mu.Lock(); defer b.mu.Unlock(); b.render(true) }

func (b *Bar) render(final bool) {
	const width = 20
	filled := 0
	if b.total > 0 {
		filled = b.completed * width / b.total
	}
	if filled > width {
		filled = width
	}
	percent := 0.0
	if b.total > 0 {
		percent = 100 * float64(b.completed) / float64(b.total)
	}
	prefix, end := "", "\n"
	if b.terminal {
		prefix = "\r\033[2K"
		if !final {
			end = ""
		}
	}
	fmt.Fprintf(b.out, "%s%s [%s%s] %d/%d (%.1f%%), %s%s", prefix, b.label, strings.Repeat("#", filled), strings.Repeat("-", width-filled), b.completed, b.total, percent, time.Since(b.started).Round(time.Second), end)
}
