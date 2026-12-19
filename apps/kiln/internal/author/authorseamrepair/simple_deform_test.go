package authorseamrepair

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// makeTestBeam builds a subdivided vertical rectangular prism along Y in [0, height] centered on X/Z with UVs and normals.
func makeTestBeam(width, height float64, segY int) render3d.Mesh {
	hw := width * 0.5
	ring := [][2]float64{
		{-hw, -hw},
		{hw, -hw},
		{hw, hw},
		{-hw, hw},
	}
	var pos []math3d.Vec3
	var nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32

	// Side walls: 4 faces x (segY+1) rings.
	faceNorms := []math3d.Vec3{
		{Z: -1},
		{X: 1},
		{Z: 1},
		{X: -1},
	}
	for f := range 4 {
		pA := ring[f]
		pB := ring[(f+1)%4]
		base := uint32(len(pos))
		for iy := 0; iy <= segY; iy++ {
			v := float64(iy) / float64(segY)
			y := v * height
			pos = append(pos,
				math3d.Vec3{X: float32(pA[0]), Y: float32(y), Z: float32(pA[1])},
				math3d.Vec3{X: float32(pB[0]), Y: float32(y), Z: float32(pB[1])},
			)
			nrm = append(nrm, faceNorms[f], faceNorms[f])
			uvs = append(uvs, math3d.Vec2{X: 0, Y: float32(v)}, math3d.Vec2{X: 1, Y: float32(v)})
		}
		for iy := 0; iy < segY; iy++ {
			r0 := base + uint32(iy*2)
			r1 := r0 + 2
			idx = append(idx, r0, r1+1, r0+1, r0, r1, r1+1)
		}
	}

	// Bottom cap (Y = 0, normal -Y).
	bOff := uint32(len(pos))
	for k, c := range ring {
		pos = append(pos, math3d.Vec3{X: float32(c[0]), Y: 0, Z: float32(c[1])})
		nrm = append(nrm, math3d.Vec3{Y: -1})
		uvs = append(uvs, math3d.Vec2{X: float32(k & 1), Y: float32((k >> 1) & 1)})
	}
	idx = append(idx, bOff+0, bOff+1, bOff+2, bOff+0, bOff+2, bOff+3)

	// Top cap (Y = height, normal +Y).
	tOff := uint32(len(pos))
	for k, c := range ring {
		pos = append(pos, math3d.Vec3{X: float32(c[0]), Y: float32(height), Z: float32(c[1])})
		nrm = append(nrm, math3d.Vec3{Y: 1})
		uvs = append(uvs, math3d.Vec2{X: float32(k & 1), Y: float32((k >> 1) & 1)})
	}
	idx = append(idx, tOff+0, tOff+3, tOff+2, tOff+0, tOff+2, tOff+1)

	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

// makeSubdividedCube builds a cube in [-half, half]^3 with n x n quads per face.
func makeSubdividedCube(half float64, n int) render3d.Mesh {
	type faceSpec struct {
		origin, uAxis, vAxis, normal [3]float64
	}
	faces := []faceSpec{
		{[3]float64{-half, -half, half}, [3]float64{2 * half, 0, 0}, [3]float64{0, 2 * half, 0}, [3]float64{0, 0, 1}},
		{[3]float64{half, -half, -half}, [3]float64{-2 * half, 0, 0}, [3]float64{0, 2 * half, 0}, [3]float64{0, 0, -1}},
		{[3]float64{half, -half, half}, [3]float64{0, 0, -2 * half}, [3]float64{0, 2 * half, 0}, [3]float64{1, 0, 0}},
		{[3]float64{-half, -half, -half}, [3]float64{0, 0, 2 * half}, [3]float64{0, 2 * half, 0}, [3]float64{-1, 0, 0}},
		{[3]float64{-half, half, half}, [3]float64{2 * half, 0, 0}, [3]float64{0, 0, -2 * half}, [3]float64{0, 1, 0}},
		{[3]float64{-half, -half, -half}, [3]float64{2 * half, 0, 0}, [3]float64{0, 0, 2 * half}, [3]float64{0, -1, 0}},
	}
	var pos []math3d.Vec3
	var nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32

	for _, f := range faces {
		base := uint32(len(pos))
		for iv := 0; iv <= n; iv++ {
			v := float64(iv) / float64(n)
			for iu := 0; iu <= n; iu++ {
				u := float64(iu) / float64(n)
				p := math3d.Vec3{
					X: float32(f.origin[0] + u*f.uAxis[0] + v*f.vAxis[0]),
					Y: float32(f.origin[1] + u*f.uAxis[1] + v*f.vAxis[1]),
					Z: float32(f.origin[2] + u*f.uAxis[2] + v*f.vAxis[2]),
				}
				pos = append(pos, p)
				nrm = append(nrm, math3d.Vec3{X: float32(f.normal[0]), Y: float32(f.normal[1]), Z: float32(f.normal[2])})
				uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
			}
		}
		stride := uint32(n + 1)
		for iv := 0; iv < n; iv++ {
			for iu := 0; iu < n; iu++ {
				a := base + uint32(iv)*stride + uint32(iu)
				b := a + 1
				c := a + stride
				d := c + 1
				idx = append(idx, a, b, d, a, d, c)
			}
		}
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestDeformBend90Arc(t *testing.T) {
	beam := makeTestBeam(0.2, 2.0, 20)
	out, rep, err := DeformMesh(beam, SimpleDeformOptions{
		Op:       DeformBend,
		Axis:     DeformAxisY,
		Angle:    90,
		AngleSet: true,
	})
	if err != nil {
		t.Fatalf("DeformMesh bend: %v", err)
	}
	if rep.MaxDisplacement <= 0.5 {
		t.Fatalf("expected substantial bend displacement, got %v", rep.MaxDisplacement)
	}

	// Expected arc radius R = L / (pi/2) = 4 / pi.
	R := 2.0 / (math.Pi / 2.0)
	// Base vertices (orig Y == 0) must stay at Y == 0.
	// Top centerline (orig Y == 2) must curve to roughly (X = R, Y = R).
	var topSumX, topSumY float64
	var topCount int
	for i, orig := range beam.Positions {
		p := out.Positions[i]
		if orig.Y == 0 {
			if math.Abs(float64(p.Y)) > 1e-4 {
				t.Fatalf("base vertex %d moved in Y: got %v, want 0", i, p.Y)
			}
		}
		if math.Abs(float64(orig.Y)-2.0) < 1e-4 {
			topSumX += float64(p.X)
			topSumY += float64(p.Y)
			topCount++
		}
	}
	if topCount == 0 {
		t.Fatal("no top vertices found")
	}
	topMeanX := topSumX / float64(topCount)
	topMeanY := topSumY / float64(topCount)
	if math.Abs(topMeanX-R) > 0.02 || math.Abs(topMeanY-R) > 0.02 {
		t.Fatalf("top centerline = (%.4f, %.4f), want ~(%.4f, %.4f)", topMeanX, topMeanY, R, R)
	}

	// Verify limits "0.5,1" keeps bottom half completely unbent.
	outLim, _, err := DeformMesh(beam, SimpleDeformOptions{
		Op:        DeformBend,
		Axis:      DeformAxisY,
		Angle:     90,
		AngleSet:  true,
		Limits:    [2]float64{0.5, 1.0},
		LimitsSet: true,
	})
	if err != nil {
		t.Fatalf("DeformMesh bend with limits: %v", err)
	}
	for i, orig := range beam.Positions {
		if orig.Y <= 1.0+1e-5 {
			p := outLim.Positions[i]
			if math.Abs(float64(p.X-orig.X)) > 1e-4 || math.Abs(float64(p.Y-orig.Y)) > 1e-4 {
				t.Fatalf("vertex below lower limit moved: orig=%v got=%v", orig, p)
			}
		}
	}
}

func TestDeformTaper(t *testing.T) {
	beam := makeTestBeam(1.0, 2.0, 10)
	out, rep, err := DeformMesh(beam, SimpleDeformOptions{
		Op:        DeformTaper,
		Axis:      DeformAxisY,
		Factor:    0.5,
		FactorSet: true,
	})
	if err != nil {
		t.Fatalf("DeformMesh taper: %v", err)
	}
	if rep.MaxDisplacement <= 0 {
		t.Fatalf("expected positive displacement, got %v", rep.MaxDisplacement)
	}

	maxTopX := 0.0
	maxBotX := 0.0
	for i, orig := range beam.Positions {
		p := out.Positions[i]
		if math.Abs(float64(orig.Y)-2.0) < 1e-4 {
			if ax := math.Abs(float64(p.X)); ax > maxTopX {
				maxTopX = ax
			}
		}
		if math.Abs(float64(orig.Y)) < 1e-4 {
			if ax := math.Abs(float64(p.X)); ax > maxBotX {
				maxBotX = ax
			}
		}
	}
	if math.Abs(maxBotX-0.5) > 1e-4 {
		t.Fatalf("bottom half-width = %.4f, want 0.5", maxBotX)
	}
	if math.Abs(maxTopX-0.25) > 1e-4 {
		t.Fatalf("top half-width = %.4f, want 0.25 (50%% narrowed)", maxTopX)
	}

	// Negative factor flares top.
	flared, _, err := DeformMesh(beam, SimpleDeformOptions{
		Op:        DeformTaper,
		Axis:      DeformAxisY,
		Factor:    -0.5,
		FactorSet: true,
	})
	if err != nil {
		t.Fatalf("DeformMesh taper flare: %v", err)
	}
	maxFlareX := 0.0
	for i, orig := range beam.Positions {
		if math.Abs(float64(orig.Y)-2.0) < 1e-4 {
			if ax := math.Abs(float64(flared.Positions[i].X)); ax > maxFlareX {
				maxFlareX = ax
			}
		}
	}
	if math.Abs(maxFlareX-0.75) > 1e-4 {
		t.Fatalf("flared top half-width = %.4f, want 0.75", maxFlareX)
	}
}

func TestDeformTwist(t *testing.T) {
	beam := makeTestBeam(1.0, 2.0, 12)
	out, _, err := DeformMesh(beam, SimpleDeformOptions{
		Op:       DeformTwist,
		Axis:     DeformAxisY,
		Angle:    90,
		AngleSet: true,
	})
	if err != nil {
		t.Fatalf("DeformMesh twist: %v", err)
	}
	for i, orig := range beam.Positions {
		p := out.Positions[i]
		if math.Abs(float64(orig.Y)) < 1e-4 {
			if math.Abs(float64(p.X-orig.X)) > 1e-4 || math.Abs(float64(p.Z-orig.Z)) > 1e-4 {
				t.Fatalf("bottom vertex rotated: orig=%v got=%v", orig, p)
			}
		}
		if math.Abs(float64(orig.Y)-2.0) < 1e-4 {
			// 90 deg rotation in (X, Z): (x', z') = (-z, x).
			wantX := -float64(orig.Z)
			wantZ := float64(orig.X)
			if math.Abs(float64(p.X)-wantX) > 1e-4 || math.Abs(float64(p.Z)-wantZ) > 1e-4 {
				t.Fatalf("top vertex twisted wrong: orig=%v got=%v want=(%.3f, %.3f)", orig, p, wantX, wantZ)
			}
		}
	}
}

func TestDeformInflate(t *testing.T) {
	cube := makeSubdividedCube(0.5, 4)
	out, rep, err := DeformMesh(cube, SimpleDeformOptions{
		Op:        DeformInflate,
		Factor:    0.2,
		FactorSet: true,
	})
	if err != nil {
		t.Fatalf("DeformMesh inflate: %v", err)
	}
	if rep.AfterBounds.Size[0] <= rep.BeforeBounds.Size[0]+0.2 {
		t.Fatalf("expected inflated X size > %.3f, got %.3f", rep.BeforeBounds.Size[0]+0.2, rep.AfterBounds.Size[0])
	}
	// Check every vertex moved outward from origin.
	for i, orig := range cube.Positions {
		p := out.Positions[i]
		rBefore := math.Sqrt(float64(orig.X*orig.X + orig.Y*orig.Y + orig.Z*orig.Z))
		rAfter := math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z))
		if rAfter <= rBefore+0.05 {
			t.Fatalf("vertex %d did not inflate outward: before=%.4f after=%.4f", i, rBefore, rAfter)
		}
	}
}

func TestDeformSpherify(t *testing.T) {
	cube := makeSubdividedCube(0.5, 4)
	out, _, err := DeformMesh(cube, SimpleDeformOptions{
		Op:        DeformSpherify,
		Factor:    1.0,
		FactorSet: true,
	})
	if err != nil {
		t.Fatalf("DeformMesh spherify: %v", err)
	}
	wantR := math.Sqrt(0.5 * 0.5 * 3.0)
	for i, p := range out.Positions {
		r := math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z))
		if math.Abs(r-wantR) > 1e-4 {
			t.Fatalf("vertex %d radius = %.5f, want %.5f", i, r, wantR)
		}
	}

	// Explicit radius override.
	outR, _, err := DeformMesh(cube, SimpleDeformOptions{
		Op:        DeformSpherify,
		Factor:    1.0,
		FactorSet: true,
		Radius:    2.0,
	})
	if err != nil {
		t.Fatalf("DeformMesh spherify explicit radius: %v", err)
	}
	for i, p := range outR.Positions {
		r := math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z))
		if math.Abs(r-2.0) > 1e-4 {
			t.Fatalf("vertex %d radius = %.5f, want 2.0", i, r)
		}
	}
}

