package clitests8

import (
	"flag"
	"io"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
)

// TestFlagUsagePlaceholders holds every flag's usage text to what the flag package reads from it: the first backquoted word names the value, so a boolean flag, which takes none, quotes nothing, and any other flag quotes at most that one word, since every later backquote reaches kiln help and the reference as a literal one.
func TestFlagUsagePlaceholders(t *testing.T) {
	cmds := cliassetgraph.Commands[:len(cliassetgraph.Commands):len(cliassetgraph.Commands)]
	for _, g := range cligen.Catalog {
		cmds = append(cmds, g.Named())
	}
	for _, c := range cmds {
		fs := flag.NewFlagSet("kiln "+c.Name, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
		fs.VisitAll(func(f *flag.Flag) {
			n := strings.Count(f.Usage, "`")
			if b, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && b.IsBoolFlag() {
				if n != 0 {
					t.Errorf("kiln %s -%s is a boolean flag, so its usage quotes no placeholder: %q", c.Name, f.Name, f.Usage)
				}
				return
			}
			if n != 0 && n != 2 {
				t.Errorf("kiln %s -%s quotes %d backquotes in its usage, want one quoted placeholder at most: %q", c.Name, f.Name, n, f.Usage)
			}
		})
	}
}

// TestSizeFlagsTakeN holds every flag that reads a clicore.Size, and every other -size of a width and height, to the placeholder N|WxH, so -size 512 means 512x512 on every command, as kiln texture and kiln gen tex read it.
func TestSizeFlagsTakeN(t *testing.T) {
	cmds := cliassetgraph.Commands[:len(cliassetgraph.Commands):len(cliassetgraph.Commands)]
	for _, g := range cligen.Catalog {
		cmds = append(cmds, g.Named())
	}
	sizes := 0
	for _, c := range cmds {
		fs := flag.NewFlagSet("kiln "+c.Name, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
		fs.VisitAll(func(f *flag.Flag) {
			name, _ := flag.UnquoteUsage(f)
			_, isSize := f.Value.(*clicore.Size)
			if !isSize && (f.Name != "size" || !strings.Contains(name, "WxH") || strings.Contains(name, "WxHx")) {
				return
			}
			sizes++
			if name != "N|WxH" {
				t.Errorf("kiln %s -%s names its value %q, want N|WxH", c.Name, f.Name, name)
			}
		})
	}
	if sizes < 30 {
		t.Errorf("found %d size flags, want the 30 or more kiln has", sizes)
	}
	var s clicore.Size
	if err := s.Set("48"); err != nil || s != (clicore.Size{W: 48, H: 48}) {
		t.Errorf("Size.Set(\"48\") = %+v, %v; want 48x48", s, err)
	}
}
