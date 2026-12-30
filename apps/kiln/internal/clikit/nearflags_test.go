package clikit

import (
	"errors"
	"flag"
	"io"
	"testing"
)

// TestNearFlags checks what an unknown flag's error suggests: kiln's name for one other tools have, the flags it is a typo of, or the few that share a word with it, and nothing when no flag is close or many are.
func TestNearFlags(t *testing.T) {
	for _, c := range []struct{ arg, hint, one string }{
		{"-cam-target", "did you mean -look-at?", "look-at"},
		{"-resolutoin", "did you mean -resolution?", "resolution"},
		{"-shadow", "the flags named like it: -fog-shadow-samples, -shadow-res", ""},
		{"-glare", "", ""},
		{"-bogus", "", ""},
		{"-o", "", ""},
	} {
		fs := flag.NewFlagSet("kiln probe", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		for _, name := range []string{"look-at", "cam-pos", "resolution", "shadow-res", "fog-shadow-samples", "glare-angle", "glare-size", "glare-streaks", "glare-threshold"} {
			fs.String(name, "", "")
		}
		err := renamedFlag(fs, fs.Parse([]string{c.arg, "x"}))
		r, ok := errors.AsType[*RenamedFlagError](err)
		if !ok {
			r = &RenamedFlagError{}
		}
		if r.Hint != c.hint || r.New != c.one {
			t.Errorf("%s: suggested %q naming %q; want %q naming %q", c.arg, r.Hint, r.New, c.hint, c.one)
		}
	}
}
