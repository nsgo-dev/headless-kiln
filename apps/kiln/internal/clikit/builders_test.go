package clikit

import (
	"bytes"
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
		b := JoinBuilders(&IO{}, fs, Builder{Command: builder("a", 2, "leaves"), For: "-build a"}, Builder{Command: builder("b", 5, "crowns"), For: "-build b"})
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

// TestWithStyles holds a generator with the styles of a merged kind to the kind's own defaults, value types and flag names for them, and to its own for its other styles.
func TestWithStyles(t *testing.T) {
	var ran string
	report := func(a *IO, style string) error {
		_, err := fmt.Fprintf(a.Stdout, "{\n  \"style\": %q\n}\n", style)
		return err
	}
	base := &Command{Name: "ship", Define: func(a *IO, fs *flag.FlagSet) func([]string) error {
		style := fs.String("style", "war", "ship `style`: war or trade; kiln other makes others")
		height := fs.Float64("height", 2, "mast height in `metres`")
		open := fs.Int("open", 0, "`0` or 1")
		shields := fs.Bool("shields", true, "hang shields")
		color := fs.String("color", "red", "hull `color`")
		return func([]string) error {
			if *style != "war" && *style != "trade" {
				return Usagef("-style must be war or trade, got %q", *style)
			}
			ran = fmt.Sprintf("base %s height=%g open=%d shields=%t color=%s", *style, *height, *open, *shields, *color)
			return report(a, *style)
		}
	}}
	old := &Command{Name: "boat", Define: func(a *IO, fs *flag.FlagSet) func([]string) error {
		style := fs.String("style", "war", "boat `style`: war or karve")
		height := fs.Float64("height", 5, "mast height in `metres`")
		open := fs.Float64("open", 0.5, "opening `fraction`")
		shields := fs.Int("shields", 3, "shield `count`")
		oars := fs.Bool("oars", true, "add oars")
		return func([]string) error {
			ran = fmt.Sprintf("old %s height=%g open=%g shields=%d oars=%t", *style, *height, *open, *shields, *oars)
			return report(a, *style)
		}
	}}
	c := WithStyles(base, Builder{Command: old, Styles: [][2]string{{"rowed-war", "war"}, {"karve", "karve"}}, Flags: map[string]string{"shield-count": "shields"}})

	fs := flag.NewFlagSet("", flag.ContinueOnError)
	c.Define(&IO{}, fs)
	for name, want := range map[string]string{
		"style":        "ship `style`: war or trade; or rowed-war or karve; kiln other makes others",
		"height":       "mast height in `metres`; for -style rowed-war or karve: mast height in metres, default 5",
		"open":         "`0` or 1; for -style rowed-war or karve: opening fraction, default 0.5",
		"shields":      "hang shields; for -style war or trade",
		"shield-count": "shield `count`; for -style rowed-war or karve",
		"oars":         "add oars; for -style rowed-war or karve",
	} {
		if got := fs.Lookup(name).Usage; got != want {
			t.Errorf("-%s: usage %q, want %q", name, got, want)
		}
	}

	for _, x := range []struct {
		args              []string
		want, style, fail string
	}{
		{want: "base war height=2 open=0 shields=true color=red", style: "war"},
		{args: []string{"-style", "trade", "-height", "3", "-open", "1", "-shields=false", "-color", "blue"}, want: "base trade height=3 open=1 shields=false color=blue", style: "trade"},
		{args: []string{"-style", "rowed-war"}, want: "old war height=5 open=0.5 shields=3 oars=true", style: "rowed-war"},
		{args: []string{"-style", " Karve", "-height", "2", "-open", "0.25", "-shield-count", "7", "-oars=false"}, want: "old karve height=2 open=0.25 shields=7 oars=false", style: "karve"},
		{args: []string{"-style", "war", "-open", "0.25"}, fail: `invalid value "0.25" for flag -open: parse error`},
		{args: []string{"-style", "karve", "-color", "blue"}, fail: "-color is for -style war or trade, not for -style karve"},
		{args: []string{"-style", "karve", "-shields=false"}, fail: "-shields is for -style war or trade, not for -style karve"},
		{args: []string{"-oars"}, fail: "-oars is for -style rowed-war or karve, not for -style war"},
		{args: []string{"-style", "raft"}, fail: `-style must be war or trade, got "raft"; or -style rowed-war or karve`},
	} {
		ran = ""
		var out bytes.Buffer
		fs := flag.NewFlagSet("", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		run := c.Define(&IO{Stdout: &out}, fs)
		if err := fs.Parse(x.args); err != nil {
			t.Fatal(err)
		}
		err := run(fs.Args())
		if x.fail != "" {
			if _, ok := errors.AsType[*UsageError](err); !ok || err.Error() != x.fail || ran != "" {
				t.Errorf("%v: error %v, ran %q; want the usage error %q", x.args, err, ran, x.fail)
			}
			continue
		}
		if want := fmt.Sprintf("{\n  \"style\": %q\n}\n", x.style); err != nil || ran != x.want || out.String() != want {
			t.Errorf("%v: ran %q, %v, wrote %q; want %q and %q", x.args, ran, err, out.String(), x.want, want)
		}
	}
}
