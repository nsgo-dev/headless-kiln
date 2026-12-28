package sceneuvminimize

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenemask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvabf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvaudit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvstretch"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeTestBoxMesh(sx, sy, sz float32) render3d.Mesh {
	hx, hy, hz := sx/2, sy/2, sz/2
	// 6 faces, 4 vertices each, 2 triangles per face.
	type face struct {
		n math3d.Vec3
		v [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: hx, Y: -hy, Z: hz}, {X: hx, Y: -hy, Z: -hz}, {X: hx, Y: hy, Z: -hz}, {X: hx, Y: hy, Z: hz}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: -hz}, {X: -hx, Y: -hy, Z: hz}, {X: -hx, Y: hy, Z: hz}, {X: -hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -hx, Y: hy, Z: hz}, {X: hx, Y: hy, Z: hz}, {X: hx, Y: hy, Z: -hz}, {X: -hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: -hz}, {X: hx, Y: -hy, Z: -hz}, {X: hx, Y: -hy, Z: hz}, {X: -hx, Y: -hy, Z: hz}}},
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: hz}, {X: hx, Y: -hy, Z: hz}, {X: hx, Y: hy, Z: hz}, {X: -hx, Y: hy, Z: hz}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: hx, Y: -hy, Z: -hz}, {X: -hx, Y: -hy, Z: -hz}, {X: -hx, Y: hy, Z: -hz}, {X: hx, Y: hy, Z: -hz}}},
	}
	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for _, p := range f.v {
			m.Positions = append(m.Positions, p)
			m.Normals = append(m.Normals, f.n)
		}
		m.UVs = append(m.UVs,
			math3d.Vec2{X: 0, Y: 1},
			math3d.Vec2{X: 1, Y: 1},
			math3d.Vec2{X: 1, Y: 0},
			math3d.Vec2{X: 0, Y: 0},
		)
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func makeTestCylinderMesh(radius, height float32, segs int) render3d.Mesh {
	var m render3d.Mesh
	hy := height / 2
	for i := range segs {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := float32(math.Cos(a0)), float32(math.Sin(a0))
		c1, s1 := float32(math.Cos(a1)), float32(math.Sin(a1))
		base := uint32(len(m.Positions))
		m.Positions = append(m.Positions,
			math3d.Vec3{X: radius * c0, Y: -hy, Z: radius * s0},
			math3d.Vec3{X: radius * c1, Y: -hy, Z: radius * s1},
			math3d.Vec3{X: radius * c1, Y: hy, Z: radius * s1},
			math3d.Vec3{X: radius * c0, Y: hy, Z: radius * s0},
		)
		m.Normals = append(m.Normals,
			math3d.Vec3{X: c0, Z: s0},
			math3d.Vec3{X: c1, Z: s1},
			math3d.Vec3{X: c1, Z: s1},
			math3d.Vec3{X: c0, Z: s0},
		)
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func makeTestSphereMesh(radius float32, rings, segs int) render3d.Mesh {
	var m render3d.Mesh
	for r := 0; r <= rings; r++ {
		phi := math.Pi * float64(r) / float64(rings)
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			theta := 2 * math.Pi * float64(s) / float64(segs)
			nx := float32(sp * math.Cos(theta))
			ny := float32(cp)
			nz := float32(sp * math.Sin(theta))
			m.Positions = append(m.Positions, math3d.Vec3{X: radius * nx, Y: radius * ny, Z: radius * nz})
			m.Normals = append(m.Normals, math3d.Vec3{X: nx, Y: ny, Z: nz})
		}
	}
	stride := uint32(segs + 1)
	for r := range rings {
		for s := range segs {
			i0 := uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if r > 0 {
				m.Indices = append(m.Indices, i0, i2, i1)
			}
			if r < rings-1 {
				m.Indices = append(m.Indices, i1, i2, i3)
			}
		}
	}
	return m
}

func makeBuiltSingle(name string, m render3d.Mesh) *scenemodel.Built {
	node := scene3d.NewNode(name)
	d := &scenemodel.Drawable{
		Object: name,
		Node:   node,
		Parts:  []scenemodel.Part{{Mesh: m}},
	}
	return &scenemodel.Built{
		Objects:   map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{d},
	}
}

func TestUVProjectSmart(t *testing.T) {
	b1 := makeBuiltSingle("box", makeTestBoxMesh(1, 1, 1))
	rep1, err := sceneuvabf.ProjectBuiltUVs(b1, "", sceneuvproject.UVProjectOptions{
		Mode:       sceneuvproject.UVProjectSmart,
		AngleLimit: 66,
		PackOpts:   sceneuvpack.UVPackOptions{Size: 1024, Margin: 4},
	})
	if err != nil {
		t.Fatalf("ProjectBuiltUVs smart: %v", err)
	}
	if rep1.Charts != 6 {
		t.Errorf("smart box charts = %d, want 6", rep1.Charts)
	}
	if rep1.Coverage < 0.5 {
		t.Errorf("smart box coverage = %v, want >= 0.5", rep1.Coverage)
	}
	m1 := b1.Drawables[0].Parts[0].Mesh
	if len(m1.Tangents) != len(m1.Positions) {
		t.Errorf("tangents not regenerated: got %d, want %d", len(m1.Tangents), len(m1.Positions))
	}

	_, stats, err := scenemask.RenderUVLayoutWithOptions(&sceneclothedit1.Scene{Built: b1}, "", sceneuvaudit.UVLayoutOptions{Size: 256, UVSize: 1024})
	if err != nil {
		t.Fatalf("RenderUVLayoutWithOptions: %v", err)
	}
	st := stats["box"]
	if st.OutOfBoundsTriangles != 0 || st.ZeroAreaUVTriangles != 0 {
		t.Errorf("unexpected invalid UVs: %+v", st)
	}
	if st.OverlapRatio > 0.01 {
		t.Errorf("smart box overlap = %v, want <= 0.01", st.OverlapRatio)
	}
	if st.AreaStretch > 0.01 || st.AngleDistortion > 0.01 {
		t.Errorf("smart box should have near-zero distortion: area=%v angle=%v", st.AreaStretch, st.AngleDistortion)
	}

	// Determinism check.
	b2 := makeBuiltSingle("box", makeTestBoxMesh(1, 1, 1))
	if _, err := sceneuvabf.ProjectBuiltUVs(b2, "", sceneuvproject.UVProjectOptions{
		Mode:       sceneuvproject.UVProjectSmart,
		AngleLimit: 66,
		PackOpts:   sceneuvpack.UVPackOptions{Size: 1024, Margin: 4},
	}); err != nil {
		t.Fatalf("second run: %v", err)
	}
	m2 := b2.Drawables[0].Parts[0].Mesh
	if len(m1.UVs) != len(m2.UVs) {
		t.Fatalf("determinism UV len mismatch: %d vs %d", len(m1.UVs), len(m2.UVs))
	}
	for i := range m1.UVs {
		if m1.UVs[i] != m2.UVs[i] {
			t.Fatalf("UV[%d] not deterministic: %v vs %v", i, m1.UVs[i], m2.UVs[i])
		}
	}

	// Tighter angle limit on a sphere should produce more charts.
	sLoose := makeBuiltSingle("sphere", makeTestSphereMesh(1, 10, 16))
	rLoose, err := sceneuvabf.ProjectBuiltUVs(sLoose, "", sceneuvproject.UVProjectOptions{Mode: sceneuvproject.UVProjectSmart, AngleLimit: 66, PackOpts: sceneuvpack.UVPackOptions{Size: 1024, Margin: 4}})
	if err != nil {
		t.Fatalf("smart sphere 66: %v", err)
	}
	sTight := makeBuiltSingle("sphere", makeTestSphereMesh(1, 10, 16))
	rTight, err := sceneuvabf.ProjectBuiltUVs(sTight, "", sceneuvproject.UVProjectOptions{Mode: sceneuvproject.UVProjectSmart, AngleLimit: 30, PackOpts: sceneuvpack.UVPackOptions{Size: 1024, Margin: 4}})
	if err != nil {
		t.Fatalf("smart sphere 30: %v", err)
	}
	if rTight.Charts <= rLoose.Charts {
		t.Errorf("expected tighter angle limit (30 deg -> %d charts) to produce more charts than 66 deg (%d charts)", rTight.Charts, rLoose.Charts)
	}
}

func TestUVProjectBox(t *testing.T) {
	b := makeBuiltSingle("box", makeTestBoxMesh(2, 1, 1))
	rep, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{
		Mode:     sceneuvproject.UVProjectBox,
		PackOpts: sceneuvpack.UVPackOptions{Size: 1024, Margin: 4},
	})
	if err != nil {
		t.Fatalf("ProjectBuiltUVs box: %v", err)
	}
	if rep.Charts != 6 {
		t.Errorf("box charts = %d, want 6", rep.Charts)
	}
	_, stats, err := scenemask.RenderUVLayoutWithOptions(&sceneclothedit1.Scene{Built: b}, "", sceneuvaudit.UVLayoutOptions{Size: 256, UVSize: 1024})
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	st := stats["box"]
	if st.OutOfBoundsTriangles != 0 || st.OverlapRatio > 0.01 || st.AreaStretch > 0.01 || st.AngleDistortion > 0.01 {
		t.Errorf("box projection stats unexpected: %+v", st)
	}
}

