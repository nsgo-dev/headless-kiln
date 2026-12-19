package authormeshuvcopy

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshTrashcanAllStylesAndGLBRoundTrip(t *testing.T) {
	styles := []struct {
		name         string
		wantHeight   float64
		wantSubmesh  int
		wantMatNames []string
	}{
		{name: "metal", wantHeight: 0.78, wantSubmesh: 3, wantMatNames: []string{"body", "lid", "hardware"}},
		{name: "dumpster", wantHeight: 1.35, wantSubmesh: 3, wantMatNames: []string{"body", "lid", "hardware"}},
		{name: "wheelie", wantHeight: 1.05, wantSubmesh: 3, wantMatNames: []string{"body", "lid", "hardware"}},
		{name: "park", wantHeight: 0.95, wantSubmesh: 3, wantMatNames: []string{"body", "lid", "hardware"}},
		{name: "office", wantHeight: 0.35, wantSubmesh: 2, wantMatNames: []string{"body", "lid"}},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTrashcanOptions()
			opts.Style = tc.name

			built, rep, err := BuildMeshTrashcan(opts)
			if err != nil {
				t.Fatalf("BuildMeshTrashcan(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style: got %q, want %q", rep.Style, tc.name)
			}
			if math.Abs(rep.Height-tc.wantHeight) > 1e-6 {
				t.Fatalf("default height: got %g, want %g", rep.Height, tc.wantHeight)
			}
			if rep.Submeshes != tc.wantSubmesh {
				t.Fatalf("submeshes: got %d, want %d", rep.Submeshes, tc.wantSubmesh)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded BoundsMin[1]==0, got %g", rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-tc.wantHeight) > 0.02 {
				t.Fatalf("expected BoundsMax[1] near %g, got %g", tc.wantHeight, rep.BoundsMax[1])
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

			outPath := filepath.Join(dir, tc.name+".glb")
			wrep, err := WriteMeshTrashcanGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshTrashcanGLB(%s): %v", tc.name, err)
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

func TestMeshTrashcanOpenAngleAndLidToggle(t *testing.T) {
	for _, style := range []string{"metal", "dumpster", "wheelie"} {
		t.Run(style, func(t *testing.T) {
			closedOpts := DefaultMeshTrashcanOptions()
			closedOpts.Style = style
			closedOpts.OpenAngle = 0
			_, closedRep, err := BuildMeshTrashcan(closedOpts)
			if err != nil {
				t.Fatalf("closed %s: %v", style, err)
			}

			openOpts := closedOpts
			openOpts.OpenAngle = 65
			_, openRep, err := BuildMeshTrashcan(openOpts)
			if err != nil {
				t.Fatalf("open %s: %v", style, err)
			}
			if math.Abs(openRep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s open lid should stay grounded at Y=0, got %g", style, openRep.BoundsMin[1])
			}
			if openRep.BoundsMax[1] <= closedRep.BoundsMax[1]+0.05 {
				t.Fatalf("%s expected open lid BoundsMax[1] (%g) > closed (%g)", style, openRep.BoundsMax[1], closedRep.BoundsMax[1])
			}

			noLidOpts := closedOpts
			noLidOpts.Lid = false
			_, noLidRep, err := BuildMeshTrashcan(noLidOpts)
			if err != nil {
				t.Fatalf("no-lid %s: %v", style, err)
			}
			if noLidRep.Submeshes != closedRep.Submeshes-1 {
				t.Fatalf("%s no-lid expected %d submeshes, got %d", style, closedRep.Submeshes-1, noLidRep.Submeshes)
			}
			if noLidRep.Triangles >= closedRep.Triangles {
				t.Fatalf("%s no-lid expected fewer triangles (%d) than with lid (%d)", style, noLidRep.Triangles, closedRep.Triangles)
			}
			if math.Abs(noLidRep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s no-lid should stay grounded at Y=0, got %g", style, noLidRep.BoundsMin[1])
			}
		})
	}
}

func TestMeshTrashcanHeightOverrideColorsAndDeterminism(t *testing.T) {
	opts := DefaultMeshTrashcanOptions()
	opts.Style = "dumpster"
	opts.Height = 1.6
	opts.OpenAngle = 35
	opts.BodyColor = "#ff0000"
	opts.LidColor = "#00ff00"
	opts.Seed = 42

	built, rep, err := BuildMeshTrashcan(opts)
	if err != nil {
		t.Fatalf("BuildMeshTrashcan: %v", err)
	}
	if math.Abs(rep.Height-1.6) > 1e-6 {
		t.Fatalf("height override: got %g, want 1.6", rep.Height)
	}
	parts := built.Drawables[0].Parts
	if parts[0].Material.BaseColor.X < 0.99 || parts[0].Material.BaseColor.Y > 0.01 {
		t.Fatalf("expected red body color override, got %+v", parts[0].Material.BaseColor)
	}
	if parts[1].Material.BaseColor.Y < 0.99 || parts[1].Material.BaseColor.X > 0.01 {
		t.Fatalf("expected green lid color override, got %+v", parts[1].Material.BaseColor)
	}

	dir := t.TempDir()
	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshTrashcanGLB(p1, opts); err != nil {
		t.Fatalf("write p1: %v", err)
	}
	if _, err := WriteMeshTrashcanGLB(p2, opts); err != nil {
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

	optsDiff := opts
	optsDiff.Seed = 99
	p3 := filepath.Join(dir, "c.glb")
	if _, err := WriteMeshTrashcanGLB(p3, optsDiff); err != nil {
		t.Fatalf("write p3: %v", err)
	}
	b3, err := os.ReadFile(p3)
	if err != nil {
		t.Fatalf("read p3: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different seeds to produce distinct geometry variation")
	}
}

func TestMeshTrashcanInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		edit func(*MeshTrashcanOptions)
	}{
		{name: "bad style", edit: func(o *MeshTrashcanOptions) { o.Style = "compactor" }},
		{name: "neg height", edit: func(o *MeshTrashcanOptions) { o.Height = -0.5 }},
		{name: "nan height", edit: func(o *MeshTrashcanOptions) { o.Height = math.NaN() }},
		{name: "inf height", edit: func(o *MeshTrashcanOptions) { o.Height = math.Inf(1) }},
		{name: "neg open angle", edit: func(o *MeshTrashcanOptions) { o.OpenAngle = -5 }},
		{name: "over open angle", edit: func(o *MeshTrashcanOptions) { o.OpenAngle = 125 }},
		{name: "nan open angle", edit: func(o *MeshTrashcanOptions) { o.OpenAngle = math.NaN() }},
		{name: "bad body color", edit: func(o *MeshTrashcanOptions) { o.BodyColor = "not-hex" }},
		{name: "bad lid color", edit: func(o *MeshTrashcanOptions) { o.LidColor = "#123" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTrashcanOptions()
			tc.edit(&opts)
			if _, _, err := BuildMeshTrashcan(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := WriteMeshTrashcanGLB("", DefaultMeshTrashcanOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
