package authormeshuvcopy

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mtrtMaxVertDiff(a, b *scenemodel.Built) float64 {
	maxD := 0.0
	pa := a.Drawables[0].Parts
	pb := b.Drawables[0].Parts
	for pi := 0; pi < len(pa) && pi < len(pb); pi++ {
		ma := pa[pi].Mesh.Positions
		mb := pb[pi].Mesh.Positions
		for vi := 0; vi < len(ma) && vi < len(mb); vi++ {
			dx := float64(ma[vi].X - mb[vi].X)
			dy := float64(ma[vi].Y - mb[vi].Y)
			dz := float64(ma[vi].Z - mb[vi].Z)
			d := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if d > maxD {
				maxD = d
			}
		}
	}
	return maxD
}

func TestMeshTurretAllStyles(t *testing.T) {
	for _, style := range MeshTurretStyles() {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshTurretOptions()
			opts.Style = style
			built, rep, err := BuildMeshTurret(opts)
			if err != nil {
				t.Fatalf("BuildMeshTurret(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("style %s produced empty mesh: %+v", style, rep)
			}
			if !rep.Glow || !rep.HasEmissive {
				t.Fatalf("style %s expected glow=true hasEmissive=true, got %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("style %s not grounded at Y=0: BoundsMin[1]=%g", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < opts.Height*0.75 || rep.BoundsMax[1] > opts.Height*1.25 {
				t.Fatalf("style %s top Y=%g outside expected range around %g", style, rep.BoundsMax[1], opts.Height)
			}
			for _, wantMat := range []string{"turret_hull", "turret_metal", "turret_glow"} {
				if !slices.Contains(rep.Materials, wantMat) {
					t.Fatalf("style %s missing material %q in %v", style, wantMat, rep.Materials)
				}
			}

			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("part %d invalid counts: pos=%d idx=%d", pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %d attribute mismatch: pos=%d norm=%d uv=%d", pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
				}

				for vi, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("part %d vert %d non-unit normal: %+v (len=%g)", pi, vi, n, l)
					}
					uv := m.UVs[vi]
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) {
						t.Fatalf("part %d vert %d NaN UV", pi, vi)
					}
				}

				// Verify every non-degenerate triangle's geometric winding agrees with its vertex normals.
				for ti := 0; ti < len(m.Indices); ti += 3 {
					p0 := m.Positions[m.Indices[ti]]
					p1 := m.Positions[m.Indices[ti+1]]
					p2 := m.Positions[m.Indices[ti+2]]
					ux, uy, uz := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
					vx, vy, vz := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
					cx := uy*vz - uz*vy
					cy := uz*vx - ux*vz
					cz := ux*vy - uy*vx
					area2 := math.Sqrt(cx*cx + cy*cy + cz*cz)
					if area2 < 1e-10 {
						continue
					}
					n0 := m.Normals[m.Indices[ti]]
					n1 := m.Normals[m.Indices[ti+1]]
					n2 := m.Normals[m.Indices[ti+2]]
					ax := float64(n0.X+n1.X+n2.X) / 3.0
					ay := float64(n0.Y+n1.Y+n2.Y) / 3.0
					az := float64(n0.Z+n1.Z+n2.Z) / 3.0
					dot := (cx*ax + cy*ay + cz*az) / area2
					if dot <= 0 {
						t.Fatalf("style %s part %d tri %d inverted winding vs normal (dot=%g)", style, pi, ti/3, dot)
					}
				}
			}
			if !hasEmissive {
				t.Fatalf("style %s expected emissive material when glow=true", style)
			}
		})
	}
}

