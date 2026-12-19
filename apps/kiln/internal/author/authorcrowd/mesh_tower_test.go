package authorcrowd

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func mtwrVerifyBuiltGeometry(t *testing.T, opts MeshTowerOptions) {
	t.Helper()
	built, rep, err := BuildMeshTower(opts)
	if err != nil {
		t.Fatalf("BuildMeshTower(%+v): %v", opts, err)
	}
	if rep.Vertices <= 0 || rep.Triangles <= 0 {
		t.Fatalf("empty geometry for style %q: verts=%d tris=%d", opts.Style, rep.Vertices, rep.Triangles)
	}
	if math.Abs(rep.MinY) > 1e-5 {
		t.Fatalf("style %q not grounded at Y=0: MinY=%v", opts.Style, rep.MinY)
	}
	if rep.MaxY <= 0 {
		t.Fatalf("style %q invalid MaxY=%v", opts.Style, rep.MaxY)
	}
	if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) == 0 {
		t.Fatalf("style %q unexpected drawables/parts", opts.Style)
	}

	totalVerts := 0
	totalTris := 0
	for pi, part := range built.Drawables[0].Parts {
		m := part.Mesh
		if len(m.Positions) == 0 || len(m.Indices) == 0 {
			t.Fatalf("style %q part[%d] empty mesh", opts.Style, pi)
		}
		if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
			t.Fatalf("style %q part[%d] attr len mismatch: pos=%d norm=%d uv=%d",
				opts.Style, pi, len(m.Positions), len(m.Normals), len(m.UVs))
		}
		if len(m.Indices)%3 != 0 {
			t.Fatalf("style %q part[%d] index count %d not multiple of 3", opts.Style, pi, len(m.Indices))
		}
		for vi, p := range m.Positions {
			if !mtwrIsFinite(float64(p.X)) || !mtwrIsFinite(float64(p.Y)) || !mtwrIsFinite(float64(p.Z)) {
				t.Fatalf("style %q part[%d] pos[%d] non-finite: %+v", opts.Style, pi, vi, p)
			}
			if p.Y < -1e-4 {
				t.Fatalf("style %q part[%d] pos[%d] below Y=0: %v", opts.Style, pi, vi, p.Y)
			}
		}
		for vi, n := range m.Normals {
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if !mtwrIsFinite(l) || math.Abs(l-1.0) > 1e-3 {
				t.Fatalf("style %q part[%d] normal[%d] not unit length: %+v (len=%v)", opts.Style, pi, vi, n, l)
			}
		}
		for vi, uv := range m.UVs {
			if !mtwrIsFinite(float64(uv.X)) || !mtwrIsFinite(float64(uv.Y)) {
				t.Fatalf("style %q part[%d] uv[%d] non-finite: %+v", opts.Style, pi, vi, uv)
			}
		}
		nVerts := uint32(len(m.Positions))
		for ii, idx := range m.Indices {
			if idx >= nVerts {
				t.Fatalf("style %q part[%d] index[%d]=%d out of range [0,%d)", opts.Style, pi, ii, idx, nVerts)
			}
		}
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
	}
	if totalVerts != rep.Vertices || totalTris != rep.Triangles {
		t.Fatalf("style %q report counts (%d, %d) != actual (%d, %d)",
			opts.Style, rep.Vertices, rep.Triangles, totalVerts, totalTris)
	}
}

func TestMeshTowerAllStylesAndGLBRoundTrip(t *testing.T) {
	styles := []MeshTowerStyle{
		MeshTowerCastle,
		MeshTowerWatchtower,
		MeshTowerWizard,
		MeshTowerLighthouse,
		MeshTowerScifi,
	}
	dir := t.TempDir()
	for _, st := range styles {
		t.Run(string(st), func(t *testing.T) {
			opts := DefaultMeshTowerOptions()
			opts.Style = st
			opts.Height = 9.0
			opts.Radius = 2.2
			opts.Seed = 42

			mtwrVerifyBuiltGeometry(t, opts)

			outPath := filepath.Join(dir, string(st)+".glb")
			rep, err := WriteMeshTowerGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshTowerGLB(%s): %v", st, err)
			}
			if rep.Output != outPath || rep.Style != st {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if math.Abs(rep.MaxY-opts.Height) > 0.6 {
				t.Fatalf("style %q MaxY=%v far from target Height=%v", st, rep.MaxY, opts.Height)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", st, err)
			}
			if len(parsed.Meshes) == 0 || len(parsed.Materials) != len(rep.Materials) {
				t.Fatalf("style %q decoded glb mismatch: meshes=%d mats=%d wantMats=%d",
					st, len(parsed.Meshes), len(parsed.Materials), len(rep.Materials))
			}

			// Wizard, lighthouse, and scifi should include an emissive material.
			if st == MeshTowerWizard || st == MeshTowerLighthouse || st == MeshTowerScifi {
				foundEmissive := false
				for _, name := range rep.Materials {
					if name == "tower_emissive" {
						foundEmissive = true
						break
					}
				}
				if !foundEmissive {
					t.Fatalf("style %q expected tower_emissive material, got %v", st, rep.Materials)
				}
			}
		})
	}
}

