package scenevfx

import (
	"bytes"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestWeatherFXAllTypesDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()

	for _, wt := range WeatherFXTypes() {
		t.Run(wt, func(t *testing.T) {
			spec := WeatherFXSpec{
				Type:        wt,
				WithTexture: true,
				Seed:        7,
			}
			scA, stA, err := BuildWeatherFX(spec)
			if err != nil {
				t.Fatalf("BuildWeatherFX(%s) A failed: %v", wt, err)
			}
			scB, stB, err := BuildWeatherFX(spec)
			if err != nil {
				t.Fatalf("BuildWeatherFX(%s) B failed: %v", wt, err)
			}
			if stA != stB {
				t.Fatalf("non-deterministic stats: %+v vs %+v", stA, stB)
			}
			if stA.Type != wt || stA.Vertices == 0 || stA.Triangles == 0 || stA.Elements == 0 {
				t.Fatalf("unexpected empty geometry: %+v", stA)
			}
			if !stA.HasUVs || !stA.HasNormals || !stA.HasTangents || !stA.HasVertexColors || !stA.HasTexture {
				t.Fatalf("missing required attributes: %+v", stA)
			}
			if !stA.DoubleSided {
				t.Fatalf("expected double-sided material")
			}
			if stA.BlendMode != WeatherBlendAlpha && stA.BlendMode != WeatherBlendAdditive {
				t.Fatalf("unexpected blendMode %q", stA.BlendMode)
			}
			if stA.ScrollUV[0] == 0 && stA.ScrollUV[1] == 0 {
				t.Fatalf("expected non-zero scrollUV speed vector, got %v", stA.ScrollUV)
			}
			if stA.Bounds.Max[0] <= stA.Bounds.Min[0] || stA.Bounds.Max[1] <= stA.Bounds.Min[1] {
				t.Fatalf("degenerate bounds: %+v", stA.Bounds)
			}

			part := scA.Built.Drawables[0].Parts[0]
			if part.Material.AlphaMode != render3d.AlphaBlend {
				t.Fatalf("expected AlphaBlend material, got %v", part.Material.AlphaMode)
			}
			if part.Material.BaseColorTexture == nil || part.Material.BaseColorTexture.Image == nil {
				t.Fatalf("expected embedded procedural BaseColorTexture")
			}
			checkWeatherTextureImage(t, wt, part.Material.BaseColorTexture.Image)

			for i, n := range part.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("vertex %d non-unit normal %v (len=%v)", i, n, l)
				}
			}

			// GLB export determinism + embedded texture round-trip reload.
			glbA, rep, err := sceneexportglb.ExportGLB(scA.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB A failed: %v", err)
			}
			glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB B failed: %v", err)
			}
			if !bytes.Equal(glbA, glbB) {
				t.Fatalf("GLB output not byte-identical for %s", wt)
			}
			if rep.Meshes != 1 || rep.Materials != 1 {
				t.Fatalf("expected 1 mesh and 1 material, got meshes=%d materials=%d", rep.Meshes, rep.Materials)
			}

			glbName := wt + ".glb"
			if err := os.WriteFile(filepath.Join(dir, glbName), glbA, 0o644); err != nil {
				t.Fatalf("write glb: %v", err)
			}
			reloaded, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), glbName, scenecore2.ImportOptions{})
			if err != nil {
				t.Fatalf("LoadModelFS(%s): %v (diags=%+v)", glbName, err, ds)
			}
			if reloaded.Built == nil || len(reloaded.Built.Drawables) == 0 || len(reloaded.Built.Drawables[0].Parts) == 0 {
				t.Fatalf("reloaded GLB %s has no drawable parts", glbName)
			}
			rp := reloaded.Built.Drawables[0].Parts[0]
			if len(rp.Mesh.Positions) != stA.Vertices {
				t.Fatalf("round-trip vertex count mismatch: got %d, want %d", len(rp.Mesh.Positions), stA.Vertices)
			}
			if len(rp.Mesh.UVs) != stA.Vertices {
				t.Fatalf("round-trip UV count mismatch: got %d, want %d", len(rp.Mesh.UVs), stA.Vertices)
			}
			if !rp.Material.DoubleSided {
				t.Fatalf("round-trip lost DoubleSided flag")
			}
			if rp.Material.BaseColorTexture == nil || rp.Material.BaseColorTexture.Image == nil {
				t.Fatalf("round-trip lost embedded BaseColorTexture")
			}
		})
	}
}

func checkWeatherTextureImage(t *testing.T, label string, img image.Image) {
	t.Helper()
	b := img.Bounds()
	if b.Dx() < 64 || b.Dy() < 64 {
		t.Fatalf("%s texture too small: %v", label, b)
	}
	var minA, maxA uint8 = 255, 0
	for y := b.Min.Y; y < b.Max.Y; y += 2 {
		for x := b.Min.X; x < b.Max.X; x += 2 {
			_, _, _, a16 := img.At(x, y).RGBA()
			a := uint8(a16 >> 8)
			if a < minA {
				minA = a
			}
			if a > maxA {
				maxA = a
			}
		}
	}
	if maxA <= minA+20 {
		t.Fatalf("%s procedural texture lacks alpha contrast: minA=%d maxA=%d", label, minA, maxA)
	}
}

