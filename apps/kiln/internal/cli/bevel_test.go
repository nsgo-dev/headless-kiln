package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

func makeCLISharpCube(size float32) render3d.Mesh {
	h := size * 0.5
	corners := []math3d.Vec3{
		{X: -h, Y: -h, Z: -h},
		{X: h, Y: -h, Z: -h},
		{X: h, Y: h, Z: -h},
		{X: -h, Y: h, Z: -h},
		{X: -h, Y: -h, Z: h},
		{X: h, Y: -h, Z: h},
		{X: h, Y: h, Z: h},
		{X: -h, Y: h, Z: h},
	}
	faces := []struct {
		v [4]int
		n math3d.Vec3
	}{
		{[4]int{0, 3, 2, 1}, math3d.Vec3{Z: -1}},
		{[4]int{4, 5, 6, 7}, math3d.Vec3{Z: 1}},
		{[4]int{0, 1, 5, 4}, math3d.Vec3{Y: -1}},
		{[4]int{3, 7, 6, 2}, math3d.Vec3{Y: 1}},
		{[4]int{0, 4, 7, 3}, math3d.Vec3{X: -1}},
		{[4]int{1, 2, 6, 5}, math3d.Vec3{X: 1}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	var pos, nrm []math3d.Vec3
	var uv []math3d.Vec2
	var idx []uint32
	for _, f := range faces {
		off := uint32(len(pos))
		for k, ci := range f.v {
			pos = append(pos, corners[ci])
			nrm = append(nrm, f.n)
			uv = append(uv, uvs[k])
		}
		idx = append(idx, off+0, off+1, off+2, off+0, off+2, off+3)
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uv, Indices: idx}
}

func makeCLIFlatQuad() render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -0.5, Y: 0, Z: -0.5},
			{X: -0.5, Y: 0, Z: 0.5},
			{X: 0.5, Y: 0, Z: 0.5},
			{X: 0.5, Y: 0, Z: -0.5},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
}

func TestBevelCLICubeJSONAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-bevel.glb")
	outPath2 := filepath.Join(dir, "cube-bevel-2.glb")

	writeTransformedTestGLB(t, inPath, "cube", makeCLISharpCube(1.0), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := Run([]string{"bevel", inPath, "-width", "0.05", "-segments", "2", "-angle", "30", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln bevel exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc bevelResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "bevel" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.Parts != 1 || doc.BeveledEdges != 12 || doc.BeveledCorners != 8 {
		t.Fatalf("unexpected bevel counts: %+v", doc.BevelReport)
	}
	if doc.After.Triangles != 92 {
		t.Fatalf("After.Triangles = %d, want 92", doc.After.Triangles)
	}
	for axis := range 3 {
		if math.Abs(doc.After.BoundsMin[axis]-(-0.5)) > 1e-4 || math.Abs(doc.After.BoundsMax[axis]-0.5) > 1e-4 {
			t.Fatalf("axis %d bounds = [%v, %v], want [-0.5, 0.5]", axis, doc.After.BoundsMin[axis], doc.After.BoundsMax[axis])
		}
	}

	// Reload output GLB to verify round-trip fidelity.
	reloaded, ds, err := loadMeshInput(outPath)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload beveled GLB failed: err=%v ds=%v", err, ds)
	}

	// Determinism: second run writes byte-identical GLB.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"bevel", inPath, "-width", "0.05", "-segments", "2", "-angle", "30", "-o", outPath2}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("second run exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "beveled-edges 12") {
		t.Fatalf("expected text summary with beveled-edges 12, got:\n%s", stdout.String())
	}
	b1, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestBevelCLISolidifyQuad(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "quad.glb")
	outPath := filepath.Join(dir, "plate.glb")

	writeTransformedTestGLB(t, inPath, "quad", makeCLIFlatQuad(), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := Run([]string{"bevel", inPath, "-solidify", "0.1", "-width", "0", "-offset", "-1", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln bevel -solidify exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc bevelResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.RimQuads != 4 || doc.After.Triangles != 12 {
		t.Fatalf("unexpected solidify report: %+v", doc.BevelReport)
	}
	reloaded, ds, err := loadMeshInput(outPath)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload solidified GLB failed: err=%v ds=%v", err, ds)
	}
}

func TestBevelCLIUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"no args", []string{"bevel"}},
		{"negative width", []string{"bevel", "a.glb", "-width", "-0.01"}},
		{"segments too low", []string{"bevel", "a.glb", "-segments", "0"}},
		{"segments too high", []string{"bevel", "a.glb", "-segments", "5"}},
		{"angle out of range", []string{"bevel", "a.glb", "-angle", "200"}},
		{"negative solidify", []string{"bevel", "a.glb", "-solidify", "-0.1"}},
		{"offset out of range", []string{"bevel", "a.glb", "-solidify", "0.1", "-offset", "2"}},
		{"no active operation", []string{"bevel", "a.glb", "-width", "0", "-solidify", "0", "-weighted-normals=false"}},
		{"bad output ext", []string{"bevel", "a.glb", "-o", "out.png"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("args=%v: exit=%d, want %d (stderr=%s)", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
