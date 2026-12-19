package authorcore

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// mpipCountBoundaryEdges counts spatially welded undirected edges that are
// referenced by only one triangle (open boundary edges).
func mpipCountBoundaryEdges(m render3d.Mesh) int {
	type qpt [3]int64
	quant := func(x, y, z float32) qpt {
		return qpt{
			int64(math.Round(float64(x) * 1e4)),
			int64(math.Round(float64(y) * 1e4)),
			int64(math.Round(float64(z) * 1e4)),
		}
	}
	type edge struct {
		a, b qpt
	}
	less := func(p, q qpt) bool {
		if p[0] != q[0] {
			return p[0] < q[0]
		}
		if p[1] != q[1] {
			return p[1] < q[1]
		}
		return p[2] < q[2]
	}
	makeEdge := func(p, q qpt) edge {
		if less(q, p) {
			return edge{a: q, b: p}
		}
		return edge{a: p, b: q}
	}

	counts := make(map[edge]int, len(m.Indices))
	for i := 0; i+2 < len(m.Indices); i += 3 {
		p0 := m.Positions[m.Indices[i]]
		p1 := m.Positions[m.Indices[i+1]]
		p2 := m.Positions[m.Indices[i+2]]
		q0 := quant(p0.X, p0.Y, p0.Z)
		q1 := quant(p1.X, p1.Y, p1.Z)
		q2 := quant(p2.X, p2.Y, p2.Z)
		if q0 == q1 || q1 == q2 || q2 == q0 {
			continue
		}
		counts[makeEdge(q0, q1)]++
		counts[makeEdge(q1, q2)]++
		counts[makeEdge(q2, q0)]++
	}
	open := 0
	for _, c := range counts {
		if c == 1 {
			open++
		}
	}
	return open
}

func mpipAssertValidMesh(t *testing.T, m render3d.Mesh) {
	t.Helper()
	if len(m.Positions) == 0 || len(m.Indices) == 0 {
		t.Fatalf("expected non-empty mesh, got %d verts, %d indices", len(m.Positions), len(m.Indices))
	}
	if len(m.Normals) != len(m.Positions) {
		t.Fatalf("normals len %d != positions len %d", len(m.Normals), len(m.Positions))
	}
	if len(m.UVs) != len(m.Positions) {
		t.Fatalf("uvs len %d != positions len %d", len(m.UVs), len(m.Positions))
	}
	if len(m.Tangents) != len(m.Positions) {
		t.Fatalf("tangents len %d != positions len %d", len(m.Tangents), len(m.Positions))
	}
	for i, p := range m.Positions {
		if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) {
			t.Fatalf("position[%d] has NaN: %+v", i, p)
		}
	}
	for i, n := range m.Normals {
		nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
		if math.IsNaN(nx) || math.IsNaN(ny) || math.IsNaN(nz) {
			t.Fatalf("normal[%d] has NaN: %+v", i, n)
		}
		l := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if math.Abs(l-1.0) > 1e-3 {
			t.Fatalf("normal[%d] length = %v, want 1", i, l)
		}
	}
	for i, idx := range m.Indices {
		if int(idx) >= len(m.Positions) {
			t.Fatalf("index[%d] = %d out of range [0, %d)", i, idx, len(m.Positions))
		}
	}
}

func TestMeshPipeStraightWatertight(t *testing.T) {
	opts := DefaultMeshPipeOptions()
	opts.Points = [][3]float64{{0, 0, 0}, {0, 4, 0}}
	opts.Radius = 0.5
	opts.Sides = 12
	opts.Smooth = false
	opts.CapEnds = true

	b, rep, err := BuildMeshPipe(opts)
	if err != nil {
		t.Fatalf("BuildMeshPipe: %v", err)
	}
	m := b.Drawables[0].Parts[0].Mesh
	mpipAssertValidMesh(t, m)

	if math.Abs(rep.ArcLength-4.0) > 1e-6 {
		t.Errorf("ArcLength = %v, want 4.0", rep.ArcLength)
	}
	if rep.ControlPoints != 2 || rep.PathSamples != 2 {
		t.Errorf("ControlPoints=%d PathSamples=%d, want 2, 2", rep.ControlPoints, rep.PathSamples)
	}
	if rep.Sides != 12 || rep.Radius != 0.5 || rep.EndRadius != 0.5 || rep.Closed {
		t.Errorf("unexpected report metadata: %+v", rep)
	}

	wantMin := [3]float64{-0.5, 0, -0.5}
	wantMax := [3]float64{0.5, 4, 0.5}
	for k := 0; k < 3; k++ {
		if math.Abs(rep.BoundsMin[k]-wantMin[k]) > 1e-4 {
			t.Errorf("BoundsMin[%d] = %v, want %v", k, rep.BoundsMin[k], wantMin[k])
		}
		if math.Abs(rep.BoundsMax[k]-wantMax[k]) > 1e-4 {
			t.Errorf("BoundsMax[%d] = %v, want %v", k, rep.BoundsMax[k], wantMax[k])
		}
	}

	if open := mpipCountBoundaryEdges(m); open != 0 {
		t.Errorf("expected watertight capped straight pipe (0 boundary edges), got %d", open)
	}

	// Verify outward normals on side vertices (radial dot product > 0) and cap normals.
	for i := range m.Positions {
		p := m.Positions[i]
		n := m.Normals[i]
		if math.Abs(float64(n.Y)) > 0.99 {
			if p.Y < 0.5 && n.Y > 0 {
				t.Fatalf("start cap normal[%d] points inward: %+v", i, n)
			}
			if p.Y > 3.5 && n.Y < 0 {
				t.Fatalf("end cap normal[%d] points inward: %+v", i, n)
			}
		} else {
			if float64(p.X*n.X+p.Z*n.Z) <= 0 {
				t.Fatalf("side normal[%d] points inward at pos %+v: n=%+v", i, p, n)
			}
		}
	}
}

