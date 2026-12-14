package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

func makeCLISubdivFlatGrid(nx, nz int) render3d.Mesh {
	vx, vz := nx+1, nz+1
	pos := make([]math3d.Vec3, 0, vx*vz)
	nrm := make([]math3d.Vec3, 0, vx*vz)
	uv := make([]math3d.Vec2, 0, vx*vz)
	for iz := range vz {
		fz := float32(iz) / float32(nz)
		for ix := range vx {
			fx := float32(ix) / float32(nx)
			pos = append(pos, math3d.Vec3{X: fx, Y: 0, Z: fz})
			nrm = append(nrm, math3d.Vec3{Y: 1})
			uv = append(uv, math3d.Vec2{X: fx, Y: fz})
		}
	}
	idx := make([]uint32, 0, nx*nz*6)
	for iz := range nz {
		for ix := range nx {
			v00 := uint32(iz*vx + ix)
			v10 := v00 + 1
			v01 := uint32((iz+1)*vx + ix)
			v11 := v01 + 1
			idx = append(idx, v00, v01, v11, v00, v11, v10)
		}
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uv, Indices: idx}
}

func TestPlanarCLIGridJSONRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grid.glb")
	out1 := filepath.Join(dir, "grid-planar-1.glb")
	out2 := filepath.Join(dir, "grid-planar-2.glb")

	writeTransformedTestGLB(t, inPath, "grid", makeCLISubdivFlatGrid(4, 4), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := Run([]string{"planar", inPath, "-angle", "5.0", "-delimit-uv", "-recalc-normals", "-o", out1, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln planar exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc planarResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "planar" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.VerticesBefore != 25 || doc.VerticesAfter != 4 || doc.TrianglesBefore != 32 || doc.TrianglesAfter != 2 {
		t.Fatalf("unexpected planar report: %+v", doc.PlanarDecimateReport)
	}
	if doc.PlanarRegions != 1 || doc.RegionsSimplified != 1 || doc.RegionsSkipped != 0 || !doc.DelimitUV {
		t.Fatalf("unexpected region report: %+v", doc.PlanarDecimateReport)
	}

	reloaded, ds, err := loadMeshInput(out1)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload planar GLB failed: err=%v ds=%v", err, ds)
	}

	// Second run: text mode + byte-identical GLB determinism check.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"planar", inPath, "-angle", "5.0", "-delimit-uv", "-recalc-normals", "-o", out2}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("second run exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "tris 32->2") {
		t.Fatalf("unexpected text summary:\n%s", stdout.String())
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
		t.Fatalf("GLB output not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestPlanarCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grid.glb")
	writeTransformedTestGLB(t, inPath, "grid", makeCLISubdivFlatGrid(2, 2), math3d.TransformIdentity())

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{
			name:     "missing args",
			args:     []string{"planar"},
			wantCode: ExitUsage,
		},
		{
			name:     "negative angle",
			args:     []string{"planar", inPath, "-angle", "-1", "-o", filepath.Join(dir, "out.glb")},
			wantCode: ExitUsage,
		},
		{
			name:     "angle over 180",
			args:     []string{"planar", inPath, "-angle", "181", "-o", filepath.Join(dir, "out.glb")},
			wantCode: ExitUsage,
		},
		{
			name:     "invalid collinear angle",
			args:     []string{"planar", inPath, "-collinear-angle", "-5", "-o", filepath.Join(dir, "out.glb")},
			wantCode: ExitUsage,
		},
		{
			name:     "missing input file",
			args:     []string{"planar", filepath.Join(dir, "does-not-exist.glb"), "-o", filepath.Join(dir, "out.glb"), "-json"},
			wantCode: ExitFailed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("exit=%d, want %d (stderr=%s stdout=%s)", code, tc.wantCode, stderr.String(), stdout.String())
			}
		})
	}
}
