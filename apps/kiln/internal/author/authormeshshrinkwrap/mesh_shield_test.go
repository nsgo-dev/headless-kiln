package authormeshshrinkwrap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshShieldAllStylesAndRoundTrip(t *testing.T) {
	styles := []struct {
		name  string
		wantW float64
		wantH float64
	}{
		{"heater", 0.6, 0.8},
		{"round", 0.7, 0.7},
		{"kite", 0.6, 0.8},
		{"tower", 0.65, 1.2},
		{"scifi", 0.75, 0.9},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshShieldOptions()
			opts.Style = tc.name

			built, rep, err := BuildMeshShield(opts)
			if err != nil {
				t.Fatalf("BuildMeshShield(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Submeshes != 3 {
				t.Fatalf("submeshes = %d, want 3", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.Width-tc.wantW) > 1e-6 || math.Abs(rep.Height-tc.wantH) > 1e-6 {
				t.Fatalf("default dims = (%g, %g), want (%g, %g)", rep.Width, rep.Height, tc.wantW, tc.wantH)
			}

			// Centered at (0, 0, 0) in X and Y, matching width and height.
			gotW := rep.BoundsMax[0] - rep.BoundsMin[0]
			gotH := rep.BoundsMax[1] - rep.BoundsMin[1]
			if math.Abs(gotW-tc.wantW) > 1e-4 || math.Abs(gotH-tc.wantH) > 1e-4 {
				t.Fatalf("bounds span = (%g, %g), want (%g, %g)", gotW, gotH, tc.wantW, tc.wantH)
			}
			cx := 0.5 * (rep.BoundsMin[0] + rep.BoundsMax[0])
			cy := 0.5 * (rep.BoundsMin[1] + rep.BoundsMax[1])
			if math.Abs(cx) > 1e-4 || math.Abs(cy) > 1e-4 {
				t.Fatalf("shield not centered in XY: center=(%g, %g)", cx, cy)
			}
			if rep.BoundsMax[2] <= 0 || rep.BoundsMin[2] >= 0 {
				t.Fatalf("expected shield Z to straddle 0 (front +Z, grip -Z), got [%g, %g]", rep.BoundsMin[2], rep.BoundsMax[2])
			}

			parts := built.Drawables[0].Parts
			if len(parts) != 3 {
				t.Fatalf("parts = %d, want 3", len(parts))
			}
			wantNames := []string{"shield_face", "shield_rim", "shield_grip"}
			for i, p := range parts {
				if p.Material.Name != wantNames[i] {
					t.Fatalf("part[%d] material = %q, want %q", i, p.Material.Name, wantNames[i])
				}
				if len(p.Mesh.Positions) == 0 || len(p.Mesh.Indices) == 0 {
					t.Fatalf("part[%d] (%s) is empty", i, p.Material.Name)
				}
				if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
					t.Fatalf("part[%d] attribute length mismatch", i)
				}
				for vi, n := range p.Mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("part[%d] vert %d non-unit normal (%g,%g,%g) len=%g", i, vi, n.X, n.Y, n.Z, l)
					}
				}
			}

			// Verify front heraldry UVs on shield_face cover [0, 1]^2.
			faceUVs := parts[0].Mesh.UVs
			uMin, uMax := float32(1e9), float32(-1e9)
			vMin, vMax := float32(1e9), float32(-1e9)
			for _, uv := range faceUVs {
				if uv.X < -1e-6 || uv.X > 1+1e-6 || uv.Y < -1e-6 || uv.Y > 1+1e-6 {
					t.Fatalf("face UV out of [0,1]^2: (%g, %g)", uv.X, uv.Y)
				}
				if uv.X < uMin {
					uMin = uv.X
				}
				if uv.X > uMax {
					uMax = uv.X
				}
				if uv.Y < vMin {
					vMin = uv.Y
				}
				if uv.Y > vMax {
					vMax = uv.Y
				}
			}
			if math.Abs(float64(uMin)) > 1e-4 || math.Abs(float64(uMax-1)) > 1e-4 ||
				math.Abs(float64(vMin)) > 1e-4 || math.Abs(float64(vMax-1)) > 1e-4 {
				t.Fatalf("face UVs should span [0,1]^2, got U=[%g,%g] V=[%g,%g]", uMin, uMax, vMin, vMax)
			}

			if tc.name == "scifi" {
				em := parts[0].Material.Emissive
				if em.Y <= 0.5 || em.Z <= 0.5 {
					t.Fatalf("scifi shield_face should have cyan emissive, got %+v", em)
				}
			}

			// GLB write + gltf.Load round-trip.
			outPath := filepath.Join(dir, tc.name+".glb")
			wRep, err := WriteMeshShieldGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshShieldGLB(%s): %v", tc.name, err)
			}
			if wRep.Output != outPath || wRep.Submeshes != 3 {
				t.Fatalf("unexpected write report: %+v", wRep)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != 3 {
				t.Fatalf("glTF materials = %d, want 3", len(g.Materials))
			}
			if len(g.Meshes) == 0 || len(g.Meshes[0].Primitives) != 3 {
				t.Fatalf("expected 3 primitives in glTF mesh, got meshes=%d", len(g.Meshes))
			}
		})
	}
}

