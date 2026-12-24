package clitests14

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

// cpuMasks opens one render session of s, size pixels square, on the CPU for the rest of the test and returns a function that renders it through a camera and returns the opaque mask.
func cpuMasks(t *testing.T, s *sceneclothedit1.Scene, size int) func(*scene3d.Camera) []bool {
	t.Helper()
	sess, err := renderanime.NewSession(s.Built, clitest4.CPURenderOptions(size, size))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sess.Close() })
	return func(cam *scene3d.Camera) []bool {
		img, _, err := sess.Frame(cam)
		if err != nil {
			t.Fatal(err)
		}
		mask, _ := clitest4.OpaqueMask(img)
		return mask
	}
}

// treeImpostor is a tree baked by kiln billboard -mode octahedral with its -shader wgsl, drawn in NSGo Game, next to the tree itself.
type treeImpostor struct {
	impostor, direct *sceneclothedit1.Scene
	center           math3d.Vec3
	radius           float32
	out              string
	// views are four baked views low enough that a raised camera looks across the canopy, and next each one's neighbour in the grid.
	views, next []math3d.Vec3
}

// bakeTreeImpostor bakes kiln tree's default tree into an 8x8 hemisphere impostor, its atlas atlas pixels square, on the CPU and loads it, drawn through the material kiln billboard writes, and the tree as NSGo Game scenes.
func bakeTreeImpostor(t *testing.T, atlas int) treeImpostor {
	t.Helper()
	dir := t.TempDir()
	model := filepath.Join(dir, "tree.glb")
	if code, _, stderr := clitest1.RunCapture(t, "tree", "-o", model); code != clicore.ExitOK {
		t.Fatalf("tree failed (%d): %s", code, stderr)
	}
	out := filepath.Join(dir, "impostor")
	if code, _, stderr := clitest1.RunCapture(t, "billboard", "-mode", "octahedral", "-grid", "8", "-atlas-size", strconv.Itoa(atlas), "-device", "cpu", "-shader", "wgsl", "-mesh", filepath.Join(out, "card.glb"), "-o", out, model); code != clicore.ExitOK {
		t.Fatalf("billboard failed (%d): %s", code, stderr)
	}
	var m mediatexdelight.ImpostorManifest
	raw, err := os.ReadFile(filepath.Join(out, "impostor.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	c := m.BoundingSphere.Center
	tr := treeImpostor{
		impostor: clitest4.LoadBillboardScene(t, filepath.Join(out, "card-only.scene.yaml"), clitest4.BillboardSceneYAML("card.glb", climesh.ImpostorMaterialFile, 2*m.BoundingSphere.Radius)),
		direct:   clitest4.LoadBillboardScene(t, filepath.Join(dir, "tree.scene.yaml"), clitest4.BillboardSceneYAML("tree.glb", "", 0)),
		center:   math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
		radius:   float32(m.BoundingSphere.Radius),
		out:      out,
	}
	vec := func(d [3]float64) math3d.Vec3 {
		return math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])}
	}
	var low []mediatexdelight.ImpostorCell
	for _, cell := range m.Cells {
		if d := cell.Direction; d[1] > 0.1 && d[1] < 0.6 {
			low = append(low, cell)
		}
	}
	if len(low) < 4 {
		t.Fatalf("only %d baked views between the low and middle elevations", len(low))
	}
	for _, cell := range []mediatexdelight.ImpostorCell{low[0], low[len(low)/4], low[len(low)/2], low[3*len(low)/4]} {
		tr.views = append(tr.views, vec(cell.Direction))
		col := cell.Col + 1
		if col >= m.ShaderParams.GridSize {
			col = cell.Col - 1
		}
		for _, n := range m.Cells {
			if n.Row == cell.Row && n.Col == col {
				tr.next = append(tr.next, vec(n.Direction))
			}
		}
	}
	return tr
}

// TestBillboardShaderSceneRaised draws a tree's octahedral impostor in NSGo Game through the material -shader wgsl writes, on the CPU, and holds its silhouette to a direct render of the tree: from four baked views, and from cameras raised 15 and 30 degrees off them and off the directions halfway to their neighbours, where the shader's ray-march through each blended frame's depth must keep the trunk and branches without drawing where the tree is not.
func TestBillboardShaderSceneRaised(t *testing.T) {
	const atlas = 512
	tr := bakeTreeImpostor(t, atlas)
	// The masks draw the bounding sphere as many pixels across as the 8x8 atlas's cells, the finest detail the impostor holds, and a stray pixel lies more than one of them, a 64th of the sphere's diameter, off the tree. The CPU interprets the card's ray-march for each pixel the card covers, about half a millisecond each, so the sphere fills the middle half of a frame twice as wide: the empty border costs nothing, and the frame is large enough for NSGo's software rasterizer to shade its rows in parallel (rasterParallelMinPixels, 128x128, in nsgo's internal/driver/gpu_software.go).
	const size, span, grow = 2 * atlas / 8, 2, 1
	impostor, direct := cpuMasks(t, tr.impostor, size), cpuMasks(t, tr.direct, size)
	for i, v := range tr.views {
		// From the baked view itself the impostor is the tree's own silhouette.
		level := clitest4.SpanImpostorCamera(tr.center, tr.radius, v, 0, 1, span)
		if iou := clitest4.MaskIoU(impostor(level), direct(level)); iou < 0.85 {
			t.Errorf("view %d %v: silhouette IoU %.3f against the tree, want at least 0.85", i, v, iou)
		}
	}
	clitest4.CheckImpostorFits(t, "tree", clitest4.ImpostorProbes(tr.views, tr.next), size, grow, func(p clitest4.ImpostorProbe) (got, want []bool) {
		cam := clitest4.SpanImpostorCamera(tr.center, tr.radius, p.Dir, p.Elevation, 1, span)
		return impostor(cam), direct(cam)
	}, map[float64]float64{15: 0.83, 30: 0.88}, map[float64]float64{15: 0.02, 30: 0.02})

	golden := clitest4.RenderCPU(t, tr.impostor, clitest4.RaisedImpostorCamera(tr.center, tr.radius, tr.views[0], 15, 64.0/36), 64, 36)
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests14", "testdata", "billboard-shader-raised.png"), golden, clitest1.PixelTolerance)
}
