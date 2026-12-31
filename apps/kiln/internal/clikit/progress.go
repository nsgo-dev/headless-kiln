package clikit

import (
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/term"
)

// Progress tells on stderr how a command that makes many pictures gets on: line by line on a terminal, and elsewhere, as for an agent that pays for each line it reads, with one line once it is known that the rest takes a while.
type Progress struct {
	w     io.Writer
	cmd   string
	total int
	each  bool
	start time.Time
	now   func() time.Time
	told  bool
}

// NewProgress starts the clock for total pictures of kiln cmd. quiet, as with -json, says nothing.
func NewProgress(w io.Writer, cmd string, total int, quiet bool) *Progress {
	if quiet {
		w = io.Discard
	}
	f, ok := w.(*os.File)
	return &Progress{w: w, cmd: cmd, total: total, each: ok && term.IsTerminal(int(f.Fd())), start: time.Now(), now: time.Now}
}

// Done reports that done pictures are finished, the last of them described by the format and its arguments.
func (p *Progress) Done(done int, format string, args ...any) {
	if p.each {
		fmt.Fprintf(p.w, "kiln %s: %s\n", p.cmd, fmt.Sprintf(format, args...))
		return
	}
	spent := p.now().Sub(p.start)
	if p.told || done < 1 || spent < 2*time.Second {
		return
	}
	if left := spent / time.Duration(done) * time.Duration(p.total-done); left >= 5*time.Second {
		p.told = true
		fmt.Fprintf(p.w, "kiln %s: %d of %d done, about %.0f s left\n", p.cmd, done, p.total, left.Seconds())
	}
}