func TestWeatherFXRainSheetsVerticalUVsAndWindTilt(t *testing.T) {
	tilt0 := 0.0
	tilt30 := 30.0

	sc0, st0, err := BuildWeatherFX(WeatherFXSpec{
		Type:        WeatherTypeRainSheets,
		Radius:      5.0,
		Height:      10.0,
		Density:     1.0,
		WindTiltDeg: &tilt0,
		Seed:        3,
	})
	if err != nil {
		t.Fatalf("BuildWeatherFX rain-sheets tilt=0: %v", err)
	}
	sc30, st30, err := BuildWeatherFX(WeatherFXSpec{
		Type:        WeatherTypeRainSheets,
		Radius:      5.0,
		Height:      10.0,
		Density:     1.0,
		WindTiltDeg: &tilt30,
		Seed:        3,
	})
	if err != nil {
		t.Fatalf("BuildWeatherFX rain-sheets tilt=30: %v", err)
	}

	if st0.BlendMode != WeatherBlendAlpha {
		t.Fatalf("rain-sheets blendMode = %q, want %q", st0.BlendMode, WeatherBlendAlpha)
	}
	if st0.ScrollUV[1] >= 0 {
		t.Fatalf("rain-sheets should scroll downward (negative V speed), got %v", st0.ScrollUV)
	}
	if st30.Bounds.Max[0] <= st0.Bounds.Max[0]+0.5 {
		t.Fatalf("wind-tilt=30 should shear rain curtains horizontally: maxX(0)=%v maxX(30)=%v", st0.Bounds.Max[0], st30.Bounds.Max[0])
	}

	// Verify V increases continuously with Y and top/bottom vertices fade to alpha 0.
	part := sc0.Built.Drawables[0].Parts[0]
	var maxV float32
	for i, pos := range part.Mesh.Positions {
		uv := part.Mesh.UVs[i]
		a := part.VertexColors[i].W
		if uv.Y > maxV {
			maxV = uv.Y
		}
		if pos.Y <= 1e-4 && uv.Y > 1e-4 {
			t.Fatalf("rain vertex %d at Y=0 has non-zero V=%v", i, uv.Y)
		}
		if pos.Y <= 1e-4 && a > 1e-4 {
			t.Fatalf("rain vertex %d at Y=0 should fade to alpha 0, got %v", i, a)
		}
		if pos.Y >= 10.0-1e-4 && a > 1e-4 {
			t.Fatalf("rain vertex %d at Y=H should fade to alpha 0, got %v", i, a)
		}
	}
	if maxV < 1.0 {
		t.Fatalf("expected continuous vertical UVs spanning >= 1.0, got maxV=%v", maxV)
	}
	_ = sc30
}

func TestWeatherFXLightningBoltBranchingGeometry(t *testing.T) {
	scLow, stLow, err := BuildWeatherFX(WeatherFXSpec{
		Type:    WeatherTypeLightningBolt,
		Radius:  2.0,
		Height:  12.0,
		Density: 0.5,
		Seed:    11,
	})
	if err != nil {
		t.Fatalf("BuildWeatherFX lightning low density: %v", err)
	}
	scHigh, stHigh, err := BuildWeatherFX(WeatherFXSpec{
		Type:    WeatherTypeLightningBolt,
		Radius:  2.0,
		Height:  12.0,
		Density: 2.0,
		Seed:    11,
	})
	if err != nil {
		t.Fatalf("BuildWeatherFX lightning high density: %v", err)
	}

	if stLow.BlendMode != WeatherBlendAdditive {
		t.Fatalf("lightning-bolt blendMode = %q, want %q", stLow.BlendMode, WeatherBlendAdditive)
	}
	if stLow.Branches < 2 {
		t.Fatalf("expected at least 2 secondary forks, got %d", stLow.Branches)
	}
	if stHigh.Branches <= stLow.Branches {
		t.Fatalf("higher density should spawn more lightning branches: low=%d high=%d", stLow.Branches, stHigh.Branches)
	}
	if stHigh.Triangles <= stLow.Triangles {
		t.Fatalf("higher density should produce more triangles: low=%d high=%d", stLow.Triangles, stHigh.Triangles)
	}
	if stLow.Bounds.Min[1] > 0.1 || stLow.Bounds.Max[1] < 11.9 {
		t.Fatalf("lightning bolt should span [0, 12] vertically, got Y=[%v, %v]", stLow.Bounds.Min[1], stLow.Bounds.Max[1])
	}
	if stLow.Bounds.Max[0]-stLow.Bounds.Min[0] < 0.3 || stLow.Bounds.Max[2]-stLow.Bounds.Min[2] < 0.3 {
		t.Fatalf("lightning bolt lacks 3D jagged/branching spread: bounds=%+v", stLow.Bounds)
	}
	if stLow.Emissive < 2.0 {
		t.Fatalf("lightning bolt should have intense default emissive, got %v", stLow.Emissive)
	}
	_ = scLow
	_ = scHigh
}