func TestDeformWaveAndNoiseDeterministic(t *testing.T) {
	cube := makeSubdividedCube(0.5, 6)

	w1, repW1, err := DeformMesh(cube, SimpleDeformOptions{
		Op:           DeformWave,
		Axis:         DeformAxisX,
		Amplitude:    0.15,
		AmplitudeSet: true,
		Frequency:    1.0,
		FrequencySet: true,
		Phase:        0.5,
	})
	if err != nil {
		t.Fatalf("DeformMesh wave: %v", err)
	}
	w2, _, err := DeformMesh(cube, SimpleDeformOptions{
		Op:           DeformWave,
		Axis:         DeformAxisX,
		Amplitude:    0.15,
		AmplitudeSet: true,
		Frequency:    1.0,
		FrequencySet: true,
		Phase:        0.5,
	})
	if err != nil {
		t.Fatalf("DeformMesh wave repeat: %v", err)
	}
	if repW1.MaxDisplacement < 0.1 {
		t.Fatalf("expected wave displacement >= 0.1, got %v", repW1.MaxDisplacement)
	}
	for i := range w1.Positions {
		if w1.Positions[i] != w2.Positions[i] {
			t.Fatalf("wave not deterministic at vertex %d: %v vs %v", i, w1.Positions[i], w2.Positions[i])
		}
	}

	n1, repN1, err := DeformMesh(cube, SimpleDeformOptions{
		Op:           DeformNoise,
		Amplitude:    0.2,
		AmplitudeSet: true,
		Frequency:    2.0,
		FrequencySet: true,
		Seed:         42,
	})
	if err != nil {
		t.Fatalf("DeformMesh noise: %v", err)
	}
	n2, _, err := DeformMesh(cube, SimpleDeformOptions{
		Op:           DeformNoise,
		Amplitude:    0.2,
		AmplitudeSet: true,
		Frequency:    2.0,
		FrequencySet: true,
		Seed:         42,
	})
	if err != nil {
		t.Fatalf("DeformMesh noise repeat: %v", err)
	}
	n3, _, err := DeformMesh(cube, SimpleDeformOptions{
		Op:           DeformNoise,
		Amplitude:    0.2,
		AmplitudeSet: true,
		Frequency:    2.0,
		FrequencySet: true,
		Seed:         99,
	})
	if err != nil {
		t.Fatalf("DeformMesh noise seed 99: %v", err)
	}
	if repN1.MaxDisplacement <= 1e-3 {
		t.Fatalf("expected non-zero noise displacement, got %v", repN1.MaxDisplacement)
	}
	for i := range n1.Positions {
		if n1.Positions[i] != n2.Positions[i] {
			t.Fatalf("noise not deterministic at vertex %d: %v vs %v", i, n1.Positions[i], n2.Positions[i])
		}
	}
	diffCount := 0
	for i := range n1.Positions {
		if n1.Positions[i] != n3.Positions[i] {
			diffCount++
		}
	}
	if diffCount == 0 {
		t.Fatal("different noise seeds produced identical meshes")
	}
}

