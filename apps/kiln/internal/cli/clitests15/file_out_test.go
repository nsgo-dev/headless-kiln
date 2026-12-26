package clitests15

import (
	"flag"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// TestFileOutputsCheckTheirName gives every flag of every command and mesh generator that writes a file a name the file cannot have: another extension, a folder and, for a document, the input. Each is a usage error before any work, and nothing is written.
func TestFileOutputsCheckTheirName(t *testing.T) {
	seen := 0
	run := func(t *testing.T, want string, args ...string) {
		t.Helper()
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage || !strings.Contains(stderr, want) {
			t.Errorf("kiln %s: exit %d, %q; want a usage error with %q", strings.Join(args, " "), code, stderr, want)
		}
	}
	check := func(name string, args []string, c *cliassemble2.Command) {
		set := definedFlags(c)
		kit := c.Kit(&cliassemble2.App{})
		set.VisitAll(func(f *flag.Flag) {
			if !clikit.WritesFile(f) {
				return
			}
			exts := clikit.OutExtsOf(kit, f)
			at := "kiln " + name + " -" + f.Name
			if len(exts) == 0 {
				t.Errorf("%s: %q names no extension the file has; name one, or give the command OutExts", at, f.Usage)
				return
			}
			seen++
			dir := t.TempDir()
			t.Chdir(dir)
			with := func(more ...string) []string { return append(slices.Clone(args), more...) }
			run(t, "must end with", with("-"+f.Name, "out.mp3")...)
			ext := exts[0]
			if err := os.Mkdir("folder"+ext, 0o755); err != nil {
				t.Fatal(err)
			}
			run(t, "is a folder", with("-"+f.Name, "folder"+ext)...)
			if f.Name == "o" && !strings.HasSuffix(ext, ".json") && !strings.HasSuffix(ext, ".yaml") || strings.Contains(f.Usage, "may be the") {
				return
			}
			in := "in" + ext
			if err := os.WriteFile(in, []byte("kept"), 0o644); err != nil {
				t.Fatal(err)
			}
			run(t, "is the input", with("-"+f.Name, in, in)...)
			if got, err := os.ReadFile(in); err != nil || string(got) != "kept" {
				t.Errorf("%s %s changed its input", at, in)
			}
			ents, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(ents) != 2 {
				t.Errorf("%s wrote something: %v", at, ents)
			}
		})
	}
	for _, c := range cliassetgraph.Commands {
		if c.Name != cligen.Command.Name {
			check(c.Name, []string{c.Name}, c)
		}
	}
	for i := range cligen.Catalog {
		if g := &cligen.Catalog[i]; g.Family != cligen.Tex {
			check("gen "+g.Family+" "+g.Kind, []string{cligen.Command.Name, g.Family, g.Kind}, g.Named())
		}
	}
	if seen < 1000 {
		t.Errorf("found %d outputs that are files, want the 1000 or more kiln has", seen)
	}
}
