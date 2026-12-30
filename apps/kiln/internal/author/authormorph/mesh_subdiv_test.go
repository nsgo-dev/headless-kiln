package authormorph

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo/core"
)

// makeUVCubeMesh builds a 1x1x1 unit cube with 24 vertices (4 per face, UV seams at all 12 edges) and 12 triangles.
func makeUVCubeMesh() render3d.Mesh {
	corners := []math3d.Vec3{
		{X: -0.5, Y: -0.5, Z: -0.5}, // 0
		{X: 0.5, Y: -0.5, Z: -0.5},  // 1
		{X: 0.5, Y: 0.5, Z: -0.5},   // 2
		{X: -0.5, Y: 0.5, Z: -0.5},  // 3
		{X: -0.5, Y: -0.5, Z: 0.5},  // 4
		{X: 0.5, Y: -0.5, Z: 0.5},   // 5
		{X: 0.5, Y: 0.5, Z: 0.5},    // 6
		{X: -0.5, Y: 0.5, Z: 0.5},   // 7
	}
	// Outward CCW faces.
	faces := [][4]int{
		{0, 3, 2, 1}, // -Z
		{4, 5, 6, 7}, // +Z
		{0, 1, 5, 4}, // -Y
		{3, 7, 6, 2}, // +Y
		{0, 4, 7, 3}, // -X
		{1, 2, 6, 5}, // +X
	}
	// Distinct non-overlapping UV islands per face to catch any UV seam tearing.
	uvOrigins := [][2]float32{
		{0.0, 0.0},
		{0.35, 0.0},
		{0.70, 0.0},
		{0.0, 0.5},
		{0.35, 0.5},
		{0.70, 0.5},
	}

	var pos []math3d.Vec3
	var uvs []math3d.Vec2
	var cols []core.Color
	var idx []uint32

	for fi, f := range faces {
		off := uint32(len(pos))
		uo := uvOrigins[fi]
		localUV := [4][2]float32{
			{uo[0], uo[1]},
			{uo[0] + 0.25, uo[1]},
			{uo[0] + 0.25, uo[1] + 0.25},
			{uo[0], uo[1] + 0.25},
		}
		for k, ci := range f {
			pos = append(pos, corners[ci])
			uvs = append(uvs, math3d.Vec2{X: localUV[k][0], Y: localUV[k][1]})
			cols = append(cols, core.Color(0xff8040ff))
		}
		idx = append(idx, off+0, off+1, off+2, off+0, off+2, off+3)
	}
	return render3d.Mesh{
		Positions: pos,
		UVs:       uvs,
		Colors:    cols,
		Indices:   idx,
	}
}

func subdivSignedVolume(m render3d.Mesh) float64 {
	var vol6 float64
	for i := 0; i+2 < len(m.Indices); i += 3 {
		a := m.Positions[m.Indices[i]]
		b := m.Positions[m.Indices[i+1]]
		c := m.Positions[m.Indices[i+2]]
		ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
		bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
		cx, cy, cz := float64(c.X), float64(c.Y), float64(c.Z)
		vol6 += ax*(by*cz-bz*cy) + ay*(bz*cx-bx*cz) + az*(bx*cy-by*cx)
	}
	return vol6 / 6.0
}

func radiusStats(positions []math3d.Vec3) (minR, maxR, meanR, stdR float64) {
	minR = math.Inf(1)
	maxR = 0
	var sum float64
	for _, p := range positions {
		r := math.Sqrt(float64(p.X)*float64(p.X) + float64(p.Y)*float64(p.Y) + float64(p.Z)*float64(p.Z))
		if r < minR {
			minR = r
		}
		if r > maxR {
			maxR = r
		}
		sum += r
	}
	meanR = sum / float64(len(positions))
	var varSum float64
	for _, p := range positions {
		r := math.Sqrt(float64(p.X)*float64(p.X) + float64(p.Y)*float64(p.Y) + float64(p.Z)*float64(p.Z))
		d := r - meanR
		varSum += d * d
	}
	stdR = math.Sqrt(varSum / float64(len(positions)))
	return minR, maxR, meanR, stdR
}

