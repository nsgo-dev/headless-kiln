package authorcrowd

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func marnBoolPtr(v bool) *bool { return &v }

func marnAssertValidBuilt(t *testing.T, built *scenemodel.Built, rep MeshArenaReport) {
	t.Helper()
	if len(built.Drawables) != 1 {
		t.Fatalf("drawables = %d, want 1", len(built.Drawables))
	}
	parts := built.Drawables[0].Parts
	if len(parts) != 3 {
		t.Fatalf("parts = %d, want 3 (floor, wall, accent)", len(parts))
	}
	if rep.Materials != 3 {
		t.Fatalf("report.Materials = %d, want 3", rep.Materials)
	}
	if math.Abs(rep.MinY) > 1e-4 {
		t.Fatalf("style %s not grounded at Y=0: MinY = %v", rep.Style, rep.MinY)
	}
	if rep.MaxY <= 2.0 {
		t.Fatalf("style %s MaxY = %v, want > 2.0", rep.Style, rep.MaxY)
	}

	wantMats := []string{"arena_floor", "arena_wall", "arena_accent"}
	totalVerts := 0
	totalTris := 0
	for pIdx, part := range parts {
		if part.Material.Name != wantMats[pIdx] {
			t.Fatalf("part[%d].Material.Name = %q, want %q", pIdx, part.Material.Name, wantMats[pIdx])
		}
		m := part.Mesh
		if len(m.Positions) == 0 || len(m.Indices) == 0 {
			t.Fatalf("part %q is empty", part.Material.Name)
		}
		if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
			t.Fatalf("part %q attribute length mismatch: pos=%d norm=%d uv=%d",
				part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
		}
		if len(m.Indices)%3 != 0 {
			t.Fatalf("part %q indices length %d not divisible by 3", part.Material.Name, len(m.Indices))
		}

		for i, p := range m.Positions {
			if !marnIsFinite(float64(p.X)) || !marnIsFinite(float64(p.Y)) || !marnIsFinite(float64(p.Z)) {
				t.Fatalf("part %q vertex %d non-finite position: %+v", part.Material.Name, i, p)
			}
			n := m.Normals[i]
			if !marnIsFinite(float64(n.X)) || !marnIsFinite(float64(n.Y)) || !marnIsFinite(float64(n.Z)) {
				t.Fatalf("part %q vertex %d non-finite normal: %+v", part.Material.Name, i, n)
			}
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-3 {
				t.Fatalf("part %q vertex %d normal length = %v, want 1.0", part.Material.Name, i, nLen)
			}
			uv := m.UVs[i]
			if !marnIsFinite(float64(uv.X)) || !marnIsFinite(float64(uv.Y)) {
				t.Fatalf("part %q vertex %d non-finite UV: %+v", part.Material.Name, i, uv)
			}
		}

		// Verify outward CCW winding matches vertex normals.
		for ti := 0; ti < len(m.Indices); ti += 3 {
			i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
			if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
				t.Fatalf("part %q triangle %d index out of bounds", part.Material.Name, ti/3)
			}
			p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
			e1 := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
			e2 := math3d.Vec3{X: p2.X - p0.X, Y: p2.Y - p0.Y, Z: p2.Z - p0.Z}
			cx := float64(e1.Y*e2.Z - e1.Z*e2.Y)
			cy := float64(e1.Z*e2.X - e1.X*e2.Z)
			cz := float64(e1.X*e2.Y - e1.Y*e2.X)
			n0, n1, n2 := m.Normals[i0], m.Normals[i1], m.Normals[i2]
			nx := float64(n0.X+n1.X+n2.X) / 3.0
			ny := float64(n0.Y+n1.Y+n2.Y) / 3.0
			nz := float64(n0.Z+n1.Z+n2.Z) / 3.0
			if cx*nx+cy*ny+cz*nz <= 0 {
				t.Fatalf("part %q triangle %d has inward winding (dot <= 0)", part.Material.Name, ti/3)
			}
		}
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
	}
	if rep.Vertices != totalVerts || rep.Triangles != totalTris {
		t.Fatalf("report counts (%d verts, %d tris) != actual (%d verts, %d tris)",
			rep.Vertices, rep.Triangles, totalVerts, totalTris)
	}
}