func TestUVProjectCylinderAndSphere(t *testing.T) {
	for _, axis := range []string{"x", "y", "z"} {
		bCyl := makeBuiltSingle("cyl", makeTestCylinderMesh(0.5, 2, 16))
		if _, err := sceneuvabf.ProjectBuiltUVs(bCyl, "", sceneuvproject.UVProjectOptions{
			Mode: sceneuvproject.UVProjectCylinder,
			Axis: axis,
		}); err != nil {
			t.Fatalf("cylinder axis %s: %v", axis, err)
		}
		m := bCyl.Drawables[0].Parts[0].Mesh
		for ti := 0; ti+2 < len(m.Indices); ti += 3 {
			u0 := float64(m.UVs[m.Indices[ti]].X)
			u1 := float64(m.UVs[m.Indices[ti+1]].X)
			u2 := float64(m.UVs[m.Indices[ti+2]].X)
			if max(u0, u1, u2)-min(u0, u1, u2) > 0.55 {
				t.Fatalf("cylinder axis %s seam wrap-around on tri %d: u=(%v,%v,%v)", axis, ti/3, u0, u1, u2)
			}
		}
		_, stats, err := scenemask.RenderUVLayoutWithOptions(&sceneclothedit1.Scene{Built: bCyl}, "", sceneuvaudit.UVLayoutOptions{Size: 128})
		if err != nil {
			t.Fatalf("audit cyl: %v", err)
		}
		if stats["cyl"].OutOfBoundsTriangles != 0 {
			t.Errorf("cylinder axis %s has %d OOB triangles", axis, stats["cyl"].OutOfBoundsTriangles)
		}
	}

	bSph := makeBuiltSingle("sph", makeTestSphereMesh(1, 10, 16))
	if _, err := sceneuvabf.ProjectBuiltUVs(bSph, "", sceneuvproject.UVProjectOptions{
		Mode: sceneuvproject.UVProjectSphere,
		Axis: "y",
	}); err != nil {
		t.Fatalf("sphere projection: %v", err)
	}
	ms := bSph.Drawables[0].Parts[0].Mesh
	for ti := 0; ti+2 < len(ms.Indices); ti += 3 {
		u0 := float64(ms.UVs[ms.Indices[ti]].X)
		u1 := float64(ms.UVs[ms.Indices[ti+1]].X)
		u2 := float64(ms.UVs[ms.Indices[ti+2]].X)
		if max(u0, u1, u2)-min(u0, u1, u2) > 0.55 {
			t.Fatalf("sphere seam wrap-around on tri %d: u=(%v,%v,%v)", ti/3, u0, u1, u2)
		}
	}
	_, stats, err := scenemask.RenderUVLayoutWithOptions(&sceneclothedit1.Scene{Built: bSph}, "", sceneuvaudit.UVLayoutOptions{Size: 128})
	if err != nil {
		t.Fatalf("audit sphere: %v", err)
	}
	if stats["sph"].OutOfBoundsTriangles != 0 {
		t.Errorf("sphere has %d OOB triangles", stats["sph"].OutOfBoundsTriangles)
	}
}