func TestMeshTurretYawAndPitchAiming(t *testing.T) {
	for _, style := range MeshTurretStyles() {
		t.Run(style, func(t *testing.T) {
			base := DefaultMeshTurretOptions()
			base.Style = style
			base.Yaw = 0
			base.Pitch = 0
			bBase, rBase, err := BuildMeshTurret(base)
			if err != nil {
				t.Fatalf("base build: %v", err)
			}

			yawed := base
			yawed.Yaw = 90
			bYaw, rYaw, err := BuildMeshTurret(yawed)
			if err != nil {
				t.Fatalf("yaw build: %v", err)
			}
			if rYaw.Yaw != 90 {
				t.Fatalf("report yaw = %g, want 90", rYaw.Yaw)
			}

			pitchedUp := base
			pitchedUp.Pitch = 45
			bUp, rUp, err := BuildMeshTurret(pitchedUp)
			if err != nil {
				t.Fatalf("pitch up build: %v", err)
			}
			if rUp.Pitch != 45 {
				t.Fatalf("report pitch = %g, want 45", rUp.Pitch)
			}

			pitchedDown := base
			pitchedDown.Pitch = -25
			bDown, _, err := BuildMeshTurret(pitchedDown)
			if err != nil {
				t.Fatalf("pitch down build: %v", err)
			}

			yawDiff := mtrtMaxVertDiff(bBase, bYaw)
			if yawDiff < 0.05 {
				t.Fatalf("style %s: yaw=90 produced negligible geometry change (%g)", style, yawDiff)
			}
			pitchDiff := mtrtMaxVertDiff(bUp, bDown)
			if pitchDiff < 0.05 {
				t.Fatalf("style %s: pitch=+45 vs -25 produced negligible geometry change (%g)", style, pitchDiff)
			}
			if math.Abs(rBase.BoundsMin[1]) > 1e-5 || math.Abs(rYaw.BoundsMin[1]) > 1e-5 || math.Abs(rUp.BoundsMin[1]) > 1e-5 {
				t.Fatalf("style %s: turret lost grounding after aiming", style)
			}
		})
	}
}

func TestMeshTurretGlowToggle(t *testing.T) {
	for _, style := range MeshTurretStyles() {
		opts := DefaultMeshTurretOptions()
		opts.Style = style
		opts.Glow = false
		built, rep, err := BuildMeshTurret(opts)
		if err != nil {
			t.Fatalf("style %s glow=false: %v", style, err)
		}
		if rep.Glow || rep.HasEmissive {
			t.Fatalf("style %s expected glow=false hasEmissive=false, got %+v", style, rep)
		}
		for _, part := range built.Drawables[0].Parts {
			if part.Material.Emissive.X != 0 || part.Material.Emissive.Y != 0 || part.Material.Emissive.Z != 0 {
				t.Fatalf("style %s part %q unexpectedly emissive when glow=false: %+v", style, part.Material.Name, part.Material.Emissive)
			}
		}
	}
}

func TestMeshTurretDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "turret_a.glb")
	outB := filepath.Join(dir, "turret_b.glb")

	opts := DefaultMeshTurretOptions()
	opts.Style = MeshTurretStyleLaser
	opts.Height = 2.1
	opts.Yaw = -35
	opts.Pitch = 18
	opts.HullColor = "#e0e6ed"
	opts.MetalColor = "#242b33"
	opts.GlowColor = "#00ffaa"
	opts.Seed = 42

	repA, err := WriteMeshTurretGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshTurretGLB A: %v", err)
	}
	repB, err := WriteMeshTurretGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshTurretGLB B: %v", err)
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
		t.Fatalf("GLB outputs are not byte-identical for identical options")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles || repA.Bytes != len(bytesA) {
		t.Fatalf("report mismatch: A=%+v B=%+v", repA, repB)
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected non-empty glTF meshes")
	}
}

func TestMeshTurretValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshTurretOptions)
	}{
		{"bad style", func(o *MeshTurretOptions) { o.Style = "catapult" }},
		{"height too small", func(o *MeshTurretOptions) { o.Height = 0.1 }},
		{"height too large", func(o *MeshTurretOptions) { o.Height = 20 }},
		{"height NaN", func(o *MeshTurretOptions) { o.Height = math.NaN() }},
		{"yaw too low", func(o *MeshTurretOptions) { o.Yaw = -200 }},
		{"yaw too high", func(o *MeshTurretOptions) { o.Yaw = 200 }},
		{"pitch too low", func(o *MeshTurretOptions) { o.Pitch = -45 }},
		{"pitch too high", func(o *MeshTurretOptions) { o.Pitch = 75 }},
		{"bad hull color", func(o *MeshTurretOptions) { o.HullColor = "red" }},
		{"bad metal color", func(o *MeshTurretOptions) { o.MetalColor = "#12345" }},
		{"bad glow color", func(o *MeshTurretOptions) { o.GlowColor = "#zzzzzz" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTurretOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshTurret(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshTurretGLB("", DefaultMeshTurretOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
