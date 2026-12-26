//go:build !handler

package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
)

const (
	progressBarWidth = 24
	progressInterval = 100 * time.Millisecond
	progressMinWidth = 80 // a wrapped line can't be redrawn in place
)

// progressBar draws on one line how much has been written to it. It uses no
// escape codes, as not every Windows console has them turned on.
type progressBar struct {
	out         io.Writer
	label       string
	total, done int64 // total is -1 if unknown
	drawn       time.Time
}

// canShowProgress is false when output goes to a file or another program.
func canShowProgress(f *os.File) bool {
	if !term.IsTerminal(f.Fd()) {
		return false
	}
	width, _, err := term.GetSize(f.Fd())
	return err == nil && width >= progressMinWidth
}

func (b *progressBar) start(total int64) {
	b.total = total
	b.draw()
}

func (b *progressBar) Write(data []byte) (int, error) {
	b.done += int64(len(data))
	if time.Since(b.drawn) >= progressInterval {
		b.draw()
	}
	return len(data), nil
}

// finish leaves the bar as it ended, so a failure shows how far it got.
func (b *progressBar) finish() {
	b.draw()
	fmt.Fprintln(b.out)
}

func (b *progressBar) draw() {
	b.drawn = time.Now()
	const mb = 1e6
	if b.total <= 0 {
		fmt.Fprintf(b.out, "\r%s  %.1f MB", b.label, float64(b.done)/mb)
		return
	}
	part := min(float64(b.done)/float64(b.total), 1)
	full := int(part * progressBarWidth)
	fmt.Fprintf(b.out, "\r%s  %s%s  %3d%%  %.1f of %.1f MB", b.label,
		strings.Repeat("█", full), strings.Repeat("░", progressBarWidth-full),
		int(part*100), float64(b.done)/mb, float64(b.total)/mb)
}