func TestUVProjectUnfold(t *testing.T) {
	b := makeBuiltSingle("cyl", makeTestCylinderMesh(0.5, 2, 12))
	rep, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{
		Mode:     sceneuvproject.UVProjectUnfold,
		PackOpts: sceneuvpack.UVPackOptions{Size: 1024, Margin: 4},
	})
	if err != nil {
		t.Fatalf("ProjectBuiltUVs unfold: %v", err)
	}
	if rep.Charts < 1 || rep.Coverage <= 0 {
		t.Errorf("unfold report unexpected: %+v", rep)
	}
	_, stats, err := scenemask.RenderUVLayoutWithOptions(&sceneclothedit1.Scene{Built: b}, "", sceneuvaudit.UVLayoutOptions{Size: 256, UVSize: 1024})
	if err != nil {
		t.Fatalf("audit unfold: %v", err)
	}
	st := stats["cyl"]
	if st.OutOfBoundsTriangles != 0 || st.OverlapRatio > 0.01 {
		t.Errorf("unfold stats unexpected: %+v", st)
	}
	if st.AngleDistortion > 0.05 {
		t.Errorf("unfold cylinder angle distortion = %v, want <= 0.05", st.AngleDistortion)
	}
}

func TestUVPackOptions(t *testing.T) {
	// Two boxes of different world sizes (1m and 2m) initially both mapped to [0,1]^2 (unequal texel density).
	n1 := scene3d.NewNode("small")
	n2 := scene3d.NewNode("large")
	n2.SetPosition(math3d.Vec3{X: 3})
	b := &scenemodel.Built{
		Objects: map[string]*scene3d.Node{"small": n1, "large": n2},
		Drawables: []*scenemodel.Drawable{
			{Object: "small", Node: n1, Parts: []scenemodel.Part{{Mesh: makeTestBoxMesh(1, 1, 1)}}},
			{Object: "large", Node: n2, Parts: []scenemodel.Part{{Mesh: makeTestBoxMesh(2, 2, 2)}}},
		},
	}

	// Pack with default maximize-fill and margin=4.
	rep, err := sceneuvpack.PackBuiltUVs(b, "", sceneuvpack.UVPackOptions{Size: 1024, Margin: 4})
	if err != nil {
		t.Fatalf("PackBuiltUVs: %v", err)
	}
	if rep.Charts < 2 || rep.TexelDensity <= 0 {
		t.Errorf("unexpected pack report: %+v", rep)
	}
	_, stats, err := scenemask.RenderUVLayoutWithOptions(&sceneclothedit1.Scene{Built: b}, "", sceneuvaudit.UVLayoutOptions{Size: 256, UVSize: 1024})
	if err != nil {
		t.Fatalf("audit packed: %v", err)
	}
	tdSmall, tdLarge := stats["small"].TexelDensity, stats["large"].TexelDensity
	if tdSmall <= 0 || tdLarge <= 0 {
		t.Fatalf("expected positive texel densities: small=%v large=%v", tdSmall, tdLarge)
	}
	if math.Abs(tdSmall-tdLarge)/max(tdSmall, tdLarge) > 0.05 {
		t.Errorf("texel density not equalized: small=%v large=%v", tdSmall, tdLarge)
	}

	// Explicit target texel density.
	bTD := makeBuiltSingle("box", makeTestBoxMesh(1, 1, 1))
	if _, err := sceneuvabf.ProjectBuiltUVs(bTD, "", sceneuvproject.UVProjectOptions{
		Mode:     sceneuvproject.UVProjectBox,
		PackOpts: sceneuvpack.UVPackOptions{Size: 1024, Margin: 4, TexelDensity: 200},
	}); err != nil {
		t.Fatalf("explicit texel density 200: %v", err)
	}
	_, stTD, _ := scenemask.RenderUVLayoutWithOptions(&sceneclothedit1.Scene{Built: bTD}, "", sceneuvaudit.UVLayoutOptions{Size: 256, UVSize: 1024})
	if math.Abs(stTD["box"].TexelDensity-200) > 2.0 {
		t.Errorf("texel density = %v, want ~200", stTD["box"].TexelDensity)
	}

	// Impossibly high texel density should return an error naming max fitting density.
	_, err = sceneuvpack.PackBuiltUVs(bTD, "", sceneuvpack.UVPackOptions{Size: 512, Margin: 4, TexelDensity: 50000})
	if err == nil || !strings.Contains(err.Error(), "max fitting density") {
		t.Errorf("expected max fitting density error, got: %v", err)
	}

	// NoRotate preserves island aspect orientation.
	quad := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0}, {X: 4, Y: 0}, {X: 4, Y: 1}, {X: 0, Y: 1},
		},
		Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 0.25}, {X: 0, Y: 0.25},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	bNR := makeBuiltSingle("quad", quad)
	if _, err := sceneuvpack.PackBuiltUVs(bNR, "", sceneuvpack.UVPackOptions{Size: 512, Margin: 4, NoRotate: true}); err != nil {
		t.Fatalf("PackBuiltUVs no-rotate: %v", err)
	}
	uvs := bNR.Drawables[0].Parts[0].Mesh.UVs
	du := math.Abs(float64(uvs[1].X - uvs[0].X))
	dv := math.Abs(float64(uvs[3].Y - uvs[0].Y))
	if !(du > dv*3) {
		t.Errorf("expected horizontal quad to stay wider than tall with NoRotate, got du=%v dv=%v", du, dv)
	}
}

