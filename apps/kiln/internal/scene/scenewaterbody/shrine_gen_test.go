package scenewaterbody

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildShrineAllTypesAndSocketsInGLB(t *testing.T) {
	expectedSockets := map[string][]string{
		ShrineTypeWayshrine:       {"socket_interact", "socket_vfx_beacon"},
		ShrineTypePortalGate:      {"socket_portal_center", "socket_interact"},
		ShrineTypeCrystalPylon:    {"socket_vfx_core", "socket_interact"},
		ShrineTypeHealingFountain: {"socket_interact", "socket_vfx_water"},
		ShrineTypeRunestone:       {"socket_interact", "socket_vfx_runes"},
		ShrineTypeSummoningCircle: {"socket_vfx_center", "socket_interact"},
		ShrineTypeFloatingIsland:  {"socket_spawn", "socket_vfx_core"},
	}

	types := ShrineTypes()
	if len(types) != 7 {
		t.Fatalf("expected 7 shrine types, got %d", len(types))
	}

	for _, st := range types {
		t.Run(st, func(t *testing.T) {
			sc, stats, err := BuildShrine(ShrineSpec{
				Type:      st,
				Alignment: ShrineAlignmentArcane,
				Scale:     1.0,
				Seed:      7,
			})
			if err != nil {
				t.Fatalf("BuildShrine(%s): %v", st, err)
			}
			if stats.Type != st {
				t.Errorf("stats.Type = %q, want %q", stats.Type, st)
			}
			if stats.Vertices < 40 || stats.Triangles < 20 {
				t.Errorf("%s: unexpectedly small mesh: verts=%d tris=%d", st, stats.Vertices, stats.Triangles)
			}
			if !stats.HasUVs {
				t.Errorf("%s: expected HasUVs=true", st)
			}
			if !stats.HasTangents {
				t.Errorf("%s: expected HasTangents=true", st)
			}
			if len(stats.Materials) < 3 {
				t.Errorf("%s: expected >= 3 materials, got %v", st, stats.Materials)
			}

			// Verify unit normals and finite vertices/UVs/tangents on all parts.
			for _, d := range sc.Built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s empty", st, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) || len(m.Tangents) != len(m.Positions) {
						t.Fatalf("%s part %s attribute length mismatch", st, part.Material.Name)
					}
					for _, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal len=%v", st, part.Material.Name, l)
						}
					}
				}
			}

			// Ground alignment check:
			// floating-island top plateau sits at y = 0 (maxY == 0, minY < -1.0);
			// all other shrines rest flush on y = 0 (minY == 0, maxY > 0.5).
			if st == ShrineTypeFloatingIsland {
				if math.Abs(stats.Bounds.Max[1]) > 1e-3 {
					t.Errorf("floating-island maxY = %v, want 0 (flat top plateau at y=0)", stats.Bounds.Max[1])
				}
				if stats.Bounds.Min[1] >= -1.0 {
					t.Errorf("floating-island minY = %v, want < -1.0", stats.Bounds.Min[1])
				}
			} else {
				if math.Abs(stats.Bounds.Min[1]) > 1e-3 {
					t.Errorf("%s minY = %v, want 0", st, stats.Bounds.Min[1])
				}
				if stats.Bounds.Max[1] <= 0.5 {
					t.Errorf("%s maxY = %v, want > 0.5", st, stats.Bounds.Max[1])
				}
			}

			// Export GLB and verify socket nodes are present and parented in glTF JSON.
			glb, report, err := ExportShrineGLB(sc, stats)
			if err != nil {
				t.Fatalf("ExportShrineGLB(%s): %v", st, err)
			}
			if len(glb) < 12 || string(glb[:4]) != "glTF" {
				t.Fatalf("%s: invalid GLB header", st)
			}
			if report.Nodes < 1+len(expectedSockets[st]) {
				t.Errorf("%s: report.Nodes=%d, want >= %d", st, report.Nodes, 1+len(expectedSockets[st]))
			}

			rawDoc, _, err := scenecore3.UnpackGLB(glb)
			if err != nil {
				t.Fatalf("unpackGLB(%s): %v", st, err)
			}
			var nodes []struct {
				Name        string    `json:"name"`
				Children    []int     `json:"children"`
				Translation []float64 `json:"translation"`
			}
			if err := json.Unmarshal(rawDoc["nodes"], &nodes); err != nil {
				t.Fatalf("decode nodes(%s): %v", st, err)
			}
			nodeIdx := make(map[string]int, len(nodes))
			for i, n := range nodes {
				nodeIdx[n.Name] = i
			}
			for _, wantSock := range expectedSockets[st] {
				idx, ok := nodeIdx[wantSock]
				if !ok {
					t.Errorf("%s: GLB missing expected socket node %q", st, wantSock)
					continue
				}
				// Verify socket is referenced as a child of its parent node.
				foundParent := false
				for _, n := range nodes {
					for _, ch := range n.Children {
						if ch == idx {
							foundParent = true
							break
						}
					}
				}
				if !foundParent {
					t.Errorf("%s: socket node %q (idx %d) has no parent in GLB", st, wantSock, idx)
				}
			}

			// Round-trip reload the exported GLB via gltf.Load.
			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) round-trip failed: %v", st, err)
			}
			if doc == nil || len(doc.Meshes) == 0 || len(doc.Nodes) < 1+len(expectedSockets[st]) {
				t.Fatalf("gltf.Load(%s) returned unexpected structure: meshes=%d nodes=%d", st, len(doc.Meshes), len(doc.Nodes))
			}
		})
	}
}