func TestMeshTowerRoofAndMerlonsOptions(t *testing.T) {
	// Castle with roof vs open battlement deck.
	withRoof := DefaultMeshTowerOptions()
	withRoof.Style = MeshTowerCastle
	withRoof.Roof = true
	_, repWithRoof, err := BuildMeshTower(withRoof)
	if err != nil {
		t.Fatalf("castle with roof: %v", err)
	}

	openDeck := withRoof
	openDeck.Roof = false
	mtwrVerifyBuiltGeometry(t, openDeck)
	_, repOpen, err := BuildMeshTower(openDeck)
	if err != nil {
		t.Fatalf("castle open deck: %v", err)
	}
	if repWithRoof.Triangles <= repOpen.Triangles {
		t.Fatalf("expected roofed castle (%d tris) to have more triangles than open deck (%d tris)",
			repWithRoof.Triangles, repOpen.Triangles)
	}

	// Merlons count changes geometry deterministically.
	fewMerlons := openDeck
	fewMerlons.Merlons = 6
	_, repFew, err := BuildMeshTower(fewMerlons)
	if err != nil {
		t.Fatalf("castle 6 merlons: %v", err)
	}
	manyMerlons := openDeck
	manyMerlons.Merlons = 20
	_, repMany, err := BuildMeshTower(manyMerlons)
	if err != nil {
		t.Fatalf("castle 20 merlons: %v", err)
	}
	if repMany.Triangles <= repFew.Triangles {
		t.Fatalf("expected 20 merlons (%d tris) > 6 merlons (%d tris)", repMany.Triangles, repFew.Triangles)
	}

	// Watchtower without roof leaves open lookout deck (no tower_roof material).
	wtOpen := DefaultMeshTowerOptions()
	wtOpen.Style = MeshTowerWatchtower
	wtOpen.Roof = false
	mtwrVerifyBuiltGeometry(t, wtOpen)
	_, repWTOpen, err := BuildMeshTower(wtOpen)
	if err != nil {
		t.Fatalf("watchtower open: %v", err)
	}
	for _, m := range repWTOpen.Materials {
		if m == "tower_roof" {
			t.Fatalf("expected open watchtower to omit tower_roof material, got %v", repWTOpen.Materials)
		}
	}
	wtRoof := wtOpen
	wtRoof.Roof = true
	_, repWTRoof, err := BuildMeshTower(wtRoof)
	if err != nil {
		t.Fatalf("watchtower roof: %v", err)
	}
	hasRoofMat := false
	for _, m := range repWTRoof.Materials {
		if m == "tower_roof" {
			hasRoofMat = true
			break
		}
	}
	if !hasRoofMat {
		t.Fatalf("expected roofed watchtower to include tower_roof material, got %v", repWTRoof.Materials)
	}
}

func TestMeshTowerDeterminismAndCustomColors(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshTowerOptions()
	opts.Style = MeshTowerWizard
	opts.Seed = 777
	opts.WallColor = "#112233"
	opts.RoofColor = "#445566"
	opts.AccentColor = "#778899"

	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshTowerGLB(outA, opts); err != nil {
		t.Fatalf("WriteMeshTowerGLB A: %v", err)
	}
	if _, err := WriteMeshTowerGLB(outB, opts); err != nil {
		t.Fatalf("WriteMeshTowerGLB B: %v", err)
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
		t.Fatalf("identical seed produced different GLB bytes")
	}

	// Different seed produces different GLB bytes.
	optsC := opts
	optsC.Seed = 778
	outC := filepath.Join(dir, "c.glb")
	if _, err := WriteMeshTowerGLB(outC, optsC); err != nil {
		t.Fatalf("WriteMeshTowerGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}
}

func TestMeshTowerValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshTowerOptions)
	}{
		{"unknown-style", func(o *MeshTowerOptions) { o.Style = "pagoda" }},
		{"zero-height", func(o *MeshTowerOptions) { o.Height = 0 }},
		{"neg-height", func(o *MeshTowerOptions) { o.Height = -3 }},
		{"nan-height", func(o *MeshTowerOptions) { o.Height = math.NaN() }},
		{"zero-radius", func(o *MeshTowerOptions) { o.Radius = 0 }},
		{"inf-radius", func(o *MeshTowerOptions) { o.Radius = math.Inf(1) }},
		{"low-merlons", func(o *MeshTowerOptions) { o.Merlons = 5 }},
		{"high-merlons", func(o *MeshTowerOptions) { o.Merlons = 25 }},
		{"bad-wall-color", func(o *MeshTowerOptions) { o.WallColor = "#12345" }},
		{"bad-roof-color", func(o *MeshTowerOptions) { o.RoofColor = "#GGGGGG" }},
		{"bad-accent-color", func(o *MeshTowerOptions) { o.AccentColor = "red" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTowerOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshTower(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshTowerGLB("   ", DefaultMeshTowerOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
