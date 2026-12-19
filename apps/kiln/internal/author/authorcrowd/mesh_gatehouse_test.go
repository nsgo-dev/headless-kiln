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

func mgthAssertValidBuilt(t *testing.T, built *scenemodel.Built, rep MeshGatehouseReport) {
	t.Helper()
	if len(built.Drawables) != 1 {
		t.Fatalf("drawables = %d, want 1", len(built.Drawables))
	}
	parts := built.Drawables[0].Parts
	if len(parts) != 3 {
		t.Fatalf("parts = %d, want 3 (wall, gate, trim)", len(parts))
	}
	if rep.Materials != 3 {
		t.Fatalf("report.Materials = %d, want 3", rep.Materials)
	}
	if math.Abs(rep.MinY) > 1e-4 {
		t.Fatalf("style %s not grounded at Y=0: MinY = %v", rep.Style, rep.MinY)
	}
	if rep.MaxY < rep.Height {
		t.Fatalf("style %s MaxY = %v, want >= Height (%v)", rep.Style, rep.MaxY, rep.Height)
	}

	wantMats := []string{"gatehouse_wall", "gatehouse_gate", "gatehouse_trim"}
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
			if !mgthIsFinite(float64(p.X)) || !mgthIsFinite(float64(p.Y)) || !mgthIsFinite(float64(p.Z)) {
				t.Fatalf("part %q vertex %d non-finite position: %+v", part.Material.Name, i, p)
			}
			if p.Y < -1e-4 {
				t.Fatalf("part %q vertex %d below ground: Y=%v", part.Material.Name, i, p.Y)
			}
			n := m.Normals[i]
			if !mgthIsFinite(float64(n.X)) || !mgthIsFinite(float64(n.Y)) || !mgthIsFinite(float64(n.Z)) {
				t.Fatalf("part %q vertex %d non-finite normal: %+v", part.Material.Name, i, n)
			}
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-3 {
				t.Fatalf("part %q vertex %d normal length = %v, want 1.0", part.Material.Name, i, nLen)
			}
			uv := m.UVs[i]
			if !mgthIsFinite(float64(uv.X)) || !mgthIsFinite(float64(uv.Y)) {
				t.Fatalf("part %q vertex %d non-finite UV: %+v", part.Material.Name, i, uv)
			}
		}

		// Verify outward CCW winding matches vertex normals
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

func TestMeshGatehouseAllStyles(t *testing.T) {
	styles := []MeshGatehouseStyle{
		MeshGatehouseCastle,
		MeshGatehouseDrawbridge,
		MeshGatehousePalisade,
		MeshGatehouseEastern,
		MeshGatehouseSciFi,
	}

	dir := t.TempDir()
	for _, st := range styles {
		t.Run(string(st), func(t *testing.T) {
			opts := DefaultMeshGatehouseOptions()
			opts.Style = st

			built, rep, err := BuildMeshGatehouse(opts)
			if err != nil {
				t.Fatalf("BuildMeshGatehouse(%s): %v", st, err)
			}
			if rep.Style != string(st) {
				t.Fatalf("rep.Style = %q, want %q", rep.Style, st)
			}
			mgthAssertValidBuilt(t, built, rep)

			outPath := filepath.Join(dir, string(st)+".glb")
			wRep, err := WriteMeshGatehouseGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshGatehouseGLB(%s): %v", st, err)
			}
			if wRep.Output != outPath {
				t.Fatalf("Output = %q, want %q", wRep.Output, outPath)
			}
			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("ReadFile: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", st, err)
			}
			if len(parsed.Materials) != 3 {
				t.Fatalf("gltf.Load(%s) materials = %d, want 3", st, len(parsed.Materials))
			}
		})
	}
}