func TestMeshPipeSmoothSCurveAndLBend(t *testing.T) {
	for _, name := range []string{"s-curve", "l-bend"} {
		t.Run(name, func(t *testing.T) {
			opts := DefaultMeshPipeOptions()
			opts.Preset = name
			opts.Smooth = true
			opts.StepsPerSegment = 10

			b, rep, err := BuildMeshPipe(opts)
			if err != nil {
				t.Fatalf("BuildMeshPipe(%s): %v", name, err)
			}
			m := b.Drawables[0].Parts[0].Mesh
			mpipAssertValidMesh(t, m)

			pts, _ := mpipPresetPoints(name)
			chord := mpipDist3(pts[0], pts[len(pts)-1])
			if rep.ArcLength <= chord {
				t.Errorf("ArcLength = %v, want > chord length %v", rep.ArcLength, chord)
			}
			if rep.PathSamples <= rep.ControlPoints {
				t.Errorf("expected smooth subdivision PathSamples (%d) > ControlPoints (%d)", rep.PathSamples, rep.ControlPoints)
			}
			if open := mpipCountBoundaryEdges(m); open != 0 {
				t.Errorf("expected 0 boundary edges on capped smooth %s, got %d", name, open)
			}
		})
	}
}

func TestMeshPipeClosedLoopWatertight(t *testing.T) {
	opts := DefaultMeshPipeOptions()
	opts.Points = [][3]float64{
		{1, 0, 0},
		{0, 0.5, 1},
		{-1, 0, 0},
		{0, -0.5, -1},
	}
	opts.Smooth = true
	opts.StepsPerSegment = 8
	opts.Closed = true
	opts.Radius = 0.12
	opts.Sides = 16

	b, rep, err := BuildMeshPipe(opts)
	if err != nil {
		t.Fatalf("BuildMeshPipe(closed): %v", err)
	}
	m := b.Drawables[0].Parts[0].Mesh
	mpipAssertValidMesh(t, m)

	if !rep.Closed {
		t.Errorf("expected Closed=true")
	}
	if open := mpipCountBoundaryEdges(m); open != 0 {
		t.Errorf("expected 0 boundary edges on closed loop, got %d", open)
	}
}

func TestMeshPipeTaperedEndRadius(t *testing.T) {
	opts := DefaultMeshPipeOptions()
	opts.Points = [][3]float64{{0, 0, 0}, {0, 3, 0}}
	opts.Smooth = false
	opts.Radius = 0.4
	opts.EndRadius = 0.05
	opts.Sides = 16
	opts.CapEnds = true

	b, rep, err := BuildMeshPipe(opts)
	if err != nil {
		t.Fatalf("BuildMeshPipe(taper): %v", err)
	}
	m := b.Drawables[0].Parts[0].Mesh
	mpipAssertValidMesh(t, m)

	if rep.Radius != 0.4 || rep.EndRadius != 0.05 {
		t.Errorf("Radius=%v EndRadius=%v, want 0.4, 0.05", rep.Radius, rep.EndRadius)
	}

	// Measure max radial extent at bottom (y~0) vs top (y~3).
	var maxBotR, maxTopR float64
	for _, p := range m.Positions {
		r := math.Hypot(float64(p.X), float64(p.Z))
		if p.Y < 0.01 && r > maxBotR {
			maxBotR = r
		}
		if p.Y > 2.99 && r > maxTopR {
			maxTopR = r
		}
	}
	if math.Abs(maxBotR-0.4) > 1e-4 {
		t.Errorf("bottom radius = %v, want 0.4", maxBotR)
	}
	if math.Abs(maxTopR-0.05) > 1e-4 {
		t.Errorf("top radius = %v, want 0.05", maxTopR)
	}
	if open := mpipCountBoundaryEdges(m); open != 0 {
		t.Errorf("expected watertight tapered pipe, got %d boundary edges", open)
	}
}