func TestMeshShieldExplicitDimensionsAndCurvature(t *testing.T) {
	flatOpts := DefaultMeshShieldOptions()
	flatOpts.Style = "heater"
	flatOpts.Width = 0.8
	flatOpts.Height = 1.0
	flatOpts.Curvature = 0.0

	_, flatRep, err := BuildMeshShield(flatOpts)
	if err != nil {
		t.Fatalf("flat BuildMeshShield: %v", err)
	}
	if math.Abs(flatRep.BoundsMin[0]+0.4) > 1e-4 || math.Abs(flatRep.BoundsMax[0]-0.4) > 1e-4 {
		t.Fatalf("explicit width=0.8 X bounds = [%g, %g], want [-0.4, 0.4]", flatRep.BoundsMin[0], flatRep.BoundsMax[0])
	}
	if math.Abs(flatRep.BoundsMin[1]+0.5) > 1e-4 || math.Abs(flatRep.BoundsMax[1]-0.5) > 1e-4 {
		t.Fatalf("explicit height=1.0 Y bounds = [%g, %g], want [-0.5, 0.5]", flatRep.BoundsMin[1], flatRep.BoundsMax[1])
	}

	curvedOpts := flatOpts
	curvedOpts.Curvature = 0.24
	builtCurved, curvedRep, err := BuildMeshShield(curvedOpts)
	if err != nil {
		t.Fatalf("curved BuildMeshShield: %v", err)
	}
	if curvedRep.BoundsMax[2] <= flatRep.BoundsMax[2]+0.1 {
		t.Fatalf("expected Curvature=0.24 to bow forward along +Z: flatMaxZ=%g curvedMaxZ=%g", flatRep.BoundsMax[2], curvedRep.BoundsMax[2])
	}
	// Verify center front vertex Z is strictly ahead of outer edge front vertex Z.
	facePos := builtCurved.Drawables[0].Parts[0].Mesh.Positions
	centerZ := float64(facePos[0].Z)
	maxEdgeX := 0.0
	edgeZ := centerZ
	for _, p := range facePos {
		if float64(p.Z) > 0 && math.Abs(float64(p.X)) > maxEdgeX {
			maxEdgeX = math.Abs(float64(p.X))
			edgeZ = float64(p.Z)
		}
	}
	if centerZ <= edgeZ+0.1 {
		t.Fatalf("expected bowed centerZ (%g) > edgeZ (%g)", centerZ, edgeZ)
	}
}

func TestMeshShieldDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshShieldOptions()
	opts.Style = "tower"
	opts.Curvature = 0.18
	opts.FaceColor = "#882233"

	p1 := filepath.Join(dir, "s1.glb")
	p2 := filepath.Join(dir, "s2.glb")
	if _, err := WriteMeshShieldGLB(p1, opts); err != nil {
		t.Fatalf("write 1: %v", err)
	}
	if _, err := WriteMeshShieldGLB(p2, opts); err != nil {
		t.Fatalf("write 2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read 1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read 2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic byte-identical GLB output")
	}
}

func TestMeshShieldInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshShieldOptions)
	}{
		{"bad-style", func(o *MeshShieldOptions) { o.Style = "buckler" }},
		{"neg-width", func(o *MeshShieldOptions) { o.Width = -0.5 }},
		{"nan-width", func(o *MeshShieldOptions) { o.Width = math.NaN() }},
		{"neg-height", func(o *MeshShieldOptions) { o.Height = -1 }},
		{"neg-curvature", func(o *MeshShieldOptions) { o.Curvature = -0.01 }},
		{"high-curvature", func(o *MeshShieldOptions) { o.Curvature = 0.6 }},
		{"zero-thickness", func(o *MeshShieldOptions) { o.Thickness = 0 }},
		{"neg-thickness", func(o *MeshShieldOptions) { o.Thickness = -0.02 }},
		{"bad-face-color", func(o *MeshShieldOptions) { o.FaceColor = "blue" }},
		{"bad-rim-color", func(o *MeshShieldOptions) { o.RimColor = "#12345" }},
		{"bad-grip-color", func(o *MeshShieldOptions) { o.GripColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshShieldOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshShield(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshShieldGLB("", DefaultMeshShieldOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