func TestUVStretchMetricsAndHeatmap(t *testing.T) {
	// Perfect unit quad: 0 area stretch and 0 angle distortion.
	clean := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	msClean := sceneuvstretch.ComputeMeshUVStretch(clean, math3d.Mat4Identity())
	if msClean.AreaStretch > 1e-6 || msClean.AngleDistortion > 1e-6 {
		t.Errorf("clean quad stretch should be 0, got area=%v angle=%v", msClean.AreaStretch, msClean.AngleDistortion)
	}

	// Distorted mesh: two equal 3D triangles, one squeezed into a tiny sheared UV sliver.
	distorted := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1},
			{X: 1, Y: 0}, {X: 2, Y: 0}, {X: 1, Y: 1},
		},
		Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 0.9, Y: 0}, {X: 0, Y: 0.9},
			{X: 0.9, Y: 0}, {X: 0.95, Y: 0}, {X: 0.92, Y: 0.4},
		},
		Indices: []uint32{0, 1, 2, 3, 4, 5},
	}
	msDist := sceneuvstretch.ComputeMeshUVStretch(distorted, math3d.Mat4Identity())
	if msDist.AreaStretch < 0.2 || msDist.AngleDistortion < 0.1 {
		t.Errorf("expected significant stretch on distorted mesh, got area=%v angle=%v", msDist.AreaStretch, msDist.AngleDistortion)
	}

	// Color ramp sanity checks.
	cLow := sceneuvstretch.StretchHeatmapColor(0)
	cMid := sceneuvstretch.StretchHeatmapColor(0.5)
	cHigh := sceneuvstretch.StretchHeatmapColor(1)
	if !(cLow.B > cLow.R && cLow.B > cLow.G) {
		t.Errorf("low stretch color should be blue, got %+v", cLow)
	}
	if !(cMid.G > cMid.R && cMid.G > cMid.B) {
		t.Errorf("mid stretch color should be green, got %+v", cMid)
	}
	if !(cHigh.R > cHigh.G && cHigh.R > cHigh.B) {
		t.Errorf("high stretch color should be red, got %+v", cHigh)
	}

	// Heatmap PNG differs from coverage PNG.
	sc := &sceneclothedit1.Scene{Built: makeBuiltSingle("dist", distorted)}
	imgCov, _, err := scenemask.RenderUVLayoutWithOptions(sc, "", sceneuvaudit.UVLayoutOptions{Size: 64, Heatmap: "coverage"})
	if err != nil {
		t.Fatalf("coverage layout: %v", err)
	}
	imgStr, stats, err := scenemask.RenderUVLayoutWithOptions(sc, "", sceneuvaudit.UVLayoutOptions{Size: 64, Heatmap: "stretch"})
	if err != nil {
		t.Fatalf("stretch layout: %v", err)
	}
	same := true
	for i := range imgCov.Pix {
		if imgCov.Pix[i] != imgStr.Pix[i] {
			same = false
			break
		}
	}
	if same {
		t.Errorf("stretch heatmap PNG should differ from coverage PNG")
	}
	if stats["dist"].AreaStretch < 0.2 || stats["dist"].AngleDistortion < 0.1 || stats["dist"].TexelDensity <= 0 {
		t.Errorf("unexpected stretch audit stats: %+v", stats["dist"])
	}
}

