package clitests15

import (
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// brickCrate writes crate.glb, a brick-textured brick.glb of it, whose factors are 1 and whose map holds no metal, and var.glb with two colour variants, in a new working directory.
func brickCrate(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	runOK(t, "gen", "mesh", "crate", "-o", "crate.glb")
	runOK(t, "texture", "-preset", "brick", "-tile-size", "0.5", "-size", "64", "-o", "brick.glb", "crate.glb")
	runOK(t, "matswap", "brick.glb", "-variant", "red", "-tint", "#ff4040", "-variant", "blue", "-tint", "#4040ff", "-o", "var.glb")
}

// TestExportedBrickIsNoMetal: a format without the metallic-roughness map gets the map's mean, not its factor of 1, so brick read back is rough and not metal. An .fbx keeps the roughness map itself.
func TestExportedBrickIsNoMetal(t *testing.T) {
	brickCrate(t)
	for _, format := range []string{"fbx", "obj", "dae"} {
		runOK(t, "export", "brick.glb", "-o", "brick."+format)
		runOK(t, "convert", "brick."+format, "-o", format+".glb")
		doc := clitest1.LoadDoc(t, format+".glb")
		if len(doc.Materials) == 0 {
			t.Fatalf("%s: no materials", format)
		}
		for _, m := range doc.Materials {
			if format == "fbx" {
				if m.MetallicFactor > 0.01 || m.MetallicRoughnessTexture == nil {
					t.Errorf("fbx: %s reads back with metallic %.2f and roughness map %v, want the brick's 0 and its map", m.Name, m.MetallicFactor, m.MetallicRoughnessTexture != nil)
				}
				continue
			}
			if m.MetallicFactor > 0.01 || m.RoughnessFactor < 0.5 || m.RoughnessFactor > 0.99 {
				t.Errorf("%s: %s reads back with metallic %.2f and roughness %.2f, want the brick's 0 and about 0.85", format, m.Name, m.MetallicFactor, m.RoughnessFactor)
			}
		}
	}
	mtl, err := os.ReadFile("brick.mtl")
	if err != nil || strings.Contains(string(mtl), "Pm 1") {
		t.Errorf("brick.mtl (%v):\n%s", err, mtl)
	}
	// A real metal keeps its metalness.
	runOK(t, "gen", "mesh", "barrel", "-o", "barrel.glb")
	runOK(t, "export", "barrel.glb", "-o", "barrel.fbx")
	runOK(t, "convert", "barrel.fbx", "-o", "barrel2.glb")
	metal := false
	for _, m := range clitest1.LoadDoc(t, "barrel2.glb").Materials {
		metal = metal || m.MetallicFactor > 0.8
	}
	if !metal {
		t.Error("the barrel's iron hoops lost their metalness in .fbx")
	}
}

// TestExportTellsWhatItDrops lists what each format leaves out of a model with variants, metal and several colours: a warning for what one expects the format to hold, an info line for the surface a format of shapes has no place for.
func TestExportTellsWhatItDrops(t *testing.T) {
	brickCrate(t)
	runOK(t, "gen", "mesh", "barrel", "-o", "barrel.glb")
	for _, tc := range []struct {
		in, out, severity, want string
	}{
		{"var.glb", "v.usdz", "warning", "red, blue"},
		{"var.glb", "v.fbx", "warning", "red, blue"},
		{"var.glb", "v.obj", "warning", "red, blue"},
		{"var.glb", "v.dae", "warning", "red, blue"},
		{"barrel.glb", "b.dae", "warning", "metalness of "},
		{"barrel.glb", "b.3mf", "info", "metalness and roughness of "},
		{"barrel.glb", "b.ply", "info", "metalness and roughness of "},
		{"barrel.glb", "b.stl", "info", "colours and materials of "},
	} {
		found := false
		ds := withCode(diagnosticsOf(t, "export", tc.in, "-o", tc.out), diag.CodeExportAttributeDropped)
		for _, d := range ds {
			found = found || strings.HasPrefix(d, tc.severity+": ") && strings.Contains(d, tc.want)
		}
		if !found {
			t.Errorf("%s -> %s: no %s about %q in %q", tc.in, tc.out, tc.severity, tc.want, ds)
		}
	}
	for _, tc := range [][]string{
		{"export", "var.glb", "-o", "v2.glb"},
		{"export", "var.glb", "-usd-variants", "-o", "v2.usda"},
	} {
		for _, d := range withCode(diagnosticsOf(t, tc...), diag.CodeExportAttributeDropped) {
			if strings.Contains(d, "variant") {
				t.Errorf("kiln %s: %s", strings.Join(tc, " "), d)
			}
		}
	}
	if doc := clitest1.LoadDoc(t, "v2.glb"); len(doc.Variants) != 2 {
		t.Errorf("v2.glb has the variants %v, want red and blue", doc.Variants)
	}
}

// TestExportTellsDroppedEvents: only a .glb holds clip events, so every other format says how many it leaves out, unless a sidecar takes them.
func TestExportTellsDroppedEvents(t *testing.T) {
	walk := walkingBody(t)
	for _, args := range [][]string{
		{"export", walk, "-o", "w.fbx"},
		{"export", walk, "-o", "w.dae"},
		{"export", walk, "-o", "w.usda"},
	} {
		ds := withCode(diagnosticsOf(t, args...), diag.CodeExportAnimDropped)
		if len(ds) != 1 || !strings.Contains(ds[0], "events of walk (2 in all)") {
			t.Errorf("kiln %s: %q, want one warning naming walk's 2 events", strings.Join(args, " "), ds)
		}
	}
	for _, args := range [][]string{
		{"export", walk, "-events-sidecar", "unity", "-o", "s.fbx"},
		{"export", walk, "-o", "w2.glb"},
	} {
		if ds := withCode(diagnosticsOf(t, args...), diag.CodeExportAnimDropped); len(ds) != 0 {
			t.Errorf("kiln %s: %q", strings.Join(args, " "), ds)
		}
	}
}

// TestHiddenNodesToldOnlyWhenLost: the stumps kiln dismember hides stay hidden and in the file through the .glb commands, which say nothing of it, while a format or edit that drops them names them.
func TestHiddenNodesToldOnlyWhenLost(t *testing.T) {
	walk := walkingBody(t)
	runOK(t, "dismember", walk, "-cuts", "RightLowerArm", "-o", "cut.glb")
	var hidden []string
	for _, n := range clitest1.LoadDoc(t, "cut.glb").Nodes {
		if n.Hidden {
			hidden = append(hidden, n.Name)
		}
	}
	if len(hidden) == 0 {
		t.Fatal("dismember hid no node")
	}
	about := func(ds []diag.Diagnostic) []string {
		var out []string
		for _, d := range ds {
			if strings.Contains(d.Message, "KHR_node_visibility") || strings.Contains(d.Message, "hidden node") {
				out = append(out, d.Code+": "+d.Message)
			}
		}
		return out
	}
	for _, args := range [][]string{
		{"inspect", "cut.glb"},
		{"glbopt", "cut.glb", "-o", "opt.glb"},
		{"render", "cut.glb", "-size", "24x24", "-device", "cpu", "-o", "r.png"},
	} {
		if ds := about(diagnosticsOf(t, args...)); len(ds) != 0 {
			t.Errorf("kiln %s: %q, want nothing said of nodes it keeps hidden", strings.Join(args, " "), ds)
		}
	}
	runOK(t, "pose", "cut.glb", "-o", "pose.glb")
	runOK(t, "softbody", "cut.glb", "-frames", "2", "-o", "soft.glb")
	runOK(t, "softbody", "cut.glb", "-frames", "2", "-format", "vat", "-o", "vat/soft.glb")
	for _, file := range []string{"opt.glb", "pose.glb", "soft.glb", "vat/soft.glb"} {
		kept := 0
		for _, n := range clitest1.LoadDoc(t, file).Nodes {
			if n.Hidden {
				kept++
			}
		}
		if kept != len(hidden) {
			t.Errorf("%s keeps %d of %d hidden nodes hidden", file, kept, len(hidden))
		}
	}
	for _, args := range [][]string{
		{"export", "cut.glb", "-o", "cut.fbx"},
		{"export", "cut.glb", "-o", "cut.obj"},
		{"merge", "cut.glb", "-o", "merged.glb"},
		{"swatch", "cut.glb", "-o", "swatch.glb"},
		{"array", "cut.glb", "-o", "array.glb"},
		{"remesh", "cut.glb", "-o", "remesh.glb"},
		{"voxelize", "cut.glb", "-resolution", "16", "-o", "voxels.glb"},
		{"split", "cut.glb", "-out-dir", "split"},
		{"parts", "filter", "cut.glb", "-keep", "body", "-o", "parts.glb"},
	} {
		if ds := about(diagnosticsOf(t, args...)); len(ds) == 0 {
			t.Errorf("kiln %s says nothing of the hidden nodes it drops", strings.Join(args, " "))
		}
	}
}

// TestShapeWithoutMaterialIsMatte: an .stl, or an .obj without a library, says nothing of its surface and converts to the plain matte one a .ply gets, not to glTF's default of full metal.
func TestShapeWithoutMaterialIsMatte(t *testing.T) {
	t.Chdir(t.TempDir())
	runOK(t, "gen", "mesh", "crate", "-o", "crate.glb")
	runOK(t, "export", "crate.glb", "-o", "s.stl")
	clitest1.WriteTestFile(t, "o.obj", "o tri\nv 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n")
	for _, in := range []string{"s.stl", "o.obj"} {
		for _, args := range [][]string{{"convert", in, "-o", in + ".glb"}, {"export", in, "-o", in + ".glb"}} {
			runOK(t, args...)
			doc := clitest1.LoadDoc(t, in+".glb")
			if len(doc.Materials) == 0 {
				t.Errorf("kiln %s: no material, which glTF reads as full metal", strings.Join(args, " "))
			}
			for _, m := range doc.Materials {
				if m.MetallicFactor != 0 || m.RoughnessFactor < 0.69 || m.RoughnessFactor > 0.71 || m.BaseColorFactor.X > 0.5 {
					t.Errorf("kiln %s: metallic %v roughness %v colour %v, want 0, 0.7 and a mid-grey", strings.Join(args, " "), m.MetallicFactor, m.RoughnessFactor, m.BaseColorFactor)
				}
			}
		}
	}
}

// TestAtlasTellsSmearedTiling: one copy of a repeating texture cannot repeat in an atlas, which atlas says for each material it happens to, and not with -mode rebake or for a model that does not repeat.
func TestAtlasTellsSmearedTiling(t *testing.T) {
	brickCrate(t)
	if ds := withCode(diagnosticsOf(t, "atlas", "brick.glb", "-size", "128", "-o", "a.glb"), diag.CodeAtlasTilingSmeared); len(ds) == 0 || !strings.Contains(ds[0], `"body"`) {
		t.Errorf("remapping a tiling model: %q, want a warning naming body", ds)
	}
	if ds := withCode(diagnosticsOf(t, "atlas", "brick.glb", "-mode", "rebake", "-size", "128", "-o", "b.glb"), diag.CodeAtlasTilingSmeared); len(ds) != 0 {
		t.Errorf("rebaking it: %q", ds)
	}
	if ds := withCode(diagnosticsOf(t, "atlas", "crate.glb", "-size", "128", "-o", "c.glb"), diag.CodeAtlasTilingSmeared); len(ds) != 0 {
		t.Errorf("a plain model: %q", ds)
	}
}