func TestSubdivSimpleExactGeometryAndTriCount(t *testing.T) {
	cube := makeUVCubeMesh()
	for levels := 1; levels <= 3; levels++ {
		opts := authormeshdecimate.DefaultSubdivOptions()
		opts.Scheme = authormeshdecimate.SubdivSimple
		opts.Levels = levels

		out, rep, err := authormeshdecimate.SubdivMesh(cube, opts)
		if err != nil {
			t.Fatalf("levels=%d error: %v", levels, err)
		}
		wantTris := 12 * (1 << (2 * levels)) // 12 * 4^levels
		if rep.After.Triangles != wantTris || len(out.Indices)/3 != wantTris {
			t.Fatalf("levels=%d tris=%d (indices=%d), want %d", levels, rep.After.Triangles, len(out.Indices)/3, wantTris)
		}
		// Exact zero bounding-box shrinkage.
		for axis := range 3 {
			if math.Abs(rep.Bounds.Min[axis]-(-0.5)) > 1e-5 || math.Abs(rep.Bounds.Max[axis]-0.5) > 1e-5 {
				t.Fatalf("levels=%d axis=%d bounds=[%g, %g], want [-0.5, 0.5]", levels, axis, rep.Bounds.Min[axis], rep.Bounds.Max[axis])
			}
		}
		vol := subdivSignedVolume(out)
		if math.Abs(vol-1.0) > 1e-4 {
			t.Fatalf("levels=%d volume=%g, want 1.0", levels, vol)
		}
		if len(out.Normals) != len(out.Positions) || len(out.UVs) != len(out.Positions) || len(out.Tangents) != len(out.Positions) {
			t.Fatalf("levels=%d attribute lengths mismatch: pos=%d nrm=%d uv=%d tan=%d",
				levels, len(out.Positions), len(out.Normals), len(out.UVs), len(out.Tangents))
		}
	}
}

func TestSubdivLoopSmoothsCubeToNearSphereAndConvergesVolume(t *testing.T) {
	cube := makeUVCubeMesh()
	var vols []float64

	for levels := 1; levels <= 3; levels++ {
		opts := authormeshdecimate.DefaultSubdivOptions()
		opts.Scheme = authormeshdecimate.SubdivLoop
		opts.Levels = levels
		opts.CreaseAngleDeg = 180

		out, rep, err := authormeshdecimate.SubdivMesh(cube, opts)
		if err != nil {
			t.Fatalf("levels=%d error: %v", levels, err)
		}
		if rep.CreaseEdgeCount != 0 {
			t.Fatalf("levels=%d expected 0 creases at 180°, got %d", levels, rep.CreaseEdgeCount)
		}
		wantTris := 12 * (1 << (2 * levels))
		if rep.After.Triangles != wantTris {
			t.Fatalf("levels=%d tris=%d, want %d", levels, rep.After.Triangles, wantTris)
		}

		// Ensure watertight positional topology (zero boundary or non-manifold positional edges).
		posID := authormeshchair.BuildPositionIDs(out.Positions)
		posEdgeCount := make(map[[2]uint32]int)
		for i := 0; i+2 < len(out.Indices); i += 3 {
			t0, t1, t2 := posID[out.Indices[i]], posID[out.Indices[i+1]], posID[out.Indices[i+2]]
			posEdgeCount[authormeshchair.U32EdgeKey(t0, t1)]++
			posEdgeCount[authormeshchair.U32EdgeKey(t1, t2)]++
			posEdgeCount[authormeshchair.U32EdgeKey(t2, t0)]++
		}
		for e, c := range posEdgeCount {
			if c != 2 {
				t.Fatalf("levels=%d non-manifold/boundary positional edge %v count=%d", levels, e, c)
			}
		}

		_, _, meanR, stdR := radiusStats(out.Positions)
		if meanR <= 0.3 || meanR >= 0.7 {
			t.Fatalf("levels=%d unexpected mean radius %g", levels, meanR)
		}
		if stdR >= 0.03 {
			t.Fatalf("levels=%d expected near-spherical radius std < 0.03, got %g", levels, stdR)
		}
		vols = append(vols, subdivSignedVolume(out))
	}

	// Cube smoothed by Loop shrinks from 1.0 and converges monotonically to a stable limit volume.
	if vols[0] >= 0.9 || vols[2] <= 0.3 {
		t.Fatalf("unexpected Loop cube volumes: %v", vols)
	}
	diff12 := math.Abs(vols[1] - vols[0])
	diff23 := math.Abs(vols[2] - vols[1])
	if diff23 >= diff12 {
		t.Fatalf("expected volume to converge: vols=%v (diff12=%g diff23=%g)", vols, diff12, diff23)
	}
}

