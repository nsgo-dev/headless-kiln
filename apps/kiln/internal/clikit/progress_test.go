package clikit

import (
	"bytes"
	"testing"
	"time"
)

func TestProgressTellsOnce(t *testing.T) {
	var out bytes.Buffer
	p := NewProgress(&out, "frames", 100, false)
	at := p.start
	p.now = func() time.Time { return at }
	for i := range 100 {
		at = at.Add(500 * time.Millisecond)
		p.Done(i+1, "frame %d", i+1)
	}
	if got, want := out.String(), "kiln frames: 4 of 100 done, about 48 s left\n"; got != want {
		t.Errorf("a slow command printed %q, want %q", got, want)
	}

	out.Reset()
	p = NewProgress(&out, "frames", 5, false)
	at = p.start
	p.now = func() time.Time { return at }
	for i := range 5 {
		at = at.Add(time.Second)
		p.Done(i+1, "frame %d", i+1)
	}
	if out.Len() > 0 {
		t.Errorf("a quick command printed %q", out.String())
	}
}
