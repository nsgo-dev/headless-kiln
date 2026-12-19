package clitests13

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func examplePattern(name string) string {
	return filepath.Join("..", "..", "examples", "garments", name+".pattern.yaml")
}

// runGarment sews pattern round body and returns its report.
func runGarment(t *testing.T, pattern, body, out string, extra ...string) cliuv.GarmentResult {
	t.Helper()
	args := append([]string{"garment", pattern, "-body", body, "-o", out, "-json"}, extra...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	var doc cliuv.GarmentResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("kiln %s: exit %d %+v\n%s", strings.Join(args, " "), code, doc, stderr)
	}
	return doc
}

// TestGarmentEndToEnd sews the example T-shirt round Kiln's template body: the report holds the drape's guarantees, the GLB is byte for byte the same on a second run, every garment vertex is skinned with weights summing to 1, and posing an arm moves the seams' copies of a vertex together, so no seam tears.
func TestGarmentEndToEnd(t *testing.T) {
	dir := t.TempDir()
	body := filepath.Join(dir, "body.glb")
	clitest4.WriteTemplateBodyGLB(t, body)
	out := filepath.Join(dir, "tshirt.glb")
	doc := runGarment(t, examplePattern("tshirt"), body, out)
	if doc.Panels != 4 || doc.Seams != 10 || doc.Vertices == 0 || doc.Triangles == 0 || doc.Bytes == 0 {
		t.Fatalf("report counts: %+v", doc.Report)
	}
	if doc.MaxSeamGap >= 1e-3 || doc.MaxPenetration >= 0.004 || doc.MaxStretch < 1 || doc.MaxStretch > 1.25 {
		t.Errorf("drape: seam gap %g, penetration %g, stretch %g", doc.MaxSeamGap, doc.MaxPenetration, doc.MaxStretch)
	}
	if doc.Skin == nil || doc.Skin.Transferred == 0 || doc.Skin.Unmatched != 0 {
		t.Errorf("skin report %+v", doc.Skin)
	}
	first, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	again := filepath.Join(dir, "again.glb")
	runGarment(t, examplePattern("tshirt"), body, again)
	if second, err := os.ReadFile(again); err != nil || !bytes.Equal(first, second) {
		t.Errorf("a second run wrote different bytes (%v)", err)
	}

	sc, ds, err := climesh.LoadMeshInput(out)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("NSGo Game cannot load the garment: %v %v", err, ds)
	}
	var garment *scenemodel.Drawable
	for _, d := range sc.Built.Drawables {
		if d.Object == "tshirt" {
			garment = d
		}
	}
	if garment == nil || garment.Skin == nil || len(garment.Parts) != 4 {
		t.Fatalf("no skinned 4-part tshirt drawable in %d drawables", len(sc.Built.Drawables))
	}
	for _, p := range garment.Parts {
		if !scenecore2.PartSkinned(garment, &p) || !scenecore2.SkinLengthsMatch(&p) {
			t.Fatalf("part %q is not skinned", p.Material.Name)
		}
		for v, w := range p.Skin.Weights {
			if s := w.X + w.Y + w.Z + w.W; math.Abs(float64(s)-1) > 1e-5 {
				t.Fatalf("part %q vertex %d weights sum to %g", p.Material.Name, v, s)
			}
		}
	}

	rest := skinnedPositions(garment)
	posedArm := false
	for _, j := range garment.Skin.Joints {
		if j != nil && j.Name == "LeftUpperArm" {
			j.SetRotation(j.Local.Rot.Mul(math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, 0.7)))
			posedArm = true
		}
	}
	if !posedArm {
		t.Fatal("no LeftUpperArm joint in the garment's skin")
	}
	posed := skinnedPositions(garment)
	moved := 0.0
	copies := map[[3]float64][3]float64{}
	tears, shared := 0.0, 0
	for i, r := range rest {
		p := posed[i]
		moved = math.Max(moved, dist3(p, r))
		if q, ok := copies[r]; ok {
			shared++
			tears = math.Max(tears, dist3(p, q))
		} else {
			copies[r] = p
		}
	}
	if moved < 0.05 {
		t.Errorf("posing the left upper arm moved the sleeve only %g m", moved)
	}
	if shared == 0 || tears > 1e-4 {
		t.Errorf("posed seams: %d shared vertices, copies up to %g m apart", shared, tears)
	}
}

// skinnedPositions are every vertex of d's parts, in part order, at the skin's current pose; two vertices with the same bind position and weights land on exactly the same point.
func skinnedPositions(d *scenemodel.Drawable) [][3]float64 {
	jm := scenecore2.SkinRestJointMatrices(d.Skin)
	var out [][3]float64
	for _, p := range d.Parts {
		for v, lp := range p.Mesh.Positions {
			w := scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).TransformPoint(lp)
			out = append(out, [3]float64{float64(w.X), float64(w.Y), float64(w.Z)})
		}
	}
	return out
}

func dist3(a, b [3]float64) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

// TestGarmentRenderGolden renders the example skirt merged with the template body at 64 x 36.
func TestGarmentRenderGolden(t *testing.T) {
	dir := t.TempDir()
	body := filepath.Join(dir, "body.glb")
	clitest4.WriteTemplateBodyGLB(t, body)
	out := filepath.Join(dir, "skirt.glb")
	if doc := runGarment(t, examplePattern("skirt"), body, out, "-merge", "-edge", "4"); doc.Panels != 3 || doc.Seams != 6 || !doc.Merged {
		t.Fatalf("skirt report %+v", doc)
	}
	png := filepath.Join(dir, "skirt.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", out, "-size", "64x36", "-device", "cpu", "-o", png); code != clicore.ExitOK {
		t.Fatalf("render: exit %d\n%s", code, stderr)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "garment-skirt.png"), clitest2.DecodePNGFile(t, png), gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

// TestGarmentUsage checks the command's argument errors and that a bad pattern is a diagnostic, not a crash.
func TestGarmentUsage(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.pattern.yaml")
	if err := os.WriteFile(bad, []byte("version: 1\npanels: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		code int
	}{
		{[]string{"garment"}, clicore.ExitUsage},
		{[]string{"garment", "shirt.yaml", "-body", "b.glb"}, clicore.ExitUsage},
		{[]string{"garment", bad}, clicore.ExitUsage},
		{[]string{"garment", bad, "-body", "b.glb", "-o", "x.obj"}, clicore.ExitUsage},
		{[]string{"garment", bad, "-body", "b.glb", "-edge", "0"}, clicore.ExitUsage},
		{[]string{"garment", bad, "-body", "b.glb", "-o", filepath.Join(dir, "x.glb")}, clicore.ExitFailed},
	} {
		if code, _, stderr := clitest1.RunCapture(t, c.args...); code != c.code {
			t.Errorf("kiln %s: exit %d, want %d\n%s", strings.Join(c.args, " "), code, c.code, stderr)
		}
	}
}
