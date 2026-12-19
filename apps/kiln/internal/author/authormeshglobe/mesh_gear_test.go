package authormeshglobe

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshGearAllStyles(t *testing.T) {
	styles := []string{"spur", "spoked", "helical", "bevel", "sprocket"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshGearOptions()
			opts.Style = style
			built, rep, err := BuildMeshGear(opts)
			if err != nil {
				t.Fatalf("BuildMeshGear(%s): %v", style, err)
			}
			if rep.Style != style || rep.Parts != 2 || rep.Materials != 2 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: %+v", style, rep)
			}

			// Centered on origin in X, Y, Z.
			if math.Abs(rep.BoundsMin[0]+rep.BoundsMax[0]) > 1e-3 {
				t.Fatalf("%s X bounds not centered: [%g, %g]", style, rep.BoundsMin[0], rep.BoundsMax[0])
			}
			if math.Abs(rep.BoundsMin[1]+rep.BoundsMax[1]) > 1e-3 {
				t.Fatalf("%s Y bounds not centered: [%g, %g]", style, rep.BoundsMin[1], rep.BoundsMax[1])
			}
			if math.Abs(rep.BoundsMin[2]+rep.BoundsMax[2]) > 1e-3 {
				t.Fatalf("%s Z bounds not centered: [%g, %g]", style, rep.BoundsMin[2], rep.BoundsMax[2])
			}

			// Verify outer radius exceeds pitch radius (teeth protrude past pitch circle).
			if rep.BoundsMax[0] <= opts.Radius {
				t.Fatalf("%s max X (%g) should exceed pitch radius (%g)", style, rep.BoundsMax[0], opts.Radius)
			}

			parts := built.Drawables[0].Parts
			if len(parts) != 2 {
				t.Fatalf("%s expected 2 parts, got %d", style, len(parts))
			}
			if parts[0].Material.Name != "gear_body" || parts[1].Material.Name != "gear_hub" {
				t.Fatalf("%s unexpected material names: %q, %q", style, parts[0].Material.Name, parts[1].Material.Name)
			}

			for pi, part := range parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d invalid counts: pos=%d idx=%d", style, pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %d attribute length mismatch", style, pi)
				}
				for ni, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-4 {
						t.Fatalf("%s part %d normal %d not unit length: %g (%+v)", style, pi, ni, l, n)
					}
				}
				for ui, uv := range m.UVs {
					if !mgerIsFinite(float64(uv.X)) || !mgerIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %d uv %d non-finite: %+v", style, pi, ui, uv)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index %d out of range %d", style, pi, idx, len(m.Positions))
					}
				}
			}
		})
	}
}

func TestMeshGearTeethScaling(t *testing.T) {
	counts := []int{6, 16, 48, 64}
	prevTris := 0
	for _, teeth := range counts {
		opts := DefaultMeshGearOptions()
		opts.Style = "spur"
		opts.Teeth = teeth
		_, rep, err := BuildMeshGear(opts)
		if err != nil {
			t.Fatalf("teeth=%d: %v", teeth, err)
		}
		if rep.Teeth != teeth {
			t.Fatalf("expected teeth=%d, got %d", teeth, rep.Teeth)
		}
		if rep.Triangles <= prevTris {
			t.Fatalf("expected triangles to increase with teeth: teeth=%d got %d <= prev %d", teeth, rep.Triangles, prevTris)
		}
		prevTris = rep.Triangles
	}
}

func TestMeshGearBoreAndSpokes(t *testing.T) {
	// Verify central bore hole stays completely clear of geometry.
	opts := DefaultMeshGearOptions()
	opts.Style = "spoked"
	opts.Radius = 0.6
	opts.Bore = 0.35
	opts.Spokes = 4
	built4, rep4, err := BuildMeshGear(opts)
	if err != nil {
		t.Fatalf("spoked(4): %v", err)
	}
	rBore := opts.Bore * opts.Radius
	for _, part := range built4.Drawables[0].Parts {
		for _, p := range part.Mesh.Positions {
			r := math.Hypot(float64(p.X), float64(p.Y))
			if r < rBore-1e-3 {
				t.Fatalf("vertex penetrates central bore: r=%g < rBore=%g", r, rBore)
			}
		}
	}

	// Increasing spokes increases triangle count for both spoked and sprocket.
	opts.Spokes = 8
	_, rep8, err := BuildMeshGear(opts)
	if err != nil {
		t.Fatalf("spoked(8): %v", err)
	}
	if rep8.Triangles <= rep4.Triangles {
		t.Fatalf("expected more triangles for 8 spokes (%d) than 4 spokes (%d)", rep8.Triangles, rep4.Triangles)
	}

	sOpts := DefaultMeshGearOptions()
	sOpts.Style = "sprocket"
	sOpts.Spokes = 3
	_, sRep3, err := BuildMeshGear(sOpts)
	if err != nil {
		t.Fatalf("sprocket(3): %v", err)
	}
	sOpts.Spokes = 7
	_, sRep7, err := BuildMeshGear(sOpts)
	if err != nil {
		t.Fatalf("sprocket(7): %v", err)
	}
	if sRep7.Triangles <= sRep3.Triangles {
		t.Fatalf("expected more triangles for sprocket 7 spokes/bolts (%d) than 3 (%d)", sRep7.Triangles, sRep3.Triangles)
	}
}

