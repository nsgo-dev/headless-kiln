package clitests14

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// runLodgen generates the mesh kind and runs kiln lodgen on it with args.
func runLodgen(t *testing.T, kind string, args ...string) cliuv.LodgenResult {
	t.Helper()
	dir := t.TempDir()
	model := filepath.Join(dir, kind+".glb")
	if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", kind, "-o", model); code != clicore.ExitOK {
		t.Fatalf("kiln gen mesh %s: exit %d\n%s", kind, code, stderr)
	}
	args = append([]string{"lodgen", model, "-out-dir", filepath.Join(dir, "lod"), "-json"}, args...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	if code != clicore.ExitOK {
		t.Fatalf("kiln %v: exit %d\n%s", args, code, stderr)
	}
	var doc cliuv.LodgenResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("kiln %v: %v\n%s", args, err, stdout)
	}
	return doc
}

func withCode(ds []diag.Diagnostic, code string) []diag.Diagnostic {
	return slices.DeleteFunc(slices.Clone(ds), func(d diag.Diagnostic) bool { return d.Code != code })
}

// legWidths cuts the triangles the .glb at path draws with the material whose name contains material at height y, and returns the width in X and Z of the cut in each quadrant of the ground.
func legWidths(t *testing.T, path, material string, y float32) map[[2]bool][2]float32 {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	inf := float32(math.Inf(1))
	bounds := map[[2]bool][4]float32{}
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			if p.Material < 0 || !strings.Contains(doc.Materials[p.Material].Name, material) {
				continue
			}
			for i := 0; i+2 < len(p.Indices); i += 3 {
				for k := range 3 {
					a, b := p.Positions[p.Indices[i+k]], p.Positions[p.Indices[i+(k+1)%3]]
					if (a.Y-y)*(b.Y-y) >= 0 {
						continue
					}
					f := (y - a.Y) / (b.Y - a.Y)
					x, z := a.X+f*(b.X-a.X), a.Z+f*(b.Z-a.Z)
					key := [2]bool{x > 0, z > 0}
					q, ok := bounds[key]
					if !ok {
						q = [4]float32{inf, -inf, inf, -inf}
					}
					bounds[key] = [4]float32{min(q[0], x), max(q[1], x), min(q[2], z), max(q[3], z)}
				}
			}
		}
	}
	out := map[[2]bool][2]float32{}
	for key, q := range bounds {
		out[key] = [2]float32{q[1] - q[0], q[3] - q[2]}
	}
	return out
}

// TestLodgenKeepsLegsThick decimates a war drum, whose stand has few of its triangles and whose tacks have most of them: the four legs keep at least 80% of their thickness at LOD1 and LOD2, and the levels still meet their ratios.
func TestLodgenKeepsLegsThick(t *testing.T) {
	doc := runLodgen(t, "wardrum")
	if len(doc.Levels) != 4 {
		t.Fatalf("%d levels, want 4", len(doc.Levels))
	}
	for _, y := range []float32{0.25, 0.35, 0.55} {
		source := legWidths(t, doc.Levels[0].File, "stand", y)
		if len(source) != 4 {
			t.Fatalf("the cut at %g meets %d legs, want 4", y, len(source))
		}
		for _, lv := range doc.Levels[1:3] {
			got := legWidths(t, lv.File, "stand", y)
			for key, want := range source {
				for axis := range 2 {
					if got[key][axis] < 0.8*want[axis] {
						t.Errorf("LOD%d at height %g: a leg is %.4f wide of %.4f along axis %d", lv.Level, y, got[key][axis], want[axis], axis)
					}
				}
			}
		}
	}
	for _, lv := range doc.Levels[1:3] {
		if lv.Triangles > lv.TargetTriangles {
			t.Errorf("LOD%d has %d triangles of the %d asked", lv.Level, lv.Triangles, lv.TargetTriangles)
		}
	}
	// LOD3 asks for about the 4 triangles every separate tack keeps, which is out of reach: the other parts keep their shape rather than make up for the tacks, so it lands above its ratio.
	if lv := doc.Levels[3]; lv.Triangles > lv.TargetTriangles*5/4 {
		t.Errorf("LOD3 has %d triangles of the %d asked", lv.Triangles, lv.TargetTriangles)
	}
	for _, d := range withCode(doc.Diagnostics, diag.CodeLODTargetMissed) {
		if !strings.HasPrefix(d.Message, "LOD3") {
			t.Errorf("a level misses its ratio: %s", d.Message)
		}
	}
	for _, d := range withCode(doc.Diagnostics, diag.CodeLODThinPart) {
		if strings.HasPrefix(d.Message, "LOD1") || strings.HasPrefix(d.Message, "LOD2") {
			t.Errorf("warns of legs that kept their thickness: %s", d.Message)
		}
	}
}

