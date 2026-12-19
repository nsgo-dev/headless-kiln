package sceneuvminimize

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvabf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlscm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvstretch"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func makeTestHemisphereMesh(radius float32, rings, segs int) render3d.Mesh {
	var m render3d.Mesh
	for r := 0; r <= rings; r++ {
		phi := (math.Pi * 0.5) * float64(r) / float64(rings)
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
			m.Indices = append(m.Indices, i1, i2, i3)
		}
	}
	return m
}

func makeTestBumpySphereMesh(radius float32, rings, segs int) render3d.Mesh {
	m := makeTestSphereMesh(radius, rings, segs)
	for i, p := range m.Positions {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		bump := 1.0 + 0.08*math.Sin(3*x)*math.Cos(3*y) + 0.05*math.Sin(4*z)
		m.Positions[i] = math3d.Vec3{
			X: float32(x * bump),
			Y: float32(y * bump),
			Z: float32(z * bump),
		}
	}
	return m
}

func makeTestTorusMesh(majorR, minorR float32, majorSegs, minorSegs int) render3d.Mesh {
	var m render3d.Mesh
	for i := 0; i < majorSegs; i++ {
		u := 2 * math.Pi * float64(i) / float64(majorSegs)
		cu, su := math.Cos(u), math.Sin(u)
		for j := 0; j < minorSegs; j++ {
			v := 2 * math.Pi * float64(j) / float64(minorSegs)
			cv, sv := math.Cos(v), math.Sin(v)
			r := float64(majorR) + float64(minorR)*cv
			x := r * cu
			y := float64(minorR) * sv
			z := r * su
			nx := cv * cu
			ny := sv
			nz := cv * su
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
			m.Normals = append(m.Normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
		}
	}
	for i := range majorSegs {
		ni := (i + 1) % majorSegs
		for j := range minorSegs {
			nj := (j + 1) % minorSegs
			a := uint32(i*minorSegs + j)
			b := uint32(ni*minorSegs + j)
			c := uint32(ni*minorSegs + nj)
			d := uint32(i*minorSegs + nj)
			m.Indices = append(m.Indices, a, b, c, a, c, d)
		}
	}
	return m
}

func makeCurvedQuadStripMesh(cols, rows int) render3d.Mesh {
	var m render3d.Mesh
	// Build a tilted, slightly wavy quad strip in UV space [0.1, 0.9]^2.
	tilt := 18.0 * math.Pi / 180.0
	ct, st := math.Cos(tilt), math.Sin(tilt)
	for r := 0; r <= rows; r++ {
		vr := float64(r) / float64(rows)
		for c := 0; c <= cols; c++ {
			uc := float64(c) / float64(cols)
			// 3D flat strip
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(uc * 2.0), Y: float32(vr * 0.5), Z: 0})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
			// Wavy + tilted UV strip
			lx := (uc - 0.5) * 0.6
			ly := (vr-0.5)*0.18 + 0.035*math.Sin(uc*math.Pi)
			u := 0.5 + lx*ct - ly*st
			v := 0.5 + lx*st + ly*ct
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(u), Y: float32(v)})
			m.UV2s = append(m.UV2s, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(cols + 1)
	for r := range rows {
		for c := range cols {
			i0 := uint32(r)*stride + uint32(c)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			m.Indices = append(m.Indices, i0, i1, i3, i0, i3, i2)
		}
	}
	return m
}

func assertUVsInUnitSquare(t *testing.T, m render3d.Mesh) {
	t.Helper()
	if len(m.UVs) != len(m.Positions) {
		t.Fatalf("len(UVs)=%d != len(Positions)=%d", len(m.UVs), len(m.Positions))
	}
	for i, uv := range m.UVs {
		if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
			t.Fatalf("vertex %d has non-finite UV %v", i, uv)
		}
		if uv.X < -1e-4 || uv.X > 1+1e-4 || uv.Y < -1e-4 || uv.Y > 1+1e-4 {
			t.Fatalf("vertex %d UV %v out of [0,1]^2", i, uv)
		}
	}
}

