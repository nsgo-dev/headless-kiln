package clitests2

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestAssembleSculptBuildKeepsShapes checks that a sculpt part builds with its build settings as kiln sculpt builds the file with the same flags, decimated and baked, and that the assembled .glb keeps the sculpt's shapes as named morph targets on every primitive, as an .fbx and a .usda do; an .obj output warns that it leaves them out.
func TestAssembleSculptBuildKeepsShapes(t *testing.T) {
	dir := t.TempDir()
	clitest2.WriteFile(t, filepath.Join(dir, "face.sculpt.yaml"), clitest3.ShapesSculpt)
	clitest2.WriteFile(t, filepath.Join(dir, "hat.cad.yaml"), "version: 1\nname: hat\nunits: m\nparts:\n  - name: crown\n    primitive: cylinder\n    radius: 0.05\n    height: 0.03\n    segments: 12\n")
	asm := filepath.Join(dir, "face.assembly.yaml")
	clitest2.WriteFile(t, asm, `version: 1
name: face_rig
parts:
  - id: face
    sculpt: face.sculpt.yaml
    build: {targetTris: 1200, colorTexture: 256, normalMap: 256}
  - id: hat
    cad: hat.cad.yaml
    pos: [0, 0.24, 0]
`)
	names := []string{"blink", "jawOpen", "flat", "squint"}

	code, stdout, stderr := clitest1.RunCapture(t, "sculpt", filepath.Join(dir, "face.sculpt.yaml"), "-o", filepath.Join(dir, "face.glb"), "-target-tris", "1200", "-color-texture", "256", "-normal-map", "256", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, stdout, stderr)
	}
	var sr clicore.SculptResult
	clitest1.DecodeOne(t, stdout, &sr)

	out := filepath.Join(dir, "face_rig.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "assemble", asm, "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln assemble: exit %d, stdout=%s stderr=%s", code, stdout, stderr)
	}
	var ar cliassemble2.AssembleResult
	clitest1.DecodeOne(t, stdout, &ar)
	if len(ar.Parts) != 2 || ar.Parts[0].Kind != "sculpt" {
		t.Fatalf("parts %+v, want the sculpt face and the cad hat", ar.Parts)
	}
	if ar.Parts[0].Triangles != sr.Triangles || sr.Triangles > 1200 {
		t.Errorf("the face part has %d triangles, kiln sculpt -target-tris 1200 %d", ar.Parts[0].Triangles, sr.Triangles)
	}
	for _, d := range ar.Diagnostics {
		if d.Code == diag.CodeSculptShapeDropped {
			t.Errorf("a .glb assembly reports %s", d.String())
		}
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	var face *gltf.Mesh
	for i := range doc.Meshes {
		if len(doc.Meshes[i].Primitives) > 0 && len(doc.Meshes[i].Primitives[0].Targets) > 0 {
			if face != nil {
				t.Fatal("more than one mesh carries morph targets")
			}
			face = &doc.Meshes[i]
		}
	}
	if face == nil {
		t.Fatal("no mesh of the assembled .glb carries morph targets")
	}
	if tn := face.TargetNames(); !slices.Equal(tn, names) {
		t.Errorf("target names %v, want %v", tn, names)
	}
	baseTex, normalTex := false, false
	for pi, p := range face.Primitives {
		if len(p.Targets) != len(names) {
			t.Fatalf("primitive %d has %d targets, want %d", pi, len(p.Targets), len(names))
		}
		for ti, tg := range p.Targets {
			if len(tg.Positions) != len(p.Positions) {
				t.Fatalf("primitive %d target %s has %d position deltas for %d vertices", pi, names[ti], len(tg.Positions), len(p.Positions))
			}
		}
		if p.Material >= 0 {
			m := doc.Materials[p.Material]
			baseTex = baseTex || m.BaseColorTexture != nil
			normalTex = normalTex || m.NormalTexture != nil
		}
	}
	if !baseTex || !normalTex {
		t.Errorf("the face's materials have a base colour map %v and a normal map %v, want both baked", baseTex, normalTex)
	}

	code, stdout, stderr = clitest1.RunCapture(t, "assemble", asm, "-o", filepath.Join(dir, "face_rig.obj"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln assemble -o .obj: exit %d, stdout=%s stderr=%s", code, stdout, stderr)
	}
	clitest1.DecodeOne(t, stdout, &ar)
	dropped := 0
	for _, d := range ar.Diagnostics {
		if d.Code == diag.CodeSculptShapeDropped && d.Object == "face" {
			dropped++
		}
	}
	if dropped != 1 {
		t.Errorf("an .obj assembly reports %d %s warnings for the face, want 1", dropped, diag.CodeSculptShapeDropped)
	}

	// An .fbx keeps the shapes as BlendShapeChannels and USD as UsdSkel BlendShape prims, so neither warns.
	for _, c := range []struct {
		ext  string
		want func(name string) string
	}{
		{"fbx", func(n string) string { return n + "\x00\x01SubDeformer" }},
		{"usda", func(n string) string { return `def BlendShape "` + n + `"` }},
	} {
		path := filepath.Join(dir, "face_rig."+c.ext)
		code, stdout, stderr = clitest1.RunCapture(t, "assemble", asm, "-o", path, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("kiln assemble -o .%s: exit %d, stdout=%s stderr=%s", c.ext, code, stdout, stderr)
		}
		clitest1.DecodeOne(t, stdout, &ar)
		for _, d := range ar.Diagnostics {
			if d.Code == diag.CodeSculptShapeDropped {
				t.Errorf("an .%s assembly reports %s", c.ext, d.String())
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range names {
			if !strings.Contains(string(data), c.want(n)) {
				t.Errorf("the .%s output has no blend shape %q", c.ext, n)
			}
		}
	}
}

// TestParseAssemblyBuild checks that build takes a texture size as a number or a string, and is refused on a part that is not a sculpt and with settings kiln sculpt's flags refuse.
func TestParseAssemblyBuild(t *testing.T) {
	ok := "version: 1\nparts:\n  - id: body\n    sculpt: body.sculpt.yaml\n    build: {resolution: 96, smooth: 0, targetTris: 5000, colorTexture: 1024, normalMap: '1024', aoMap: auto, ormMap: off, aoStrength: 0.5, pose: rest}\n"
	doc, ds := sceneassembly.ParseAssembly("a.assembly.yaml", []byte(ok))
	if len(ds) > 0 {
		t.Fatalf("diagnostics %v", ds)
	}
	if b := doc.Parts[0].Build; b == nil || b.ColorTexture != "1024" || b.NormalMap != "1024" || b.Smooth == nil || *b.Smooth != 0 {
		t.Fatalf("build %+v", doc.Parts[0].Build)
	}
	o := clibakemaps.AssemblySculptOptions(doc.Parts[0])
	if o.Resolution != 96 || o.Smooth != 0 || o.TargetTris != 5000 || o.ColorTexture != "1024" || o.ORMMap != "off" || o.AOStrength != 0.5 || o.Pose != "rest" {
		t.Errorf("sculpt options %+v", o)
	}
	for _, c := range []struct{ build, want string }{
		{"    cad: hat.cad.yaml\n    build: {targetTris: 100}", "build is only supported on sculpt parts"},
		{"    sculpt: b.sculpt.yaml\n    build: {colorTexture: 1024, normalMap: 512}", "must be the same size"},
		{"    sculpt: b.sculpt.yaml\n    build: {normalMap: 100}", "normalMap must be auto, off or a power of two"},
		{"    sculpt: b.sculpt.yaml\n    build: {decimate: 0.5, targetTris: 100}", "cannot be used together"},
		{"    sculpt: b.sculpt.yaml\n    build: {resolution: 4}", "resolution must be between"},
		{"    sculpt: b.sculpt.yaml\n    build: {smooth: 60}", "smooth must be between"},
	} {
		_, ds := sceneassembly.ParseAssembly("a.assembly.yaml", []byte("version: 1\nparts:\n  - id: p\n"+c.build+"\n"))
		if len(ds) != 1 || !strings.Contains(ds[0].Message, c.want) {
			t.Errorf("%q: diagnostics %v, want one containing %q", c.build, ds, c.want)
		}
	}
}

// TestGoblinExampleAssembles checks that the goblin example builds from its sources on a clean checkout: the body is the sculpt, decimated to its build's targetTris and baked, with its 19-bone skeleton that the CAD gear attaches to.
func TestGoblinExampleAssembles(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the full goblin sculpt")
	}
	const goblin = "../../examples/goblin/goblin.assembly.yaml"
	out := filepath.Join(t.TempDir(), "goblin.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "assemble", goblin, "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln assemble: exit %d, stdout=%s stderr=%s", code, stdout, stderr)
	}
	var ar cliassemble2.AssembleResult
	clitest1.DecodeOne(t, stdout, &ar)
	for _, d := range ar.Diagnostics {
		if d.Severity != diag.Info {
			t.Errorf("%s", d.String())
		}
	}
	if len(ar.Parts) != 5 || ar.Parts[0].ID != "body" || ar.Parts[0].Kind != "sculpt" || !ar.Parts[0].Skinned {
		t.Fatalf("parts %+v, want the skinned sculpt body and four cad parts", ar.Parts)
	}
	if n := ar.Parts[0].Triangles; n > 68000 || n < 60000 {
		t.Errorf("the body has %d triangles, want its build's targetTris 68000", n)
	}
	if ar.Skins != 1 || ar.Joints != 19 || len(ar.Attachments) != 4 {
		t.Errorf("%d skins, %d joints and %d attachments, want 1, 19 and 4", ar.Skins, ar.Joints, len(ar.Attachments))
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	baked := map[string]bool{}
	for _, m := range doc.Materials {
		baked["base"] = baked["base"] || m.BaseColorTexture != nil
		baked["normal"] = baked["normal"] || m.NormalTexture != nil
		baked["occlusion"] = baked["occlusion"] || m.OcclusionTexture != nil
		baked["orm"] = baked["orm"] || m.MetallicRoughnessTexture != nil
	}
	if slices.Contains(slices.Collect(maps.Values(baked)), false) {
		t.Errorf("baked maps %v, want base colour, normal, occlusion and ORM", baked)
	}
}
