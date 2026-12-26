package clitests15

import (
	"flag"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// folderOrFile are the outputs whose usage quotes a folder and that take a file as well, in another mode or for another input.
var folderOrFile = []string{"billboard -o", "texture -o"}

// TestFolderOutputsRefuseFileNames gives every command and generator that writes a folder the name of a model, an image and a document for it: each is a usage error that says so, and no folder of that name is made.
func TestFolderOutputsRefuseFileNames(t *testing.T) {
	seen := 0
	check := func(name string, args []string, set *flag.FlagSet) {
		for _, o := range []string{"o", "out-dir"} {
			f := set.Lookup(o)
			if f == nil {
				continue
			}
			if kind, _ := flag.UnquoteUsage(f); kind != "dir" && kind != "directory" && kind != "folder" || slices.Contains(folderOrFile, name+" -"+o) {
				continue
			}
			seen++
			for _, out := range []string{"out.glb", "out.png", "out.json"} {
				if out == "out.png" && (strings.HasPrefix(name, "gen "+cligen.Tex) || name == "assets") {
					continue // the .png of a set of maps names the albedo, and assets thumb writes one
				}
				code, _, stderr := clitest1.RunCapture(t, append(slices.Clone(args), "-"+o, out)...)
				if code != clicore.ExitUsage || !strings.Contains(stderr, "must be a folder") {
					t.Errorf("kiln %s -%s %s: exit %d, %q; want a usage error", name, o, out, code, stderr)
				}
				if _, err := os.Stat(out); err == nil {
					t.Fatalf("kiln %s -%s %s made it", name, o, out)
				}
			}
		}
	}
	t.Chdir(t.TempDir())
	for _, c := range cliassetgraph.Commands {
		if c.Name != cligen.Command.Name {
			check(c.Name, []string{c.Name}, definedFlags(c))
		}
	}
	for i := range cligen.Catalog {
		g := &cligen.Catalog[i]
		check("gen "+g.Family+" "+g.Kind, []string{cligen.Command.Name, g.Family, g.Kind}, definedFlags(g.Named()))
	}
	if seen < 150 {
		t.Errorf("found %d outputs that are folders, want the 150 or more kiln has", seen)
	}
}
