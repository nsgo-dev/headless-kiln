package authormeshfiretruck

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func mdskBoolPtr(v bool) *bool { return &v }

func TestMeshDeskAllStylesGeometryAndGrounding(t *testing.T) {
	styles := []struct {
		name            string
		wantDefDrawers  bool
		wantDefMonitors bool
		wantEmissive    bool
	}{
		{"executive", true, false, false},
		{"scholar", true, false, false},
		{"school", true, false, false},
		{"computer", true, true, true},
		{"console", true, true, true},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshDeskOptions()
			opts.Style = tc.name
			built, rep, err := BuildMeshDesk(opts)
			if err != nil {
				t.Fatalf("BuildMeshDesk(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Drawers != tc.wantDefDrawers || rep.Monitors != tc.wantDefMonitors {
				t.Fatalf("defaults for %s: drawers=%v monitors=%v, want %v %v",
					tc.name, rep.Drawers, rep.Monitors, tc.wantDefDrawers, tc.wantDefMonitors)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh for %s: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) != 3 {
				t.Fatalf("expected 3 PBR materials for %s, got %v", tc.name, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < opts.Height*0.95 {
				t.Fatalf("%s maxY=%.3f unexpectedly below height=%.3f", tc.name, rep.BoundsMax[1], opts.Height)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			if math.Abs(spanX-opts.Width) > 0.20 {
				t.Fatalf("%s X span=%.3f far from width=%.3f", tc.name, spanX, opts.Width)
			}
			spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(spanZ-opts.Depth) > 0.25 {
				t.Fatalf("%s Z span=%.3f far from depth=%.3f", tc.name, spanZ, opts.Depth)
			}

			hasEmissive := false
			hasUnitScreenUV := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("part %d attribute length mismatch", pi)
				}
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
					// Check that display screens include exact [0, 1]^2 UVs.
					var seen00, seen10, seen11, seen01 bool
					for _, uv := range m.UVs {
						if uv.X == 0 && uv.Y == 0 {
							seen00 = true
						}
						if uv.X == 1 && uv.Y == 0 {
							seen10 = true
						}
						if uv.X == 1 && uv.Y == 1 {
							seen11 = true
						}
						if uv.X == 0 && uv.Y == 1 {
							seen01 = true
						}
					}
					if seen00 && seen10 && seen11 && seen01 {
						hasUnitScreenUV = true
					}
				}
				for vi, n := range m.Normals {
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("part %d vert %d non-unit normal len=%.6f", pi, vi, nl)
					}
				}
				for vi, uv := range m.UVs {
					if !mdskIsFinite(float64(uv.X)) || !mdskIsFinite(float64(uv.Y)) {
						t.Fatalf("part %d vert %d non-finite UV %v", pi, vi, uv)
					}
				}
				for ti := 0; ti+2 < len(m.Indices); ti += 3 {
					i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
					p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
					e1 := mdskVec3{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
					e2 := mdskVec3{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
					geo := e1.Cross(e2)
					if geo.Len() <= 1e-10 {
						continue
					}
					vn := mdskVec3{float64(m.Normals[i0].X), float64(m.Normals[i0].Y), float64(m.Normals[i0].Z)}
					if geo.Dot(vn) <= 0 {
						t.Fatalf("part %d tri %d winding disagrees with vertex normal", pi, ti/3)
					}
				}
			}

			if hasEmissive != tc.wantEmissive {
				t.Fatalf("%s hasEmissive=%v, want %v", tc.name, hasEmissive, tc.wantEmissive)
			}
			if tc.wantEmissive && !hasUnitScreenUV {
				t.Fatalf("%s emissive display missing [0, 1]^2 screen quad UVs", tc.name)
			}
		})
	}
}