func TestLSCMCylinderConformal(t *testing.T) {
	b1 := makeBuiltSingle("cyl", makeTestCylinderMesh(0.5, 2.0, 24))
	rep1, err := sceneuvabf.ProjectBuiltUVs(b1, "", sceneuvproject.UVProjectOptions{
		Mode:     sceneuvproject.UVProjectLSCM,
		Seams:    sceneuvlscm.UVSeamAuto,
		PackOpts: sceneuvpack.UVPackOptions{Size: 1024, Margin: 4},
	})
	if err != nil {
		t.Fatalf("ProjectBuiltUVs(lscm cylinder): %v", err)
	}
	if rep1.Mode != sceneuvproject.UVProjectLSCM || rep1.Charts != 1 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	mesh1 := b1.Drawables[0].Parts[0].Mesh
	assertUVsInUnitSquare(t, mesh1)
	if len(mesh1.Tangents) != len(mesh1.Positions) {
		t.Errorf("expected regenerated tangents (%d), got %d", len(mesh1.Positions), len(mesh1.Tangents))
	}

	stretch := sceneuvstretch.ComputeMeshUVStretch(mesh1, math3d.Mat4Identity())
	if stretch.AngleDistortion > 0.01 {
		t.Errorf("cylinder LSCM AngleDistortion = %.4f, want <= 0.01", stretch.AngleDistortion)
	}
	if stretch.AreaStretch > 0.02 {
		t.Errorf("cylinder LSCM AreaStretch = %.4f, want <= 0.02", stretch.AreaStretch)
	}

	// Determinism check.
	b2 := makeBuiltSingle("cyl", makeTestCylinderMesh(0.5, 2.0, 24))
	if _, err := sceneuvabf.ProjectBuiltUVs(b2, "", sceneuvproject.UVProjectOptions{
		Mode:     sceneuvproject.UVProjectLSCM,
		Seams:    sceneuvlscm.UVSeamAuto,
		PackOpts: sceneuvpack.UVPackOptions{Size: 1024, Margin: 4},
	}); err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	mesh2 := b2.Drawables[0].Parts[0].Mesh
	if len(mesh1.UVs) != len(mesh2.UVs) {
		t.Fatalf("non-deterministic UV count: %d vs %d", len(mesh1.UVs), len(mesh2.UVs))
	}
	for i := range mesh1.UVs {
		if mesh1.UVs[i] != mesh2.UVs[i] {
			t.Fatalf("non-deterministic UV[%d]: %v vs %v", i, mesh1.UVs[i], mesh2.UVs[i])
		}
	}
}

func TestLSCMHemisphereConformal(t *testing.T) {
	b := makeBuiltSingle("hemi", makeTestHemisphereMesh(1.0, 10, 20))
	rep, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{
		Mode:     sceneuvproject.UVProjectLSCM,
		Seams:    sceneuvlscm.UVSeamAuto,
		PackOpts: sceneuvpack.UVPackOptions{Size: 1024, Margin: 4},
	})
	if err != nil {
		t.Fatalf("ProjectBuiltUVs(lscm hemisphere): %v", err)
	}
	if rep.Charts != 1 {
		t.Errorf("hemisphere charts = %d, want 1", rep.Charts)
	}
	mesh := b.Drawables[0].Parts[0].Mesh
	assertUVsInUnitSquare(t, mesh)
	stretch := sceneuvstretch.ComputeMeshUVStretch(mesh, math3d.Mat4Identity())
	if stretch.AngleDistortion > 0.08 {
		t.Errorf("hemisphere LSCM AngleDistortion = %.4f, want <= 0.08", stretch.AngleDistortion)
	}
}

