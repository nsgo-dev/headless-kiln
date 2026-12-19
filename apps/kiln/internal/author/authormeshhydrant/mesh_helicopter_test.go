package authormeshhydrant

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshHelicopterAllStyles(t *testing.T) {
	styles := []string{"utility", "gunship", "civilian", "cargo", "vtol"}
	wantMats := []string{"heli_hull", "heli_glass", "heli_trim", "heli_glow"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshHelicopterOptions()
			opts.Style = style

			built, rep, err := BuildMeshHelicopter(opts)
			if err != nil {
				t.Fatalf("BuildMeshHelicopter(%s): %v", style, err)
			}
			if rep.Style != style || rep.Parts != 4 || len(rep.Materials) != 4 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: %+v", style, rep)
			}

			// Grounded at Y = 0.
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: minY=%g", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s height too small: maxY=%g", style, rep.BoundsMax[1])
			}
			// Spans nose (+Z) to tail (-Z).
			if rep.BoundsMax[2] <= 2.0 || rep.BoundsMin[2] >= -2.0 {
				t.Fatalf("%s unexpected Z span: [%g, %g]", style, rep.BoundsMin[2], rep.BoundsMax[2])
			}

			parts := built.Drawables[0].Parts
			if len(parts) != len(wantMats) {
				t.Fatalf("%s expected %d parts, got %d", style, len(wantMats), len(parts))
			}
			for pi, part := range parts {
				if part.Material.Name != wantMats[pi] {
					t.Fatalf("%s part %d material = %q, want %q", style, pi, part.Material.Name, wantMats[pi])
				}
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
					if !mhlcIsFinite(float64(uv.X)) || !mhlcIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %d uv %d non-finite: %+v", style, pi, ui, uv)
					}
				}
				for ti := 0; ti < len(m.Indices); ti += 3 {
					i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
					if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
						t.Fatalf("%s part %d index out of range", style, pi)
					}
					p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
					e1 := mhlcV3(float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z))
					e2 := mhlcV3(float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z))
					fn := e1.Cross(e2)
					if fn.Len() > 1e-9 {
						n0 := m.Normals[i0]
						dot := fn.x*float64(n0.X) + fn.y*float64(n0.Y) + fn.z*float64(n0.Z)
						if dot <= 0 {
							t.Fatalf("%s part %d tri %d winding disagrees with stored normal (dot=%g)", style, pi, ti/3, dot)
						}
					}
				}
			}
		})
	}
}

func TestMeshHelicopterLengthScaling(t *testing.T) {
	optsSmall := DefaultMeshHelicopterOptions()
	optsSmall.Style = "utility"
	optsSmall.Length = 6.0
	_, repSmall, err := BuildMeshHelicopter(optsSmall)
	if err != nil {
		t.Fatalf("small: %v", err)
	}

	optsLarge := DefaultMeshHelicopterOptions()
	optsLarge.Style = "utility"
	optsLarge.Length = 15.0
	_, repLarge, err := BuildMeshHelicopter(optsLarge)
	if err != nil {
		t.Fatalf("large: %v", err)
	}

	spanSmall := repSmall.BoundsMax[2] - repSmall.BoundsMin[2]
	spanLarge := repLarge.BoundsMax[2] - repLarge.BoundsMin[2]
	ratio := spanLarge / spanSmall
	wantRatio := 15.0 / 6.0
	if math.Abs(ratio-wantRatio) > 0.02 {
		t.Fatalf("length scaling ratio = %g, want ~%g", ratio, wantRatio)
	}
}

func TestMeshHelicopterRotorAngleAndGlow(t *testing.T) {
	for _, style := range []string{"utility", "gunship", "civilian", "cargo", "vtol"} {
		opts0 := DefaultMeshHelicopterOptions()
		opts0.Style = style
		opts0.RotorAngle = 0
		opts0.Glow = true
		built0, _, err := BuildMeshHelicopter(opts0)
		if err != nil {
			t.Fatalf("%s angle 0: %v", style, err)
		}

		opts45 := opts0
		opts45.RotorAngle = 45
		opts45.Glow = false
		built45, _, err := BuildMeshHelicopter(opts45)
		if err != nil {
			t.Fatalf("%s angle 45: %v", style, err)
		}

		// Trim part holds spinning rotor/fan blades; vertices must move when rotor-angle changes.
		trim0 := built0.Drawables[0].Parts[2].Mesh.Positions
		trim45 := built45.Drawables[0].Parts[2].Mesh.Positions
		if len(trim0) != len(trim45) {
			t.Fatalf("%s trim vertex count changed with rotor-angle: %d vs %d", style, len(trim0), len(trim45))
		}
		maxDelta := 0.0
		for i := range trim0 {
			dx := float64(trim0[i].X - trim45[i].X)
			dy := float64(trim0[i].Y - trim45[i].Y)
			dz := float64(trim0[i].Z - trim45[i].Z)
			d := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if d > maxDelta {
				maxDelta = d
			}
		}
		if maxDelta < 0.25 {
			t.Fatalf("%s expected rotor-angle 45 to rotate blades significantly, maxDelta=%g", style, maxDelta)
		}

		// Glow material emissive toggles cleanly.
		glowMatOn := built0.Drawables[0].Parts[3].Material.Emissive
		glowMatOff := built45.Drawables[0].Parts[3].Material.Emissive
		if glowMatOn.X+glowMatOn.Y+glowMatOn.Z <= 0.1 {
			t.Fatalf("%s expected emissive > 0 when glow=true, got %+v", style, glowMatOn)
		}
		if glowMatOff.X != 0 || glowMatOff.Y != 0 || glowMatOff.Z != 0 {
			t.Fatalf("%s expected emissive == 0 when glow=false, got %+v", style, glowMatOff)
		}
	}
}

func TestMeshHelicopterCustomColorsAndDeterminismGLB(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "gunship_a.glb")
	outB := filepath.Join(dir, "gunship_b.glb")

	opts := DefaultMeshHelicopterOptions()
	opts.Style = "gunship"
	opts.Length = 12.0
	opts.RotorAngle = 30
	opts.HullColor = "#2a4438"
	opts.GlassColor = "#0b1a2a"
	opts.TrimColor = "#1f242b"

	repA, err := WriteMeshHelicopterGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshHelicopterGLB A: %v", err)
	}
	repB, err := WriteMeshHelicopterGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshHelicopterGLB B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", repA, repB)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output is not deterministic")
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 glTF materials, got %d", len(g.Materials))
	}
}

func TestMeshHelicopterValidationErrors(t *testing.T) {
	base := DefaultMeshHelicopterOptions()

	cases := []struct {
		name string
		mod  func(*MeshHelicopterOptions)
	}{
		{"bad_style", func(o *MeshHelicopterOptions) { o.Style = "blimp" }},
		{"zero_length", func(o *MeshHelicopterOptions) { o.Length = 0 }},
		{"neg_length", func(o *MeshHelicopterOptions) { o.Length = -5 }},
		{"nan_length", func(o *MeshHelicopterOptions) { o.Length = math.NaN() }},
		{"inf_rotor", func(o *MeshHelicopterOptions) { o.RotorAngle = math.Inf(1) }},
		{"bad_hull_color", func(o *MeshHelicopterOptions) { o.HullColor = "red" }},
		{"bad_glass_color", func(o *MeshHelicopterOptions) { o.GlassColor = "#1234" }},
		{"bad_trim_color", func(o *MeshHelicopterOptions) { o.TrimColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := base
			tc.mod(&opts)
			if _, _, err := BuildMeshHelicopter(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshHelicopterGLB("", base); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
