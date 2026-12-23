package animclipsel

import (
	"strings"
	"testing"
)

func TestOne(t *testing.T) {
	for _, c := range []struct {
		clips    []string
		selector string
		want     int
		err      string
	}{
		{nil, "", -1, ""},
		{nil, "walk", 0, "the model has no clips"},
		{[]string{"walk"}, "", 0, ""},
		{[]string{"walk", "run"}, "", 0, "2 clips (walk, run); name the one to use with -clip"},
		{[]string{"walk", "run"}, "run", 1, ""},
		{[]string{"walk", "run"}, "1", 1, ""},
		{[]string{"walk", ""}, "", 0, "(walk, #1)"},
		{[]string{"walk", "run"}, "jump", 0, `clip "jump" not found; the model's clips are walk, run`},
	} {
		got, err := One(c.clips, c.selector)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("One(%q, %q) err = %v, want one containing %q", c.clips, c.selector, err, c.err)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("One(%q, %q) = %d, %v, want %d", c.clips, c.selector, got, err, c.want)
		}
	}
}
