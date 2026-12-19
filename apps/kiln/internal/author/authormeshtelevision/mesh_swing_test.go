package authormeshtelevision

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshSwingAllStylesGeometryIntegrity(t *testing.T) {
	for _, style := range MeshSwingStyles() {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshSwingOptions()
			opts.Style = style

			built, rep, err := BuildMeshSwing(opts)
			if err != nil {
				t.Fatalf("BuildMeshSwing(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != 3 || len(rep.Materials) != 3 {
				t.Fatalf("expected 3 submeshes/materials, got submeshes=%d materials=%v", rep.Submeshes, rep.Materials)
			}
			for _, wantMat := range []string{"swing_frame", "swing_seat", "swing_hardware"} {
				if !slices.Contains(rep.Materials, wantMat) {
					t.Errorf("missing material %q in %v", wantMat, rep.Materials)
				}
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Errorf("expected grounded min Y = 0, got %v", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0.4 {
				t.Errorf("expected positive height, got max Y = %v", rep.BoundsMax[1])
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("part %s attribute length mismatch: pos=%d nrm=%d uv=%d",
							p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for i, pos := range p.Mesh.Positions {
						if !mswgIsFinite(float64(pos.X)) || !mswgIsFinite(float64(pos.Y)) || !mswgIsFinite(float64(pos.Z)) {
							t.Fatalf("part %s vertex %d non-finite: %v", p.Material.Name, i, pos)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !mswgIsFinite(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s normal %d not unit length: %v (len=%v)", p.Material.Name, i, n, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if !mswgIsFinite(float64(uv.X)) || !mswgIsFinite(float64(uv.Y)) {
							t.Fatalf("part %s uv %d non-finite: %v", p.Material.Name, i, uv)
						}
						if uv.X < -1e-4 || uv.X > 1+1e-4 || uv.Y < -1e-4 || uv.Y > 1+1e-4 {
							t.Fatalf("part %s uv %d out of [0,1]: %v", p.Material.Name, i, uv)
						}
					}
					// Verify triangle winding agrees with stored outward normals.
					for i := 0; i < len(p.Mesh.Indices); i += 3 {
						i0, i1, i2 := p.Mesh.Indices[i], p.Mesh.Indices[i+1], p.Mesh.Indices[i+2]
						if int(i0) >= nVerts || int(i1) >= nVerts || int(i2) >= nVerts {
							t.Fatalf("part %s triangle %d index out of range", p.Material.Name, i/3)
						}
						v0 := mswgVec3{float64(p.Mesh.Positions[i0].X), float64(p.Mesh.Positions[i0].Y), float64(p.Mesh.Positions[i0].Z)}
						v1 := mswgVec3{float64(p.Mesh.Positions[i1].X), float64(p.Mesh.Positions[i1].Y), float64(p.Mesh.Positions[i1].Z)}
						v2 := mswgVec3{float64(p.Mesh.Positions[i2].X), float64(p.Mesh.Positions[i2].Y), float64(p.Mesh.Positions[i2].Z)}
						fn := mswgCross(mswgSub(v1, v0), mswgSub(v2, v0))
						if mswgLen(fn) <= 1e-10 {
							continue
						}
						fn = mswgNorm(fn)
						avgN := mswgVec3{
							float64(p.Mesh.Normals[i0].X + p.Mesh.Normals[i1].X + p.Mesh.Normals[i2].X),
							float64(p.Mesh.Normals[i0].Y + p.Mesh.Normals[i1].Y + p.Mesh.Normals[i2].Y),
							float64(p.Mesh.Normals[i0].Z + p.Mesh.Normals[i1].Z + p.Mesh.Normals[i2].Z),
						}
						if mswgDot(fn, avgN) <= 0 {
							t.Fatalf("part %s tri %d winding disagrees with vertex normals: dot=%v", p.Material.Name, i/3, mswgDot(fn, avgN))
						}
					}
				}
			}
		})
	}
}

func TestMeshSwingParkSeatsCount(t *testing.T) {
	prevTris := 0
	for seats := 1; seats <= 4; seats++ {
		opts := DefaultMeshSwingOptions()
		opts.Style = "park"
		opts.Seats = seats
		_, rep, err := BuildMeshSwing(opts)
		if err != nil {
			t.Fatalf("BuildMeshSwing(seats=%d): %v", seats, err)
		}
		if rep.Seats != seats {
			t.Fatalf("report seats = %d, want %d", rep.Seats, seats)
		}
		if rep.Triangles <= prevTris {
			t.Fatalf("seats=%d triangles=%d did not increase over previous %d", seats, rep.Triangles, prevTris)
		}
		prevTris = rep.Triangles
	}
}

func TestMeshSwingAnglePoseability(t *testing.T) {
	// Swinging styles move along Z when SwingAngle != 0.
	for _, style := range []string{"park", "porch", "tire"} {
		t.Run(style, func(t *testing.T) {
			opts0 := DefaultMeshSwingOptions()
			opts0.Style = style
			opts0.SwingAngle = 0
			_, rep0, err := BuildMeshSwing(opts0)
			if err != nil {
				t.Fatalf("angle=0: %v", err)
			}

			optsPos := opts0
			optsPos.SwingAngle = 35
			_, repPos, err := BuildMeshSwing(optsPos)
			if err != nil {
				t.Fatalf("angle=35: %v", err)
			}
			if repPos.BoundsMax[2] <= rep0.BoundsMax[2]+0.1 {
				t.Errorf("%s angle=35 should extend max Z beyond rest (%v <= %v)", style, repPos.BoundsMax[2], rep0.BoundsMax[2])
			}
			if math.Abs(repPos.BoundsMin[1]) > 1e-4 {
				t.Errorf("%s angle=35 should remain grounded at Y=0, got %v", style, repPos.BoundsMin[1])
			}

			optsNeg := opts0
			optsNeg.SwingAngle = -35
			_, repNeg, err := BuildMeshSwing(optsNeg)
			if err != nil {
				t.Fatalf("angle=-35: %v", err)
			}
			if repNeg.BoundsMin[2] >= rep0.BoundsMin[2]-0.1 {
				t.Errorf("%s angle=-35 should extend min Z beyond rest (%v >= %v)", style, repNeg.BoundsMin[2], rep0.BoundsMin[2])
			}
		})
	}

	// Seesaw tilts around Z, raising one end and keeping the fulcrum grounded.
	t.Run("seesaw", func(t *testing.T) {
		opts0 := DefaultMeshSwingOptions()
		opts0.Style = "seesaw"
		opts0.SwingAngle = 0
		_, rep0, err := BuildMeshSwing(opts0)
		if err != nil {
			t.Fatalf("seesaw angle=0: %v", err)
		}
		optsTilt := opts0
		optsTilt.SwingAngle = 20
		_, repTilt, err := BuildMeshSwing(optsTilt)
		if err != nil {
			t.Fatalf("seesaw angle=20: %v", err)
		}
		if repTilt.BoundsMax[1] <= rep0.BoundsMax[1]+0.15 {
			t.Errorf("seesaw tilt should raise max Y (%v <= %v)", repTilt.BoundsMax[1], rep0.BoundsMax[1])
		}
		if math.Abs(repTilt.BoundsMin[1]) > 1e-4 {
			t.Errorf("seesaw tilt should remain grounded at Y=0, got %v", repTilt.BoundsMin[1])
		}
	})
}

func TestMeshSwingColorOverridesAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "swing1.glb")
	out2 := filepath.Join(dir, "swing2.glb")

	opts := DefaultMeshSwingOptions()
	opts.Style = "park"
	opts.Seats = 3
	opts.SwingAngle = 18
	opts.FrameColor = "#cc3322"
	opts.SeatColor = "#2244cc"

	rep1, err := WriteMeshSwingGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshSwingGLB 1: %v", err)
	}
	rep2, err := WriteMeshSwingGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshSwingGLB 2: %v", err)
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", rep1, rep2)
	}

	raw1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	raw2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(raw1, raw2) {
		t.Fatalf("expected byte-identical deterministic GLB output")
	}
	if _, err := gltf.Load(raw1, nil); err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
}

func TestMeshSwingValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*MeshSwingOptions)
	}{
		{"bad style", func(o *MeshSwingOptions) { o.Style = "carousel" }},
		{"zero width", func(o *MeshSwingOptions) { o.Width = 0 }},
		{"neg height", func(o *MeshSwingOptions) { o.Height = -1 }},
		{"nan width", func(o *MeshSwingOptions) { o.Width = math.NaN() }},
		{"seats too high", func(o *MeshSwingOptions) { o.Seats = 5 }},
		{"seats negative", func(o *MeshSwingOptions) { o.Seats = -1 }},
		{"angle too high", func(o *MeshSwingOptions) { o.SwingAngle = 60 }},
		{"angle too low", func(o *MeshSwingOptions) { o.SwingAngle = -50 }},
		{"bad frame color", func(o *MeshSwingOptions) { o.FrameColor = "green" }},
		{"bad seat color", func(o *MeshSwingOptions) { o.SeatColor = "#12345" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSwingOptions()
			tc.edit(&opts)
			if _, _, err := BuildMeshSwing(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
	if _, err := WriteMeshSwingGLB("", DefaultMeshSwingOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
