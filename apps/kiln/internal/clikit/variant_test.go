package clikit_test

import (
	"flag"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// variantRun parses args with a generator of the styles own and plain, into which one of the styles worn and torn was merged, and says what ran.
func variantRun(args ...string) (ran string, fs *flag.FlagSet, err error) {
	merged := clikit.Variant{Values: []string{"worn", "torn"}, Command: &clikit.Command{Define: func(_ *clikit.IO, fs *flag.FlagSet) func([]string) error {
		style := fs.String("style", "worn", "cloth `style` (worn, torn)")
		repeat := fs.Int("repeat", 3, "`repeats` per edge (2..8)")
		wear := fs.Float64("wear", 0.5, "`wear` (0..1)")
		fs.Float64("bend", 0.5, "`bend` in (0.1..0.98]")
		fs.String("size", "", "`N|WxH` (16..64)")
		fray := fs.Int("fray", 7, "loose `threads`")
		return func([]string) error {
			ran = fmt.Sprintf("merged %s repeat=%d wear=%g fray=%d", *style, *repeat, *wear, *fray)
			return nil
		}
	}}}
	fs = flag.NewFlagSet("cloth", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	style := fs.String("style", "own", "cloth `style` (own, plain)")
	repeat := fs.Int("repeat", 1, "`repeats` per edge (1..16)")
	fs.Float64("wear", 0.5, "`wear` (0..1)")
	fs.Float64("bend", 0.5, "`bend` (0.15..1)")
	fs.String("size", "", "`N|WxH` (8..64)")
	fs.Int("width", 32, "`pixels`")
	fs.Int("shine", 0, "`shine`")
	run := clikit.TakeVariants(&clikit.IO{}, fs, "style", merged)
	if err := fs.Parse(args); err != nil {
		return "", fs, err
	}
	if did, err := run(fs.Args()); did {
		return ran, fs, err
	}
	return fmt.Sprintf("own %s repeat=%d", *style, *repeat), fs, nil
}

func TestTakeVariantsKeepsEachGeneratorsDefaults(t *testing.T) {
	for args, want := range map[string]string{
		"":                                    "own own repeat=1",
		"-style plain -repeat 2":              "own plain repeat=2",
		"-style worn":                         "merged worn repeat=3 wear=0.5 fray=7",
		"-style torn -repeat 1 -fray 2":       "merged torn repeat=1 wear=0.5 fray=2",
		"-repeat 4 -wear 0.25 -style  torn  ": "merged torn repeat=4 wear=0.25 fray=7",
	} {
		if got, _, err := variantRun(strings.Fields(args)...); err != nil || got != want {
			t.Errorf("%q ran %q, %v; want %q", args, got, err, want)
		}
	}
}

func TestTakeVariantsRejectsFlagsOfTheOtherGenerator(t *testing.T) {
	for args, want := range map[string]string{
		"-fray 2":              "-fray applies to -style worn or torn only",
		"-style worn -shine 2": "-shine does not apply to -style worn",
	} {
		if got, _, err := variantRun(strings.Fields(args)...); err == nil || err.Error() != want {
			t.Errorf("%q ran %q, %v; want the error %q", args, got, err, want)
		}
	}
}

func TestTakeVariantsSaysWhereUsageDiffers(t *testing.T) {
	_, fs, err := variantRun()
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"style":  "cloth `style` (own, plain), or worn or torn",
		"repeat": "`repeats` per edge (1..16); with -style worn or torn 2..8, default 3",
		"wear":   "`wear` (0..1)",
		"bend":   "`bend` (0.15..1); with -style worn or torn 0.1..0.98",
		"size":   "`N|WxH` (8..64); with -style worn or torn 16..64",
		"shine":  "`shine`",
		"fray":   "with -style worn or torn, loose `threads`",
	} {
		if got := fs.Lookup(name).Usage; got != want {
			t.Errorf("-%s: %q, want %q", name, got, want)
		}
	}
}

// TestTakeVariantsOfSeveralGenerators merges two generators into one that has none of their flags: each keeps its own default, a value of neither takes no flag of theirs, and the usage names the values a flag goes with, those with the same difference together.
func TestTakeVariantsOfSeveralGenerators(t *testing.T) {
	var ran string
	merged := func(repeat int, wear float64, styles ...string) clikit.Variant {
		return clikit.Variant{Values: styles, Command: &clikit.Command{Define: func(_ *clikit.IO, fs *flag.FlagSet) func([]string) error {
			style := fs.String("style", styles[0], "`style`")
			repeat := fs.Int("repeat", repeat, "`repeats` per edge (1..16)")
			wear := fs.Float64("wear", wear, "`wear` (0..1)")
			return func([]string) error {
				ran = fmt.Sprintf("%s repeat=%d wear=%g", *style, *repeat, *wear)
				return nil
			}
		}}}
	}
	run := func(args ...string) (*flag.FlagSet, error) {
		ran = "own"
		fs := flag.NewFlagSet("cloth", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.String("style", "own", "cloth `style` (own)")
		take := clikit.TakeVariants(&clikit.IO{}, fs, "style", merged(3, 0.5, "worn", "torn"), merged(3, 0.2, "aged"), merged(5, 0.2, "wet"))
		if err := fs.Parse(args); err != nil {
			return fs, err
		}
		_, err := take(fs.Args())
		return fs, err
	}
	for args, want := range map[string]string{
		"":                      "own",
		"-style torn":           "torn repeat=3 wear=0.5",
		"-style aged":           "aged repeat=3 wear=0.2",
		"-style wet":            "wet repeat=5 wear=0.2",
		"-style wet -repeat 3":  "wet repeat=3 wear=0.2",
		"-style aged -wear 0.5": "aged repeat=3 wear=0.5",
	} {
		if _, err := run(strings.Fields(args)...); err != nil || ran != want {
			t.Errorf("%q ran %q, %v; want %q", args, ran, err, want)
		}
	}
	fs, err := run("-wear", "0.5")
	if want := "-wear applies to -style worn, torn, aged or wet only"; err == nil || err.Error() != want {
		t.Errorf("-wear without a merged style: %v, want %q", err, want)
	}
	for name, want := range map[string]string{
		"style":  "cloth `style` (own), or worn, torn, aged or wet",
		"repeat": "with -style worn, torn or aged, `repeats` per edge (1..16); with -style wet default 5",
		"wear":   "with -style worn or torn, `wear` (0..1); with -style aged or wet default 0.2",
	} {
		if got := fs.Lookup(name).Usage; got != want {
			t.Errorf("-%s: %q, want %q", name, got, want)
		}
	}
}
