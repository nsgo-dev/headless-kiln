package authormeshglobe

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshGazeboAllStylesGeometryAndGrounding(t *testing.T) {
	styles := []struct {
		name         string
		defaultSides int
		minMaterials int
	}{
		{"victorian", 8, 5},
		{"pavilion", 6, 5},
		{"rotunda", 8, 5},
		{"pergola", 4, 5},
		{"bandstand", 8, 5},
	}

	for _, st := range styles {
		t.Run(st.name, func(t *testing.T) {
			opts := DefaultMeshGazeboOptions()
			opts.Style = st.name
			built, rep, err := BuildMeshGazebo(opts)
			if err != nil {
				t.Fatalf("BuildMeshGazebo(%s): %v", st.name, err)
			}
			if rep.Style != st.name {
				t.Fatalf("expected style %s, got %s", st.name, rep.Style)
			}
			if rep.Sides != st.defaultSides {
				t.Fatalf("expected default sides %d for %s, got %d", st.defaultSides, st.name, rep.Sides)
			}
			if !rep.Railings {
				t.Fatalf("expected default railings=true for %s", st.name)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh for %s: verts=%d tris=%d", st.name, rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) < st.minMaterials {
				t.Fatalf("expected at least %d materials for %s, got %d (%v)", st.minMaterials, st.name, len(rep.Materials), rep.Materials)
			}

			// Grounding at Y = 0 and total height close to requested height.
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: BoundsMin[1]=%v", st.name, rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 0.15 {
				t.Fatalf("%s height mismatch: BoundsMax[1]=%v want ~%v", st.name, rep.BoundsMax[1], opts.Height)
			}

			// Verify unit normals, finite positions/UVs, and outward CCW winding.
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("%s part %s attribute length mismatch", st.name, part.Material.Name)
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s normal[%d] not unit length: %v (len=%v)", st.name, part.Material.Name, i, n, l)
						}
					}
					for i, uv := range m.UVs {
						if !mgzbIsFinite(float64(uv.X)) || !mgzbIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s uv[%d] not finite: %v", st.name, part.Material.Name, i, uv)
						}
					}
					for i := 0; i+2 < len(m.Indices); i += 3 {
						ia, ib, ic := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
						pa, pb, pc := m.Positions[ia], m.Positions[ib], m.Positions[ic]
						ux, uy, uz := float64(pb.X-pa.X), float64(pb.Y-pa.Y), float64(pb.Z-pa.Z)
						vx, vy, vz := float64(pc.X-pa.X), float64(pc.Y-pa.Y), float64(pc.Z-pa.Z)
						cx, cy, cz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
						area := math.Sqrt(cx*cx + cy*cy + cz*cz)
						if area < 1e-9 {
							continue
						}
						na := m.Normals[ia]
						dot := cx*float64(na.X) + cy*float64(na.Y) + cz*float64(na.Z)
						if dot <= 0 {
							t.Fatalf("%s part %s tri %d inverted winding: dot=%v", st.name, part.Material.Name, i/3, dot)
						}
					}
				}
			}
		})
	}
}

func TestMeshGazeboRailingsAndSidesOptions(t *testing.T) {
	for _, style := range []string{"victorian", "pavilion", "rotunda", "pergola", "bandstand"} {
		withRail := DefaultMeshGazeboOptions()
		withRail.Style = style
		withRail.Railings = true
		_, repWith, err := BuildMeshGazebo(withRail)
		if err != nil {
			t.Fatalf("%s railings=true: %v", style, err)
		}

		noRail := withRail
		noRail.Railings = false
		_, repNo, err := BuildMeshGazebo(noRail)
		if err != nil {
			t.Fatalf("%s railings=false: %v", style, err)
		}
		if repWith.Triangles <= repNo.Triangles {
			t.Fatalf("%s expected railings=true (%d tris) > railings=false (%d tris)", style, repWith.Triangles, repNo.Triangles)
		}
	}

	// Verify explicit sides override from 4 to 12.
	for _, sides := range []int{4, 6, 8, 10, 12} {
		opts := DefaultMeshGazeboOptions()
		opts.Style = "victorian"
		opts.Sides = sides
		_, rep, err := BuildMeshGazebo(opts)
		if err != nil {
			t.Fatalf("sides=%d: %v", sides, err)
		}
		if rep.Sides != sides {
			t.Fatalf("expected sides=%d, got %d", sides, rep.Sides)
		}
	}
}

func TestMeshGazeboGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "gazebo1.glb")
	out2 := filepath.Join(dir, "gazebo2.glb")

	opts := DefaultMeshGazeboOptions()
	opts.Style = "pavilion"
	opts.Radius = 2.8
	opts.Height = 4.6
	opts.Sides = 6
	opts.BodyColor = "#a82e24"
	opts.RoofColor = "#343e48"
	opts.FloorColor = "#b89c74"

	rep1, err := WriteMeshGazeboGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshGazeboGLB #1: %v", err)
	}
	rep2, err := WriteMeshGazeboGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshGazeboGLB #2: %v", err)
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}

	g, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected multi-material GLB, got %d materials", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected non-empty meshes in GLB")
	}
}

func TestMeshGazeboValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshGazeboOptions)
	}{
		{"unknown style", func(o *MeshGazeboOptions) { o.Style = "bunker" }},
		{"radius too small", func(o *MeshGazeboOptions) { o.Radius = 0.2 }},
		{"radius too large", func(o *MeshGazeboOptions) { o.Radius = 25.0 }},
		{"radius NaN", func(o *MeshGazeboOptions) { o.Radius = math.NaN() }},
		{"height too small", func(o *MeshGazeboOptions) { o.Height = 0.5 }},
		{"height too large", func(o *MeshGazeboOptions) { o.Height = 30.0 }},
		{"height Inf", func(o *MeshGazeboOptions) { o.Height = math.Inf(1) }},
		{"sides too small", func(o *MeshGazeboOptions) { o.Sides = 3 }},
		{"sides too large", func(o *MeshGazeboOptions) { o.Sides = 16 }},
		{"sides negative", func(o *MeshGazeboOptions) { o.Sides = -2 }},
		{"bad body color", func(o *MeshGazeboOptions) { o.BodyColor = "red" }},
		{"bad roof color", func(o *MeshGazeboOptions) { o.RoofColor = "#12345" }},
		{"bad floor color", func(o *MeshGazeboOptions) { o.FloorColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshGazeboOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshGazebo(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshGazeboGLB("", DefaultMeshGazeboOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
