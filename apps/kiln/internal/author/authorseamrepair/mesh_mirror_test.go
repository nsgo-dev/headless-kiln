package authorseamrepair

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// makeOpenHalfBoxMesh builds a half-box x in [0, 1], y in [-0.5, 0.5], z in [-0.5, 0.5]
// open at x == 0 (5 faces, 8 shared vertices, 10 outward-wound triangles).
func makeOpenHalfBoxMesh() render3d.Mesh {
	pos := []math3d.Vec3{
		{X: 0, Y: -0.5, Z: -0.5}, // 0
		{X: 1, Y: -0.5, Z: -0.5}, // 1
		{X: 1, Y: 0.5, Z: -0.5},  // 2
		{X: 0, Y: 0.5, Z: -0.5},  // 3
		{X: 0, Y: -0.5, Z: 0.5},  // 4
		{X: 1, Y: -0.5, Z: 0.5},  // 5
		{X: 1, Y: 0.5, Z: 0.5},   // 6
		{X: 0, Y: 0.5, Z: 0.5},   // 7
	}
	nrm := make([]math3d.Vec3, len(pos))
	uvs := make([]math3d.Vec2, len(pos))
	for i, p := range pos {
		l := float32(math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z)))
		nrm[i] = math3d.Vec3{X: p.X / l, Y: p.Y / l, Z: p.Z / l}
		uvs[i] = math3d.Vec2{X: 0.5 * p.X, Y: p.Y + 0.5}
	}
	// Outward CCW winding on all 5 faces (omit x == 0 face).
	idx := []uint32{
		// +X face (1, 2, 6, 5)
		1, 2, 6, 1, 6, 5,
		// -Z face (0, 3, 2, 1)
		0, 3, 2, 0, 2, 1,
		// +Z face (4, 5, 6, 7)
		4, 5, 6, 4, 6, 7,
		// -Y face (0, 1, 5, 4)
		0, 1, 5, 0, 5, 4,
		// +Y face (3, 7, 6, 2)
		3, 7, 6, 3, 6, 2,
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

// makeClosedBoxMesh builds a closed, outward-wound box with interpolated UVs and linear colors.
func makeClosedBoxMesh(minX, maxX, minY, maxY, minZ, maxZ float32) render3d.Mesh {
	pos := []math3d.Vec3{
		{X: minX, Y: minY, Z: minZ}, // 0
		{X: maxX, Y: minY, Z: minZ}, // 1
		{X: maxX, Y: maxY, Z: minZ}, // 2
		{X: minX, Y: maxY, Z: minZ}, // 3
		{X: minX, Y: minY, Z: maxZ}, // 4
		{X: maxX, Y: minY, Z: maxZ}, // 5
		{X: maxX, Y: maxY, Z: maxZ}, // 6
		{X: minX, Y: maxY, Z: maxZ}, // 7
	}
	cx := 0.5 * (minX + maxX)
	cy := 0.5 * (minY + maxY)
	cz := 0.5 * (minZ + maxZ)
	nrm := make([]math3d.Vec3, len(pos))
	uvs := make([]math3d.Vec2, len(pos))
	cols := make([]math3d.Vec4, len(pos))
	dx := maxX - minX
	dy := maxY - minY
	for i, p := range pos {
		vx, vy, vz := p.X-cx, p.Y-cy, p.Z-cz
		l := float32(math.Sqrt(float64(vx*vx + vy*vy + vz*vz)))
		nrm[i] = math3d.Vec3{X: vx / l, Y: vy / l, Z: vz / l}
		u := (p.X - minX) / dx
		v := (p.Y - minY) / dy
		uvs[i] = math3d.Vec2{X: u, Y: v}
		cols[i] = math3d.Vec4{X: u, Y: v, Z: 0.5, W: 1}
	}
	idx := []uint32{
		// -X face (0, 4, 7, 3)
		0, 4, 7, 0, 7, 3,
		// +X face (1, 2, 6, 5)
		1, 2, 6, 1, 6, 5,
		// -Z face (0, 3, 2, 1)
		0, 3, 2, 0, 2, 1,
		// +Z face (4, 5, 6, 7)
		4, 5, 6, 4, 6, 7,
		// -Y face (0, 1, 5, 4)
		0, 1, 5, 0, 5, 4,
		// +Y face (3, 7, 6, 2)
		3, 7, 6, 3, 6, 2,
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, LinearColors: cols, Indices: idx}
}

func TestMirrorHalfBoxWatertightAndOutwardNormals(t *testing.T) {
	half := makeOpenHalfBoxMesh()
	out, rep, err := MirrorMesh(half, authormeshchair.MirrorOptions{
		Axis:        authormeshchair.MirrorAxisX,
		Side:        authormeshchair.MirrorSidePositive,
		WeldEpsilon: authormeshchair.DefaultMirrorWeldEpsilon,
	})
	if err != nil {
		t.Fatalf("MirrorMesh failed: %v", err)
	}
	if rep.Before.BoundaryEdges != 4 {
		t.Fatalf("before boundary edges = %d, want 4", rep.Before.BoundaryEdges)
	}
	if rep.After.BoundaryEdges != 0 || rep.After.NonManifoldEdges != 0 {
		t.Fatalf("expected watertight manifold mesh, got boundary=%d nonManifold=%d", rep.After.BoundaryEdges, rep.After.NonManifoldEdges)
	}
	if rep.WeldedVertices != 4 {
		t.Fatalf("welded vertices = %d, want 4", rep.WeldedVertices)
	}
	if rep.After.Vertices != 12 || rep.After.Triangles != 20 || rep.MirroredTriangles != 10 {
		t.Fatalf("unexpected topology: %+v", rep)
	}

	// Signed volume of [-1, 1] x [-0.5, 0.5] x [-0.5, 0.5] must be +2.0 (strictly outward).
	vol := meshSignedVolume(out)
	if math.Abs(vol-2.0) > 1e-4 {
		t.Fatalf("signed volume = %.6f, want +2.0", vol)
	}

	// Every triangle geometric normal must point away from origin.
	for i := 0; i+2 < len(out.Indices); i += 3 {
		a := out.Positions[out.Indices[i]]
		b := out.Positions[out.Indices[i+1]]
		c := out.Positions[out.Indices[i+2]]
		n, area := authormeshchair.TriNormal64(a, b, c)
		if area < 1e-6 {
			t.Fatalf("degenerate triangle %d", i/3)
		}
		cx := (float64(a.X) + float64(b.X) + float64(c.X)) / 3.0
		cy := (float64(a.Y) + float64(b.Y) + float64(c.Y)) / 3.0
		cz := (float64(a.Z) + float64(b.Z) + float64(c.Z)) / 3.0
		if dot := n[0]*cx + n[1]*cy + n[2]*cz; dot <= 0 {
			t.Fatalf("triangle %d normal points inward: dot=%.6f", i/3, dot)
		}
	}

	audit, err := authormeshchair.AuditMeshSymmetry(out, authormeshchair.SymmetryAuditOptions{
		Axis:      authormeshchair.MirrorAxisX,
		Tolerance: 1e-5,
	})
	if err != nil {
		t.Fatalf("AuditMeshSymmetry failed: %v", err)
	}
	if !audit.Passed || audit.SymmetricVertexPercent != 100 || audit.UnmatchedVertices != 0 || audit.MaxAsymmetry > 1e-6 {
		t.Fatalf("expected 100%% symmetry, got %+v", audit)
	}
}

func TestMirrorBisectAsymmetricMesh(t *testing.T) {
	asym := makeClosedBoxMesh(-0.3, 1.0, -0.5, 0.5, -0.5, 0.5)

	beforeAudit, err := authormeshchair.AuditMeshSymmetry(asym, authormeshchair.SymmetryAuditOptions{
		Axis:      authormeshchair.MirrorAxisX,
		Tolerance: 1e-3,
	})
	if err != nil {
		t.Fatalf("AuditMeshSymmetry before failed: %v", err)
	}
	if beforeAudit.Passed || beforeAudit.UnmatchedVertices == 0 || beforeAudit.MaxAsymmetry < 0.6 {
		t.Fatalf("expected asymmetric mesh to fail audit, got %+v", beforeAudit)
	}

	out, rep, err := MirrorMesh(asym, authormeshchair.MirrorOptions{
		Axis:        authormeshchair.MirrorAxisX,
		Side:        authormeshchair.MirrorSidePositive,
		Bisect:      true,
		WeldEpsilon: authormeshchair.DefaultMirrorWeldEpsilon,
	})
	if err != nil {
		t.Fatalf("MirrorMesh -bisect failed: %v", err)
	}
	if rep.ClippedTriangles == 0 || rep.DiscardedTriangles == 0 {
		t.Fatalf("expected clipped and discarded triangles > 0, got %+v", rep)
	}
	if rep.After.BoundaryEdges != 0 || rep.After.NonManifoldEdges != 0 {
		t.Fatalf("expected watertight bisected+mirrored mesh, got boundary=%d nonManifold=%d", rep.After.BoundaryEdges, rep.After.NonManifoldEdges)
	}

	// Keeping +X [0, 1] and mirroring yields [-1, 1] x [-0.5, 0.5] x [-0.5, 0.5] -> volume +2.0.
	vol := meshSignedVolume(out)
	if math.Abs(vol-2.0) > 1e-4 {
		t.Fatalf("bisected +X signed volume = %.6f, want +2.0", vol)
	}

	// Verify interpolated UV.u at x == 0 is (0 - (-0.3)) / 1.3 = 0.3/1.3 (~0.23077).
	wantU := float32(0.3 / 1.3)
	checkedCenter := 0
	for i, p := range out.Positions {
		if math.Abs(float64(p.X)) < 1e-5 {
			checkedCenter++
			if math.Abs(float64(out.UVs[i].X-wantU)) > 1e-4 {
				t.Fatalf("centerline vertex %d UV.u = %.6f, want %.6f", i, out.UVs[i].X, wantU)
			}
			if math.Abs(float64(out.LinearColors[i].X-wantU)) > 1e-4 {
				t.Fatalf("centerline vertex %d color.R = %.6f, want %.6f", i, out.LinearColors[i].X, wantU)
			}
		}
	}
	if checkedCenter == 0 {
		t.Fatalf("expected centerline vertices at x == 0")
	}

	afterAudit, err := authormeshchair.AuditMeshSymmetry(out, authormeshchair.SymmetryAuditOptions{
		Axis:      authormeshchair.MirrorAxisX,
		Tolerance: 1e-5,
	})
	if err != nil {
		t.Fatalf("AuditMeshSymmetry after failed: %v", err)
	}
	if !afterAudit.Passed || afterAudit.SymmetricVertexPercent != 100 || afterAudit.UnmatchedVertices != 0 {
		t.Fatalf("expected 100%% symmetry after bisect+mirror, got %+v", afterAudit)
	}

	// Also verify -side - keeps [-0.3, 0] and mirrors to [-0.3, +0.3] -> volume +0.6.
	outNeg, _, err := MirrorMesh(asym, authormeshchair.MirrorOptions{
		Axis:        authormeshchair.MirrorAxisX,
		Side:        authormeshchair.MirrorSideNegative,
		Bisect:      true,
		WeldEpsilon: authormeshchair.DefaultMirrorWeldEpsilon,
	})
	if err != nil {
		t.Fatalf("MirrorMesh -bisect -side - failed: %v", err)
	}
	if volNeg := meshSignedVolume(outNeg); math.Abs(volNeg-0.6) > 1e-4 {
		t.Fatalf("bisected -X signed volume = %.6f, want +0.6", volNeg)
	}
}

func TestMirrorAxesAndPlaneOffset(t *testing.T) {
	// Box centered at y = 0.25..1.25 (asymmetric around y = 0.5).
	box := makeClosedBoxMesh(-0.5, 0.5, 0.25, 1.25, -0.5, 0.5)
	out, rep, err := MirrorMesh(box, authormeshchair.MirrorOptions{
		Axis:        authormeshchair.MirrorAxisY,
		Side:        authormeshchair.MirrorSidePositive,
		PlaneOffset: 0.5,
		Bisect:      true,
		WeldEpsilon: authormeshchair.DefaultMirrorWeldEpsilon,
	})
	if err != nil {
		t.Fatalf("MirrorMesh Y offset failed: %v", err)
	}
	if rep.After.BoundaryEdges != 0 || rep.After.NonManifoldEdges != 0 {
		t.Fatalf("expected watertight mesh across Y=0.5, got %+v", rep.After)
	}
	// Kept y in [0.5, 1.25] (height 0.75) -> mirrored to [-0.25, 1.25] (height 1.5), volume = 1*1.5*1 = 1.5.
	if vol := meshSignedVolume(out); math.Abs(vol-1.5) > 1e-4 {
		t.Fatalf("Y-offset signed volume = %.6f, want 1.5", vol)
	}
	audit, err := authormeshchair.AuditMeshSymmetry(out, authormeshchair.SymmetryAuditOptions{
		Axis:        authormeshchair.MirrorAxisY,
		PlaneOffset: 0.5,
		Tolerance:   1e-5,
	})
	if err != nil || !audit.Passed {
		t.Fatalf("expected Y=0.5 symmetry audit pass, err=%v rep=%+v", err, audit)
	}
}

func TestMirrorFlipUAndUVOffset(t *testing.T) {
	half := makeOpenHalfBoxMesh()
	// Half UVs have X in {0.0, 0.5}.
	out, _, err := MirrorMesh(half, authormeshchair.MirrorOptions{
		Axis:        authormeshchair.MirrorAxisX,
		Side:        authormeshchair.MirrorSidePositive,
		WeldEpsilon: authormeshchair.DefaultMirrorWeldEpsilon,
		FlipU:       true,
		UVOffsetU:   1.0,
	})
	if err != nil {
		t.Fatalf("MirrorMesh flip-u + offset failed: %v", err)
	}
	// Original vertices (first 8) keep U in [0, 0.5]; mirrored vertices have U = (1 - u) + 1.0 in [1.5, 2.0].
	mirroredCount := 0
	for i, uv := range out.UVs {
		if i < len(half.Positions) {
			if uv.X < -1e-5 || uv.X > 0.5+1e-5 {
				t.Fatalf("original vertex %d UV.u changed unexpectedly to %.4f", i, uv.X)
			}
		} else {
			mirroredCount++
			if uv.X < 1.5-1e-5 || uv.X > 2.0+1e-5 {
				t.Fatalf("mirrored vertex %d UV.u = %.4f, want in [1.5, 2.0]", i, uv.X)
			}
		}
	}
	if mirroredCount != len(half.Positions) {
		t.Fatalf("expected %d UV-separated mirrored vertices, got %d", len(half.Positions), mirroredCount)
	}
}

func TestMirrorDeterminism(t *testing.T) {
	asym := makeClosedBoxMesh(-0.3, 1.0, -0.5, 0.5, -0.5, 0.5)
	opts := authormeshchair.MirrorOptions{
		Axis:        authormeshchair.MirrorAxisX,
		Side:        authormeshchair.MirrorSidePositive,
		Bisect:      true,
		WeldEpsilon: authormeshchair.DefaultMirrorWeldEpsilon,
		FlipU:       true,
	}
	m1, r1, err := MirrorMesh(asym, opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	m2, r2, err := MirrorMesh(asym, opts)
	if err != nil {
		t.Fatalf("run 2 failed: %v", err)
	}
	if !reflect.DeepEqual(r1, r2) {
		t.Fatalf("non-deterministic reports:\n1: %+v\n2: %+v", r1, r2)
	}
	if !slices.Equal(m1.Positions, m2.Positions) ||
		!slices.Equal(m1.Normals, m2.Normals) ||
		!slices.Equal(m1.UVs, m2.UVs) ||
		!slices.Equal(m1.Indices, m2.Indices) {
		t.Fatalf("non-deterministic mesh output between runs")
	}
}
