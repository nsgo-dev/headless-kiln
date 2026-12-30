package clitests9

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestRemeshCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-remeshed.glb")
	clitest2.WriteRemeshTestGLB(t, inPath, true)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"remesh", inPath,
		"-o", outPath,
		"-resolution", "24",
		"-sharp",
		"-smooth", "1",
		"-target-tris", "300",
		"-project-details",
		"-unwrap-uv",
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln remesh exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var res clitintmask.RemeshResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("decode json: %v\nraw: %s", err, stdout.String())
	}
	if !res.OK || res.Command != "remesh" {
		t.Fatalf("unexpected envelope: %+v", res.JSONResult)
	}
	if res.File != outPath || res.Format != "glb" || res.Bytes <= 0 {
		t.Fatalf("unexpected output metadata: file=%q format=%q bytes=%d", res.File, res.Format, res.Bytes)
	}
	if res.BeforeTriangles != 12 || res.BeforeVertices != 8 {
		t.Errorf("unexpected before counts: verts=%d tris=%d", res.BeforeVertices, res.BeforeTriangles)
	}
	if !res.Watertight {
		t.Errorf("expected watertight output, got boundary=%d nonManifold=%d", res.BoundaryEdges, res.NonManifoldEdges)
	}
	if res.VoxelSize <= 0 {
		t.Errorf("expected positive voxelSize, got %v", res.VoxelSize)
	}
	if res.FeatureVertices == 0 {
		t.Errorf("expected sharp feature vertices > 0")
	}
	if res.UVCharts <= 0 {
		t.Errorf("expected UVCharts > 0")
	}
	if len(res.ProjectedAttrs) != 2 {
		t.Errorf("expected 2 projected attrs (normals, colors), got %v", res.ProjectedAttrs)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output file missing: %v", err)
	}

	// Verify the written GLB reloads cleanly.
	reloaded, ds, err := climesh.LoadMeshInput(outPath)
	if err != nil || reloaded == nil || len(reloaded.Built.Drawables) == 0 {
		t.Fatalf("reload output glb failed: err=%v diags=%v", err, ds)
	}
}

func TestRemeshCLIVoxelSizeAndOBJ(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube.obj")
	clitest2.WriteRemeshTestGLB(t, inPath, false)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"remesh", inPath,
		"-o", outPath,
		"-voxel-size", "0.08",
		"-smooth", "0",
		"-quads",
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln remesh obj exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var res clitintmask.RemeshResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if !res.OK || res.Format != "obj" || !res.Watertight {
		t.Fatalf("unexpected obj remesh result: %+v", res)
	}
	if res.VoxelSize != 0.08 {
		t.Errorf("voxels of %v, want the 0.08 asked for", res.VoxelSize)
	}
	obj, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("output obj missing: %v", err)
	}
	faces := 0
	for line := range strings.Lines(string(obj)) {
		if fields := strings.Fields(line); len(fields) > 0 && fields[0] == "f" {
			faces++
			if len(fields) != 5 {
				t.Fatalf("a face of %d corners among quads: %s", len(fields)-1, line)
			}
		}
	}
	if faces != res.Quads || 2*faces != res.Triangles {
		t.Errorf("%d faces written, %d quads and %d triangles reported", faces, res.Quads, res.Triangles)
	}
}

func TestRemeshCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	clitest2.WriteRemeshTestGLB(t, inPath, false)

	cases := []struct {
		name string
		args []string
	}{
		{"no args", []string{"remesh"}},
		{"too many args", []string{"remesh", inPath, inPath}},
		{"both res and voxel-size", []string{"remesh", inPath, "-resolution", "32", "-voxel-size", "0.05"}},
		{"bad resolution", []string{"remesh", inPath, "-resolution", "4"}},
		{"negative voxel-size", []string{"remesh", inPath, "-voxel-size", "-0.1"}},
		{"negative smooth", []string{"remesh", inPath, "-smooth", "-1"}},
		{"negative target-tris", []string{"remesh", inPath, "-target-tris", "-10"}},
		{"bad output ext", []string{"remesh", inPath, "-o", filepath.Join(dir, "out.txt")}},
		{"bad mode", []string{"remesh", inPath, "-mode", "quad"}},
		{"isotropic flag in voxel mode", []string{"remesh", inPath, "-target-edge", "0.1"}},
		{"voxel flag in isotropic mode", []string{"remesh", inPath, "-mode", "isotropic", "-resolution", "32"}},
		{"negative target-edge", []string{"remesh", inPath, "-mode", "isotropic", "-target-edge", "-0.5"}},
		{"no iterations", []string{"remesh", inPath, "-mode", "isotropic", "-iterations", "0"}},
		{"too many iterations", []string{"remesh", inPath, "-mode", "isotropic", "-iterations", "13"}},
		{"relax too strong", []string{"remesh", inPath, "-mode", "isotropic", "-relax", "0.9"}},
		{"triangle cap too low", []string{"remesh", inPath, "-mode", "isotropic", "-max-tris", "50"}},
		{"octree flag in voxel mode", []string{"remesh", inPath, "-octree-depth", "5"}},
		{"voxel flag in octree mode", []string{"remesh", inPath, "-mode", "sharp", "-smooth", "1"}},
		{"isotropic flag in octree mode", []string{"remesh", inPath, "-mode", "blocks", "-relax", "0.2"}},
		{"octree depth too low", []string{"remesh", inPath, "-mode", "smooth", "-octree-depth", "0"}},
		{"octree scale too high", []string{"remesh", inPath, "-mode", "smooth", "-octree-scale", "1"}},
		{"quads in a GLB", []string{"remesh", inPath, "-quads"}},
		{"quads of a decimated surface", []string{"remesh", inPath, "-quads", "-target-tris", "100", "-o", filepath.Join(dir, "out.obj")}},
		{"remove-disconnected above 1", []string{"remesh", inPath, "-mode", "sharp", "-remove-disconnected", "1.5"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Errorf("args %v: got exit %d, want %d (stderr=%s)", tc.args, code, clicore.ExitUsage, stderr.String())
			}
		})
	}
}

// TestRemeshCLIIsotropicKeepsOpenBorders evens out the edges of an open 2 m square made of two triangles: the result has more, shorter edges on the same surface, and its open border stays where it was.
func TestRemeshCLIIsotropicKeepsOpenBorders(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "quad.glb")
	quad := render3d.Mesh{
		Positions: []math3d.Vec3{{X: -1, Z: -1}, {X: 1, Z: -1}, {X: 1, Z: 1}, {X: -1, Z: 1}},
		Normals:   []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		Indices:   []uint32{0, 2, 1, 0, 3, 2},
	}
	clitest2.WriteTransformedTestGLB(t, inPath, "quad", quad, math3d.TransformIdentity())
	outPath := filepath.Join(dir, "quad-isotropic.glb")

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"remesh", inPath, "-mode", "isotropic", "-target-edge", "0.35", "-iterations", "3", "-relax", "0.25", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln remesh -mode isotropic exited %d: %s", code, stderr.String())
	}
	var res clitintmask.RemeshResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	iso := res.Isotropic
	if iso == nil || iso.EdgesSplit == 0 || iso.TargetEdge != 0.35 || iso.Iterations != 3 || !iso.PreserveBorders {
		t.Fatalf("isotropic report %+v", iso)
	}
	if res.BeforeTriangles != 2 || res.Triangles <= res.BeforeTriangles || iso.MaxEdgeAfter >= 1 {
		t.Fatalf("triangles %d -> %d, longest edge %g: the square was not refined", res.BeforeTriangles, res.Triangles, iso.MaxEdgeAfter)
	}
	if res.Watertight || res.BoundaryEdges == 0 {
		t.Fatalf("watertight=%v with %d boundary edges, want the square's open border kept", res.Watertight, res.BoundaryEdges)
	}
	if res.Bounds.Min[0] != -1 || res.Bounds.Max[0] != 1 || res.Bounds.Min[2] != -1 || res.Bounds.Max[2] != 1 {
		t.Fatalf("bounds %v..%v, want the input's [-1, 1] square", res.Bounds.Min, res.Bounds.Max)
	}
	if res.Resolution != 0 || res.VoxelSize != 0 {
		t.Fatalf("isotropic run reports a voxel grid: resolution %d, voxel %g", res.Resolution, res.VoxelSize)
	}

	stdout.Reset()
	if code := cliassetgraph.Run([]string{"remesh", inPath, "-mode", "isotropic", "-o", filepath.Join(dir, "auto.glb")}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln remesh -mode isotropic with the automatic edge length exited %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "target edge") {
		t.Fatalf("text output %q does not report the target edge", stdout.String())
	}
}

