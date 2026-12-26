package clitests15

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// modelTools are the tools that make .glb bytes and convert them to the format of -o (clikit.IO.ModelOut), with arguments that make each one do its work on a crate.
var modelTools = map[string][]string{
	"gridfill":      nil,
	"meshalign":     nil,
	"meshbridge":    nil,
	"meshdecimate":  {"-ratio", "0.5"},
	"meshdirtskirt": nil,
	"meshdouble":    nil,
	"meshexplode":   nil,
	"meshextrude":   nil,
	"meshflatten":   nil,
	"meshflip":      nil,
	"meshground":    nil,
	"meshjitter":    nil,
	"meshoutline":   nil,
	"meshshadow":    nil,
	"meshskinfix":   nil,
	"meshskirt":     nil,
	"meshsubmesh":   nil,
	"meshtangent":   nil,
	"meshtransform": {"-scale", "2"},
	"meshuvtile":    nil,
	"split":         nil,
	"weld":          nil,
}

// glbTools are the tools whose -o takes a .glb alone, since no other format holds what they make.
var glbTools = []string{"meshclean", "meshboundsfix", "meshinst", "meshquantize", "meshsculpt", "meshstrip", "meshcache"}

// TestModelToolsWriteTheirOutFormat runs every tool of modelTools into folders that do not exist yet: a .glb, an .obj that is one, and an .fbx kiln reads back, while an extension kiln writes no mesh to exits 2 and writes nothing. Every other mesh command with an output model is in glbTools, which refuse any other extension.
func TestModelToolsWriteTheirOutFormat(t *testing.T) {
	dir := t.TempDir()
	crate := filepath.Join(dir, "crate.glb")
	if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "crate", "-o", crate); code != clicore.ExitOK {
		t.Fatal(stderr)
	}
	for name, flags := range modelTools {
		t.Run(name, func(t *testing.T) {
			in := crate
			switch name {
			case "meshskinfix":
				in = filepath.Join(clitest3.ClipRig(t), "rig.glb")
			case "meshbridge", "gridfill":
				in = filepath.Join(t.TempDir(), "open.glb")
				clitest4.MbrgCLIWriteTwoRingsGLB(t, in, 12)
			}
			run := func(file string) (int, string, string) {
				return clitest1.RunCapture(t, slices.Concat([]string{name, in, "-o", file, "-json"}, flags)...)
			}
			out := filepath.Join(t.TempDir(), "new", "dir")
			for _, c := range []struct {
				file string
				is   func(b []byte) bool
			}{
				{"m.glb", func(b []byte) bool { return bytes.HasPrefix(b, []byte("glTF")) }},
				{"m.obj", func(b []byte) bool { return bytes.Contains(b, []byte("\nv ")) && bytes.Contains(b, []byte("\nf ")) }},
				{"m.fbx", func(b []byte) bool { return bytes.HasPrefix(b, []byte("Kaydara FBX Binary")) }},
			} {
				file := filepath.Join(out, c.file)
				code, stdout, stderr := run(file)
				var doc struct {
					Output      string            `json:"output"`
					Sidecars    []string          `json:"sidecars"`
					Diagnostics []diag.Diagnostic `json:"diagnostics"`
				}
				if err := json.Unmarshal([]byte(stdout), &doc); err != nil || code != clicore.ExitOK {
					t.Fatalf("%s: exit %d, %v\n%s%s", c.file, code, err, stdout, stderr)
				}
				b, err := os.ReadFile(file)
				if err != nil || !c.is(b) {
					t.Errorf("%s: not a %s file: %v, %q", c.file, filepath.Ext(c.file), err, b[:min(len(b), 40)])
				}
				if doc.Output != file {
					t.Errorf("%s: output %q", c.file, doc.Output)
				}
				for _, s := range doc.Sidecars {
					if _, err := os.Stat(s); err != nil || filepath.Dir(s) != out {
						t.Errorf("%s: sidecar %s: %v", c.file, s, err)
					}
				}
				if strings.Contains(stdout, "kiln-model-") {
					t.Errorf("%s: names the temporary .glb:\n%s", c.file, stdout)
				}
			}
			png := filepath.Join(out, "m.png")
			if code, _, stderr := run(png); code != clicore.ExitUsage || !strings.Contains(stderr, "-o") || !strings.Contains(stderr, ".glb, .obj") {
				t.Errorf("m.png: exit %d, %s", code, stderr)
			}
			if _, err := os.Stat(png); err == nil {
				t.Error("m.png was written")
			}
		})
	}
	names := newCommandNames()
	for _, c := range cliassetgraph.Commands {
		f := names.sets[c.Name].Lookup("o")
		if f == nil || !strings.HasPrefix(c.Name, "mesh") || strings.Contains(f.Usage, ".fbx") || strings.Contains(f.Usage, "JSON") || strings.Contains(f.Usage, "`png`") {
			continue
		}
		if !slices.Contains(glbTools, c.Name) {
			t.Errorf("%s writes a model (-o: %s) and is in neither modelTools nor glbTools", c.Name, f.Usage)
			continue
		}
		file := filepath.Join(dir, c.Name+".png")
		args := []string{c.Name, crate, "-o", file}
		if c.Name == "meshcache" {
			args = []string{c.Name, "apply", crate, "-cache", "x.pc2", "-o", file}
		}
		code, _, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, "-o") || !strings.Contains(stderr, ".glb") {
			t.Errorf("%s -o x.png: exit %d, %s", c.Name, code, stderr)
		}
		if _, err := os.Stat(file); err == nil {
			t.Errorf("%s wrote %s", c.Name, file)
		}
	}
}

