package clitests8

import (
	"flag"
	"io"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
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