// TestUVProjectReadsUnmirrored counts mirrored triangles, whose UV area is positive because glTF's V points down, for every projection of solids seen from outside.
func TestUVProjectReadsUnmirrored(t *testing.T) {
	sphere := makeTestSphereMesh(1, 8, 16)
	for i := 0; i < len(sphere.Indices); i += 3 { // it is wound inwards
		sphere.Indices[i+1], sphere.Indices[i+2] = sphere.Indices[i+2], sphere.Indices[i+1]
	}
	box := makeTestBoxMesh(1, 2, 3)
	for _, tc := range []struct {
		mode  sceneuvproject.UVProjectMode
		axes  []string
		solid map[string]render3d.Mesh
	}{
		{sceneuvproject.UVProjectSmart, []string{""}, map[string]render3d.Mesh{"box": box, "sphere": sphere}},
		{sceneuvproject.UVProjectBox, []string{""}, map[string]render3d.Mesh{"box": box, "sphere": sphere}},
		{sceneuvproject.UVProjectUnfold, []string{""}, map[string]render3d.Mesh{"box": box, "sphere": sphere}},
		{sceneuvproject.UVProjectLSCM, []string{""}, map[string]render3d.Mesh{"box": box, "sphere": sphere}},
		{sceneuvproject.UVProjectABF, []string{""}, map[string]render3d.Mesh{"box": box, "sphere": sphere}},
		{sceneuvproject.UVProjectFollowQuads, []string{""}, map[string]render3d.Mesh{"box": box}},
		{sceneuvproject.UVProjectCylinder, []string{"x", "y", "z"}, map[string]render3d.Mesh{"sphere": sphere}},
		{sceneuvproject.UVProjectSphere, []string{"x", "y", "z"}, map[string]render3d.Mesh{"sphere": sphere}},
	} {
		for name, m := range tc.solid {
			for _, axis := range tc.axes {
				b := makeBuiltSingle(name, m)
				if _, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{Mode: tc.mode, Axis: axis, PairQuads: stripPairer, PackOpts: sceneuvpack.UVPackOptions{Size: 1024, Margin: 4}}); err != nil {
					t.Fatal(err)
				}
				got := b.Drawables[0].Parts[0].Mesh
				mirrored := 0
				for i := 0; i < len(got.Indices); i += 3 {
					a, p, q := got.UVs[got.Indices[i]], got.UVs[got.Indices[i+1]], got.UVs[got.Indices[i+2]]
					if (p.X-a.X)*(q.Y-a.Y)-(p.Y-a.Y)*(q.X-a.X) > 1e-7 {
						mirrored++
					}
				}
				if mirrored > 0 {
					t.Errorf("%s %s of a %s: %d of %d triangles are mirrored", tc.mode, axis, name, mirrored, len(got.Indices)/3)
				}
			}
		}
	}
}