func TestWeatherFXGodRaysTopToBottomAlphaFade(t *testing.T) {
	sc, st, err := BuildWeatherFX(WeatherFXSpec{
		Type:   WeatherTypeGodRays,
		Radius: 4.0,
		Height: 10.0,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("BuildWeatherFX god-rays: %v", err)
	}
	if st.BlendMode != WeatherBlendAdditive {
		t.Fatalf("god-rays blendMode = %q, want %q", st.BlendMode, WeatherBlendAdditive)
	}
	if st.AlphaMin > 1e-5 || math.Abs(st.AlphaMax-0.8) > 1e-4 {
		t.Fatalf("god-rays alpha range = [%v, %v], want [0.0, 0.8]", st.AlphaMin, st.AlphaMax)
	}

	part := sc.Built.Drawables[0].Parts[0]
	var topCount, botCount int
	for i, pos := range part.Mesh.Positions {
		a := float64(part.VertexColors[i].W)
		if pos.Y <= 1e-4 {
			botCount++
			if a > 1e-4 {
				t.Fatalf("god-rays ground vertex %d has alpha %v, want 0", i, a)
			}
		} else if pos.Y >= 10.0-1e-4 {
			topCount++
			if math.Abs(a-0.8) > 1e-3 {
				t.Fatalf("god-rays source vertex %d has alpha %v, want 0.8", i, a)
			}
		}
	}
	if topCount == 0 || botCount == 0 {
		t.Fatalf("expected vertices at both source and ground, got top=%d bot=%d", topCount, botCount)
	}
}

func TestWeatherFXSnowPhaseAndFogEdgeFade(t *testing.T) {
	// Without the phase, every flake and leaf keeps the tint's own ratio of blue to red.
	for _, tc := range []struct{ kind, tint string }{{WeatherTypeSnowDrift, "#ffffff"}, {WeatherTypeFallingLeaves, "#ff8000"}} {
		sc, _, err := BuildWeatherFX(WeatherFXSpec{Type: tc.kind, Color: tc.tint, Seed: 9})
		if err != nil {
			t.Fatalf("BuildWeatherFX %s: %v", tc.kind, err)
		}
		for i, c := range sc.Built.Drawables[0].Parts[0].VertexColors {
			want := c.X
			if tc.kind == WeatherTypeFallingLeaves {
				want = 0
			}
			if c.Z != want {
				t.Fatalf("%s %s vertex %d has blue %v, want %v", tc.kind, tc.tint, i, c.Z, want)
			}
		}
	}

	scSnow, _, err := BuildWeatherFX(WeatherFXSpec{Type: WeatherTypeSnowDrift, Seed: 9, WindColors: true})
	if err != nil {
		t.Fatalf("BuildWeatherFX snow-drift: %v", err)
	}
	snowColors := scSnow.Built.Drawables[0].Parts[0].VertexColors
	var minB, maxB float32 = 10, -10
	for _, c := range snowColors {
		if c.Z < minB {
			minB = c.Z
		}
		if c.Z > maxB {
			maxB = c.Z
		}
	}
	if minB > 0.1 || maxB < 0.9 {
		t.Fatalf("snow-drift COLOR_0.B phase should span [0,1], got [%v, %v]", minB, maxB)
	}

	scFog, stFog, err := BuildWeatherFX(WeatherFXSpec{Type: WeatherTypeFogCards, Seed: 9})
	if err != nil {
		t.Fatalf("BuildWeatherFX fog-cards: %v", err)
	}
	if stFog.AlphaMin > 1e-5 || stFog.AlphaMax < 0.5 {
		t.Fatalf("fog-cards should radially fade from 0 at border to >0.5 at center, got [%v, %v]", stFog.AlphaMin, stFog.AlphaMax)
	}
	_ = scFog
}

func TestWeatherFXValidationErrors(t *testing.T) {
	badTilt := 95.0
	negEm := -0.5

	cases := []WeatherFXSpec{
		{Type: ""},
		{Type: "tornado"},
		{Type: WeatherTypeRainSheets, Radius: -1},
		{Type: WeatherTypeRainSheets, Height: -2},
		{Type: WeatherTypeRainSheets, Density: -0.5},
		{Type: WeatherTypeRainSheets, WindTiltDeg: &badTilt},
		{Type: WeatherTypeRainSheets, Color: "not-a-color"},
		{Type: WeatherTypeRainSheets, Emissive: &negEm},
		{Type: WeatherTypeRainSheets, WindColors: true},
	}
	for i, spec := range cases {
		if _, _, err := BuildWeatherFX(spec); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, spec)
		}
	}
}
