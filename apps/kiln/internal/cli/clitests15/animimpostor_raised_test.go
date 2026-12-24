package clitests15

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/impostorshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/animimpostor"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
)

// characterImpostor is the template character's walk baked by kiln animimpostor into a hemisphere grid with depth, its card drawn in NSGo Game by the animated WGSL shader at one frame, next to the character posed at that frame.
type characterImpostor struct {
	impostor, direct *sceneclothedit1.Scene
	m                *animimpostor.Metadata
	// center is the bounds sphere's center in the bake's in-place space; toImpostor and toDirect move a point of that space into each scene.
	center               math3d.Vec3
	radius               float32
	toImpostor, toDirect math3d.Vec3
	// views are four baked views low enough that a raised camera looks down across the figure, and next each one's neighbour in the grid.
	views, next []math3d.Vec3
}

// bakeCharacterImpostor bakes the walk of Kiln's skinned template character into an 8x8 hemisphere grid of 4 frames with depth, shows frame frame on the scene's card, and poses the character at that frame in a scene of its own.
func bakeCharacterImpostor(t *testing.T, frame int) characterImpostor {
	t.Helper()
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-cadence", "120")
	rig := filepath.Join(dir, "rig.glb")
	out := filepath.Join(dir, "imp")
	m := runAnimimpostor(t, rig, out, "-clips", "walk", "-layout", "hemi", "-views", "8", "-frames", "4", "-size", "64x64", "-depth").Impostor
	vec := func(a [3]float64) math3d.Vec3 {
		return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
	}
	c := characterImpostor{m: m, center: vec(m.Bounds.Center), radius: float32(m.Bounds.Radius)}

	c.impostor = loadImpostorScene(t, out)
	card := c.impostor.Built.Objects["clip00_walk"]
	if card == nil {
		t.Fatal("no scene object clip00_walk")
	}
	card.UserData.(*sceneformat.ObjectDoc).Tint = impostorshader.PlayheadTint(0, (float64(frame)+0.5)/m.Clips[0].FPS)
	c.toImpostor = card.WorldMatrix().TransformPoint(math3d.Vec3{}).Sub(vec(m.Pivot.World))

	// The bake keeps the root in place, so the posed character stands its root's travel away from the cell's.
	c.direct = clitest4.LoadBillboardScene(t, filepath.Join(dir, "rig.scene.yaml"), clitest4.BillboardSceneYAML("rig.glb", "", 0))
	root := rootNode(t, c.direct.Built, m.Root.Node)
	rest := worldOf(root)
	poser, err := sceneclothproxy.NewClipPoser(c.direct.Built, "walk")
	if err != nil {
		t.Fatal(err)
	}
	poser.Pose(m.Frames[frame].Time)
	moved := worldOf(root).Sub(rest)
	c.toDirect = math3d.Vec3{X: moved.X, Z: moved.Z}

	byCell := map[[2]int]math3d.Vec3{}
	for _, v := range m.Views {
		byCell[[2]int{v.Col, v.Row}] = vec(v.Direction)
	}
	var low []animimpostor.View
	for _, v := range m.Views {
		if d := v.Direction; d[1] > 0.1 && d[1] < 0.6 {
			low = append(low, v)
		}
	}
	if len(low) < 4 {
		t.Fatalf("only %d baked views between the low and middle elevations", len(low))
	}
	for _, v := range []animimpostor.View{low[0], low[len(low)/4], low[len(low)/2], low[3*len(low)/4]} {
		c.views = append(c.views, vec(v.Direction))
		col := v.Col + 1
		if col >= m.Grid {
			col = v.Col - 1
		}
		c.next = append(c.next, byCell[[2]int{col, v.Row}])
	}
	return c
}

// cameras returns the orthographic camera along dir raised by elevation degrees, about the bounds sphere's center, in the impostor's scene and in the character's, its view span times the sphere's diameter high.
func (c characterImpostor) cameras(dir math3d.Vec3, elevation float64, span float32) (impostor, direct *scene3d.Camera) {
	return clitest4.SpanImpostorCamera(c.center.Add(c.toImpostor), c.radius, dir, elevation, 1, span), clitest4.SpanImpostorCamera(c.center.Add(c.toDirect), c.radius, dir, elevation, 1, span)
}

// TestAnimimpostorShaderSceneRaised draws a walking character's animated hemisphere impostor in NSGo Game through the animated WGSL shader on the CPU and holds its silhouette to a direct render of the character in the same pose, from cameras raised 15 and 30 degrees off four baked views and off the directions halfway to their neighbours, where the shader's ray-march through each blended view's depth must keep the limbs without drawing where the character is not.
func TestAnimimpostorShaderSceneRaised(t *testing.T) {
	c := bakeCharacterImpostor(t, 1)
	// The masks' pixels are the cells' texels, the finest detail the impostor holds, so the bounds sphere is about 56 pixels across, and a stray pixel lies more than one texel off the figure. The CPU interprets the card's ray-march for each pixel the card covers (https://github.com/nsgo-dev/nsgo/issues/5821), so the sphere sits in the middle of a frame that is otherwise empty and costs nothing, but large enough, 128x128, for NSGo's software rasterizer to shade its rows in parallel (https://github.com/nsgo-dev/nsgo/issues/5822).
	const size, grow = 128, 1
	span := float32(size * c.m.Cell.WorldHeight / float64(c.m.Cell.Height) / (2 * float64(c.radius)))
	impostor, direct := clitest4.CPUMasks(t, c.impostor, size), clitest4.CPUMasks(t, c.direct, size)
	for i, v := range c.views {
		imp, dir := c.cameras(v, 0, span)
		if iou := clitest4.MaskIoU(impostor(imp), direct(dir)); iou < 0.8 {
			t.Errorf("view %d %v: silhouette IoU %.3f against the character, want at least 0.8", i, v, iou)
		}
	}
	clitest4.CheckImpostorFits(t, "character", clitest4.ImpostorProbes(c.views, c.next), size, grow, func(p clitest4.ImpostorProbe) (got, want []bool) {
		imp, dir := c.cameras(p.Dir, p.Elevation, span)
		return impostor(imp), direct(dir)
	}, map[float64]float64{15: 0.9, 30: 0.91}, map[float64]float64{15: 0.01, 30: 0.01})
}
