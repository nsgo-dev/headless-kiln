package authormeshrocket

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshRoadAllPresetsAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name         string
		expectClosed bool
		minHeight    float64
	}{
		{name: "straight", expectClosed: false, minHeight: 0.1},
		{name: "s-curve", expectClosed: false, minHeight: 0.1},
		{name: "turn90", expectClosed: false, minHeight: 0.1},
		{name: "loop", expectClosed: true, minHeight: 0.1},
		{name: "bridge", expectClosed: false, minHeight: 3.5},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshRoadOptions()
			opts.Preset = tc.name

			built, rep, err := BuildMeshRoad(opts)
			if err != nil {
				t.Fatalf("BuildMeshRoad(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("preset=%q, want %q", rep.Preset, tc.name)
			}
			if rep.Closed != tc.expectClosed {
				t.Fatalf("closed=%v, want %v", rep.Closed, tc.expectClosed)
			}
			if rep.ArcLength <= 0 {
				t.Fatalf("expected ArcLength > 0, got %v", rep.ArcLength)
			}
			if rep.ControlPoints < 2 || rep.PathSamples < 2 {
				t.Fatalf("unexpected counts: controlPoints=%d pathSamples=%d", rep.ControlPoints, rep.PathSamples)
			}
			if rep.Submeshes != 2 || !rep.Curbs {
				t.Fatalf("expected 2 submeshes with curbs, got submeshes=%d curbs=%v", rep.Submeshes, rep.Curbs)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.BoundsMax[1] < tc.minHeight {
				t.Fatalf("BoundsMax[1]=%g, want >= %g", rep.BoundsMax[1], tc.minHeight)
			}

			parts := built.Drawables[0].Parts
			if len(parts) != 2 {
				t.Fatalf("expected 2 parts, got %d", len(parts))
			}
			if parts[0].Material.Name != "road" || parts[1].Material.Name != "curb" {
				t.Fatalf("unexpected material names: %q, %q", parts[0].Material.Name, parts[1].Material.Name)
			}

			for pi, p := range parts {
				m := p.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("part %d invalid mesh sizes: pos=%d idx=%d", pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %d attribute count mismatch: pos=%d norm=%d uv=%d", pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for vi, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-4 {
						t.Fatalf("part %d vert %d non-unit normal (%g,%g,%g) len=%g", pi, vi, n.X, n.Y, n.Z, l)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %d index out of range: %d >= %d", pi, idx, len(m.Positions))
					}
				}
			}

			outPath := filepath.Join(dir, tc.name+".glb")
			wrep, err := WriteMeshRoadGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshRoadGLB(%s): %v", tc.name, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("report output=%q, want %q", wrep.Output, outPath)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != 2 {
				t.Fatalf("gltf materials=%d, want 2", len(g.Materials))
			}
			if g.Materials[0].Name != "road" || g.Materials[1].Name != "curb" {
				t.Fatalf("gltf material names=(%q, %q), want (road, curb)", g.Materials[0].Name, g.Materials[1].Name)
			}
			if len(g.Meshes) == 0 || len(g.Meshes[0].Primitives) != 2 {
				t.Fatalf("expected 2 glTF primitives, got meshes=%d", len(g.Meshes))
			}
		})
	}
}

func TestMeshRoadCurbsToggleAndCamber(t *testing.T) {
	opts := DefaultMeshRoadOptions()
	opts.Preset = "straight"
	opts.Curbs = false
	opts.Camber = 0.2
	opts.Thickness = 0.3

	built, rep, err := BuildMeshRoad(opts)
	if err != nil {
		t.Fatalf("BuildMeshRoad(no curbs): %v", err)
	}
	if rep.Submeshes != 1 || rep.Curbs {
		t.Fatalf("expected 1 submesh without curbs, got submeshes=%d curbs=%v", rep.Submeshes, rep.Curbs)
	}
	if len(built.Drawables[0].Parts) != 1 || built.Drawables[0].Parts[0].Material.Name != "road" {
		t.Fatalf("unexpected parts: %d", len(built.Drawables[0].Parts))
	}
	if math.Abs(rep.BoundsMax[1]-0.2) > 1e-5 {
		t.Fatalf("expected camber peak at Y=0.2, got %g", rep.BoundsMax[1])
	}
	if math.Abs(rep.BoundsMin[1]+0.3) > 1e-5 {
		t.Fatalf("expected underside deck at Y=-0.3, got %g", rep.BoundsMin[1])
	}
	// Width without curbs should match opts.Width exactly on straight road along Z.
	if math.Abs((rep.BoundsMax[0]-rep.BoundsMin[0])-opts.Width) > 1e-5 {
		t.Fatalf("expected X span=%g, got [%g, %g]", opts.Width, rep.BoundsMin[0], rep.BoundsMax[0])
	}
}