func TestMeshGatehouseOpenFactor(t *testing.T) {
	styles := []MeshGatehouseStyle{
		MeshGatehouseCastle,
		MeshGatehouseDrawbridge,
		MeshGatehousePalisade,
		MeshGatehouseEastern,
		MeshGatehouseSciFi,
	}

	for _, st := range styles {
		t.Run(string(st), func(t *testing.T) {
			optsClosed := DefaultMeshGatehouseOptions()
			optsClosed.Style = st
			optsClosed.Open = 0.0
			builtClosed, repClosed, err := BuildMeshGatehouse(optsClosed)
			if err != nil {
				t.Fatalf("BuildMeshGatehouse closed: %v", err)
			}
			mgthAssertValidBuilt(t, builtClosed, repClosed)

			optsOpen := optsClosed
			optsOpen.Open = 1.0
			builtOpen, repOpen, err := BuildMeshGatehouse(optsOpen)
			if err != nil {
				t.Fatalf("BuildMeshGatehouse open: %v", err)
			}
			mgthAssertValidBuilt(t, builtOpen, repOpen)

			// Wall geometry stays identical, gate geometry moves significantly.
			wallClosed := builtClosed.Drawables[0].Parts[0].Mesh.Positions
			wallOpen := builtOpen.Drawables[0].Parts[0].Mesh.Positions
			if len(wallClosed) != len(wallOpen) {
				t.Fatalf("wall vertex count changed with open: %d vs %d", len(wallClosed), len(wallOpen))
			}

			gateClosed := builtClosed.Drawables[0].Parts[1].Mesh.Positions
			gateOpen := builtOpen.Drawables[0].Parts[1].Mesh.Positions
			if len(gateClosed) != len(gateOpen) {
				t.Fatalf("gate vertex count changed with open: %d vs %d", len(gateClosed), len(gateOpen))
			}
			maxDelta := 0.0
			for i := range gateClosed {
				dx := float64(gateOpen[i].X - gateClosed[i].X)
				dy := float64(gateOpen[i].Y - gateClosed[i].Y)
				dz := float64(gateOpen[i].Z - gateClosed[i].Z)
				d := math.Sqrt(dx*dx + dy*dy + dz*dz)
				if d > maxDelta {
					maxDelta = d
				}
			}
			if maxDelta < 0.5 {
				t.Fatalf("style %s gate barely moved between open=0 and open=1 (maxDelta=%v)", st, maxDelta)
			}
		})
	}
}

func TestMeshGatehouseDeterminismAndSeed(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshGatehouseOptions()
	opts.Style = MeshGatehouseCastle
	opts.Seed = 42
	opts.WallColor = "#88847C"
	opts.GateColor = "#222428"
	opts.TrimColor = "#555048"

	out1 := filepath.Join(dir, "run1.glb")
	out2 := filepath.Join(dir, "run2.glb")
	if _, err := WriteMeshGatehouseGLB(out1, opts); err != nil {
		t.Fatalf("run1: %v", err)
	}
	if _, err := WriteMeshGatehouseGLB(out2, opts); err != nil {
		t.Fatalf("run2: %v", err)
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output not deterministic for identical seed")
	}

	optsDiff := opts
	optsDiff.Seed = 99
	out3 := filepath.Join(dir, "run3.glb")
	if _, err := WriteMeshGatehouseGLB(out3, optsDiff); err != nil {
		t.Fatalf("run3: %v", err)
	}
	b3, err := os.ReadFile(out3)
	if err != nil {
		t.Fatalf("read3: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}
}

func TestMeshGatehouseValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshGatehouseOptions)
	}{
		{"bad_style", func(o *MeshGatehouseOptions) { o.Style = "spacecastle" }},
		{"zero_width", func(o *MeshGatehouseOptions) { o.Width = 0 }},
		{"neg_width", func(o *MeshGatehouseOptions) { o.Width = -4 }},
		{"nan_width", func(o *MeshGatehouseOptions) { o.Width = math.NaN() }},
		{"zero_height", func(o *MeshGatehouseOptions) { o.Height = 0 }},
		{"inf_height", func(o *MeshGatehouseOptions) { o.Height = math.Inf(1) }},
		{"open_negative", func(o *MeshGatehouseOptions) { o.Open = -0.1 }},
		{"open_above_one", func(o *MeshGatehouseOptions) { o.Open = 1.1 }},
		{"open_nan", func(o *MeshGatehouseOptions) { o.Open = math.NaN() }},
		{"bad_wall_color", func(o *MeshGatehouseOptions) { o.WallColor = "#12345" }},
		{"bad_gate_color", func(o *MeshGatehouseOptions) { o.GateColor = "ZZZZZZ" }},
		{"bad_trim_color", func(o *MeshGatehouseOptions) { o.TrimColor = "red" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshGatehouseOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshGatehouse(opts); err == nil {
				t.Fatalf("expected validation error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshGatehouseGLB("   ", DefaultMeshGatehouseOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