func TestLSCMBumpySphereAutoAndSymmetry(t *testing.T) {
	// Closed bumpy sphere with auto seam cutting (0 boundary edges -> geodesic slit).
	bAuto := makeBuiltSingle("bumpy", makeTestBumpySphereMesh(1.0, 10, 16))
	repAuto, err := sceneuvabf.ProjectBuiltUVs(bAuto, "", sceneuvproject.UVProjectOptions{
		Mode:     sceneuvproject.UVProjectLSCM,
		Seams:    sceneuvlscm.UVSeamAuto,
		PackOpts: sceneuvpack.UVPackOptions{Size: 1024, Margin: 4},
	})
	if err != nil {
		t.Fatalf("ProjectBuiltUVs(lscm auto bumpy sphere): %v", err)
	}
	if repAuto.Charts < 1 || repAuto.Coverage <= 0 {
		t.Fatalf("unexpected auto report: %+v", repAuto)
	}
	meshAuto := bAuto.Drawables[0].Parts[0].Mesh
	assertUVsInUnitSquare(t, meshAuto)
	stretchAuto := sceneuvstretch.ComputeMeshUVStretch(meshAuto, math3d.Mat4Identity())
	if stretchAuto.AngleDistortion > 0.15 {
		t.Errorf("bumpy sphere auto LSCM AngleDistortion = %.4f, want <= 0.15", stretchAuto.AngleDistortion)
	}

	// Closed bumpy sphere with symmetry seam cutting (X=0 plane + back silhouette).
	bSym := makeBuiltSingle("bumpy", makeTestBumpySphereMesh(1.0, 10, 16))
	repSym, err := sceneuvabf.ProjectBuiltUVs(bSym, "", sceneuvproject.UVProjectOptions{
		Mode:     sceneuvproject.UVProjectLSCM,
		Seams:    sceneuvlscm.UVSeamSymmetry,
		PackOpts: sceneuvpack.UVPackOptions{Size: 1024, Margin: 4},
	})
	if err != nil {
		t.Fatalf("ProjectBuiltUVs(lscm symmetry bumpy sphere): %v", err)
	}
	if repSym.Charts < 2 {
		t.Errorf("symmetry seam mode should split sphere into >= 2 charts, got %d", repSym.Charts)
	}
	meshSym := bSym.Drawables[0].Parts[0].Mesh
	assertUVsInUnitSquare(t, meshSym)
	stretchSym := sceneuvstretch.ComputeMeshUVStretch(meshSym, math3d.Mat4Identity())
	if stretchSym.AngleDistortion > 0.08 {
		t.Errorf("bumpy sphere symmetry LSCM AngleDistortion = %.4f, want <= 0.08", stretchSym.AngleDistortion)
	}
}

func TestLSCMSharpBox(t *testing.T) {
	b := makeBuiltSingle("box", makeTestBoxMesh(1, 2, 1))
	rep, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{
		Mode:       sceneuvproject.UVProjectLSCM,
		Seams:      sceneuvlscm.UVSeamSharp,
		AngleLimit: 66,
		PackOpts:   sceneuvpack.UVPackOptions{Size: 1024, Margin: 4},
	})
	if err != nil {
		t.Fatalf("ProjectBuiltUVs(lscm sharp box): %v", err)
	}
	if rep.Charts != 6 {
		t.Errorf("sharp box charts = %d, want 6", rep.Charts)
	}
	mesh := b.Drawables[0].Parts[0].Mesh
	assertUVsInUnitSquare(t, mesh)
	stretch := sceneuvstretch.ComputeMeshUVStretch(mesh, math3d.Mat4Identity())
	if stretch.AngleDistortion > 0.005 {
		t.Errorf("sharp box LSCM AngleDistortion = %.4f, want <= 0.005", stretch.AngleDistortion)
	}
}

