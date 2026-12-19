package authormeshchair

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func mchrBoolPtr(v bool) *bool { return &v }

func TestMeshChairAllStyles(t *testing.T) {
	styles := []struct {
		name        string
		wantArms    bool
		wantCushion bool
		wantEmiss   bool
	}{
		{name: "tavern", wantArms: false, wantCushion: false, wantEmiss: false},
		{name: "stool", wantArms: false, wantCushion: false, wantEmiss: false},
		{name: "throne", wantArms: true, wantCushion: true, wantEmiss: false},
		{name: "armchair", wantArms: true, wantCushion: true, wantEmiss: false},
		{name: "scifi", wantArms: true, wantCushion: true, wantEmiss: true},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshChairOptions()
			opts.Style = tc.name
			built, rep, err := BuildMeshChair(opts)
			if err != nil {
				t.Fatalf("BuildMeshChair(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Armrests != tc.wantArms || rep.Cushion != tc.wantCushion {
				t.Fatalf("style %s: armrests=%t cushion=%t, want %t %t", tc.name, rep.Armrests, rep.Cushion, tc.wantArms, tc.wantCushion)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("style %s produced empty mesh: %+v", tc.name, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("style %s not grounded at Y=0: BoundsMin[1]=%g", tc.name, rep.BoundsMin[1])
			}
			wantTop := opts.BackHeight
			if tc.name == "stool" {
				wantTop = opts.SeatHeight
			}
			if rep.BoundsMax[1] < wantTop*0.85 || rep.BoundsMax[1] > wantTop*1.15 {
				t.Fatalf("style %s top Y=%g outside expected range around %g", tc.name, rep.BoundsMax[1], wantTop)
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
						t.Fatalf("style %s part %d tri %d inverted winding vs normal (dot=%g)", tc.name, pi, ti/3, dot)
					}
				}
			}

			if hasEmissive != tc.wantEmiss {
				t.Fatalf("style %s hasEmissive=%t, want %t", tc.name, hasEmissive, tc.wantEmiss)
			}
		})
	}
}

func TestMeshChairArmrestsAndCushionToggles(t *testing.T) {
	// Tavern: default has no armrests/cushion; enabling both adds geometry and chair_cushion material.
	baseOpts := DefaultMeshChairOptions()
	baseOpts.Style = "tavern"
	_, baseRep, err := BuildMeshChair(baseOpts)
	if err != nil {
		t.Fatalf("tavern base: %v", err)
	}
	if slices.Contains(baseRep.Materials, "chair_cushion") {
		t.Fatalf("tavern default should not have chair_cushion material: %v", baseRep.Materials)
	}

	fullOpts := baseOpts
	fullOpts.Armrests = mchrBoolPtr(true)
	fullOpts.Cushion = mchrBoolPtr(true)
	_, fullRep, err := BuildMeshChair(fullOpts)
	if err != nil {
		t.Fatalf("tavern full: %v", err)
	}
	if !fullRep.Armrests || !fullRep.Cushion {
		t.Fatalf("expected armrests=true cushion=true, got %+v", fullRep)
	}
	if fullRep.Triangles <= baseRep.Triangles {
		t.Fatalf("expected more triangles with armrests+cushion: %d vs %d", fullRep.Triangles, baseRep.Triangles)
	}
	if !slices.Contains(fullRep.Materials, "chair_cushion") {
		t.Fatalf("expected chair_cushion material when cushion=true, got %v", fullRep.Materials)
	}

	// Throne: default has armrests+cushion; disabling both removes chair_cushion and reduces triangles.
	throneBase := DefaultMeshChairOptions()
	throneBase.Style = "throne"
	_, tBaseRep, err := BuildMeshChair(throneBase)
	if err != nil {
		t.Fatalf("throne base: %v", err)
	}
	throneBare := throneBase
	throneBare.Armrests = mchrBoolPtr(false)
	throneBare.Cushion = mchrBoolPtr(false)
	_, tBareRep, err := BuildMeshChair(throneBare)
	if err != nil {
		t.Fatalf("throne bare: %v", err)
	}
	if tBareRep.Armrests || tBareRep.Cushion {
		t.Fatalf("expected throne bare armrests=false cushion=false, got %+v", tBareRep)
	}
	if tBareRep.Triangles >= tBaseRep.Triangles {
		t.Fatalf("expected fewer triangles for bare throne: %d vs %d", tBareRep.Triangles, tBaseRep.Triangles)
	}
	if slices.Contains(tBareRep.Materials, "chair_cushion") {
		t.Fatalf("bare throne should not contain chair_cushion: %v", tBareRep.Materials)
	}

	// Stool with cushion and armrests enabled.
	stoolFull := DefaultMeshChairOptions()
	stoolFull.Style = "stool"
	stoolFull.Armrests = mchrBoolPtr(true)
	stoolFull.Cushion = mchrBoolPtr(true)
	_, sRep, err := BuildMeshChair(stoolFull)
	if err != nil {
		t.Fatalf("stool full: %v", err)
	}
	if !slices.Contains(sRep.Materials, "chair_cushion") {
		t.Fatalf("stool with cushion should contain chair_cushion: %v", sRep.Materials)
	}
}

func TestMeshChairDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "scifi1.glb")
	out2 := filepath.Join(dir, "scifi2.glb")

	opts := DefaultMeshChairOptions()
	opts.Style = "scifi"
	opts.Width = 0.62
	opts.Depth = 0.58
	opts.SeatHeight = 0.48
	opts.BackHeight = 1.18
	opts.FrameColor = "#242933"
	opts.CushionColor = "#161a20"
	opts.AccentColor = "#ff6622"
	opts.Seed = 42

	rep1, err := WriteMeshChairGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshChairGLB 1: %v", err)
	}
	rep2, err := WriteMeshChairGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshChairGLB 2: %v", err)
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
		t.Fatalf("same seed produced non-identical GLB bytes (%d vs %d)", len(b1), len(b2))
	}
	if rep1.Triangles != rep2.Triangles || rep1.Vertices != rep2.Vertices {
		t.Fatalf("reports differ for same seed: %+v vs %+v", rep1, rep2)
	}

	g, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials (frame, cushion, accent), got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 || len(g.Meshes[0].Primitives) == 0 {
		t.Fatalf("expected non-empty glTF meshes")
	}
	for _, m := range g.Meshes {
		for _, p := range m.Primitives {
			if _, ok := p.Attributes["POSITION"]; !ok {
				t.Fatalf("missing POSITION attribute")
			}
			if _, ok := p.Attributes["NORMAL"]; !ok {
				t.Fatalf("missing NORMAL attribute")
			}
			if _, ok := p.Attributes["TEXCOORD_0"]; !ok {
				t.Fatalf("missing TEXCOORD_0 attribute")
			}
		}
	}

	// Verify seed variation on stool (odd=4 legs vs even=3 legs).
	sOdd := DefaultMeshChairOptions()
	sOdd.Style = "stool"
	sOdd.Seed = 1
	_, rOdd, err := BuildMeshChair(sOdd)
	if err != nil {
		t.Fatalf("stool odd seed: %v", err)
	}
	sEven := sOdd
	sEven.Seed = 2
	_, rEven, err := BuildMeshChair(sEven)
	if err != nil {
		t.Fatalf("stool even seed: %v", err)
	}
	if rOdd.Triangles == rEven.Triangles {
		t.Fatalf("expected 4-leg (seed=1) and 3-leg (seed=2) stools to differ in triangles, both got %d", rOdd.Triangles)
	}
}

func TestMeshChairValidationErrors(t *testing.T) {
	badCases := []struct {
		name   string
		mutate func(*MeshChairOptions)
	}{
		{"bad style", func(o *MeshChairOptions) { o.Style = "hammock" }},
		{"width too small", func(o *MeshChairOptions) { o.Width = 0.05 }},
		{"width too large", func(o *MeshChairOptions) { o.Width = 10.0 }},
		{"width NaN", func(o *MeshChairOptions) { o.Width = math.NaN() }},
		{"depth zero", func(o *MeshChairOptions) { o.Depth = 0 }},
		{"seat height negative", func(o *MeshChairOptions) { o.SeatHeight = -0.2 }},
		{"back height below seat", func(o *MeshChairOptions) { o.Style = "tavern"; o.SeatHeight = 0.5; o.BackHeight = 0.45 }},
		{"bad frame color", func(o *MeshChairOptions) { o.FrameColor = "not-a-color" }},
		{"bad cushion color", func(o *MeshChairOptions) { o.CushionColor = "#123" }},
		{"bad accent color", func(o *MeshChairOptions) { o.AccentColor = "#gggggg" }},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshChairOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshChair(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshChairGLB("", DefaultMeshChairOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
