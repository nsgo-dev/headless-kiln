package authormeshbook

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// lmTestRect is a lightmap UV rectangle: u0, v0, u1, v1.
type lmTestRect [4]float32

// lmTestBox builds a box whose six faces (+Y, -Y, +Z, -Z, +X, -X) each map to their own UV2 rectangle, every face with vertices of its own.
func lmTestBox(lo, hi [3]float32, rects [6]lmTestRect) render3d.Mesh {
	x0, y0, z0 := lo[0], lo[1], lo[2]
	x1, y1, z1 := hi[0], hi[1], hi[2]
	v := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	faces := []struct {
		pts [4]math3d.Vec3
		n   math3d.Vec3
	}{
		{[4]math3d.Vec3{v(x0, y1, z0), v(x0, y1, z1), v(x1, y1, z1), v(x1, y1, z0)}, math3d.Vec3{Y: 1}},
		{[4]math3d.Vec3{v(x0, y0, z0), v(x1, y0, z0), v(x1, y0, z1), v(x0, y0, z1)}, math3d.Vec3{Y: -1}},
		{[4]math3d.Vec3{v(x0, y0, z1), v(x1, y0, z1), v(x1, y1, z1), v(x0, y1, z1)}, math3d.Vec3{Z: 1}},
		{[4]math3d.Vec3{v(x1, y0, z0), v(x0, y0, z0), v(x0, y1, z0), v(x1, y1, z0)}, math3d.Vec3{Z: -1}},
		{[4]math3d.Vec3{v(x1, y0, z1), v(x1, y0, z0), v(x1, y1, z0), v(x1, y1, z1)}, math3d.Vec3{X: 1}},
		{[4]math3d.Vec3{v(x0, y0, z0), v(x0, y0, z1), v(x0, y1, z1), v(x0, y1, z0)}, math3d.Vec3{X: -1}},
	}
	var m render3d.Mesh
	for fi, f := range faces {
		base := uint32(len(m.Positions))
		r := rects[fi]
		m.Positions = append(m.Positions, f.pts[:]...)
		m.Normals = append(m.Normals, f.n, f.n, f.n, f.n)
		m.UV2s = append(m.UV2s, math3d.Vec2{X: r[0], Y: r[1]}, math3d.Vec2{X: r[2], Y: r[1]}, math3d.Vec2{X: r[2], Y: r[3]}, math3d.Vec2{X: r[0], Y: r[3]})
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

// lmTestStrip returns n small UV rectangles side by side along v in [v0, v0+0.06].
func lmTestStrip(u0, v0 float32, n int) []lmTestRect {
	out := make([]lmTestRect, n)
	for i := range out {
		u := u0 + float32(i)*0.065
		out[i] = lmTestRect{u, v0, u + 0.055, v0 + 0.06}
	}
	return out
}

func lmTestBuilt(meshes map[string]render3d.Mesh, order ...string) *scenemodel.Built {
	b := &scenemodel.Built{}
	for i, name := range order {
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{
			Object: name,
			Node:   scene3d.NewNode(name),
			Parts:  []scenemodel.Part{{MeshID: uint32(i), Mesh: meshes[name]}},
		})
	}
	return b
}

// The two-box seam scene: boxes A (x in [-1, 0]) and B (x in [0, 1]) side by side, their tops one flat surface cut at x = 0 into charts of different texel density, under a pole whose soft shadow crosses the cut.
var (
	lmSeamTopA = lmTestRect{0.04, 0.04, 0.84, 0.44} // u along z (2 units), v along x (1 unit)
	lmSeamTopB = lmTestRect{0.50, 0.50, 0.90, 0.70}
)

func lmSeamScene() *scenemodel.Built {
	sa := lmTestStrip(0.02, 0.76, 5)
	sb := lmTestStrip(0.02, 0.84, 5)
	sp := lmTestStrip(0.02, 0.92, 6)
	boxA := lmTestBox([3]float32{-1, 0, -1}, [3]float32{0, 0.5, 1}, [6]lmTestRect{lmSeamTopA, sa[0], sa[1], sa[2], sa[3], sa[4]})
	boxB := lmTestBox([3]float32{0, 0, -1}, [3]float32{1, 0.5, 1}, [6]lmTestRect{lmSeamTopB, sb[0], sb[1], sb[2], sb[3], sb[4]})
	pole := lmTestBox([3]float32{-0.12, 0.5, -0.1}, [3]float32{0.12, 2.2, 0.1}, [6]lmTestRect{sp[0], sp[1], sp[2], sp[3], sp[4], sp[5]})
	return lmTestBuilt(map[string]render3d.Mesh{"boxA": boxA, "boxB": boxB, "pole": pole}, "boxA", "boxB", "pole")
}

func lmSeamBakeOptions(stitch bool) LightmapBakeOptions {
	return LightmapBakeOptions{
		Size:         64,
		SunDir:       [3]float64{0.3, 1, 0.6},
		HasSunDir:    true,
		SunIntensity: 0.7, HasSunIntensity: true,
		SunAngleDeg: 6, HasSunAngle: true,
		Samples:   32,
		AOSamples: 32, HasAOSamples: true,
		Seed:        7,
		StitchSeams: stitch,
	}
}

// lmDecode returns an 8-bit lightmap as sRGB-encoded grey levels in [0, 1].
func lmDecode(t *testing.T, img *image.RGBA) []float64 {
	t.Helper()
	size := img.Bounds().Dx()
	out := make([]float64, size*size)
	for i := range out {
		p := img.Pix[i*4 : i*4+3]
		out[i] = (0.2126*float64(p[0]) + 0.7152*float64(p[1]) + 0.0722*float64(p[2])) / 255
	}
	return out
}

func lmSampleGrey(grey []float64, size int, uv [2]float64) float64 {
	idx, w := lbBilinear(uv, size)
	s := 0.0
	for k := range 4 {
		s += w[k] * grey[idx[k]]
	}
	return s
}

// lmSeamMismatch is the largest difference between bilinear lookups of the image along the cut between the two tops, at z from -1 to 1: box A's top corners 3 (z = -1) and 2 (z = 1), box B's corners 0 and 1.
func lmSeamMismatch(t *testing.T, img *image.RGBA) float64 {
	t.Helper()
	grey := lmDecode(t, img)
	size := img.Bounds().Dx()
	a0, a1 := [2]float64{float64(lmSeamTopA[0]), float64(lmSeamTopA[3])}, [2]float64{float64(lmSeamTopA[2]), float64(lmSeamTopA[3])}
	b0, b1 := [2]float64{float64(lmSeamTopB[0]), float64(lmSeamTopB[1])}, [2]float64{float64(lmSeamTopB[2]), float64(lmSeamTopB[1])}
	worst := 0.0
	for k := range 200 {
		s := (float64(k) + 0.5) / 200
		ua := [2]float64{a0[0] + (a1[0]-a0[0])*s, a0[1] + (a1[1]-a0[1])*s}
		ub := [2]float64{b0[0] + (b1[0]-b0[0])*s, b0[1] + (b1[1]-b0[1])*s}
		worst = max(worst, math.Abs(lmSampleGrey(grey, size, ua)-lmSampleGrey(grey, size, ub)))
	}
	return worst
}

func pngBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestLightmapStitchSeamsTwoBoxes(t *testing.T) {
	plain, err := BakeLightmap(lmSeamScene(), lmSeamBakeOptions(false))
	if err != nil {
		t.Fatal(err)
	}
	if plain.Report.Seams != nil {
		t.Fatalf("seam report without -stitch-seams: %+v", plain.Report.Seams)
	}
	stitched, err := BakeLightmap(lmSeamScene(), lmSeamBakeOptions(true))
	if err != nil {
		t.Fatal(err)
	}
	rep := stitched.Report.Seams
	if rep == nil || rep.Edges < 1 || rep.Texels == 0 || rep.SamplePoints == 0 {
		t.Fatalf("seam report = %+v, want the cut between the tops found", rep)
	}
	if rep.MaxErrorAfter >= rep.MaxErrorBefore/10 {
		t.Errorf("solve left error %.4g of %.4g", rep.MaxErrorAfter, rep.MaxErrorBefore)
	}
	before, after := lmSeamMismatch(t, plain.Lightmap), lmSeamMismatch(t, stitched.Lightmap)
	t.Logf("seam mismatch: unstitched %.4f, stitched %.4f; report %+v", before, after, *rep)
	if before < 0.03 {
		t.Fatalf("unstitched seam mismatch %.4f, want the two charts to disagree by at least 0.03", before)
	}
	if after > 0.008 {
		t.Errorf("stitched seam mismatch %.4f, want at most 0.008 (8-bit quantization)", after)
	}

	again, err := BakeLightmap(lmSeamScene(), lmSeamBakeOptions(true))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pngBytes(t, again.Lightmap), pngBytes(t, stitched.Lightmap)) {
		t.Error("two stitched bakes differ")
	}
}