func TestSubdivCreaseAngleKeepsCubeCornersSharp(t *testing.T) {
	cube := makeUVCubeMesh()
	for _, scheme := range []authormeshdecimate.SubdivScheme{authormeshdecimate.SubdivLoop, authormeshdecimate.SubdivCatmull} {
		opts := authormeshdecimate.SubdivOptions{
			Scheme:         scheme,
			Levels:         2,
			CreaseAngleDeg: 45,
		}
		out, rep, err := authormeshdecimate.SubdivMesh(cube, opts)
		if err != nil {
			t.Fatalf("scheme=%s error: %v", scheme, err)
		}
		if rep.CreaseEdgeCount != 12 {
			t.Fatalf("scheme=%s creaseEdgeCount=%d, want 12", scheme, rep.CreaseEdgeCount)
		}
		// Bounding box must remain exact [-0.5, 0.5]^3 because cube corners are pinned and edges stay crisp.
		for axis := range 3 {
			if math.Abs(rep.Bounds.Min[axis]-(-0.5)) > 1e-4 || math.Abs(rep.Bounds.Max[axis]-0.5) > 1e-4 {
				t.Fatalf("scheme=%s axis=%d bounds=[%g, %g], want [-0.5, 0.5]", scheme, axis, rep.Bounds.Min[axis], rep.Bounds.Max[axis])
			}
		}
		vol := subdivSignedVolume(out)
		if math.Abs(vol-1.0) > 1e-3 {
			t.Fatalf("scheme=%s creased cube volume=%g, want ~1.0", scheme, vol)
		}
	}
}

func TestSubdivCatmullReconstructsQuadsAndSmoothsCleanly(t *testing.T) {
	cube := makeUVCubeMesh()
	opts := authormeshdecimate.SubdivOptions{
		Scheme:         authormeshdecimate.SubdivCatmull,
		Levels:         2,
		CreaseAngleDeg: 180,
	}
	out, rep, err := authormeshdecimate.SubdivMesh(cube, opts)
	if err != nil {
		t.Fatalf("catmull error: %v", err)
	}
	// 6 reconstructed quads -> 24 quads at level 1 -> 96 quads at level 2 -> 192 triangles.
	if rep.After.Triangles != 192 {
		t.Fatalf("catmull level 2 tris=%d, want 192", rep.After.Triangles)
	}
	minR, maxR, _, stdR := radiusStats(out.Positions)
	// Catmull-Clark on a unit cube produces a very round near-sphere (stdR is very small).
	if stdR > 0.03 {
		t.Fatalf("catmull cube not spherical enough: minR=%g maxR=%g stdR=%g", minR, maxR, stdR)
	}
	vol := subdivSignedVolume(out)
	if vol <= 0.30 || vol >= 0.85 {
		t.Fatalf("unexpected catmull cube volume %g", vol)
	}
}

func TestSubdivTaubinPreservesVolumeBetterThanNaiveLaplacian(t *testing.T) {
	cube := makeUVCubeMesh()
	// Start from a level-2 simple-subdivided cube (192 tris, volume = 1.0).
	baseOpts := authormeshdecimate.SubdivOptions{
		Scheme:         authormeshdecimate.SubdivSimple,
		Levels:         2,
		CreaseAngleDeg: 180,
	}
	base, _, err := authormeshdecimate.SubdivMesh(cube, baseOpts)
	if err != nil {
		t.Fatalf("base subdiv error: %v", err)
	}
	baseVol := subdivSignedVolume(base)

	// Run Taubin smoothing via SubdivMesh (-smooth 10).
	taubinOpts := authormeshdecimate.SubdivOptions{
		Scheme:           authormeshdecimate.SubdivSimple,
		Levels:           2,
		CreaseAngleDeg:   180,
		SmoothIterations: 10,
	}
	taubinOut, _, err := authormeshdecimate.SubdivMesh(cube, taubinOpts)
	if err != nil {
		t.Fatalf("taubin subdiv error: %v", err)
	}
	taubinVol := subdivSignedVolume(taubinOut)

	// Compare against 10 iterations of naive Laplacian shrink (mu = 0).
	smNaive := authorseamrepair.NewSeamMesh(base, nil, nil)
	posID := authormeshchair.BuildPositionIDs(smNaive.Positions)
	authormeshdecimate.TaubinSmoothMesh(&smNaive, posID, nil, 10, authormeshdecimate.SubdivTaubinLambda, 0.0)
	naiveOut, _, _ := smNaive.ToMesh()
	naiveVol := subdivSignedVolume(naiveOut)

	taubinLoss := math.Abs(baseVol - taubinVol)
	naiveLoss := math.Abs(baseVol - naiveVol)
	if taubinLoss >= naiveLoss*0.5 {
		t.Fatalf("expected Taubin volume preservation to beat naive Laplacian: base=%g taubin=%g (loss=%g) naive=%g (loss=%g)",
			baseVol, taubinVol, taubinLoss, naiveVol, naiveLoss)
	}
	if taubinVol < baseVol*0.85 {
		t.Fatalf("Taubin shrank volume too much: base=%g taubin=%g", baseVol, taubinVol)
	}
}