func TestMeshDeskTogglesDrawersAndMonitors(t *testing.T) {
	// Disabling drawers reduces triangle count across all 5 styles while staying grounded.
	for _, st := range []string{"executive", "scholar", "school", "computer", "console"} {
		withDrawers := DefaultMeshDeskOptions()
		withDrawers.Style = st
		withDrawers.Drawers = mdskBoolPtr(true)
		_, repWith, err := BuildMeshDesk(withDrawers)
		if err != nil {
			t.Fatalf("%s drawers=true failed: %v", st, err)
		}

		noDrawers := withDrawers
		noDrawers.Drawers = mdskBoolPtr(false)
		_, repWithout, err := BuildMeshDesk(noDrawers)
		if err != nil {
			t.Fatalf("%s drawers=false failed: %v", st, err)
		}
		if repWithout.Triangles >= repWith.Triangles {
			t.Fatalf("%s: expected fewer tris without drawers (%d vs %d)", st, repWithout.Triangles, repWith.Triangles)
		}
		if math.Abs(repWithout.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s drawers=false not grounded: minY=%v", st, repWithout.BoundsMin[1])
		}
	}

	// Toggling monitors on computer & console changes height and triangle count.
	for _, st := range []string{"computer", "console"} {
		onOpts := DefaultMeshDeskOptions()
		onOpts.Style = st
		onOpts.Monitors = mdskBoolPtr(true)
		_, repOn, err := BuildMeshDesk(onOpts)
		if err != nil {
			t.Fatalf("%s monitors=true failed: %v", st, err)
		}

		offOpts := onOpts
		offOpts.Monitors = mdskBoolPtr(false)
		_, repOff, err := BuildMeshDesk(offOpts)
		if err != nil {
			t.Fatalf("%s monitors=false failed: %v", st, err)
		}
		if repOff.Triangles >= repOn.Triangles {
			t.Fatalf("%s: expected fewer tris without monitors (%d vs %d)", st, repOff.Triangles, repOn.Triangles)
		}
		if repOff.BoundsMax[1] >= repOn.BoundsMax[1]-0.10 {
			t.Fatalf("%s: expected lower maxY without monitors (%.3f vs %.3f)", st, repOff.BoundsMax[1], repOn.BoundsMax[1])
		}
	}

	// Enabling monitors on executive adds an emissive desk_screen material and increases height.
	execBase := DefaultMeshDeskOptions()
	execBase.Style = "executive"
	_, repBase, err := BuildMeshDesk(execBase)
	if err != nil {
		t.Fatalf("executive base failed: %v", err)
	}
	execMon := execBase
	execMon.Monitors = mdskBoolPtr(true)
	_, repMon, err := BuildMeshDesk(execMon)
	if err != nil {
		t.Fatalf("executive monitors=true failed: %v", err)
	}
	if len(repMon.Materials) != 4 {
		t.Fatalf("expected 4 materials when monitors enabled on executive, got %v", repMon.Materials)
	}
	if repMon.BoundsMax[1] <= repBase.BoundsMax[1]+0.20 {
		t.Fatalf("expected taller executive desk with monitor: %.3f vs %.3f", repMon.BoundsMax[1], repBase.BoundsMax[1])
	}
}

func TestMeshDeskDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "desk_a.glb")
	outB := filepath.Join(dir, "desk_b.glb")
	outC := filepath.Join(dir, "desk_c.glb")

	opts := DefaultMeshDeskOptions()
	opts.Style = "console"
	opts.Width = 1.85
	opts.Depth = 0.88
	opts.Height = 0.80
	opts.BodyColor = "#2f3a4a"
	opts.TrimColor = "#141820"
	opts.AccentColor = "#00f0ff"
	opts.Seed = 42

	repA, err := WriteMeshDeskGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshDeskGLB A failed: %v", err)
	}
	repB, err := WriteMeshDeskGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshDeskGLB B failed: %v", err)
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
		t.Fatalf("same seed produced non-deterministic GLB bytes")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("reports differ for same seed: %+v vs %+v", repA, repB)
	}

	optsC := opts
	optsC.Seed = 99
	if _, err := WriteMeshDeskGLB(outC, optsC); err != nil {
		t.Fatalf("WriteMeshDeskGLB C failed: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}

	doc, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(doc.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(doc.Materials))
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("expected non-empty glTF meshes")
	}
}

func TestMeshDeskValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshDeskOptions)
	}{
		{"bad style", func(o *MeshDeskOptions) { o.Style = "dining" }},
		{"width too small", func(o *MeshDeskOptions) { o.Width = 0.2 }},
		{"width too large", func(o *MeshDeskOptions) { o.Width = 6.0 }},
		{"width NaN", func(o *MeshDeskOptions) { o.Width = math.NaN() }},
		{"depth too small", func(o *MeshDeskOptions) { o.Depth = 0.1 }},
		{"depth too large", func(o *MeshDeskOptions) { o.Depth = 3.0 }},
		{"height too small", func(o *MeshDeskOptions) { o.Height = 0.2 }},
		{"height too large", func(o *MeshDeskOptions) { o.Height = 2.0 }},
		{"bad body color", func(o *MeshDeskOptions) { o.BodyColor = "mahogany" }},
		{"bad trim color", func(o *MeshDeskOptions) { o.TrimColor = "#12345" }},
		{"bad accent color", func(o *MeshDeskOptions) { o.AccentColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshDeskOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshDesk(opts); err == nil {
				t.Fatalf("expected validation error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshDeskGLB("", DefaultMeshDeskOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
