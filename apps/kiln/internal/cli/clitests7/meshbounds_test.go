package clitests7

import (
	"bytes"
	"encoding/json"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestMeshBoundsCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	clitest2.MbndWriteTestBoxGLB(t, inPath, math3d.Vec3{X: -1, Y: 0, Z: -1}, math3d.Vec3{X: 1, Y: 4, Z: 1})

	// 1. JSON output with -per-primitive and passing gates.
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{
		"meshbounds", inPath,
		"-per-primitive",
		"-max-extent", "5",
		"-max-radius", "3",
		"-require-grounded",
		"-json",
	}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("meshbounds json exit=%d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.MbndResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshbounds" || !doc.Pass || !doc.Grounded {
		t.Fatalf("unexpected doc status: %+v", doc)
	}
	if doc.VertexCount != 24 || doc.TriangleCount != 12 || doc.PrimitiveCount != 1 || len(doc.Primitives) != 1 {
		t.Fatalf("unexpected counts: verts=%d tris=%d prims=%d len(Primitives)=%d",
			doc.VertexCount, doc.TriangleCount, doc.PrimitiveCount, len(doc.Primitives))
	}
	if math.Abs(doc.SignedVolume-16) > 1e-4 || math.Abs(doc.SurfaceArea-40) > 1e-4 {
		t.Fatalf("unexpected mass props: vol=%v area=%v", doc.SignedVolume, doc.SurfaceArea)
	}

	// 2. Human-readable table output with -per-primitive.
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"meshbounds", "-per-primitive", inPath}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("meshbounds plain exit=%d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"PASS", "AABB min:", "Sphere:", "OBB:", "Nav/Capsule:", "Mass props:", "PRIM"} {
		if !strings.Contains(out, want) {
			t.Fatalf("plain output missing %q:\n%s", want, out)
		}
	}

	// 3. Budget gate failure returns ExitFailed and writes JSON error envelope when -json is set.
	floatingPath := filepath.Join(dir, "floating.glb")
	clitest2.MbndWriteTestBoxGLB(t, floatingPath, math3d.Vec3{X: 0, Y: 1, Z: 0}, math3d.Vec3{X: 2, Y: 5, Z: 2})
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{
		"meshbounds", floatingPath,
		"-max-extent", "3",
		"-max-radius", "1",
		"-require-grounded",
		"-json",
	}, nil, &stdout, &stderr); code != clicore.ExitFailed {
		t.Fatalf("meshbounds gate fail exit=%d, want %d; stdout=%s stderr=%s", code, clicore.ExitFailed, stdout.String(), stderr.String())
	}
	var failDoc clipose.MbndResult
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal fail json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Pass || len(failDoc.Violations) != 3 || failDoc.Error == "" {
		t.Fatalf("unexpected fail doc: %+v", failDoc)
	}
}

func TestMeshBoundsCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	clitest2.MbndWriteTestBoxGLB(t, inPath, math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 1, Y: 1, Z: 1})

	cases := [][]string{
		{"meshbounds"},
		{"meshbounds", inPath, inPath},
		{"meshbounds", inPath, "-ground-tol", "-0.1"},
		{"meshbounds", inPath, "-ground-tol", "NaN"},
		{"meshbounds", inPath, "-max-extent", "-1"},
		{"meshbounds", inPath, "-max-radius", "Inf"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