func TestSubdivPreservesUVSeamsWithoutTearing(t *testing.T) {
	cube := makeUVCubeMesh()
	for _, scheme := range []authormeshdecimate.SubdivScheme{authormeshdecimate.SubdivLoop, authormeshdecimate.SubdivCatmull, authormeshdecimate.SubdivSimple} {
		opts := authormeshdecimate.SubdivOptions{
			Scheme:         scheme,
			Levels:         2,
			CreaseAngleDeg: 180,
		}
		out, _, err := authormeshdecimate.SubdivMesh(cube, opts)
		if err != nil {
			t.Fatalf("scheme=%s error: %v", scheme, err)
		}
		if len(out.UVs) != len(out.Positions) {
			t.Fatalf("scheme=%s uv len=%d != pos len=%d", scheme, len(out.UVs), len(out.Positions))
		}
		// Each original face's UV island is 0.25x0.25 and separated from other islands by >= 0.10.
		// If any triangle tore across a UV seam, its UV edge length would exceed 0.26.
		for i := 0; i+2 < len(out.Indices); i += 3 {
			uv0 := out.UVs[out.Indices[i]]
			uv1 := out.UVs[out.Indices[i+1]]
			uv2 := out.UVs[out.Indices[i+2]]
			edges := [3][2]math3d.Vec2{{uv0, uv1}, {uv1, uv2}, {uv2, uv0}}
			for _, e := range edges {
				du := float64(e[0].X) - float64(e[1].X)
				dv := float64(e[0].Y) - float64(e[1].Y)
				dist := math.Hypot(du, dv)
				if dist > 0.26 {
					t.Fatalf("scheme=%s UV seam tear detected: tri %d edge UV length=%g (%v -> %v)", scheme, i/3, dist, e[0], e[1])
				}
			}
		}
	}
}

func TestSubdivDeterministic(t *testing.T) {
	cube := makeUVCubeMesh()
	for _, scheme := range []authormeshdecimate.SubdivScheme{authormeshdecimate.SubdivLoop, authormeshdecimate.SubdivCatmull, authormeshdecimate.SubdivSimple} {
		opts := authormeshdecimate.SubdivOptions{
			Scheme:           scheme,
			Levels:           2,
			CreaseAngleDeg:   60,
			SmoothIterations: 3,
		}
		a, repA, err := authormeshdecimate.SubdivMesh(cube, opts)
		if err != nil {
			t.Fatalf("scheme=%s run A error: %v", scheme, err)
		}
		b, repB, err := authormeshdecimate.SubdivMesh(cube, opts)
		if err != nil {
			t.Fatalf("scheme=%s run B error: %v", scheme, err)
		}
		if repA != repB {
			t.Fatalf("scheme=%s report mismatch: %+v vs %+v", scheme, repA, repB)
		}
		if len(a.Positions) != len(b.Positions) || len(a.Indices) != len(b.Indices) {
			t.Fatalf("scheme=%s counts mismatch", scheme)
		}
		for i := range a.Positions {
			if a.Positions[i] != b.Positions[i] {
				t.Fatalf("scheme=%s pos[%d] mismatch: %v vs %v", scheme, i, a.Positions[i], b.Positions[i])
			}
			if a.Normals[i] != b.Normals[i] {
				t.Fatalf("scheme=%s normal[%d] mismatch: %v vs %v", scheme, i, a.Normals[i], b.Normals[i])
			}
			if a.UVs[i] != b.UVs[i] {
				t.Fatalf("scheme=%s uv[%d] mismatch: %v vs %v", scheme, i, a.UVs[i], b.UVs[i])
			}
		}
		for i := range a.Indices {
			if a.Indices[i] != b.Indices[i] {
				t.Fatalf("scheme=%s index[%d] mismatch: %d vs %d", scheme, i, a.Indices[i], b.Indices[i])
			}
		}
	}
}

func TestSubdivValidationErrors(t *testing.T) {
	cube := makeUVCubeMesh()
	cases := []authormeshdecimate.SubdivOptions{
		{Scheme: "bogus", Levels: 1, CreaseAngleDeg: 180},
		{Scheme: authormeshdecimate.SubdivLoop, Levels: authormeshdecimate.MaxSubdivLevels + 1, CreaseAngleDeg: 180},
		{Scheme: authormeshdecimate.SubdivLoop, Levels: 1, CreaseAngleDeg: 200},
		{Scheme: authormeshdecimate.SubdivLoop, Levels: 1, CreaseAngleDeg: 180, SmoothIterations: -1},
	}
	for i, tc := range cases {
		if _, _, err := authormeshdecimate.SubdivMesh(cube, tc); err == nil {
			t.Fatalf("case %d (%+v): expected validation error, got nil", i, tc)
		}
	}
}
