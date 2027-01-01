package clikit

import (
	"flag"
	"io"
	"strings"
	"testing"
)

// TestWholeNumber gives a fraction to a flag that counts: the error ends in the flag as it can be written, and other mistakes stay as they are.
func TestWholeNumber(t *testing.T) {
	for _, c := range []struct{ arg, hint string }{
		{"-fps=1.5", "-fps 2"},
		{"-fps=0.2", "-fps 1"},
		{"-fps=fast", ""},
		{"-dist=far", ""},
	} {
		fs := flag.NewFlagSet("kiln probe", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.Int("fps", 12, "")
		fs.Float64("dist", 1, "")
		_, err := ParseInterspersed(fs, []string{"x", c.arg})
		_, hint, _ := strings.Cut(err.Error(), "it takes a whole number: ")
		if hint != c.hint {
			t.Errorf("%s: %v, want the hint %q", c.arg, err, c.hint)
		}
	}
}