// remeshTestBoxes is a mesh of axis-aligned boxes, each from lo to hi, wound outwards.
func remeshTestBoxes(boxes ...[2]math3d.Vec3) render3d.Mesh {
	var m render3d.Mesh
	quads := [6][4]uint32{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}}
	for _, b := range boxes {
		n := uint32(len(m.Positions))
		for i := range 8 {
			p := b[0]
			if i&4 != 0 {
				p.X = b[1].X
			}
			if i&2 != 0 {
				p.Y = b[1].Y
			}
			if i&1 != 0 {
				p.Z = b[1].Z
			}
			m.Positions = append(m.Positions, p)
		}
		for _, q := range quads {
			m.Indices = append(m.Indices, n+q[0], n+q[1], n+q[2], n+q[0], n+q[2], n+q[3])
		}
	}
	return m
}

// TestRemeshCLIOctreeMatchesBlender remeshes an off-centre box of unequal sides, and it beside a small box, in each octree mode and checks the counts and bounds against Blender 5.2's Remesh modifier on the same boxes in its axes, Z up, observed through bpy (--background --factory-startup).
func TestRemeshCLIOctreeMatchesBlender(t *testing.T) {
	dir := t.TempDir()
	big := [2]math3d.Vec3{{X: -0.7, Y: -0.3, Z: 0.2}, {X: 1.3, Y: 0.7, Z: 0.8}}
	small := [2]math3d.Vec3{{X: 2, Y: 0, Z: 0}, {X: 2.3, Y: 0.3, Z: 0.3}}
	one, two := filepath.Join(dir, "box.glb"), filepath.Join(dir, "boxes.glb")
	clitest2.WriteTransformedTestGLB(t, one, "box", remeshTestBoxes(big), math3d.TransformIdentity())
	clitest2.WriteTransformedTestGLB(t, two, "boxes", remeshTestBoxes(big, small), math3d.TransformIdentity())

	// Blender's bounds turned into kiln's axes: kiln's Y is Blender's Z and kiln's Z Blender's -Y.
	cases := []struct {
		name   string
		args   []string
		verts  int
		quads  int
		lo, hi [3]float64
	}{
		{"blocks", []string{one, "-mode", "blocks", "-octree-depth", "3"}, 104, 102, [3]float64{-0.672222, -0.216667, 0.083333}, [3]float64{1.272222, 0.616667, 0.916667}},
		{"smooth", []string{one, "-mode", "smooth"}, 432, 430, [3]float64{-0.7, -0.3, 0.2}, [3]float64{1.3, 0.7, 0.8}},
		{"sharp", []string{one, "-mode", "sharp", "-octree-scale", "0.6"}, 176, 174, [3]float64{-0.7, -0.3, 0.2}, [3]float64{1.3, 0.7, 0.8}},
		{"pieces", []string{two, "-mode", "sharp"}, 174, 170, [3]float64{-0.7, -0.3, 0}, [3]float64{2.3, 0.7, 0.8}},
		{"largest", []string{two, "-mode", "sharp", "-remove-disconnected", "1"}, 162, 160, [3]float64{-0.7, -0.3, 0.2}, [3]float64{1.3, 0.7, 0.8}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"remesh"}, tc.args...)
			args = append(args, "-o", filepath.Join(dir, tc.name+".glb"), "-json")
			var stdout, stderr bytes.Buffer
			if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
				t.Fatalf("kiln %v exited %d: %s", args, code, stderr.String())
			}
			var res clitintmask.RemeshResult
			if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
				t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
			}
			if res.Mode != tc.args[2] || res.OctreeDepth == 0 || res.OctreeScale == 0 {
				t.Errorf("mode %q, octree depth %d and scale %g, want mode %q", res.Mode, res.OctreeDepth, res.OctreeScale, tc.args[2])
			}
			if res.Vertices != tc.verts || res.Triangles != 2*tc.quads {
				t.Errorf("%d vertices and %d triangles, want Blender's %d vertices and %d quads", res.Vertices, res.Triangles, tc.verts, tc.quads)
			}
			if !res.Watertight {
				t.Errorf("not watertight: %d boundary and %d non-manifold edges", res.BoundaryEdges, res.NonManifoldEdges)
			}
			for a := range 3 {
				if math.Abs(res.Bounds.Min[a]-tc.lo[a]) > 1e-4 || math.Abs(res.Bounds.Max[a]-tc.hi[a]) > 1e-4 {
					t.Errorf("bounds %v..%v, want Blender's %v..%v", res.Bounds.Min, res.Bounds.Max, tc.lo, tc.hi)
					break
				}
			}
		})
	}
}
