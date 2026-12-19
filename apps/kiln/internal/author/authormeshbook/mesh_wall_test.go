package authormeshbook

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func mwllTestVerifyMesh(t *testing.T, style string, expectedHeight float64, rep MeshWallReport, parts []struct {
	name string
	pos  []math3d.Vec3
	nrm  []math3d.Vec3
	uv   []math3d.Vec2
	idx  []uint32
}) {
	t.Helper()
	if rep.Style != style {
		t.Fatalf("style = %q, want %q", rep.Style, style)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("%s: BoundsMin[1] = %v, want 0", style, rep.BoundsMin[1])
	}
	if math.Abs(rep.BoundsMax[1]-expectedHeight) > 1e-5 {
		t.Fatalf("%s: BoundsMax[1] = %v, want %v", style, rep.BoundsMax[1], expectedHeight)
	}
	if rep.Vertices == 0 || rep.Triangles == 0 {
		t.Fatalf("%s: empty mesh verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
	}
	for _, p := range parts {
		if len(p.pos) != len(p.nrm) || len(p.pos) != len(p.uv) {
			t.Fatalf("%s/%s: attribute length mismatch pos=%d nrm=%d uv=%d", style, p.name, len(p.pos), len(p.nrm), len(p.uv))
		}
		if len(p.idx) == 0 || len(p.idx)%3 != 0 {
			t.Fatalf("%s/%s: invalid index count %d", style, p.name, len(p.idx))
		}
		for i, n := range p.nrm {
			if math.IsNaN(float64(n.X)) || math.IsNaN(float64(n.Y)) || math.IsNaN(float64(n.Z)) {
				t.Fatalf("%s/%s: NaN normal at vertex %d: %+v", style, p.name, i, n)
			}
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(l-1.0) > 1e-4 {
				t.Fatalf("%s/%s: non-unit normal at vertex %d: len=%v (%+v)", style, p.name, i, l, n)
			}
		}
		for i, u := range p.uv {
			if math.IsNaN(float64(u.X)) || math.IsNaN(float64(u.Y)) {
				t.Fatalf("%s/%s: NaN UV at vertex %d: %+v", style, p.name, i, u)
			}
		}
		for i, idx := range p.idx {
			if int(idx) >= len(p.pos) {
				t.Fatalf("%s/%s: index %d out of range (%d >= %d)", style, p.name, i, idx, len(p.pos))
			}
		}
	}
}

func mwllRayIntersectsTriZ(px, py float64, a, b, c math3d.Vec3) bool {
	// Project triangle onto XY plane and check if (px, py) lies strictly inside.
	ax, ay := float64(a.X), float64(a.Y)
	bx, by := float64(b.X), float64(b.Y)
	cx, cy := float64(c.X), float64(c.Y)
	v0x, v0y := cx-ax, cy-ay
	v1x, v1y := bx-ax, by-ay
	v2x, v2y := px-ax, py-ay
	dot00 := v0x*v0x + v0y*v0y
	dot01 := v0x*v1x + v0y*v1y
	dot02 := v0x*v2x + v0y*v2y
	dot11 := v1x*v1x + v1y*v1y
	dot12 := v1x*v2x + v1y*v2y
	denom := dot00*dot11 - dot01*dot01
	if math.Abs(denom) < 1e-12 {
		return false
	}
	inv := 1.0 / denom
	u := (dot11*dot02 - dot01*dot12) * inv
	v := (dot00*dot12 - dot01*dot02) * inv
	return u > 1e-6 && v > 1e-6 && (u+v) < 1.0-1e-6
}

func TestMeshWallAllStyles(t *testing.T) {
	styles := []string{"solid", "doorway", "window", "archway", "corner"}
	triCounts := make(map[string]int, len(styles))

	for _, style := range styles {
		opts := DefaultMeshWallOptions()
		opts.Style = style
		built, rep, err := BuildMeshWall(opts)
		if err != nil {
			t.Fatalf("BuildMeshWall(%s) failed: %v", style, err)
		}
		if rep.Submeshes != 1 {
			t.Fatalf("%s: Submeshes = %d, want 1", style, rep.Submeshes)
		}
		if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 1 {
			t.Fatalf("%s: unexpected drawable/parts layout", style)
		}
		part := built.Drawables[0].Parts[0]
		if part.Material.Name != "wall" {
			t.Fatalf("%s: material name = %q, want wall", style, part.Material.Name)
		}
		mwllTestVerifyMesh(t, style, opts.Height, rep, []struct {
			name string
			pos  []math3d.Vec3
			nrm  []math3d.Vec3
			uv   []math3d.Vec2
			idx  []uint32
		}{{
			name: part.Material.Name,
			pos:  part.Mesh.Positions,
			nrm:  part.Mesh.Normals,
			uv:   part.Mesh.UVs,
			idx:  part.Mesh.Indices,
		}})
		triCounts[style] = rep.Triangles

		// Verify openings are clear along the Z ray through the opening center.
		if style == "doorway" || style == "archway" {
			testY := 1.1 // center of 2.2m door opening
			for i := 0; i < len(part.Mesh.Indices); i += 3 {
				a := part.Mesh.Positions[part.Mesh.Indices[i]]
				b := part.Mesh.Positions[part.Mesh.Indices[i+1]]
				c := part.Mesh.Positions[part.Mesh.Indices[i+2]]
				if mwllRayIntersectsTriZ(0, testY, a, b, c) {
					t.Fatalf("%s: triangle %d blocks opening at (0, %v)", style, i/3, testY)
				}
			}
		}
		if style == "window" {
			testY := opts.SillHeight + mwllDefaultWinHeight*0.5
			for i := 0; i < len(part.Mesh.Indices); i += 3 {
				a := part.Mesh.Positions[part.Mesh.Indices[i]]
				b := part.Mesh.Positions[part.Mesh.Indices[i+1]]
				c := part.Mesh.Positions[part.Mesh.Indices[i+2]]
				if mwllRayIntersectsTriZ(0, testY, a, b, c) {
					t.Fatalf("window: triangle %d blocks opening at (0, %v)", i/3, testY)
				}
			}
		}
	}

	if triCounts["doorway"] <= triCounts["solid"] {
		t.Fatalf("doorway triangles (%d) should be > solid (%d)", triCounts["doorway"], triCounts["solid"])
	}
	if triCounts["window"] <= triCounts["solid"] {
		t.Fatalf("window triangles (%d) should be > solid (%d)", triCounts["window"], triCounts["solid"])
	}
	if triCounts["archway"] <= triCounts["doorway"] {
		t.Fatalf("archway triangles (%d) should be > doorway (%d)", triCounts["archway"], triCounts["doorway"])
	}
}

func TestMeshWallTrimSubmesh(t *testing.T) {
	styles := []string{"solid", "doorway", "window", "archway", "corner"}
	for _, style := range styles {
		opts := DefaultMeshWallOptions()
		opts.Style = style
		opts.Trim = true

		built, rep, err := BuildMeshWall(opts)
		if err != nil {
			t.Fatalf("BuildMeshWall(%s, trim=true) failed: %v", style, err)
		}
		if !rep.Trim {
			t.Fatalf("%s: rep.Trim = false, want true", style)
		}
		if rep.Submeshes != 2 {
			t.Fatalf("%s: Submeshes = %d, want 2", style, rep.Submeshes)
		}
		parts := built.Drawables[0].Parts
		if len(parts) != 2 || parts[0].Material.Name != "wall" || parts[1].Material.Name != "trim" {
			t.Fatalf("%s: unexpected trim parts: len=%d", style, len(parts))
		}

		verifyParts := make([]struct {
			name string
			pos  []math3d.Vec3
			nrm  []math3d.Vec3
			uv   []math3d.Vec2
			idx  []uint32
		}, len(parts))
		for i, p := range parts {
			verifyParts[i] = struct {
				name string
				pos  []math3d.Vec3
				nrm  []math3d.Vec3
				uv   []math3d.Vec2
				idx  []uint32
			}{
				name: p.Material.Name,
				pos:  p.Mesh.Positions,
				nrm:  p.Mesh.Normals,
				uv:   p.Mesh.UVs,
				idx:  p.Mesh.Indices,
			}
		}
		mwllTestVerifyMesh(t, style, opts.Height, rep, verifyParts)
	}
}

func TestMeshWallWorldSpaceUVScale(t *testing.T) {
	opts := DefaultMeshWallOptions()
	opts.Style = "solid"
	opts.Width = 4.0
	opts.Height = 3.0
	opts.UVScale = 2.0

	built, _, err := BuildMeshWall(opts)
	if err != nil {
		t.Fatalf("BuildMeshWall failed: %v", err)
	}
	mesh := built.Drawables[0].Parts[0].Mesh
	// On the +Z face, UV should be (x / 2.0, y / 2.0).
	foundFront := false
	for i, n := range mesh.Normals {
		if n.Z > 0.9 {
			foundFront = true
			p := mesh.Positions[i]
			uv := mesh.UVs[i]
			wantU := float64(p.X) / 2.0
			wantV := float64(p.Y) / 2.0
			if math.Abs(float64(uv.X)-wantU) > 1e-5 || math.Abs(float64(uv.Y)-wantV) > 1e-5 {
				t.Fatalf("front vertex %d pos=%+v: uv=%+v, want (%v, %v)", i, p, uv, wantU, wantV)
			}
		}
	}
	if !foundFront {
		t.Fatalf("no +Z vertices found")
	}
}

func TestMeshWallDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "wall1.glb")
	out2 := filepath.Join(dir, "wall2.glb")

	opts := DefaultMeshWallOptions()
	opts.Style = "archway"
	opts.Trim = true

	rep1, err := WriteMeshWallGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshWallGLB 1 failed: %v", err)
	}
	rep2, err := WriteMeshWallGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshWallGLB 2 failed: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read glb 1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read glb 2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output: len1=%d len2=%d", len(b1), len(b2))
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles || rep1.Submeshes != 2 {
		t.Fatalf("report mismatch: %+v vs %+v", rep1, rep2)
	}

	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(doc.Materials) != 2 {
		t.Fatalf("GLB material count = %d, want 2", len(doc.Materials))
	}
	if doc.Materials[0].Name != "wall" || doc.Materials[1].Name != "trim" {
		t.Fatalf("unexpected GLB material names: %q, %q", doc.Materials[0].Name, doc.Materials[1].Name)
	}
}

func TestMeshWallInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshWallOptions)
	}{
		{"unknown style", func(o *MeshWallOptions) { o.Style = "hexagon" }},
		{"zero width", func(o *MeshWallOptions) { o.Width = 0 }},
		{"negative width", func(o *MeshWallOptions) { o.Width = -2 }},
		{"zero height", func(o *MeshWallOptions) { o.Height = 0 }},
		{"negative thickness", func(o *MeshWallOptions) { o.Thickness = -0.1 }},
		{"zero uv scale", func(o *MeshWallOptions) { o.UVScale = 0 }},
		{"negative sill height", func(o *MeshWallOptions) { o.SillHeight = -0.5 }},
		{"negative opening width", func(o *MeshWallOptions) { o.OpeningWidth = -1 }},
		{"doorway opening wider than wall", func(o *MeshWallOptions) {
			o.Style = "doorway"
			o.OpeningWidth = 4.5
		}},
		{"doorway opening taller than wall", func(o *MeshWallOptions) {
			o.Style = "doorway"
			o.OpeningHeight = 3.0
		}},
		{"window opening wider than wall", func(o *MeshWallOptions) {
			o.Style = "window"
			o.OpeningWidth = 4.0
		}},
		{"window exceeds height", func(o *MeshWallOptions) {
			o.Style = "window"
			o.SillHeight = 2.0
			o.OpeningHeight = 1.5
		}},
		{"archway height smaller than radius", func(o *MeshWallOptions) {
			o.Style = "archway"
			o.OpeningWidth = 2.0
			o.OpeningHeight = 0.8
		}},
		{"corner width <= thickness", func(o *MeshWallOptions) {
			o.Style = "corner"
			o.Width = 0.3
			o.Thickness = 0.3
		}},
		{"invalid color", func(o *MeshWallOptions) { o.Color = "red" }},
		{"invalid trim color", func(o *MeshWallOptions) { o.TrimColor = "#123" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshWallOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshWall(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshWallGLB("", DefaultMeshWallOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