func TestMeshGearHelicalSkew(t *testing.T) {
	optsPos := DefaultMeshGearOptions()
	optsPos.Style = "helical"
	optsPos.Skew = 30.0
	builtPos, _, err := BuildMeshGear(optsPos)
	if err != nil {
		t.Fatalf("helical(+30): %v", err)
	}

	optsNeg := optsPos
	optsNeg.Skew = -30.0
	builtNeg, _, err := BuildMeshGear(optsNeg)
	if err != nil {
		t.Fatalf("helical(-30): %v", err)
	}

	posVerts := builtPos.Drawables[0].Parts[0].Mesh.Positions
	negVerts := builtNeg.Drawables[0].Parts[0].Mesh.Positions
	if len(posVerts) != len(negVerts) {
		t.Fatalf("expected equal vertex counts for +30 and -30 skew")
	}
	maxDiff := 0.0
	for i := range posVerts {
		d := math.Hypot(float64(posVerts[i].X-negVerts[i].X), float64(posVerts[i].Y-negVerts[i].Y))
		if d > maxDiff {
			maxDiff = d
		}
	}
	if maxDiff < 0.01 {
		t.Fatalf("expected opposite helical skew to twist tooth positions, maxDiff=%g", maxDiff)
	}
}

func TestMeshGearBevelTaper(t *testing.T) {
	opts := DefaultMeshGearOptions()
	opts.Style = "bevel"
	built, _, err := BuildMeshGear(opts)
	if err != nil {
		t.Fatalf("bevel: %v", err)
	}
	maxRBack := 0.0
	maxRFront := 0.0
	for _, p := range built.Drawables[0].Parts[0].Mesh.Positions {
		r := math.Hypot(float64(p.X), float64(p.Y))
		if p.Z < -float32(opts.Thickness)*0.25 && r > maxRBack {
			maxRBack = r
		}
		if p.Z > float32(opts.Thickness)*0.25 && r > maxRFront {
			maxRFront = r
		}
	}
	if maxRFront >= maxRBack*0.85 {
		t.Fatalf("expected bevel gear front face (%g) to taper noticeably relative to back face (%g)", maxRFront, maxRBack)
	}
}

func TestMeshGearDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "gear_a.glb")
	outB := filepath.Join(dir, "gear_b.glb")

	opts := DefaultMeshGearOptions()
	opts.Style = "sprocket"
	opts.Teeth = 20
	opts.Spokes = 6
	opts.GearColor = "#c8a050"
	opts.HubColor = "#2c313a"

	repA, err := WriteMeshGearGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshGearGLB(a): %v", err)
	}
	repB, err := WriteMeshGearGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshGearGLB(b): %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", repA, repB)
	}

	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("WriteMeshGearGLB output is not byte-for-byte deterministic")
	}

	g, err := gltf.Load(dataA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 2 {
		t.Fatalf("expected 2 glTF materials, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected non-empty glTF meshes")
	}
}

func TestMeshGearValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshGearOptions)
	}{
		{"bad style", func(o *MeshGearOptions) { o.Style = "worm" }},
		{"teeth too low", func(o *MeshGearOptions) { o.Teeth = 5 }},
		{"teeth too high", func(o *MeshGearOptions) { o.Teeth = 65 }},
		{"radius zero", func(o *MeshGearOptions) { o.Radius = 0 }},
		{"radius nan", func(o *MeshGearOptions) { o.Radius = math.NaN() }},
		{"thickness negative", func(o *MeshGearOptions) { o.Thickness = -0.1 }},
		{"bore too low", func(o *MeshGearOptions) { o.Bore = 0.04 }},
		{"bore too high", func(o *MeshGearOptions) { o.Bore = 0.55 }},
		{"spokes too low", func(o *MeshGearOptions) { o.Spokes = 2 }},
		{"spokes too high", func(o *MeshGearOptions) { o.Spokes = 9 }},
		{"skew too low", func(o *MeshGearOptions) { o.Skew = -46 }},
		{"skew too high", func(o *MeshGearOptions) { o.Skew = 46 }},
		{"bad gear color", func(o *MeshGearOptions) { o.GearColor = "brass" }},
		{"bad hub color", func(o *MeshGearOptions) { o.HubColor = "#12345" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshGearOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshGear(opts); err == nil {
				t.Fatalf("expected validation error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshGearGLB("", DefaultMeshGearOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
