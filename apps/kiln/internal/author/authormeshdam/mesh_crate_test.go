package authormeshdam

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCrateAllStylesAndGLBRoundTrip(t *testing.T) {
	styles := []struct {
		name         string
		wantSubmesh  int
		wantMatNames []string
	}{
		{name: "crate", wantSubmesh: 2, wantMatNames: []string{"body", "trim"}},
		{name: "barrel", wantSubmesh: 2, wantMatNames: []string{"body", "trim"}},
		{name: "chest", wantSubmesh: 2, wantMatNames: []string{"body", "trim"}},
		{name: "pallet", wantSubmesh: 2, wantMatNames: []string{"body", "trim"}},
		{name: "scifi", wantSubmesh: 3, wantMatNames: []string{"body", "trim", "emissive"}},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCrateOptions()
			opts.Style = tc.name

			built, rep, err := BuildMeshCrate(opts)
			if err != nil {
				t.Fatalf("BuildMeshCrate(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style: got %q, want %q", rep.Style, tc.name)
			}
			if rep.Submeshes != tc.wantSubmesh {
				t.Fatalf("submeshes: got %d, want %d", rep.Submeshes, tc.wantSubmesh)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-6 {
				t.Fatalf("expected grounded BoundsMin[1]==0, got %g", rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-1.0) > 1e-5 {
				t.Fatalf("expected BoundsMax[1]==1.0, got %g", rep.BoundsMax[1])
			}
			if math.Abs(rep.BoundsMin[0]+0.5) > 1e-5 || math.Abs(rep.BoundsMax[0]-0.5) > 1e-5 {
				t.Fatalf("expected X in [-0.5, 0.5], got [%g, %g]", rep.BoundsMin[0], rep.BoundsMax[0])
			}
			if math.Abs(rep.BoundsMin[2]+0.5) > 1e-5 || math.Abs(rep.BoundsMax[2]-0.5) > 1e-5 {
				t.Fatalf("expected Z in [-0.5, 0.5], got [%g, %g]", rep.BoundsMin[2], rep.BoundsMax[2])
			}

			parts := built.Drawables[0].Parts
			if len(parts) != tc.wantSubmesh {
				t.Fatalf("parts: got %d, want %d", len(parts), tc.wantSubmesh)
			}
			for pi, p := range parts {
				if p.Material.Name != tc.wantMatNames[pi] {
					t.Fatalf("part %d material name: got %q, want %q", pi, p.Material.Name, tc.wantMatNames[pi])
				}
				if len(p.Mesh.Positions) == 0 || len(p.Mesh.Indices) == 0 {
					t.Fatalf("part %d has empty mesh", pi)
				}
				if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
					t.Fatalf("part %d attribute length mismatch: pos=%d norm=%d uv=%d",
						pi, len(p.Mesh.Positions), len(p.Mesh.Normals), len(p.Mesh.UVs))
				}
				for vi, n := range p.Mesh.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-4 {
						t.Fatalf("part %d vert %d normal not unit length: %g (%v)", pi, vi, nLen, n)
					}
				}
				for _, idx := range p.Mesh.Indices {
					if int(idx) >= len(p.Mesh.Positions) {
						t.Fatalf("part %d index out of range: %d >= %d", pi, idx, len(p.Mesh.Positions))
					}
				}
			}
			if tc.name == "scifi" {
				em := parts[2].Material.Emissive
				if em.X <= 0 && em.Y <= 0 && em.Z <= 0 {
					t.Fatalf("scifi emissive material should have positive Emissive, got %+v", em)
				}
			}

			outPath := filepath.Join(dir, tc.name+".glb")
			wrep, err := WriteMeshCrateGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshCrateGLB(%s): %v", tc.name, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("report output: got %q, want %q", wrep.Output, outPath)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != tc.wantSubmesh {
				t.Fatalf("glTF materials: got %d, want %d", len(g.Materials), tc.wantSubmesh)
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("glTF has no meshes")
			}
		})
	}
}

