package clikit

import (
	"bytes"
	"flag"
	"io"
	"strings"
	"testing"
)

// TestWholeNumber gives a fraction to a flag that counts: the error ends in the flag as it can be written, and other mistakes stay as they are.
func TestWholeNumber(t *testing.T) {
	for _, c := range []struct{ arg, hint string }{
		{"-count=1.5", "-count 2"},
		{"-count=0.2", "-count 1"},
		{"-count=fast", ""},
		{"-fps=fast", ""},
		{"-fps=-1.5", "-fps -2"},
		{"-dist=far", ""},
	} {
		fs := flag.NewFlagSet("kiln probe", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.Int("fps", 12, "")
		fs.Int("count", 12, "")
		fs.Float64("dist", 1, "")
		_, err := ParseInterspersed(fs, []string{"x", c.arg})
		_, hint, _ := strings.Cut(err.Error(), "it takes a whole number: ")
		if hint != c.hint {
			t.Errorf("%s: %v, want the hint %q", c.arg, err, c.hint)
		}
	}
}

// TestFractionRate gives frame rates with a fraction: a whole one takes the nearest and says so, and one that is not keeps it.
func TestFractionRate(t *testing.T) {
	for _, c := range []struct {
		arg  string
		want int
		said bool
	}{{"7.5", 8, true}, {"29.97", 30, true}, {"0.2", 1, true}, {"24", 24, false}} {
		var out bytes.Buffer
		fs := flag.NewFlagSet("kiln probe", flag.ContinueOnError)
		fs.SetOutput(&out)
		n := fs.Int("fps", 12, "")
		if _, err := ParseInterspersed(fs, []string{"x", "-fps", c.arg}); err != nil || *n != c.want || (out.Len() > 0) != c.said {
			t.Errorf("-fps %s: %v, %d, said %q", c.arg, err, *n, out.String())
		}
	}
	joined := flag.NewFlagSet("kiln probe", flag.ContinueOnError)
	joined.SetOutput(io.Discard)
	n := joined.Int("fps", 0, "")
	if _, err := ParseInterspersed(joined, []string{"--fps=7.5", "x"}); err != nil || *n != 8 {
		t.Errorf("--fps=7.5: %v, %d", err, *n)
	}
	fs := flag.NewFlagSet("kiln probe", flag.ContinueOnError)
	x := fs.Float64("fps", 12, "")
	if _, err := ParseInterspersed(fs, []string{"-fps", "7.5"}); err != nil || *x != 7.5 {
		t.Errorf("a rate with decimals: %v, %g", err, *x)
	}
}