// TestMeshGeneratorsRefuseOtherFormats runs every mesh generator with an -o no .glb belongs in: it exits 2 before anything is written.
func TestMeshGeneratorsRefuseOtherFormats(t *testing.T) {
	dir := t.TempDir()
	for i := range cligen.Catalog {
		g := &cligen.Catalog[i]
		if g.Family != cligen.Mesh {
			continue
		}
		for _, ext := range []string{".png", ".obj", ""} {
			if slices.Contains(g.Command.OutExts, ext) {
				continue
			}
			code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", g.Kind, "-o", filepath.Join(dir, g.Kind+ext))
			if code != clicore.ExitUsage || !strings.Contains(stderr, "must end with .glb") {
				t.Errorf("gen mesh %s -o x%s: exit %d, %s", g.Kind, ext, code, stderr)
			}
		}
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) > 0 {
		t.Errorf("the generators wrote %v, %v", left, err)
	}
}

// TestOutputFoldersAreCreated runs the commands that once failed on a missing output folder.
func TestOutputFoldersAreCreated(t *testing.T) {
	dir := t.TempDir()
	crate := filepath.Join(dir, "crate.glb")
	if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "crate", "-o", crate); code != clicore.ExitOK {
		t.Fatal(stderr)
	}
	runs := map[string][]string{
		"convert":      {"convert", crate},
		"hull":         {"hull", crate},
		"vbake":        {"vbake", crate},
		"meshanalysis": {"meshanalysis", crate},
	}
	for _, k := range []string{"bomb", "dragonstatue", "firehydrant", "magicmirror", "satellitedish", "steamengine"} {
		runs[k] = []string{"gen", "mesh", k}
	}
	for name, args := range runs {
		out := filepath.Join(dir, name, "new", "out.glb")
		if name == "meshanalysis" {
			out = filepath.Join(dir, name, "new", "heat.png")
		}
		if code, _, stderr := clitest1.RunCapture(t, append(args, "-o", out)...); code != clicore.ExitOK {
			t.Errorf("%s: exit %d, %s", name, code, stderr)
		} else if _, err := os.Stat(out); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
