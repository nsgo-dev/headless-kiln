package clikit

import (
	"flag"
	"slices"
	"testing"
)

func TestSplitFlagWords(t *testing.T) {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	fs.String("size", "", "")
	fs.String("pos", "", "")
	fs.String("title", "", "")
	for _, c := range []struct{ in, want []string }{
		{[]string{"-size 640x480 -pos=1,2", "a.glb"}, []string{"-size", "640x480", "-pos=1,2", "a.glb"}},
		{[]string{"--size 640x480"}, []string{"--size", "640x480"}},
		{[]string{"-pos", "-3, 4, 5", "my model.glb"}, []string{"-pos", "-3, 4, 5", "my model.glb"}},
		{[]string{"-title=two words", "-nosuch 3"}, []string{"-title=two words", "-nosuch 3"}},
		{[]string{"--", "-size 3"}, []string{"--", "-size 3"}},
	} {
		if got := splitFlagWords(fs, c.in); !slices.Equal(got, c.want) {
			t.Errorf("%q: %q, want %q", c.in, got, c.want)
		}
	}
}
