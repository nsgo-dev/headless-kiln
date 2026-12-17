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

func makeCLIHalfBoxMesh() render3d.Mesh {
	pos := []math3d.Vec3{
		{X: 0, Y: -0.5, Z: -0.5},
		{X: 1, Y: -0.5, Z: -0.5},
		{X: 1, Y: 0.5, Z: -0.5},
		{X: 0, Y: 0.5, Z: -0.5},
		{X: 0, Y: -0.5, Z: 0.5},
		{X: 1, Y: -0.5, Z: 0.5},
		{X: 1, Y: 0.5, Z: 0.5},
		{X: 0, Y: 0.5, Z: 0.5},
	}
	nrm := make([]math3d.Vec3, len(pos))
	uvs := make([]math3d.Vec2, len(pos))
	for i, p := range pos {
		l := float32(math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z)))
		nrm[i] = math3d.Vec3{X: p.X / l, Y: p.Y / l, Z: p.Z / l}
		uvs[i] = math3d.Vec2{X: 0.5 * p.X, Y: p.Y + 0.5}
	}
	idx := []uint32{
		1, 2, 6, 1, 6, 5,
		0, 3, 2, 0, 2, 1,
		4, 5, 6, 4, 6, 7,
		0, 1, 5, 0, 5, 4,
		3, 7, 6, 3, 6, 2,
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func makeCLIAsymmetricBoxMesh() render3d.Mesh {
	pos := []math3d.Vec3{
		{X: -0.25, Y: -0.5, Z: -0.5},
		{X: 1.0, Y: -0.5, Z: -0.5},
		{X: 1.0, Y: 0.5, Z: -0.5},
		{X: -0.25, Y: 0.5, Z: -0.5},
		{X: -0.25, Y: -0.5, Z: 0.5},
		{X: 1.0, Y: -0.5, Z: 0.5},
		{X: 1.0, Y: 0.5, Z: 0.5},
		{X: -0.25, Y: 0.5, Z: 0.5},
	}
	nrm := make([]math3d.Vec3, len(pos))
	uvs := make([]math3d.Vec2, len(pos))
	for i, p := range pos {
		l := float32(math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z)))
		nrm[i] = math3d.Vec3{X: p.X / l, Y: p.Y / l, Z: p.Z / l}
		uvs[i] = math3d.Vec2{X: (p.X + 0.25) / 1.25, Y: p.Y + 0.5}
	}
	idx := []uint32{
		0, 4, 7, 0, 7, 3,
		1, 2, 6, 1, 6, 5,
		0, 3, 2, 0, 2, 1,
		4, 5, 6, 4, 6, 7,
		0, 1, 5, 0, 5, 4,
		3, 7, 6, 3, 6, 2,
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestMirrorCLIHalfMeshRoundTripAndAuditPass(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "half-box.glb")
	outPath1 := filepath.Join(dir, "full-box-1.glb")
	outPath2 := filepath.Join(dir, "full-box-2.glb")

	writeTransformedTestGLB(t, inPath, "half", makeCLIHalfBoxMesh(), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := Run([]string{"mirror", inPath, "-o", outPath1, "-axis", "x", "-side", "+", "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln mirror exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mirrorOpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "mirror" || doc.Mode != "mirror" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.After.BoundaryEdges != 0 || doc.After.NonManifoldEdges != 0 {
		t.Fatalf("expected watertight mirrored GLB, got %+v", doc.After)
	}
	if doc.WeldedVertices != 4 || doc.MirroredTriangles != 10 {
		t.Fatalf("unexpected mirror report: %+v", doc.MirrorReport)
	}

	// Verify deterministic GLB output.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"mirror", inPath, "-o", outPath2, "-axis", "x", "-side", "+"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln mirror text run exit=%d stderr=%s", code, stderr.String())
	}
	b1, err := os.ReadFile(outPath1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected byte-identical deterministic GLB output")
	}

	// Audit the mirrored GLB: must pass with 100% symmetry.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"mirror", outPath1, "-audit", "-axis", "x", "-tol", "0.0005", "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln mirror -audit exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var auditDoc mirrorAuditResult
	if err := json.Unmarshal(stdout.Bytes(), &auditDoc); err != nil {
		t.Fatalf("unmarshal audit json: %v\n%s", err, stdout.String())
	}
	if !auditDoc.OK || !auditDoc.Passed || auditDoc.SymmetricVertexPercent != 100 || auditDoc.UnmatchedVertices != 0 {
		t.Fatalf("expected 100%% passing symmetry audit, got %+v", auditDoc)
	}
}

func TestMirrorCLIBisectAndAuditFailThenPass(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "asym.glb")
	outPath := filepath.Join(dir, "sym.glb")

	writeTransformedTestGLB(t, inPath, "asym", makeCLIAsymmetricBoxMesh(), math3d.TransformIdentity())

	// Audit asymmetric mesh: must exit 1 and emit JSON with passed=false.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"mirror", inPath, "-audit", "-axis", "x", "-tol", "0.001", "-json"}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("expected ExitFailed (%d) on asymmetric audit, got %d (stdout=%s stderr=%s)", ExitFailed, code, stdout.String(), stderr.String())
	}
	var failDoc mirrorAuditResult
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failed audit json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Passed || failDoc.UnmatchedVertices == 0 || failDoc.MaxAsymmetry < 0.5 {
		t.Fatalf("expected failed symmetry audit metrics, got %+v", failDoc)
	}

	// Bisect + mirror with -flip-u and -uv-offset-u.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"mirror", inPath, "-bisect", "-flip-u", "-uv-offset-u", "1.0", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln mirror -bisect exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var opDoc mirrorOpResult
	if err := json.Unmarshal(stdout.Bytes(), &opDoc); err != nil {
		t.Fatalf("unmarshal bisect json: %v\n%s", err, stdout.String())
	}
	if !opDoc.OK || opDoc.ClippedTriangles == 0 || opDoc.DiscardedTriangles == 0 {
		t.Fatalf("expected bisect clipping metrics, got %+v", opDoc)
	}

	// Audit the bisected+mirrored mesh in text mode: must PASS.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"mirror", outPath, "-audit", "-axis", "x", "-tol", "0.001"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("expected ExitOK after bisect+mirror, got %d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "[PASS]") || !strings.Contains(stdout.String(), "100.00%") {
		t.Fatalf("unexpected audit text output: %s", stdout.String())
	}
}

func TestMirrorCLIUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"no args", []string{"mirror"}},
		{"bad axis", []string{"mirror", "foo.glb", "-axis", "w"}},
		{"bad side", []string{"mirror", "foo.glb", "-side", "left"}},
		{"negative tol", []string{"mirror", "foo.glb", "-audit", "-tol", "-0.1"}},
		{"audit with -o", []string{"mirror", "foo.glb", "-audit", "-o", "out.glb"}},
		{"audit with -snap", []string{"mirror", "foo.glb", "-audit", "-snap"}},
		{"audit with -mirror-groups", []string{"mirror", "foo.glb", "-audit", "-mirror-groups"}},
		{"snap with -bisect", []string{"mirror", "foo.glb", "-snap", "-bisect"}},
		{"snap with -mirror-groups", []string{"mirror", "foo.glb", "-snap", "-mirror-groups"}},
		{"snap with -flip-u", []string{"mirror", "foo.glb", "-snap", "-flip-u"}},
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