func TestLSCMTorusAuto(t *testing.T) {
	b := makeBuiltSingle("torus", makeTestTorusMesh(1.0, 0.35, 16, 10))
	rep, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{
		Mode:     sceneuvproject.UVProjectLSCM,
		Seams:    sceneuvlscm.UVSeamAuto,
		PackOpts: sceneuvpack.UVPackOptions{Size: 1024, Margin: 4},
	})
	if err != nil {
		t.Fatalf("ProjectBuiltUVs(lscm auto torus): %v", err)
	}
	if rep.Charts < 1 || rep.Coverage <= 0 {
		t.Fatalf("unexpected torus report: %+v", rep)
	}
	mesh := b.Drawables[0].Parts[0].Mesh
	assertUVsInUnitSquare(t, mesh)
	stretch := sceneuvstretch.ComputeMeshUVStretch(mesh, math3d.Mat4Identity())
	if stretch.AngleDistortion > 0.12 {
		t.Errorf("torus LSCM AngleDistortion = %.4f, want <= 0.12", stretch.AngleDistortion)
	}
}

func TestUVRectifyQuadStrip(t *testing.T) {
	cols, rows := 8, 3
	b := makeBuiltSingle("strip", makeCurvedQuadStripMesh(cols, rows))
	rep, err := sceneuvlscm.RectifyBuiltUVs(b, "")
	if err != nil {
		t.Fatalf("RectifyBuiltUVs: %v", err)
	}
	if rep.Parts != 1 || rep.Islands != 1 || rep.Rectified != 1 {
		t.Fatalf("unexpected rectify report: %+v", rep)
	}
	mesh := b.Drawables[0].Parts[0].Mesh
	assertUVsInUnitSquare(t, mesh)
	if len(mesh.Tangents) != len(mesh.Positions) {
		t.Errorf("expected regenerated tangents (%d), got %d", len(mesh.Positions), len(mesh.Tangents))
	}

	// Verify bottom and top rows are horizontal (constant V) and left/right caps are vertical (constant U).
	stride := cols + 1
	botV := mesh.UVs[0].Y
	topV := mesh.UVs[rows*stride].Y
	for c := 0; c <= cols; c++ {
		if d := math.Abs(float64(mesh.UVs[c].Y - botV)); d > 1e-4 {
			t.Errorf("bottom boundary col %d V=%.6f deviates from %.6f by %.6f", c, mesh.UVs[c].Y, botV, d)
		}
		if d := math.Abs(float64(mesh.UVs[rows*stride+c].Y - topV)); d > 1e-4 {
			t.Errorf("top boundary col %d V=%.6f deviates from %.6f by %.6f", c, mesh.UVs[rows*stride+c].Y, topV, d)
		}
	}
	leftU := mesh.UVs[0].X
	rightU := mesh.UVs[cols].X
	for r := 0; r <= rows; r++ {
		if d := math.Abs(float64(mesh.UVs[r*stride].X - leftU)); d > 1e-4 {
			t.Errorf("left boundary row %d U=%.6f deviates from %.6f by %.6f", r, mesh.UVs[r*stride].X, leftU, d)
		}
		if d := math.Abs(float64(mesh.UVs[r*stride+cols].X - rightU)); d > 1e-4 {
			t.Errorf("right boundary row %d U=%.6f deviates from %.6f by %.6f", r, mesh.UVs[r*stride+cols].X, rightU, d)
		}
	}
	// Verify every triangle has positive (non-inverted, non-degenerate) UV area.
	for ti := 0; ti < len(mesh.Indices)/3; ti++ {
		u0 := mesh.UVs[mesh.Indices[ti*3]]
		u1 := mesh.UVs[mesh.Indices[ti*3+1]]
		u2 := mesh.UVs[mesh.Indices[ti*3+2]]
		area2 := (u1.X-u0.X)*(u2.Y-u0.Y) - (u1.Y-u0.Y)*(u2.X-u0.X)
		if area2 <= 1e-7 {
			t.Errorf("triangle %d has non-positive rectified UV area2 = %g", ti, area2)
		}
	}
}

func TestLSCMInvalidSeamMode(t *testing.T) {
	b := makeBuiltSingle("box", makeTestBoxMesh(1, 1, 1))
	if _, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{
		Mode:  sceneuvproject.UVProjectLSCM,
		Seams: "invalid",
	}); err == nil {
		t.Fatal("expected error for invalid seam mode")
	}
}