func TestMeshArenaAllStyles(t *testing.T) {
	cases := []struct {
		style    MeshArenaStyle
		wantGlow bool
	}{
		{MeshArenaColosseum, false},
		{MeshArenaBossRing, false},
		{MeshArenaTournament, false},
		{MeshArenaPit, false},
		{MeshArenaSciFi, true},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(string(tc.style), func(t *testing.T) {
			opts := DefaultMeshArenaOptions()
			opts.Style = tc.style
			opts.Seed = 42

			built, rep, err := BuildMeshArena(opts)
			if err != nil {
				t.Fatalf("BuildMeshArena(%s): %v", tc.style, err)
			}
			marnAssertValidBuilt(t, built, rep)
			if rep.Glow != tc.wantGlow {
				t.Fatalf("style %s Glow = %v, want %v", tc.style, rep.Glow, tc.wantGlow)
			}

			outPath := filepath.Join(dir, string(tc.style)+".glb")
			wrep, err := WriteMeshArenaGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshArenaGLB(%s): %v", tc.style, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("Output = %q, want %q", wrep.Output, outPath)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.style, err)
			}
			if len(parsed.Materials) != 3 {
				t.Fatalf("decoded materials = %d, want 3", len(parsed.Materials))
			}

			var accentMat *gltf.Material
			for i := range parsed.Materials {
				if parsed.Materials[i].Name == "arena_accent" {
					accentMat = &parsed.Materials[i]
					break
				}
			}
			if accentMat == nil {
				t.Fatalf("arena_accent material missing in GLB")
			}
			hasEmissive := accentMat.EmissiveFactor.X > 0 || accentMat.EmissiveFactor.Y > 0 || accentMat.EmissiveFactor.Z > 0
			if hasEmissive != tc.wantGlow {
				t.Fatalf("style %s GLB accent emissive=%v (%+v), want %v", tc.style, hasEmissive, accentMat.EmissiveFactor, tc.wantGlow)
			}
		})
	}
}

