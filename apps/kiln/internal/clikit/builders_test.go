package clikit

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"testing"
)

// TestJoinBuilders holds each builder to its own defaults, the flags given and the ones the generator sets for it, and a flag of another builder to a usage error that names whose it is.
func TestJoinBuilders(t *testing.T) {
	var ran string
	builder := func(name string, height float64, own string) *Command {
		return &Command{Name: name, Define: func(_ *IO, fs *flag.FlagSet) func([]string) error {
			h := fs.Float64("height", height, "height in `metres`")
			lit := fs.Bool("lit", true, "light it")
			extra := fs.Int(own, 3, "count `N`")
			style := fs.String("style", "", "`style`")
			return func([]string) error {
				set := false
				fs.Visit(func(f *flag.Flag) { set = set || f.Name == "height" })
				ran = fmt.Sprintf("%s height=%g set=%t lit=%t %s=%d style=%s", name, *h, set, *lit, own, *extra, *style)
				return nil
			}
		}}
	}
	run := func(i int, args ...string) error {
		t.Helper()
		ran = ""
		fs := flag.NewFlagSet("kiln gen mesh thing", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.String("style", "round", "outer `style`")
		b := JoinBuilders(&IO{}, fs, Builder{builder("a", 2, "leaves"), "-build a"}, Builder{builder("b", 5, "crowns"), "-build b"})
		if got, want := fs.Lookup("crowns").Usage, "count `N`; for -build b"; got != want {
			t.Errorf("usage %q, want %q", got, want)
		}
		if got, want := fs.Lookup("height").Usage, "height in `metres`"; got != want {
			t.Errorf("usage %q, want %q", got, want)
		}
		if err := fs.Parse(args); err != nil {
			t.Fatal(err)
		}
		return b.Run(i, "-style round", map[string]string{"style": "inner"}, fs.Args())
	}
	for _, c := range []struct {
		i    int
		args []string
		want string
	}{
		{0, nil, "a height=2 set=false lit=true leaves=3 style=inner"},
		{1, nil, "b height=5 set=false lit=true crowns=3 style=inner"},
		{1, []string{"-height", "2", "-lit=false", "-crowns", "7", "-style", "x"}, "b height=2 set=true lit=false crowns=7 style=inner"},
	} {
		if err := run(c.i, c.args...); err != nil || ran != c.want {
			t.Errorf("builder %d %v: ran %q, %v; want %q", c.i, c.args, ran, err, c.want)
		}
	}
	err := run(1, "-leaves", "4")
	var usage *UsageError
	if !errors.As(err, &usage) || err.Error() != "-leaves is for -build a, not for -style round" || ran != "" {
		t.Errorf("error %v, ran %q", err, ran)
	}
}