// TestLodgenWarnsOfCloseLevels holds kiln lodgen to warning in -json exactly of the coarser levels that switch in within 15% of the level before them. Which levels do depends on rounding, so TestLodgenClose in cliuv covers the warning itself.
func TestLodgenWarnsOfCloseLevels(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"levels at the hoops' floor", []string{"-ratios", "1,0.45,0.16,0.14"}},
		{"spread ratios", []string{"-ratios", "1,0.5,0.1"}},
		{"card below the last level", []string{"-ratios", "1,0.5", "-far-lod", "quad", "-far-size", "16"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := runLodgen(t, "barrel", tc.args...)
			close := 0
			for i := 2; i < len(doc.Levels); i++ {
				if doc.Levels[i].ScreenSize >= 0.85*doc.Levels[i-1].ScreenSize {
					close++
				}
			}
			got := withCode(doc.Diagnostics, diag.CodeLODLevelsClose)
			if len(got) != close {
				t.Errorf("%d warnings for %d close levels of %+v: %+v", len(got), close, doc.Levels, got)
			}
		})
	}
}

// TestLodgenLiesAsCloseAsOneRatio holds a level of a barrel, whose thin hoops take the triangles its staves need when every part lies equally close, to the deviation one ratio for every part gives: lodgen keeps that split where it is the closer one.
func TestLodgenLiesAsCloseAsOneRatio(t *testing.T) {
	lv := runLodgen(t, "barrel", "-ratios", "1,0.45")
	sc, err := scenespline.LoadDeformMesh(lv.Levels[0].File)
	if err != nil {
		t.Fatal(err)
	}
	source := scenemesh.CaptureSurface(sc.Built)
	if _, err := scenemeshops.ApplyMeshModifiers(sc.Built, scenemesh.MeshProcessOptions{DecimateRatio: 0.45}); err != nil {
		t.Fatal(err)
	}
	one := source.Deviation(sc.Built, math3d.Mat4Identity()).Max
	if one <= 0 {
		t.Fatal("one ratio for every part leaves the barrel as it was")
	}
	if got := lv.Levels[1].MaxError; got > 1.3*one {
		t.Errorf("LOD1 lies up to %.5f m from LOD0, and one ratio for every part up to %.5f m", got, one)
	}
}

// TestLodgenReliefHint checks that lodgen bakes the relief a rock's coarsest level would lose, says how to when told not to, and does neither for a boxy crate.
func TestLodgenReliefHint(t *testing.T) {
	dir := t.TempDir()
	lodgen := func(kind string, args ...string) string {
		model := filepath.Join(dir, kind+".glb")
		if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", kind, "-hd", "-o", model); code != clicore.ExitOK {
			t.Fatalf("kiln gen mesh %s: exit %d\n%s", kind, code, stderr)
		}
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"lodgen", model, "-ratios", "1,0.3,0.05", "-out-dir", filepath.Join(dir, kind)}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln lodgen %s: exit %d\n%s", kind, code, stderr)
		}
		return stdout
	}
	const hint = "-material-lod "
	out := lodgen("rock")
	if !strings.Contains(out, "relief and colour are baked") || !strings.Contains(out, "px atlas)") {
		t.Errorf("a rock's relief is not baked:\n%s", out)
	}
	if again := lodgen("rock"); again != out {
		t.Errorf("a second run differs:\n%s\n%s", out, again)
	}
	if out := lodgen("rock", "-material-lod", "none"); !strings.Contains(out, hint) || strings.Contains(out, "atlas)") {
		t.Errorf("-material-lod none bakes a rock, or has no hint:\n%s", out)
	}
	if out := lodgen("rock", "-material-lod", "1:256"); strings.Contains(out, hint) {
		t.Errorf("a hint for baked levels:\n%s", out)
	}
	if out := lodgen("crate"); strings.Contains(out, hint) {
		t.Errorf("a hint for a crate:\n%s", out)
	}
}
