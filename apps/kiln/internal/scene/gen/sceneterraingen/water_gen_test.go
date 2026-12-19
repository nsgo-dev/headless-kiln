package sceneterraingen

import (
	"bytes"
	"image"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestWaterMeshPresetsPhysicsAndSeamlessBounds(t *testing.T) {
	sigs := make(map[WaterPreset]float64, len(waterPresets))
	foamByPreset := make(map[WaterPreset]float64, len(waterPresets))

	for _, preset := range waterPresets {
		res, err := BuildWaterMesh(WaterMeshOptions{
			Preset: preset,
			ResX:   32,
			ResZ:   32,
			SizeX:  64,
			SizeZ:  64,
			Seed:   42,
			Time:   1.5,
		})
		if err != nil {
			t.Fatalf("preset %q: BuildWaterMesh failed: %v", preset, err)
		}
		if res.Scene == nil || res.Scene.Built == nil {
			t.Fatalf("preset %q: nil built scene", preset)
		}
		if res.Stats.Vertices != 32*32 || res.Stats.Triangles != 31*31*2 {
			t.Fatalf("preset %q: unexpected topology verts=%d tris=%d", preset, res.Stats.Vertices, res.Stats.Triangles)
		}
		if !res.Stats.HasTangents || res.Stats.HasVertexColors || res.Stats.MaskAttribute != WaveMaskAttribute {
			t.Fatalf("preset %q: expected tangents, no vertex colors and the %s mask: %+v", preset, WaveMaskAttribute, res.Stats)
		}
		if res.Stats.MaxHeight <= res.Stats.MinHeight {
			t.Fatalf("preset %q: flat wave height range [%.4f, %.4f]", preset, res.Stats.MinHeight, res.Stats.MaxHeight)
		}

		part := res.Scene.Built.Drawables[0].Parts[0]
		if len(part.Mesh.Normals) != len(part.Mesh.Positions) {
			t.Fatalf("preset %q: attribute length mismatch", preset)
		}
		// The wave mask stays out of COLOR_0, which glTF multiplies into the base colour.
		if len(part.VertexColors) > 0 || len(part.Mesh.LinearColors) > 0 {
			t.Fatalf("preset %q: water carries vertex colours", preset)
		}
		maskAttr, ok := part.Mesh.Custom[WaveMaskAttribute]
		if !ok || maskAttr.Components != 4 || maskAttr.Validate(len(part.Mesh.Positions)) != nil {
			t.Fatalf("preset %q: no valid four-float %s attribute", preset, WaveMaskAttribute)
		}
		mask := func(i int) math3d.Vec4 {
			d := maskAttr.Data[4*i : 4*i+4]
			return math3d.Vec4{X: d[0], Y: d[1], Z: d[2], W: d[3]}
		}

		var sig float64
		for i, n := range part.Mesh.Normals {
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-4 {
				t.Fatalf("preset %q: vertex %d normal not unit length: %.6f", preset, i, nLen)
			}
			if n.Y <= 0 {
				t.Fatalf("preset %q: vertex %d normal not upward: %v", preset, i, n)
			}
			c := mask(i)
			if c.X < -1e-5 || c.X > 1+1e-5 || c.Y < -1e-5 || c.Y > 1+1e-5 || c.Z < -1e-5 || c.Z > 1+1e-5 {
				t.Fatalf("preset %q: vertex %d mask out of [0,1]: %v", preset, i, c)
			}
			if math.Abs(float64(c.W)-1.0) > 1e-5 {
				t.Fatalf("preset %q: vertex %d alpha = %f, want 1.0", preset, i, c.W)
			}
			// B channel encodes slope = 1 - normal.Y.
			wantSlope := 1.0 - float64(n.Y)
			if math.Abs(float64(c.Z)-wantSlope) > 1e-4 {
				t.Fatalf("preset %q: vertex %d slope B=%.5f, want %.5f", preset, i, c.Z, wantSlope)
			}
			sig += float64(part.Mesh.Positions[i].Y) * float64((i%19)+1)
		}

		// Periodic boundary check: ix=0 and ix=resX-1 must match in height, normal, and foam.
		for iz := range 32 {
			i0 := iz * 32
			i1 := iz*32 + 31
			if math.Abs(float64(part.Mesh.Positions[i0].Y-part.Mesh.Positions[i1].Y)) > 1e-4 {
				t.Fatalf("preset %q: X seam height mismatch at row %d: %f vs %f", preset, iz, part.Mesh.Positions[i0].Y, part.Mesh.Positions[i1].Y)
			}
			if math.Abs(float64(mask(i0).Y-mask(i1).Y)) > 1e-4 {
				t.Fatalf("preset %q: X seam foam mismatch at row %d", preset, iz)
			}
		}

		sigs[preset] = sig
		foamByPreset[preset] = res.Stats.MaxFoam
	}

	// Verify presets produce distinct wave surfaces.
	for i := 0; i < len(waterPresets); i++ {
		for j := i + 1; j < len(waterPresets); j++ {
			a, b := waterPresets[i], waterPresets[j]
			if math.Abs(sigs[a]-sigs[b]) < 1e-2 {
				t.Errorf("presets %q and %q produced nearly identical surfaces (%.4f vs %.4f)", a, b, sigs[a], sigs[b])
			}
		}
	}

	// Choppy seas must produce stronger Jacobian crest foam than calm water.
	if foamByPreset[WaterPresetChoppy] <= foamByPreset[WaterPresetCalm] {
		t.Fatalf("expected choppy max foam (%.4f) > calm max foam (%.4f)", foamByPreset[WaterPresetChoppy], foamByPreset[WaterPresetCalm])
	}
}

func TestWaterMeshDeterminismAndTimeEvolution(t *testing.T) {
	opts := WaterMeshOptions{
		Preset:     WaterPresetOcean,
		ResX:       32,
		ResZ:       24,
		SizeX:      64,
		SizeZ:      48,
		Seed:       77,
		Time:       2.25,
		Amplitude:  1.1,
		Choppiness: 1.2,
	}
	resA, err := BuildWaterMesh(opts)
	if err != nil {
		t.Fatalf("BuildWaterMesh A: %v", err)
	}
	resB, err := BuildWaterMesh(opts)
	if err != nil {
		t.Fatalf("BuildWaterMesh B: %v", err)
	}
	glbA, _, err := sceneexportglb.ExportGLB(resA.Scene.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(resB.Scene.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("non-deterministic water GLB output (%d vs %d bytes)", len(glbA), len(glbB))
	}
	if !bytes.Contains(glbA, []byte(`"`+WaveMaskAttribute+`"`)) || bytes.Contains(glbA, []byte(`"COLOR_0"`)) {
		t.Fatalf("water GLB must carry %s and no COLOR_0", WaveMaskAttribute)
	}

	// Advancing time must move the wave surface.
	optsLater := opts
	optsLater.Time = 5.0
	resLater, err := BuildWaterMesh(optsLater)
	if err != nil {
		t.Fatalf("BuildWaterMesh later: %v", err)
	}
	pA := resA.Scene.Built.Drawables[0].Parts[0].Mesh.Positions
	pL := resLater.Scene.Built.Drawables[0].Parts[0].Mesh.Positions
	diffSum := 0.0
	for i := range pA {
		diffSum += math.Abs(float64(pA[i].Y - pL[i].Y))
	}
	if diffSum < 1.0 {
		t.Fatalf("advancing time had negligible wave motion (total |dy| = %.4f)", diffSum)
	}
}

func TestWaterMapsSeamlessAndFlowModes(t *testing.T) {
	const sz = 64

	// Bake all three maps and verify determinism.
	opts := WaterMapsOptions{
		Preset:       WaterPresetOcean,
		Seed:         123,
		Time:         1.0,
		TexSize:      sz,
		FlowMode:     FlowModeTurbulent,
		WantNormal:   true,
		WantCaustics: true,
		WantFlowmap:  true,
	}
	mA, err := BakeWaterMaps(opts)
	if err != nil {
		t.Fatalf("BakeWaterMaps A: %v", err)
	}
	mB, err := BakeWaterMaps(opts)
	if err != nil {
		t.Fatalf("BakeWaterMaps B: %v", err)
	}
	if !bytes.Equal(mA.NormalMap.Pix, mB.NormalMap.Pix) {
		t.Fatalf("non-deterministic normal map")
	}
	if !bytes.Equal(mA.CausticsMap.Pix, mB.CausticsMap.Pix) {
		t.Fatalf("non-deterministic caustics map")
	}
	if !bytes.Equal(mA.FlowMap.Pix, mB.FlowMap.Pix) {
		t.Fatalf("non-deterministic flow map")
	}

	// Normal map: must be unit-length upward tangent normals with non-flat wave detail.
	nonFlat := 0
	for y := range sz {
		for x := range sz {
			c := mA.NormalMap.NRGBAAt(x, y)
			if c.A != 255 {
				t.Fatalf("normal map (%d,%d) alpha = %d, want 255", x, y, c.A)
			}
			if c.B < 128 {
				t.Fatalf("normal map (%d,%d) B=%d, expected upward tangent normal (+Z >= 128)", x, y, c.B)
			}
			if math.Abs(float64(c.R)-128) > 3 || math.Abs(float64(c.G)-128) > 3 {
				nonFlat++
			}
		}
	}
	if nonFlat < sz*sz/4 {
		t.Fatalf("normal map looks too flat: only %d/%d tilted pixels", nonFlat, sz*sz)
	}

	// Caustics map: must have both dark interiors and bright caustic ridges.
	minC, maxC := uint8(255), uint8(0)
	for y := range sz {
		for x := range sz {
			c := mA.CausticsMap.NRGBAAt(x, y)
			if c.R != c.G || c.G != c.B || c.A != 255 {
				t.Fatalf("caustics (%d,%d) unexpected RGBA %+v", x, y, c)
			}
			if c.R < minC {
				minC = c.R
			}
			if c.R > maxC {
				maxC = c.R
			}
		}
	}
	if minC > 40 || maxC < 180 {
		t.Fatalf("caustics dynamic range too narrow: [%d, %d]", minC, maxC)
	}

	// Seamless tiling check: wrap-boundary step error must stay comparable to interior step error.
	assertSeamlessImage(t, "normal", mA.NormalMap)
	assertSeamlessImage(t, "caustics", mA.CausticsMap)
	assertSeamlessImage(t, "turbulent flow", mA.FlowMap)

	// Verify all 4 flow modes produce expected directional signatures.
	for _, mode := range flowModes {
		fm, err := BakeWaterMaps(WaterMapsOptions{
			Preset:      WaterPresetOcean,
			Seed:        123,
			TexSize:     sz,
			FlowMode:    mode,
			WantFlowmap: true,
		})
		if err != nil {
			t.Fatalf("flow mode %q failed: %v", mode, err)
		}
		if fm.FlowMap == nil || fm.NormalMap != nil || fm.CausticsMap != nil {
			t.Fatalf("flow mode %q: expected only FlowMap baked", mode)
		}
		switch mode {
		case FlowModeRiver:
			sumR := 0
			for y := range sz {
				for x := range sz {
					sumR += int(fm.FlowMap.NRGBAAt(x, y).R)
				}
			}
			meanR := float64(sumR) / float64(sz*sz)
			if meanR < 165 {
				t.Fatalf("river flow mean R = %.1f, expected strong +X flow (> 165)", meanR)
			}
		case FlowModeVortex:
			// Right of center should swirl +Y (G > 128), left of center should swirl -Y (G < 128).
			right := fm.FlowMap.NRGBAAt(sz*3/4, sz/2)
			left := fm.FlowMap.NRGBAAt(sz/4, sz/2)
			if right.G <= 140 || left.G >= 116 {
				t.Fatalf("vortex swirl unexpected: right=%+v left=%+v", right, left)
			}
			corner := fm.FlowMap.NRGBAAt(0, 0)
			if corner.B != 0 {
				t.Fatalf("vortex outer corner speed B=%d, want 0", corner.B)
			}
		case FlowModeRadial:
			// Right of center flows +X (R > 128), left flows -X (R < 128).
			right := fm.FlowMap.NRGBAAt(sz*3/4, sz/2)
			left := fm.FlowMap.NRGBAAt(sz/4, sz/2)
			if right.R <= 140 || left.R >= 116 {
				t.Fatalf("radial flow unexpected: right=%+v left=%+v", right, left)
			}
		}
	}
}

func assertSeamlessImage(t *testing.T, label string, img *image.NRGBA) {
	t.Helper()
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()

	// Compare average L1 pixel difference across the wrap seam vs across adjacent interior columns/rows.
	var seamX, interiorX, seamY, interiorY float64
	pixDiff := func(x0, y0, x1, y1 int) float64 {
		c0 := img.NRGBAAt(x0, y0)
		c1 := img.NRGBAAt(x1, y1)
		return math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
	}
	for y := range h {
		seamX += pixDiff(w-1, y, 0, y)
		interiorX += pixDiff(w/2-1, y, w/2, y)
	}
	for x := range w {
		seamY += pixDiff(x, h-1, x, 0)
		interiorY += pixDiff(x, h/2-1, x, h/2)
	}
	seamX /= float64(h)
	interiorX /= float64(h)
	seamY /= float64(w)
	interiorY /= float64(w)

	if seamX > math.Max(interiorX*2.0+6.0, 18.0) {
		t.Fatalf("%s map has visible X tiling seam: seamDiff=%.2f vs interiorDiff=%.2f", label, seamX, interiorX)
	}
	if seamY > math.Max(interiorY*2.0+6.0, 18.0) {
		t.Fatalf("%s map has visible Y tiling seam: seamDiff=%.2f vs interiorDiff=%.2f", label, seamY, interiorY)
	}
}

func TestWaterValidation(t *testing.T) {
	meshCases := []struct {
		name string
		opts WaterMeshOptions
	}{
		{"bad preset", WaterMeshOptions{Preset: "lava"}},
		{"res too small", WaterMeshOptions{ResX: 1, ResZ: 1}},
		{"res too large", WaterMeshOptions{ResX: 2048, ResZ: 16}},
		{"negative amplitude", WaterMeshOptions{Amplitude: -1}},
		{"negative choppiness", WaterMeshOptions{Choppiness: -0.5}},
		{"nan time", WaterMeshOptions{Time: math.NaN()}},
		{"negative size", WaterMeshOptions{SizeX: -10, SizeZ: 10}},
	}
	for _, tc := range meshCases {
		t.Run("mesh/"+tc.name, func(t *testing.T) {
			if _, err := BuildWaterMesh(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	mapCases := []struct {
		name string
		opts WaterMapsOptions
	}{
		{"bad preset", WaterMapsOptions{Preset: "mud"}},
		{"bad flow mode", WaterMapsOptions{FlowMode: "whirlpool"}},
		{"tex size too small", WaterMapsOptions{TexSize: 4}},
		{"tex size too large", WaterMapsOptions{TexSize: 8192}},
		{"negative amplitude", WaterMapsOptions{Amplitude: -2}},
	}
	for _, tc := range mapCases {
		t.Run("maps/"+tc.name, func(t *testing.T) {
			if _, err := BakeWaterMaps(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