func TestMeshRoadCustomPointsAndUVs(t *testing.T) {
	opts := DefaultMeshRoadOptions()
	opts.Points = [][3]float64{
		{0, 0, 0},
		{10, 0, 0},
		{20, 2, 0},
	}
	opts.StepsPerSegment = 8
	opts.UVTileV = 0.5
	opts.Curbs = false

	built, rep, err := BuildMeshRoad(opts)
	if err != nil {
		t.Fatalf("BuildMeshRoad(custom): %v", err)
	}
	if rep.Preset != "custom" || rep.ControlPoints != 3 || rep.PathSamples != 17 {
		t.Fatalf("unexpected custom report: %+v", rep)
	}
	if rep.ArcLength < 20.0 {
		t.Fatalf("expected ArcLength >= 20, got %g", rep.ArcLength)
	}

	uvs := built.Drawables[0].Parts[0].Mesh.UVs
	vMax := float32(-1e9)
	uMin, uMax := float32(1e9), float32(-1e9)
	for _, uv := range uvs {
		if uv.X < uMin {
			uMin = uv.X
		}
		if uv.X > uMax {
			uMax = uv.X
		}
		if uv.Y > vMax {
			vMax = uv.Y
		}
	}
	if math.Abs(float64(uMin)) > 1e-5 || math.Abs(float64(uMax-1.0)) > 1e-5 {
		t.Fatalf("expected U in [0, 1], got [%g, %g]", uMin, uMax)
	}
	wantV := rep.ArcLength * opts.UVTileV
	if math.Abs(float64(vMax)-wantV) > 1e-3 {
		t.Fatalf("expected max V=%g (arcLength*uvTileV), got %g", wantV, vMax)
	}
}

func TestMeshRoadDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshRoadOptions()
	opts.Preset = "s-curve"
	opts.Camber = 0.08
	opts.StepsPerSegment = 10

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshRoadGLB(p1, opts); err != nil {
		t.Fatalf("write 1: %v", err)
	}
	if _, err := WriteMeshRoadGLB(p2, opts); err != nil {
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
		t.Fatalf("non-deterministic GLB output: len1=%d len2=%d", len(b1), len(b2))
	}
}

func TestMeshRoadInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*MeshRoadOptions)
	}{
		{"bad preset", func(o *MeshRoadOptions) { o.Preset = "highway" }},
		{"steps too low", func(o *MeshRoadOptions) { o.StepsPerSegment = 0 }},
		{"steps too high", func(o *MeshRoadOptions) { o.StepsPerSegment = 65 }},
		{"width zero", func(o *MeshRoadOptions) { o.Width = 0 }},
		{"width nan", func(o *MeshRoadOptions) { o.Width = math.NaN() }},
		{"thickness zero", func(o *MeshRoadOptions) { o.Thickness = -0.1 }},
		{"camber negative", func(o *MeshRoadOptions) { o.Camber = -0.05 }},
		{"camber too high", func(o *MeshRoadOptions) { o.Camber = 0.6 }},
		{"uvTileV zero", func(o *MeshRoadOptions) { o.UVTileV = 0 }},
		{"bad color", func(o *MeshRoadOptions) { o.Color = "gray" }},
		{"bad curb color", func(o *MeshRoadOptions) { o.CurbColor = "#12345" }},
		{"too few open points", func(o *MeshRoadOptions) { o.Points = [][3]float64{{0, 0, 0}} }},
		{"too few closed points", func(o *MeshRoadOptions) { o.Points = [][3]float64{{0, 0, 0}, {5, 0, 0}}; o.Closed = true }},
		{"non-finite point", func(o *MeshRoadOptions) { o.Points = [][3]float64{{0, 0, 0}, {math.Inf(1), 0, 0}} }},
		{"collapsed points", func(o *MeshRoadOptions) { o.Points = [][3]float64{{1, 2, 3}, {1, 2, 3}} }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshRoadOptions()
			tc.mut(&opts)
			if _, _, err := BuildMeshRoad(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshRoadGLB("", DefaultMeshRoadOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
