package clitests15

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// partlyRead are the commands that load a kind of model their usage line leaves out, and why it does.
var partlyRead = map[string]string{
	"decals": "writes a scene that names the level, which a scene can only do for a .glb, .gltf, .obj or .stl",
}

// TestUsageNamesTheModelsRead gives every command whose usage line is one model an .fbx and an .obj that hold no model. A command that reads the kind says what is wrong with the file, and one that does not refuses its name, so the usage line names .fbx or .obj exactly when the command reads it, or says model alone: a reader converts a file only for a command that needs it.
func TestUsageNamesTheModelsRead(t *testing.T) {
	t.Chdir(t.TempDir())
	kinds := []struct{ ext, cause string }{{".fbx", "not a binary FBX file"}, {".obj", "has no faces"}}
	for _, k := range kinds {
		if err := os.WriteFile("bad"+k.ext, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reached := map[string]int{}
	for _, c := range cliassetgraph.Commands {
		if !modelArg.MatchString(c.Args) || !strings.Contains(c.Args, ".glb") || partlyRead[c.Name] != "" {
			continue
		}
		set := definedFlags(c)
		var out []string
		if f := set.Lookup("o"); f != nil {
			if name := outNameFor(c, f); name != "" {
				out = []string{"-o", name}
			}
		} else if set.Lookup("out-dir") != nil {
			out = []string{"-out-dir", "out"}
		}
		for _, k := range kinds {
			args := slices.Concat([]string{c.Name, "bad" + k.ext}, out, badModelFlags[c.Name])
			_, stdout, stderr := clitest1.RunCapture(t, args...)
			said, _, _ := strings.Cut(stdout+stderr, "\nusage: ")
			line := "kiln " + strings.Join(args, " ")
			reads, named := strings.Contains(said, k.cause), strings.Contains(c.Args, k.ext)
			switch {
			case reads && !named:
				t.Errorf("%s reads the file, but the usage line %q does not name %s", line, c.Args, k.ext)
			case named && !reads && strings.Contains(said, "bad"+k.ext):
				t.Errorf("%s: %q; the usage line %q names %s", line, said, c.Args, k.ext)
			case reads:
				reached[k.ext]++
			}
		}
	}
	if reached[".fbx"] < 80 || reached[".obj"] < 100 {
		t.Errorf("the commands read %v bad models, want 80 or more .fbx and 100 or more .obj", reached)
	}
}
