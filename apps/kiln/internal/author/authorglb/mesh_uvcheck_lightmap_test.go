package authorglb

import (
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// lmqaTestRects builds one mesh with a separate quad per UV2 rectangle {u0, v0, u1, v1}, each quad its own chart.
func lmqaTestRects(rects ...[4]float32) render3d.Mesh {
	var m render3d.Mesh
	for i, r := range rects {
		base := uint32(len(m.Positions))
		z := float32(i)
		m.Positions = append(m.Positions,
			math3d.Vec3{X: 0, Y: 0, Z: z}, math3d.Vec3{X: 1, Y: 0, Z: z},
			math3d.Vec3{X: 1, Y: 1, Z: z}, math3d.Vec3{X: 0, Y: 1, Z: z})
		m.Normals = append(m.Normals, math3d.Vec3{Z: 1}, math3d.Vec3{Z: 1}, math3d.Vec3{Z: 1}, math3d.Vec3{Z: 1})
		m.UVs = append(m.UVs, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0, Y: 1})
		m.UV2s = append(m.UV2s,
			math3d.Vec2{X: r[0], Y: r[1]}, math3d.Vec2{X: r[2], Y: r[1]},
			math3d.Vec2{X: r[2], Y: r[3]}, math3d.Vec2{X: r[0], Y: r[3]})
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func lmqaTestCheck(t *testing.T, m render3d.Mesh, res int, mutate func(*MeshUVCheckOptions)) MeshUVCheckReport {
	t.Helper()
	opts := DefaultMeshUVCheckOptions()
	opts.UVChannel = 1
	opts.LightmapRes = res
	if mutate != nil {
		mutate(&opts)
	}
	rep, err := CheckMeshUVBuilt(muvcTestBuiltFromMesh(m), opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Lightmap) != 1 {
		t.Fatalf("lightmap reports = %d, want 1", len(rep.Lightmap))
	}
	return rep
}

// twoCharts are two charts one texel apart at 64 px: [8,24] and [25,40] texels across.
func lmqaTwoCharts() render3d.Mesh {
	return lmqaTestRects(
		[4]float32{8.0 / 64, 8.0 / 64, 24.0 / 64, 24.0 / 64},
		[4]float32{25.0 / 64, 8.0 / 64, 40.0 / 64, 24.0 / 64},
	)
}

func TestLightmapUVCheckGutterByResolution(t *testing.T) {
	rep := lmqaTestCheck(t, lmqaTwoCharts(), 64, nil)
	lm := rep.Lightmap[0]
	if rep.Pass || lm.Pass {
		t.Fatalf("1 px apart at 64 passed: %+v", rep)
	}
	if lm.Charts != 2 || lm.WorstGutterPx == nil || *lm.WorstGutterPx != 0 {
		t.Fatalf("charts %d, worst gutter %v, want 2 charts and 0", lm.Charts, lm.WorstGutterPx)
	}
	if lm.OverlappingChartPairs != 0 {
		t.Errorf("charts 1 px apart share texels: %d pairs", lm.OverlappingChartPairs)
	}
	// 2 px apart at 128 still leaves bilinear footprints touching; 4 px at 256 leaves 2 texels.
	if lm.MinResolution != 256 {
		t.Errorf("min resolution = %d, want 256", lm.MinResolution)
	}
	if !strings.Contains(strings.Join(rep.Violations, "\n"), "min lightmap resolution 256 px") {
		t.Errorf("violations %q lack the suggestion", rep.Violations)
	}

	at128 := lmqaTestCheck(t, lmqaTwoCharts(), 128, nil)
	if at128.Pass {
		t.Errorf("2 px apart at 128 passed with min gutter 2: %+v", at128.Lightmap[0])
	}
	at256 := lmqaTestCheck(t, lmqaTwoCharts(), 256, nil)
	if !at256.Pass {
		t.Fatalf("4 px apart at 256 failed: %v", at256.Violations)
	}
	if g := at256.Lightmap[0].WorstGutterPx; g == nil || *g != 2 {
		t.Errorf("worst gutter at 256 = %v, want 2", g)
	}
	if at256.Lightmap[0].MinResolution != 256 {
		t.Errorf("min resolution at 256 = %d, want 256", at256.Lightmap[0].MinResolution)
	}
}

func TestLightmapUVCheckOverlapAndOutside(t *testing.T) {
	m := lmqaTestRects(
		[4]float32{0.1, 0.1, 0.5, 0.5},
		[4]float32{0.4, 0.4, 0.8, 0.8},
		[4]float32{0.9, 0.9, 1.2, 0.95},
	)
	lm := lmqaTestCheck(t, m, 64, nil).Lightmap[0]
	if lm.OverlappingChartPairs != 1 {
		t.Errorf("overlapping chart pairs = %d, want 1", lm.OverlappingChartPairs)
	}
	if lm.ChartsOutsideUnitBox != 1 {
		t.Errorf("charts outside = %d, want 1", lm.ChartsOutsideUnitBox)
	}
	if lm.MinResolution != 0 {
		t.Errorf("overlapping charts got min resolution %d, want 0", lm.MinResolution)
	}
}

func TestLightmapUVCheckSmallChart(t *testing.T) {
	m := lmqaTestRects(
		[4]float32{0.1, 0.1, 0.4, 0.4},
		[4]float32{0.6, 0.6, 0.6 + 0.5/64, 0.8},
	)
	rep := lmqaTestCheck(t, m, 64, nil)
	if rep.Pass || rep.Lightmap[0].SmallCharts != 1 {
		t.Fatalf("half-texel chart not flagged: %+v", rep.Lightmap[0])
	}
	if lm := lmqaTestCheck(t, m, 256, nil).Lightmap[0]; lm.SmallCharts != 0 {
		t.Errorf("2-texel chart flagged at 256: %+v", lm)
	}
	if lm := lmqaTestCheck(t, m, 64, func(o *MeshUVCheckOptions) { o.MinChartPx = 0 }).Lightmap[0]; lm.SmallCharts != 0 {
		t.Errorf("min-chart-px 0 still flags: %+v", lm)
	}
}

func TestLightmapUVCheckTexelSnap(t *testing.T) {
	// Unreal's lightmap texel grid at 64 px has a spacing of 1/62.
	snapped := lmqaTestRects(
		[4]float32{4.0 / 62, 4.0 / 62, 20.0 / 62, 20.0 / 62},
		[4]float32{30.0 / 62, 4.0 / 62, 50.0 / 62, 30.0 / 62},
	)
	snap := func(o *MeshUVCheckOptions) { o.RequireTexelSnap = true }
	if rep := lmqaTestCheck(t, snapped, 64, snap); !rep.Pass || rep.Lightmap[0].UnsnappedCharts != 0 {
		t.Fatalf("snapped charts failed: %v %+v", rep.Violations, rep.Lightmap[0])
	}
	off := lmqaTestRects(
		[4]float32{4.0 / 62, 4.0 / 62, 20.0 / 62, 20.0 / 62},
		[4]float32{30.5 / 62, 4.0 / 62, 50.5 / 62, 30.0 / 62},
	)
	rep := lmqaTestCheck(t, off, 64, snap)
	if rep.Pass || rep.Lightmap[0].UnsnappedCharts != 1 {
		t.Fatalf("half-texel offset chart not flagged: %+v", rep.Lightmap[0])
	}
	if lm := lmqaTestCheck(t, off, 64, nil).Lightmap[0]; lm.UnsnappedCharts != 0 {
		t.Errorf("snap counted without -require-texel-snap: %+v", lm)
	}
}

// TestLightmapUVCheckValidatesLightmapUV holds kiln lightmapuv's own output to the lightmap check at the resolution and margin it packed for.
func TestLightmapUVCheckValidatesLightmapUV(t *testing.T) {
	b := lmuvTestBuiltFromMeshes(lmuvTestCubeMesh(0.5, 1), lmuvTestCubeMesh(0.25, 1))
	if _, err := authormeshbook.GenerateLightmapUV2(b, authormeshbook.LightmapUVOptions{Resolution: 64, MarginPx: 4, HasMargin: true, AngleDeg: authormeshbook.DefaultLightmapUVAngleDeg, Overwrite: true}); err != nil {
		t.Fatal(err)
	}
	opts := DefaultMeshUVCheckOptions()
	opts.UVChannel = 1
	opts.LightmapRes = 64
	opts.NoOverlaps = true
	rep, err := CheckMeshUVBuilt(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Pass {
		t.Fatalf("lightmapuv -resolution 64 -margin 4 fails its own resolution: %v %+v", rep.Violations, rep.Lightmap)
	}
	for _, lm := range rep.Lightmap {
		if lm.Charts < 6 || lm.MinResolution == 0 || lm.MinResolution > 64 {
			t.Errorf("%s: %+v", lm.Mesh, lm)
		}
	}
}

func TestLightmapUVCheckDeterministic(t *testing.T) {
	b := lmuvTestBuiltFromMeshes(lmuvTestCubeMesh(0.5, 1))
	if _, err := authormeshbook.GenerateLightmapUV2(b, authormeshbook.LightmapUVOptions{Resolution: 32, MarginPx: 1, HasMargin: true, AngleDeg: authormeshbook.DefaultLightmapUVAngleDeg, Overwrite: true}); err != nil {
		t.Fatal(err)
	}
	opts := DefaultMeshUVCheckOptions()
	opts.UVChannel = 1
	opts.LightmapRes = 32
	opts.RequireTexelSnap = true
	first, err := CheckMeshUVBuilt(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		again, err := CheckMeshUVBuilt(b, opts)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(first, again) {
			t.Fatalf("reports differ:\n%+v\n%+v", first, again)
		}
	}
	if a, b2 := LightmapUVFindings("x.glb", b, 32, 2, nil, nil), LightmapUVFindings("x.glb", b, 32, 2, nil, nil); !reflect.DeepEqual(a, b2) {
		t.Fatalf("findings differ:\n%v\n%v", a, b2)
	}
}

func TestLightmapUVFindings(t *testing.T) {
	codes := func(ds []diag.Diagnostic) []string {
		var out []string
		for _, d := range ds {
			out = append(out, d.Severity+" "+d.Code)
		}
		return out
	}
	if got := codes(LightmapUVFindings("a.glb", muvcTestBuiltFromMesh(lmqaTwoCharts()), 64, 2, nil, nil)); !reflect.DeepEqual(got, []string{"error lightmap-uv-gutter"}) {
		t.Errorf("1 px gutter at 64 = %v", got)
	}
	if got := LightmapUVFindings("a.glb", muvcTestBuiltFromMesh(lmqaTwoCharts()), 256, 2, nil, nil); len(got) != 0 {
		t.Errorf("4 px gutter at 256 = %v", got)
	}
	if got := codes(LightmapUVFindings("a.glb", muvcTestBuiltFromMesh(muvcTestUnitQuad()), 64, 2, nil, nil)); !reflect.DeepEqual(got, []string{"error lightmap-uv-missing"}) {
		t.Errorf("mesh without UV2 = %v", got)
	}
	m := lmqaTestRects([4]float32{0.1, 0.1, 0.5, 0.5}, [4]float32{0.4, 0.4, 1.2, 0.8}, [4]float32{0.6, 0.9, 0.6 + 0.2/64, 0.95})
	want := []string{"error lightmap-uv-gutter", "error lightmap-uv-overlap", "error lightmap-uv-outside", "warning lightmap-uv-small-chart"}
	if got := codes(LightmapUVFindings("a.glb", muvcTestBuiltFromMesh(m), 64, 2, nil, nil)); !reflect.DeepEqual(got, want) {
		t.Errorf("bad layout = %v, want %v", got, want)
	}
}