func TestBuildShrineAllAlignments(t *testing.T) {
	alignments := ShrineAlignments()
	if len(alignments) != 6 {
		t.Fatalf("expected 6 alignments, got %d", len(alignments))
	}
	seenGLB := make(map[string][]byte, len(alignments))
	for _, al := range alignments {
		sc, stats, err := BuildShrine(ShrineSpec{
			Type:      ShrineTypePortalGate,
			Alignment: al,
			Seed:      3,
		})
		if err != nil {
			t.Fatalf("BuildShrine(alignment=%s): %v", al, err)
		}
		if stats.Alignment != al {
			t.Errorf("stats.Alignment = %q, want %q", stats.Alignment, al)
		}
		glb, _, err := ExportShrineGLB(sc, stats)
		if err != nil {
			t.Fatalf("ExportShrineGLB(%s): %v", al, err)
		}
		for prevAl, prevBytes := range seenGLB {
			if bytes.Equal(glb, prevBytes) {
				t.Errorf("alignments %q and %q produced identical GLB", prevAl, al)
			}
		}
		seenGLB[al] = glb
	}
}

func TestBuildShrineEmissiveZeroDisablesGlow(t *testing.T) {
	scGlow, statsGlow, err := BuildShrine(ShrineSpec{
		Type:      ShrineTypeWayshrine,
		Alignment: ShrineAlignmentHoly,
		Seed:      5,
	})
	if err != nil {
		t.Fatalf("BuildShrine default emissive: %v", err)
	}
	if statsGlow.Emissive != DefaultShrineEmissive {
		t.Fatalf("default emissive = %v, want %v", statsGlow.Emissive, DefaultShrineEmissive)
	}
	hasGlow := false
	for _, d := range scGlow.Built.Drawables {
		for _, p := range d.Parts {
			e := p.Material.Emissive
			if e.X > 0 || e.Y > 0 || e.Z > 0 {
				hasGlow = true
			}
		}
	}
	if !hasGlow {
		t.Fatalf("expected default shrine to have non-zero emissive materials")
	}

	scOff, statsOff, err := BuildShrine(ShrineSpec{
		Type:             ShrineTypeWayshrine,
		Alignment:        ShrineAlignmentHoly,
		Emissive:         0,
		EmissiveExplicit: true,
		Seed:             5,
	})
	if err != nil {
		t.Fatalf("BuildShrine emissive=0: %v", err)
	}
	if statsOff.Emissive != 0 {
		t.Fatalf("statsOff.Emissive = %v, want 0", statsOff.Emissive)
	}
	for _, d := range scOff.Built.Drawables {
		for _, p := range d.Parts {
			e := p.Material.Emissive
			if e.X != 0 || e.Y != 0 || e.Z != 0 {
				t.Errorf("material %q still has emissive %+v when -emissive 0", p.Material.Name, e)
			}
		}
	}
}

func TestBuildShrineDeterminismAndScale(t *testing.T) {
	spec := ShrineSpec{
		Type:      ShrineTypeCrystalPylon,
		Alignment: ShrineAlignmentVoid,
		Emissive:  3.2,
		Scale:     1.0,
		Seed:      42,
	}
	sc1, st1, err := BuildShrine(spec)
	if err != nil {
		t.Fatalf("BuildShrine 1: %v", err)
	}
	glb1, _, err := ExportShrineGLB(sc1, st1)
	if err != nil {
		t.Fatalf("ExportShrineGLB 1: %v", err)
	}

	sc2, st2, err := BuildShrine(spec)
	if err != nil {
		t.Fatalf("BuildShrine 2: %v", err)
	}
	glb2, _, err := ExportShrineGLB(sc2, st2)
	if err != nil {
		t.Fatalf("ExportShrineGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildShrine/ExportShrineGLB not deterministic for identical spec")
	}

	// Different seed should vary geometry.
	specSeed2 := spec
	specSeed2.Seed = 99
	sc3, st3, err := BuildShrine(specSeed2)
	if err != nil {
		t.Fatalf("BuildShrine seed 99: %v", err)
	}
	glb3, _, err := ExportShrineGLB(sc3, st3)
	if err != nil {
		t.Fatalf("ExportShrineGLB seed 99: %v", err)
	}
	if bytes.Equal(glb1, glb3) {
		t.Errorf("different seeds produced identical GLB")
	}

	// Scale 2.0 should double height and socket Y coordinates.
	spec2x := spec
	spec2x.Scale = 2.0
	_, st2x, err := BuildShrine(spec2x)
	if err != nil {
		t.Fatalf("BuildShrine scale 2: %v", err)
	}
	if math.Abs(st2x.Bounds.Max[1]-2.0*st1.Bounds.Max[1]) > 1e-2 {
		t.Errorf("scale 2 maxY = %v, want %v", st2x.Bounds.Max[1], 2.0*st1.Bounds.Max[1])
	}
	if math.Abs(st2x.Sockets[0].WorldPosition[1]-2.0*st1.Sockets[0].WorldPosition[1]) > 1e-2 {
		t.Errorf("scale 2 socket Y = %v, want %v", st2x.Sockets[0].WorldPosition[1], 2.0*st1.Sockets[0].WorldPosition[1])
	}
}

func TestBuildShrineValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		spec ShrineSpec
	}{
		{"bad type", ShrineSpec{Type: "castle"}},
		{"bad alignment", ShrineSpec{Alignment: "plasma"}},
		{"negative emissive", ShrineSpec{Emissive: -1.0, EmissiveExplicit: true}},
		{"negative scale", ShrineSpec{Scale: -0.5}},
		{"NaN scale", ShrineSpec{Scale: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildShrine(tc.spec); err == nil {
				t.Errorf("%s: expected error, got nil", tc.name)
			}
		})
	}
}