func TestMeshPipeAllPresets(t *testing.T) {
	presets := MeshPipePresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %v", presets)
	}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshPipeOptions()
			opts.Preset = preset
			b, rep, err := BuildMeshPipe(opts)
			if err != nil {
				t.Fatalf("BuildMeshPipe(%s): %v", preset, err)
			}
			m := b.Drawables[0].Parts[0].Mesh
			mpipAssertValidMesh(t, m)
			if rep.Preset != preset {
				t.Errorf("Preset = %q, want %q", rep.Preset, preset)
			}
			if rep.ArcLength <= 0 || rep.Vertices == 0 || rep.Triangles == 0 {
				t.Errorf("unexpected empty report: %+v", rep)
			}
			if open := mpipCountBoundaryEdges(m); open != 0 {
				t.Errorf("preset %s has %d open boundary edges, want 0", preset, open)
			}
		})
	}
}

func TestMeshPipeDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "pipe1.glb")
	out2 := filepath.Join(dir, "pipe2.glb")

	opts := DefaultMeshPipeOptions()
	opts.Preset = "coil"
	opts.Radius = 0.08
	opts.Sides = 12
	opts.MaterialName = "copper_pipe"
	opts.Color = "#b87333"

	rep1, err := WriteMeshPipeGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshPipeGLB(1): %v", err)
	}
	rep2, err := WriteMeshPipeGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshPipeGLB(2): %v", err)
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles || rep1.ArcLength != rep2.ArcLength {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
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

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), "pipe1.glb", scenecore2.ImportOptions{})
	if err != nil {
		t.Fatalf("LoadModelFS: %v", err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		t.Fatalf("loaded GLB has errors: %v", ds)
	}
	var loadedVerts, loadedTris int
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			loadedVerts += len(p.Mesh.Positions)
			loadedTris += len(p.Mesh.Indices) / 3
		}
	}
	if loadedVerts != rep1.Vertices || loadedTris != rep1.Triangles {
		t.Errorf("round-trip mismatch: loaded (%d verts, %d tris) != report (%d verts, %d tris)",
			loadedVerts, loadedTris, rep1.Vertices, rep1.Triangles)
	}
}

func TestMeshPipeInvalidOptions(t *testing.T) {
	base := DefaultMeshPipeOptions()

	cases := []struct {
		name   string
		mutate func(*MeshPipeOptions)
	}{
		{"single point", func(o *MeshPipeOptions) { o.Points = [][3]float64{{0, 0, 0}} }},
		{"duplicate points only", func(o *MeshPipeOptions) { o.Points = [][3]float64{{1, 2, 3}, {1, 2, 3}} }},
		{"closed with 2 points", func(o *MeshPipeOptions) { o.Points = [][3]float64{{0, 0, 0}, {1, 0, 0}}; o.Closed = true }},
		{"non-finite point", func(o *MeshPipeOptions) { o.Points = [][3]float64{{0, 0, 0}, {math.NaN(), 1, 0}} }},
		{"unknown preset", func(o *MeshPipeOptions) { o.Preset = "unknown" }},
		{"radius zero", func(o *MeshPipeOptions) { o.Radius = 0 }},
		{"radius negative", func(o *MeshPipeOptions) { o.Radius = -0.1 }},
		{"end-radius negative", func(o *MeshPipeOptions) { o.EndRadius = -0.05 }},
		{"sides < 3", func(o *MeshPipeOptions) { o.Sides = 2 }},
		{"sides > 64", func(o *MeshPipeOptions) { o.Sides = 65 }},
		{"steps > 64", func(o *MeshPipeOptions) { o.StepsPerSegment = 65 }},
		{"uv-tile-v negative", func(o *MeshPipeOptions) { o.UVTileV = -1 }},
		{"bad color", func(o *MeshPipeOptions) { o.Color = "not-a-color" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := base
			tc.mutate(&opts)
			if _, _, err := BuildMeshPipe(opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := ParseMeshPipePoints(""); err == nil {
		t.Errorf("expected error for empty points string")
	}
	if _, err := ParseMeshPipePoints("0,0;1,1,1"); err == nil {
		t.Errorf("expected error for malformed 2-coord point")
	}
	if _, err := WriteMeshPipeGLB("", base); err == nil {
		t.Errorf("expected error for empty output path")
	}
}
