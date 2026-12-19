package cli

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneparams"
)

// budgetSculpt is a two-bone arm with a nail in its own material, sampled at resolution 256 (3 mm voxels) and decimated to 4000 triangles by its triangles key.
const budgetSculpt = `version: 1
name: arm
resolution: 256
triangles: 4000
smoothness: 0.02
color: '#d0b090'
materials:
  - name: nail
    color: '#f0e0e0'
    roughness: 0.3
bones:
  - name: upper
    head: [0, 0, 0]
    tail: [0, 0.3, 0]
  - name: lower
    parent: upper
    head: [0, 0.3, 0]
    tail: [0, 0.6, 0]
primitives:
  - shape: capsule
    a: [0, 0, 0]
    b: [0, 0.3, 0]
    radius: 0.05
    bone: upper
  - shape: capsule
    a: [0, 0.3, 0]
    b: [0, 0.6, 0]
    radius: 0.04
    radiusB: 0.03
    bone: lower
  - shape: ellipsoid
    pos: [0, 0.6, 0.025]
    radii: [0.015, 0.02, 0.006]
    material: nail
    bone: lower
`

// TestSculptTriangleBudget checks the triangle budget of a finely sampled sculpt: the file's triangles decimates the surface while it stays watertight and keeps its blended vertex colours, both materials and both bones' weights, -target-tris overrides it, -decimate replaces it, and the same file gives the same bytes twice.
func TestSculptTriangleBudget(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "arm.sculpt.yaml")
	writeFile(t, in, budgetSculpt)
	run := func(out string, flags ...string) sculptResult {
		t.Helper()
		args := append([]string{"sculpt", in, "-o", filepath.Join(dir, out), "-color-texture", "off", "-json"}, flags...)
		code, st, stderr := runCapture(t, args...)
		if code != ExitOK {
			t.Fatalf("kiln %s: exit %d, stdout=%s stderr=%s", strings.Join(args, " "), code, st, stderr)
		}
		var sr sculptResult
		decodeOne(t, st, &sr)
		return sr
	}

	sr := run("arm.glb")
	if sr.Resolution != 256 || sr.Voxel <= 0 || sr.Voxel > 0.004 {
		t.Errorf("resolution %d, voxel %v m, want 256 and about 3 mm", sr.Resolution, sr.Voxel)
	}
	if sr.Triangles > 4000 || sr.Triangles < 3600 || sr.SampledTriangles < 10*sr.Triangles {
		t.Errorf("triangles %d from %d sampled, want about 4000 from many more", sr.Triangles, sr.SampledTriangles)
	}
	if topo := sr.Topology["arm"]; !topo.Watertight {
		t.Errorf("topology = %+v, want the decimated mesh watertight", sr.Topology)
	}
	if !sr.VertexColors {
		t.Error("the decimated mesh lost its blended vertex colours")
	}
	sum := 0
	for _, m := range sr.Materials {
		if m.Triangles == 0 {
			t.Errorf("material %s has no triangles after decimation", m.Name)
		}
		sum += m.Triangles
	}
	if len(sr.Materials) != 2 || sum != sr.Triangles {
		t.Errorf("materials = %+v, want default and nail covering all %d triangles", sr.Materials, sr.Triangles)
	}
	if len(sr.Bones) != 2 || sr.Bones[0].InfluencedVertices == 0 || sr.Bones[1].InfluencedVertices == 0 || sr.MaxInfluences < 2 {
		t.Errorf("bones = %+v with at most %d influences, want both bones weighting vertices and blending at the elbow", sr.Bones, sr.MaxInfluences)
	}
	for _, d := range sr.Diagnostics {
		if d.Severity == diag.Error || d.Code == diag.CodeSculptThinFeature {
			t.Errorf("unexpected diagnostic %+v", d)
		}
	}

	again := run("arm2.glb")
	a, errA := os.ReadFile(filepath.Join(dir, "arm.glb"))
	b, errB := os.ReadFile(filepath.Join(dir, "arm2.glb"))
	if errA != nil || errB != nil || !bytes.Equal(a, b) || again.Triangles != sr.Triangles {
		t.Errorf("the same sculpt wrote different files (errors %v, %v)", errA, errB)
	}

	if o := run("over.glb", "-target-tris", "2000"); o.Triangles > 2000 || o.Triangles < 1800 {
		t.Errorf("-target-tris 2000 gave %d triangles", o.Triangles)
	}
	if h := run("half.glb", "-decimate", "0.5"); h.Triangles < h.SampledTriangles*4/10 || h.Triangles > h.SampledTriangles*6/10 {
		t.Errorf("-decimate 0.5 gave %d of %d triangles, want it to replace the file's triangles", h.Triangles, h.SampledTriangles)
	}
}

// TestSculptThinFeatureWarning checks that kiln sculpt warns about a primitive thinner than two voxels on its line when it comes out missing, and that the resolution flag is bounded by the new maximum.
func TestSculptThinFeatureWarning(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "head.sculpt.yaml")
	writeFile(t, in, `version: 1
name: head
primitives:
  - shape: sphere
    pos: [0, 0.15, 0]
    radius: 0.12
  - shape: sphere
    pos: [0.04, 0.2, 0.11]
    radius: 0.002
`)
	code, st, stderr := runCapture(t, "sculpt", in, "-o", filepath.Join(dir, "head.glb"), "-json")
	if code != ExitOK {
		t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
	}
	var sr sculptResult
	decodeOne(t, st, &sr)
	// The speck extracts nothing, so the thin warning stands and the speck is also buried.
	if len(sr.Diagnostics) != 2 || sr.Diagnostics[0].Code != diag.CodeSculptThinFeature || sr.Diagnostics[0].Severity != diag.Warning || sr.Diagnostics[0].Line != 7 || !strings.Contains(sr.Diagnostics[0].Fix, "set resolution to") ||
		sr.Diagnostics[1].Code != diag.CodeSculptPrimitiveBuried || sr.Diagnostics[1].Severity != diag.Info || sr.Diagnostics[1].Line != 7 {
		t.Errorf("diagnostics = %+v, want a sculpt-thin-feature warning naming a resolution and a sculpt-primitive-buried note, both on line 7", sr.Diagnostics)
	}
	if code, _, _ := runCapture(t, "sculpt", in, "-o", filepath.Join(dir, "x.glb"), "-resolution", "1025"); code != ExitUsage {
		t.Errorf("-resolution 1025: exit %d, want a usage error", code)
	}
}

// TestSculptVoxelReportedPrecisely checks that -json reports a sub-micrometre voxel to six significant digits instead of rounding it to 0.
func TestSculptVoxelReportedPrecisely(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "speck.sculpt.yaml")
	src := `version: 1
name: speck
primitives:
  - shape: sphere
    radius: 0.000005
`
	writeFile(t, in, src)
	code, st, stderr := runCapture(t, "sculpt", in, "-o", filepath.Join(dir, "speck.glb"), "-json")
	if code != ExitOK {
		t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
	}
	var sr sculptResult
	decodeOne(t, st, &sr)
	doc, ds := sceneparams.ParseSculpt(in, []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	if want := f.Voxel(); want >= 5e-7 || math.Abs(sr.Voxel-want) > 1e-5*want {
		t.Errorf("voxel %v m, want %v to six significant digits (and below 0.5 µm, which rounding to 1e-6 reported as 0)", sr.Voxel, want)
	}
}