func TestMeshArenaTiersGatesAndGlowOverrides(t *testing.T) {
	// More tiers should increase MaxY and triangle count.
	lo := DefaultMeshArenaOptions()
	lo.Style = MeshArenaColosseum
	lo.Tiers = 2
	_, repLo, err := BuildMeshArena(lo)
	if err != nil {
		t.Fatalf("BuildMeshArena(tiers=2): %v", err)
	}

	hi := DefaultMeshArenaOptions()
	hi.Style = MeshArenaColosseum
	hi.Tiers = 8
	_, repHi, err := BuildMeshArena(hi)
	if err != nil {
		t.Fatalf("BuildMeshArena(tiers=8): %v", err)
	}
	if repHi.MaxY <= repLo.MaxY {
		t.Fatalf("tiers=8 MaxY (%v) should exceed tiers=2 MaxY (%v)", repHi.MaxY, repLo.MaxY)
	}
	if repHi.Triangles <= repLo.Triangles {
		t.Fatalf("tiers=8 Triangles (%d) should exceed tiers=2 Triangles (%d)", repHi.Triangles, repLo.Triangles)
	}

	// Gate count 1..4 all valid.
	for g := 1; g <= 4; g++ {
		opts := DefaultMeshArenaOptions()
		opts.Style = MeshArenaPit
		opts.Gates = g
		built, rep, err := BuildMeshArena(opts)
		if err != nil {
			t.Fatalf("BuildMeshArena(pit, gates=%d): %v", g, err)
		}
		marnAssertValidBuilt(t, built, rep)
		if rep.Gates != g {
			t.Fatalf("report.Gates = %d, want %d", rep.Gates, g)
		}
	}

	// Explicit glow override: true on colosseum, false on scifi.
	cOpts := DefaultMeshArenaOptions()
	cOpts.Style = MeshArenaColosseum
	cOpts.Glow = marnBoolPtr(true)
	cBuilt, cRep, err := BuildMeshArena(cOpts)
	if err != nil {
		t.Fatalf("colosseum glow=true: %v", err)
	}
	if !cRep.Glow {
		t.Fatalf("expected colosseum Glow=true")
	}
	accEm := cBuilt.Drawables[0].Parts[2].Material.Emissive
	if accEm.X <= 0 && accEm.Y <= 0 && accEm.Z <= 0 {
		t.Fatalf("expected non-zero emissive on colosseum with glow=true, got %+v", accEm)
	}

	sOpts := DefaultMeshArenaOptions()
	sOpts.Style = MeshArenaSciFi
	sOpts.Glow = marnBoolPtr(false)
	sBuilt, sRep, err := BuildMeshArena(sOpts)
	if err != nil {
		t.Fatalf("scifi glow=false: %v", err)
	}
	if sRep.Glow {
		t.Fatalf("expected scifi Glow=false")
	}
	sEm := sBuilt.Drawables[0].Parts[2].Material.Emissive
	if sEm.X != 0 || sEm.Y != 0 || sEm.Z != 0 {
		t.Fatalf("expected zero emissive on scifi with glow=false, got %+v", sEm)
	}
}

func TestMeshArenaDeterminismAndBossRingSeed(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshArenaOptions()
	opts.Style = MeshArenaBossRing
	opts.Seed = 12345

	p1 := filepath.Join(dir, "run1.glb")
	p2 := filepath.Join(dir, "run2.glb")
	if _, err := WriteMeshArenaGLB(p1, opts); err != nil {
		t.Fatalf("WriteMeshArenaGLB run1: %v", err)
	}
	if _, err := WriteMeshArenaGLB(p2, opts); err != nil {
		t.Fatalf("WriteMeshArenaGLB run2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read run1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read run2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output for identical bossring seed")
	}

	// Different seed should vary bossring pillar breakage.
	opts2 := opts
	opts2.Seed = 99999
	p3 := filepath.Join(dir, "run3.glb")
	if _, err := WriteMeshArenaGLB(p3, opts2); err != nil {
		t.Fatalf("WriteMeshArenaGLB run3: %v", err)
	}
	b3, err := os.ReadFile(p3)
	if err != nil {
		t.Fatalf("read run3: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different bossring seeds to produce distinct geometry")
	}
}

func TestMeshArenaValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshArenaOptions)
	}{
		{"bad style", func(o *MeshArenaOptions) { o.Style = "spacecoliseum" }},
		{"zero radius", func(o *MeshArenaOptions) { o.Radius = 0 }},
		{"negative radius", func(o *MeshArenaOptions) { o.Radius = -5 }},
		{"nan radius", func(o *MeshArenaOptions) { o.Radius = math.NaN() }},
		{"tiers too low", func(o *MeshArenaOptions) { o.Tiers = 1 }},
		{"tiers too high", func(o *MeshArenaOptions) { o.Tiers = 11 }},
		{"gates too low", func(o *MeshArenaOptions) { o.Gates = 0 }},
		{"gates too high", func(o *MeshArenaOptions) { o.Gates = 5 }},
		{"bad floor color", func(o *MeshArenaOptions) { o.FloorColor = "nothex" }},
		{"bad wall color", func(o *MeshArenaOptions) { o.WallColor = "#12345" }},
		{"bad accent color", func(o *MeshArenaOptions) { o.AccentColor = "#GGGGGG" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshArenaOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshArena(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshArenaGLB("   ", DefaultMeshArenaOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