func TestDeformKeepGroundedAndNormalsTangents(t *testing.T) {
	beam := makeTestBeam(0.5, 2.0, 8)
	out, rep, err := DeformMesh(beam, SimpleDeformOptions{
		Op:           DeformInflate,
		Factor:       0.25,
		FactorSet:    true,
		KeepGrounded: true,
	})
	if err != nil {
		t.Fatalf("DeformMesh keep-grounded: %v", err)
	}
	if math.Abs(rep.AfterBounds.Min[1]-rep.BeforeBounds.Min[1]) > 1e-4 {
		t.Fatalf("keep-grounded failed: before minY=%.5f after minY=%.5f", rep.BeforeBounds.Min[1], rep.AfterBounds.Min[1])
	}
	if rep.GroundOffsetY <= 0.1 {
		t.Fatalf("expected positive GroundOffsetY after outward inflate, got %v", rep.GroundOffsetY)
	}
	if len(out.UVs) != len(out.Positions) {
		t.Fatalf("UVs count %d != positions count %d", len(out.UVs), len(out.Positions))
	}
	if len(out.Normals) != len(out.Positions) {
		t.Fatalf("Normals count %d != positions count %d", len(out.Normals), len(out.Positions))
	}
	if len(out.Tangents) != len(out.Positions) {
		t.Fatalf("Tangents count %d != positions count %d", len(out.Tangents), len(out.Positions))
	}
	for i, n := range out.Normals {
		l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(l-1.0) > 1e-3 {
			t.Fatalf("normal %d not unit length: len=%.5f", i, l)
		}
	}
}

func TestDeformValidationErrors(t *testing.T) {
	beam := makeTestBeam(0.5, 1.0, 2)
	cases := []SimpleDeformOptions{
		{Op: "unknown"},
		{Op: DeformBend, Axis: "w"},
		{Op: DeformBend, Limits: [2]float64{0.8, 0.2}, LimitsSet: true},
		{Op: DeformSpherify, Factor: 1.5, FactorSet: true},
		{Op: DeformBend, CreaseAngleDeg: 200, CreaseAngleSet: true},
	}
	for i, tc := range cases {
		if _, _, err := DeformMesh(beam, tc); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
}