func TestMeshCrateCustomDimensions(t *testing.T) {
	const (
		w = 1.5
		h = 0.8
		d = 0.9
	)
	for _, style := range []string{"crate", "barrel", "chest", "pallet", "scifi"} {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshCrateOptions()
			opts.Style = style
			opts.Width = w
			opts.Height = h
			opts.Depth = d

			_, rep, err := BuildMeshCrate(opts)
			if err != nil {
				t.Fatalf("BuildMeshCrate(%s): %v", style, err)
			}
			if rep.Width != w || rep.Height != h || rep.Depth != d {
				t.Fatalf("report dims mismatch: %+v", rep)
			}
			if math.Abs(rep.BoundsMin[0]+w*0.5) > 1e-4 || math.Abs(rep.BoundsMax[0]-w*0.5) > 1e-4 {
				t.Fatalf("%s X bounds: got [%g, %g], want [%g, %g]", style, rep.BoundsMin[0], rep.BoundsMax[0], -w*0.5, w*0.5)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-6 || math.Abs(rep.BoundsMax[1]-h) > 1e-4 {
				t.Fatalf("%s Y bounds: got [%g, %g], want [0, %g]", style, rep.BoundsMin[1], rep.BoundsMax[1], h)
			}
			if math.Abs(rep.BoundsMin[2]+d*0.5) > 1e-4 || math.Abs(rep.BoundsMax[2]-d*0.5) > 1e-4 {
				t.Fatalf("%s Z bounds: got [%g, %g], want [%g, %g]", style, rep.BoundsMin[2], rep.BoundsMax[2], -d*0.5, d*0.5)
			}
		})
	}
}

func TestMeshCrateColorOverridesAndDeterminism(t *testing.T) {
	opts := DefaultMeshCrateOptions()
	opts.Style = "chest"
	opts.Width = 1.2
	opts.Height = 0.75
	opts.Depth = 0.85
	opts.Color = "#ff0000"
	opts.TrimColor = "#00ff00"

	built, _, err := BuildMeshCrate(opts)
	if err != nil {
		t.Fatalf("BuildMeshCrate: %v", err)
	}
	parts := built.Drawables[0].Parts
	if parts[0].Material.BaseColor.X < 0.99 || parts[0].Material.BaseColor.Y > 0.01 {
		t.Fatalf("expected red body color override, got %+v", parts[0].Material.BaseColor)
	}
	if parts[1].Material.BaseColor.Y < 0.99 || parts[1].Material.BaseColor.X > 0.01 {
		t.Fatalf("expected green trim color override, got %+v", parts[1].Material.BaseColor)
	}

	dir := t.TempDir()
	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshCrateGLB(p1, opts); err != nil {
		t.Fatalf("write p1: %v", err)
	}
	if _, err := WriteMeshCrateGLB(p2, opts); err != nil {
		t.Fatalf("write p2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read p1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read p2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected byte-identical GLB output for deterministic generation")
	}
}

func TestMeshCrateInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		edit func(*MeshCrateOptions)
	}{
		{name: "bad style", edit: func(o *MeshCrateOptions) { o.Style = "amphora" }},
		{name: "zero width", edit: func(o *MeshCrateOptions) { o.Width = 0 }},
		{name: "neg height", edit: func(o *MeshCrateOptions) { o.Height = -0.5 }},
		{name: "nan depth", edit: func(o *MeshCrateOptions) { o.Depth = math.NaN() }},
		{name: "inf width", edit: func(o *MeshCrateOptions) { o.Width = math.Inf(1) }},
		{name: "bad color", edit: func(o *MeshCrateOptions) { o.Color = "not-hex" }},
		{name: "bad trim color", edit: func(o *MeshCrateOptions) { o.TrimColor = "#123" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCrateOptions()
			tc.edit(&opts)
			if _, _, err := BuildMeshCrate(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := WriteMeshCrateGLB("", DefaultMeshCrateOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
