package authorseamrepair

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshBeaconAllStylesGeometryAndGrounding(t *testing.T) {
	styles := []string{"scifi", "radio", "buoy", "pylon", "signal"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshBeaconOptions()
			opts.Style = style
			opts.Height = 3.6
			opts.Radius = 0.85
			opts.Seed = 42

			built, rep, err := BuildMeshBeacon(opts)
			if err != nil {
				t.Fatalf("BuildMeshBeacon(%s): %v", style, err)
			}
			if rep.Style != style || rep.Materials != 3 || !rep.Active || rep.Beam {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if rep.Vertices < 100 || rep.Triangles < 60 {
				t.Fatalf("expected rich beacon geometry for %s, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: expected grounded Y=0, got BoundsMin[1]=%g", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < opts.Height*0.92 || rep.BoundsMax[1] > opts.Height*1.08 {
				t.Fatalf("%s: expected top near height %g, got BoundsMax[1]=%g", style, opts.Height, rep.BoundsMax[1])
			}

			parts := built.Drawables[0].Parts
			if len(parts) != 3 {
				t.Fatalf("%s: expected 3 parts (body/trim/glow), got %d", style, len(parts))
			}

			for pi, p := range parts {
				m := p.Mesh
				if len(m.Positions) == 0 || len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %d: inconsistent vertex buffers", style, pi)
				}
				for vi, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d vert %d: non-unit normal (%g,%g,%g) len=%g", style, pi, vi, n.X, n.Y, n.Z, l)
					}
				}
				for vi, uv := range m.UVs {
					if !mbcnIsFinite(float64(uv.X)) || !mbcnIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %d vert %d: non-finite UV %+v", style, pi, vi, uv)
					}
				}
				for ti := 0; ti+2 < len(m.Indices); ti += 3 {
					i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
					fnx, fny, fnz := mbcnTriNormal(m.Positions[i0], m.Positions[i1], m.Positions[i2])
					n0, n1, n2 := m.Normals[i0], m.Normals[i1], m.Normals[i2]
					avgX := float64(n0.X+n1.X+n2.X) / 3.0
					avgY := float64(n0.Y+n1.Y+n2.Y) / 3.0
					avgZ := float64(n0.Z+n1.Z+n2.Z) / 3.0
					dot := fnx*avgX + fny*avgY + fnz*avgZ
					if dot <= 0 {
						t.Fatalf("%s part %d tri %d: inverted winding (dot=%g)", style, pi, ti/3, dot)
					}
				}
			}

			// Active glow part must have non-zero emissive vector.
			em := parts[2].Material.Emissive
			if em == (math3d.Vec3{}) {
				t.Fatalf("%s: expected non-zero emissive when active=true", style)
			}
		})
	}
}

func TestMeshBeaconActiveAndBeamToggles(t *testing.T) {
	// Active=false disables emissive on glow material.
	offOpts := DefaultMeshBeaconOptions()
	offOpts.Style = "pylon"
	offOpts.Active = false
	offOpts.Beam = false

	offBuilt, offRep, err := BuildMeshBeacon(offOpts)
	if err != nil {
		t.Fatalf("BuildMeshBeacon(active=false): %v", err)
	}
	if offRep.Active || offRep.Beam || offRep.Materials != 3 {
		t.Fatalf("unexpected off report: %+v", offRep)
	}
	if em := offBuilt.Drawables[0].Parts[2].Material.Emissive; em != (math3d.Vec3{}) {
		t.Fatalf("expected zero emissive when active=false, got %+v", em)
	}

	// Beam=true adds translucent AlphaBlend sky-marker pillar rising above beacon height.
	beamOpts := DefaultMeshBeaconOptions()
	beamOpts.Style = "scifi"
	beamOpts.Height = 3.0
	beamOpts.Active = true
	beamOpts.Beam = true

	beamBuilt, beamRep, err := BuildMeshBeacon(beamOpts)
	if err != nil {
		t.Fatalf("BuildMeshBeacon(beam=true): %v", err)
	}
	if !beamRep.Beam || beamRep.Materials != 4 {
		t.Fatalf("expected 4 materials with beam=true, got %+v", beamRep)
	}
	if beamRep.BoundsMax[1] <= beamOpts.Height*2.0 {
		t.Fatalf("expected sky-marker beam to rise well above height %g, got BoundsMax[1]=%g", beamOpts.Height, beamRep.BoundsMax[1])
	}
	if math.Abs(beamRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded Y=0 with beam=true, got %g", beamRep.BoundsMin[1])
	}
	beamMat := beamBuilt.Drawables[0].Parts[3].Material
	if beamMat.Name != "beacon_beam" || beamMat.AlphaMode != render3d.AlphaBlend || !beamMat.DoubleSided {
		t.Fatalf("unexpected beam material: %+v", beamMat)
	}
	if beamMat.BaseColor.W <= 0 || beamMat.BaseColor.W >= 1 {
		t.Fatalf("expected translucent beam alpha in (0,1), got %g", beamMat.BaseColor.W)
	}
}

func TestMeshBeaconGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "beacon_a.glb")
	outB := filepath.Join(dir, "beacon_b.glb")
	outC := filepath.Join(dir, "beacon_c.glb")

	opts := DefaultMeshBeaconOptions()
	opts.Style = "radio"
	opts.Beam = true
	opts.BodyColor = "#aa3322"
	opts.TrimColor = "#cccccc"
	opts.GlowColor = "#ff4411"
	opts.Seed = 17

	repA, err := WriteMeshBeaconGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshBeaconGLB A: %v", err)
	}
	repB, err := WriteMeshBeaconGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshBeaconGLB B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles || repA.Materials != 4 {
		t.Fatalf("determinism report mismatch: A=%+v B=%+v", repA, repB)
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected byte-identical GLB output for identical options and seed")
	}

	g, err := gltf.Load(rawA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 glTF materials, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 || len(g.Meshes[0].Primitives) == 0 {
		t.Fatalf("expected non-empty glTF mesh primitives")
	}

	// Different seed produces distinct GLB bytes.
	opts.Seed = 99
	if _, err := WriteMeshBeaconGLB(outC, opts); err != nil {
		t.Fatalf("WriteMeshBeaconGLB C: %v", err)
	}
	rawC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(rawA, rawC) {
		t.Fatalf("expected different seed to produce distinct beacon variation")
	}
}

func TestMeshBeaconValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*MeshBeaconOptions)
	}{
		{"bad style", func(o *MeshBeaconOptions) { o.Style = "lighthouse" }},
		{"zero height", func(o *MeshBeaconOptions) { o.Height = 0 }},
		{"negative height", func(o *MeshBeaconOptions) { o.Height = -2 }},
		{"nan height", func(o *MeshBeaconOptions) { o.Height = math.NaN() }},
		{"zero radius", func(o *MeshBeaconOptions) { o.Radius = 0 }},
		{"inf radius", func(o *MeshBeaconOptions) { o.Radius = math.Inf(1) }},
		{"bad body color", func(o *MeshBeaconOptions) { o.BodyColor = "#12345" }},
		{"bad trim color", func(o *MeshBeaconOptions) { o.TrimColor = "zzzzzz" }},
		{"bad glow color", func(o *MeshBeaconOptions) { o.GlowColor = "#gggggg" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBeaconOptions()
			tc.mut(&opts)
			if _, _, err := BuildMeshBeacon(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBeaconGLB("   ", DefaultMeshBeaconOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