// The wall-through-floor scene: a 4 x 4 floor at y = 0 in one chart, and a wall box 0.4 thick standing through it at x = 0, lit from the +x side.
func lmWallScene() *scenemodel.Built {
	floor := render3d.Mesh{
		Positions: []math3d.Vec3{{X: -2, Z: -2}, {X: -2, Z: 2}, {X: 2, Z: 2}, {X: 2, Z: -2}},
		Normals:   []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		UV2s:      []math3d.Vec2{{X: 0.02, Y: 0.02}, {X: 0.6, Y: 0.02}, {X: 0.6, Y: 0.6}, {X: 0.02, Y: 0.6}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	var rects [6]lmTestRect
	for i := range rects {
		u := 0.64 + float32(i%2)*0.17
		v := 0.02 + float32(i/2)*0.32
		rects[i] = lmTestRect{u, v, u + 0.15, v + 0.3}
	}
	wall := lmTestBox([3]float32{-0.2, -0.5, -2.5}, [3]float32{0.2, 1.5, 2.5}, rects)
	return lmTestBuilt(map[string]render3d.Mesh{"floor": floor, "wall": wall}, "floor", "wall")
}

func lmWallBakeOptions(fix bool) LightmapBakeOptions {
	return LightmapBakeOptions{
		Size:      32,
		SunDir:    [3]float64{1, 1, 0.2},
		HasSunDir: true,
		Samples:   8,
		AOSamples: 16, HasAOSamples: true,
		Seed:        3,
		CheckLeaks:  true,
		FixLeaks:    fix,
		WantOverlay: true,
	}
}

func lmMeshLeaks(t *testing.T, rep *LightmapLeakReport, name string) LightmapMeshLeaks {
	t.Helper()
	for _, m := range rep.Meshes {
		if m.Mesh == name {
			return m
		}
	}
	t.Fatalf("no mesh %q in %+v", name, rep.Meshes)
	return LightmapMeshLeaks{}
}

func lmCodes(ds []diag.Diagnostic) map[string]int {
	out := map[string]int{}
	for _, d := range ds {
		out[d.Code]++
	}
	return out
}

func TestLightmapLeaksWallThroughFloor(t *testing.T) {
	plain, err := BakeLightmap(lmWallScene(), lmWallBakeOptions(false))
	if err != nil {
		t.Fatal(err)
	}
	rep := plain.Report.Leaks
	if rep == nil {
		t.Fatal("no leak report")
	}
	floor := lmMeshLeaks(t, rep, "floor")
	t.Logf("floor: %+v", floor)
	if floor.InsideTexels < 10 || floor.StraddleTexels == 0 || floor.Charts != 1 {
		t.Fatalf("floor findings %+v, want texels under the wall inside it and texels straddling it", floor)
	}
	if rep.PushedTexels+rep.FilledTexels != 0 {
		t.Fatalf("texels fixed without -fix-leaks: %+v", rep)
	}
	codes := lmCodes(LightmapLeakFindings("wall.glb", rep))
	if codes[diag.CodeLightmapLeak] == 0 || codes[diag.CodeLightmapStraddle] == 0 {
		t.Fatalf("findings %v, want lightmap-leak and lightmap-straddle", codes)
	}
	if plain.Overlay == nil || plain.Overlay.Bounds().Dx() != 32 {
		t.Fatal("no 32x32 overlay")
	}

	fixed, err := BakeLightmap(lmWallScene(), lmWallBakeOptions(true))
	if err != nil {
		t.Fatal(err)
	}
	frep := fixed.Report.Leaks
	ffloor := lmMeshLeaks(t, frep, "floor")
	if ffloor.InsideTexels != floor.InsideTexels || ffloor.FixedTexels != ffloor.InsideTexels {
		t.Fatalf("fixed floor %+v, want all %d inside texels fixed", ffloor, floor.InsideTexels)
	}
	if frep.PushedTexels == 0 {
		t.Errorf("no texel pushed out of the wall: %+v", frep)
	}
	if codes := lmCodes(LightmapLeakFindings("wall.glb", &LightmapLeakReport{Meshes: []LightmapMeshLeaks{ffloor}})); codes[diag.CodeLightmapLeak] != 0 {
		t.Fatalf("floor still leaks after -fix-leaks: %+v", ffloor)
	}

	// Under the wall the unfixed bake samples the wall's dark inside; fixed, those texels take the lighting beside the wall.
	grey0, grey1 := lmDecode(t, plain.Lightmap), lmDecode(t, fixed.Lightmap)
	var sum0, sum1 float64
	n := 0
	for idx, f := range lmFlagsOf(t, plain) {
		if f {
			sum0 += grey0[idx]
			sum1 += grey1[idx]
			n++
		}
	}
	t.Logf("texels under the wall: %d, mean grey %.3f unfixed, %.3f fixed", n, sum0/float64(n), sum1/float64(n))
	if sum1 <= sum0*1.5 || sum1/float64(n) < 0.15 {
		t.Errorf("fixed texels under the wall mean %.3f, unfixed %.3f: want them lit", sum1/float64(n), sum0/float64(n))
	}

	again, err := BakeLightmap(lmWallScene(), lmWallBakeOptions(true))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pngBytes(t, again.Lightmap), pngBytes(t, fixed.Lightmap)) || !bytes.Equal(pngBytes(t, again.Overlay), pngBytes(t, fixed.Overlay)) {
		t.Error("two fixed bakes differ")
	}
}

// lmFlagsOf marks the floor texels the overlay draws as inside geometry (red).
func lmFlagsOf(t *testing.T, res LightmapBakeResult) []bool {
	t.Helper()
	size := res.Overlay.Bounds().Dx()
	out := make([]bool, size*size)
	for i := range out {
		p := res.Overlay.Pix[i*4 : i*4+3]
		// The floor's chart spans u, v in [0.02, 0.6].
		x, y := float64(i%size)+0.5, float64(i/size)+0.5
		onFloor := x/float64(size) < 0.6 && y/float64(size) < 0.6
		out[i] = onFloor && p[0] == 230 && p[1] == 40 && p[2] == 40
	}
	return out
}

func TestLightmapLeaksOverlapAndUndersampled(t *testing.T) {
	quad := func(x0 float32, uv lmTestRect) render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{{X: x0, Z: 0}, {X: x0, Z: 1}, {X: x0 + 1, Z: 1}, {X: x0 + 1, Z: 0}},
			Normals:   []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
			UV2s:      []math3d.Vec2{{X: uv[0], Y: uv[1]}, {X: uv[2], Y: uv[1]}, {X: uv[2], Y: uv[3]}, {X: uv[0], Y: uv[3]}},
			Indices:   []uint32{0, 1, 2, 0, 2, 3},
		}
	}
	built := lmTestBuilt(map[string]render3d.Mesh{
		"a":    quad(0, lmTestRect{0.05, 0.05, 0.45, 0.45}),
		"b":    quad(2, lmTestRect{0.25, 0.25, 0.65, 0.65}), // half over a's chart
		"c":    quad(4, lmTestRect{0.70, 0.05, 0.95, 0.30}),
		"tiny": quad(6, lmTestRect{0.80, 0.80, 0.86, 0.86}),
	}, "a", "b", "c", "tiny")
	res, err := BakeLightmap(built, LightmapBakeOptions{Size: 32, Samples: 1, AOSamples: 0, HasAOSamples: true, CheckLeaks: true})
	if err != nil {
		t.Fatal(err)
	}
	rep := res.Report.Leaks
	if rep.OverlappingChartPairs != 1 || len(rep.OverlapPairs) != 1 || rep.OverlapTexels == 0 {
		t.Fatalf("overlap report %+v, want one pair", rep)
	}
	if p := rep.OverlapPairs[0]; p.A.Mesh != "a" || p.B.Mesh != "b" || p.Texels != rep.OverlapTexels {
		t.Fatalf("overlap pair %+v", p)
	}
	tiny := lmMeshLeaks(t, rep, "tiny")
	if tiny.UndersampledCharts != 1 || rep.UndersampledCharts != 1 {
		t.Fatalf("under-sampled charts: tiny %+v, total %d; want only tiny", tiny, rep.UndersampledCharts)
	}
	codes := lmCodes(LightmapLeakFindings("quads.glb", rep))
	if codes[diag.CodeLightmapUVOverlap] != 1 || codes[diag.CodeLightmapUndersampled] != 1 || codes[diag.CodeLightmapLeak] != 0 {
		t.Fatalf("findings %v", codes)
	}

	res, err = BakeLightmap(built, LightmapBakeOptions{Size: 32, Samples: 1, AOSamples: 0, HasAOSamples: true, CheckLeaks: true, TexelsPerUnit: 3})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Report.Leaks.UndersampledCharts; got != 0 {
		t.Errorf("with a target of 3 texels per unit %d charts under-sampled, want 0", got)
	}
}
