package clitests15

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// partlyRead are the commands that load a kind of model their usage line leaves out, and why it does.
var partlyRead = map[string]string{
	"decals": "writes a scene that names the level, which a scene can only do for a .glb, .gltf, .obj or .stl",
}

// TestUsageNamesTheModelsRead gives every command whose usage line is one model an .fbx, an .obj and a scene that hold none. A command that reads the kind says what is wrong with the file, and one that does not refuses its name, so the usage line names .fbx, .obj or scene.yaml exactly when the command reads it, or says model alone: a reader converts a file only for a command that needs it.
func TestUsageNamesTheModelsRead(t *testing.T) {
	t.Chdir(t.TempDir())
	kinds := []struct {
		ext    string
		causes []string
	}{{".fbx", []string{"not a binary FBX file"}}, {".obj", []string{"has no faces"}}, {".scene.yaml", []string{"want object, got the string", "cannot use !!str"}}}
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
			reads, named := slices.ContainsFunc(k.causes, func(cause string) bool { return strings.Contains(said, cause) }), strings.Contains(c.Args, strings.TrimPrefix(k.ext, "."))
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

// TestModelFlagsNameTheModelsRead gives the flags that take a second model an .fbx that holds none: as with the usage lines, a flag's help names .fbx exactly when the command reads it.
func TestModelFlagsNameTheModelsRead(t *testing.T) {
	t.Chdir(t.TempDir())
	run := func(args ...string) string {
		_, stdout, stderr := clitest1.RunCapture(t, args...)
		said, _, _ := strings.Cut(stdout+stderr, "\nusage: ")
		return said
	}
	if err := os.WriteFile("bad.fbx", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("gen", "mesh", "crate", "-o", "crate.glb")
	run("emitter", "-o", "sparks.json")
	for _, c := range []struct {
		flag, args string
	}{
		{"agent", "boids -agent bad.fbx -o o.glb"},
		{"low", "bakemaps crate.glb -low bad.fbx"},
		{"cage", "bakemaps crate.glb -low crate.glb -cage bad.fbx"},
		{"high", "cage crate.glb -high bad.fbx"},
		{"collide", "clothsim -collide bad.fbx -frames 2 -o o.glb"},
		{"from-mesh", "curve -from-mesh bad.fbx -o o.glb"},
		{"prototype", "instancer -prototype bad.fbx -count 3 -o o.json"},
		{"shrinkwrap", "mesh crate.glb -shrinkwrap bad.fbx -o o.glb"},
		{"target", "multires crate.glb -target bad.fbx -o o.glb"},
		{"collider", "particlebake -collider bad.fbx -out-dir o sparks.json"},
		{"instance", "scatter crate.glb -instance bad.fbx -o o.glb"},
		{"ground", "settle -ground bad.fbx -prop crate.glb -o o.glb"},
		{"prop", "settle -prop bad.fbx -o o.glb"},
		{"target", "surfacedeform crate.glb -target bad.fbx -morphs -o o.glb"},
		{"bake-3d", "texture -bake-3d bad.fbx -preset wood -o o"},
		{"from", "transfer crate.glb -from bad.fbx -o o.glb"},
		{"mesh", "vectorfield -curl 1 -mesh bad.fbx -o o.fga"},
	} {
		args := strings.Fields(c.args)
		said := run(args...)
		i := slices.IndexFunc(cliassetgraph.Commands, func(k *cliassemble2.Command) bool { return k.Name == args[0] })
		usage := definedFlags(cliassetgraph.Commands[i]).Lookup(c.flag).Usage
		reads, refuses, named := strings.Contains(said, "not a binary FBX file"), strings.Contains(said, "must end with"), strings.Contains(usage, ".fbx")
		if reads == refuses || reads != named {
			t.Errorf("kiln %s: %q; the help of -%s says %q", c.args, said, c.flag, usage)
		}
	}
}
