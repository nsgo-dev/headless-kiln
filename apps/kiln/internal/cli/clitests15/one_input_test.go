package clitests15

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
)

// oneInputFlags are the flags besides the input that a command reading one image needs, for those that -o out.png alone does not run.
var oneInputFlags = map[string][]string{
	"cardfit":        {"-o", "out.json"},
	"rig2d":          {"-skeleton", "bones.yaml", "-o", "out"},
	"spritephysics":  {"-o", "out.json"},
	"spriteslice":    {"-o", "out.json"},
	"tex9slice":      {"-o", "out.png", "-width", "96", "-height", "48"},
	"texchannel":     {"-flip-y", "-o", "out.png"},
	"texchannelmix":  {"-preset", "swap-rb", "-o", "out.png"},
	"texcolorgrade":  {"-exposure", "0.5", "-o", "out.png"},
	"texcolorize":    {"-hue-shift", "90", "-o", "out.png"},
	"texgradientmap": {"-preset", "fire", "-o", "out.png"},
	"texhalftone":    {"-o", "out.png", "-cell-size", "6"},
	"texheightbake":  {"-out-dir", "out"},
	"texlevels":      {"-gamma", "1.2", "-o", "out.png"},
	"texlut":         {"-mode", "apply", "-preset", "teal-orange", "-o", "out.png"},
	"texmask":        {"-mode", "dilate", "-o", "out.png"},
	"texmip":         {"-out-dir", "out"},
	"texmotionvec":   {"-grid", "2x1", "-o", "out.png"},
	"texpaletteswap": {"-map", "#ff0000=#0066ff", "-o", "out.png"},
	"texrotate":      {"-angle", "90", "-o", "out.png"},
	"texslice":       {"-cols", "2", "-rows", "1", "-out-dir", "out"},
	"texspritelight": {"-out-dir", "out"},
	"texstats":       nil,
	"texunpack":      {"-out-dir", "out"},
}

// oneImageArg is a usage line's argument of a command that reads one image, such as <input.png>, [input-image] or <sheet.png|cards.glb>.
var oneImageArg = regexp.MustCompile(`^[<\[][a-z0-9-]*[.-](png|image)(\|[^ ]*)?[>\]]$`)

func definedFlags(c *cliassemble2.Command) *flag.FlagSet {
	set := cliassemble2.NewFlagSet(c, io.Discard)
	c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, set)
	return set
}

// oneInputRun runs kiln in a new directory holding in.png and bones.yaml, a skeleton of it for rig2d, which can guess none from a disc, and returns its exit code, its output and a hash of every file it left.
func oneInputRun(t *testing.T, args ...string) (code int, stderr, result string) {
	t.Helper()
	t.Chdir(t.TempDir())
	clikittest.WriteNRGBA(t, "in.png", clikittest.Sprite(64, 32, true))
	if err := os.WriteFile("bones.yaml", []byte("bones:\n- {name: root, head: [22, 17], tail: [34, 17]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	var b strings.Builder
	b.WriteString(stdout)
	if err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		fmt.Fprintf(&b, "\n%s %x", filepath.ToSlash(path), sha256.Sum256(data))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return code, stderr, b.String()
}

// TestOneImageCommandsTakeInBothWays runs every texture and sprite command that reads one image with the image as the argument and as -in: both write the same bytes, and giving it twice, two of them or none is a usage error.
func TestOneImageCommandsTakeInBothWays(t *testing.T) {
	seen := 0
	for _, c := range cliassetgraph.Commands {
		flags, listed := oneInputFlags[c.Name]
		if !listed && (!strings.HasPrefix(c.Name, "tex") && c.Name != "dilate" || !oneImageArg.MatchString(c.Args)) {
			continue
		}
		seen++
		t.Run(c.Name, func(t *testing.T) {
			if !oneImageArg.MatchString(c.Args) {
				t.Errorf("the usage line shows %q, want the one input image", c.Args)
			}
			if definedFlags(c).Lookup(clikit.InputFlag) == nil {
				t.Fatalf("no -%s flag; wrap its Define in clikit.OneInput", clikit.InputFlag)
			}
			if !listed {
				flags = []string{"-o", "out.png"}
			}
			run := func(in ...string) (int, string, string) {
				return oneInputRun(t, append(append([]string{c.Name}, in...), flags...)...)
			}
			code, stderr, asArg := run("in.png")
			if code != clicore.ExitOK {
				t.Fatalf("as the argument: exit %d, %s", code, stderr)
			}
			code, stderr, asFlag := run("-in", "in.png")
			if code != clicore.ExitOK || asFlag != asArg {
				t.Errorf("as -in: exit %d, %s\ngot  %s\nwant %s", code, stderr, asFlag, asArg)
			}
			for _, in := range [][]string{{"in.png", "-in", "in.png"}, {"in.png", "in.png"}} {
				if code, stderr, _ := run(in...); code != clicore.ExitUsage {
					t.Errorf("%q: exit %d, %s; want a usage error", in, code, stderr)
				}
			}
			if code, stderr, _ := run(); code != clicore.ExitUsage {
				t.Errorf("without an image: exit %d, %s; want a usage error", code, stderr)
			}
		})
	}
	if seen < 60 {
		t.Errorf("found %d commands that read one image, want the 60 or more kiln has", seen)
	}
}

// TestUsageLinesShowRequiredInputs holds every texture command's usage line to the files it cannot run without: a required file flag that is not an output is part of the line.
func TestUsageLinesShowRequiredInputs(t *testing.T) {
	for _, c := range cliassetgraph.Commands {
		if !strings.HasPrefix(c.Name, "tex") {
			continue
		}
		definedFlags(c).VisitAll(func(f *flag.Flag) {
			value, usage := flag.UnquoteUsage(f)
			if value != "file" || f.Name == "o" || !strings.Contains(usage, "(required)") {
				return
			}
			if !strings.Contains(c.Args+" ", "-"+f.Name+" ") {
				t.Errorf("kiln %s needs -%s, which its usage line %q does not show", c.Name, f.Name, c.Args)
			}
		})
	}
}
