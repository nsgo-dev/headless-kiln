package clitests11

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestUnsubdivCLIGridJSONRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grid.glb")
	out1 := filepath.Join(dir, "grid-unsubdiv-1.glb")
	out2 := filepath.Join(dir, "grid-unsubdiv-2.glb")

	clitest2.WriteTransformedTestGLB(t, inPath, "grid", clitest2.MakeCLISubdivFlatGrid(4, 4), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"unsubdiv", inPath, "-o", out1, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln unsubdiv exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clirestored.UnsubdivResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "unsubdiv" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.VerticesBefore != 25 || doc.VerticesAfter != 9 || doc.FacesBefore != 16 || doc.FacesAfter != 4 || doc.TrianglesAfter != 8 || doc.IterationsApplied != 1 {
		t.Fatalf("unexpected unsubdiv report: %+v", doc.UnsubdivReport)
	}

	reloaded, ds, err := climesh.LoadMeshInput(out1)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload unsubdiv GLB failed: err=%v ds=%v", err, ds)
	}

	// A second level from the written file reaches a single quad; text mode reports it.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"unsubdiv", out1, "-o", filepath.Join(dir, "grid-1x1.glb")}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("second level exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "faces 4->1, tris 8->2") {
		t.Fatalf("unexpected text summary:\n%s", stdout.String())
	}

	stdout.Reset()
	code = cliassetgraph.Run([]string{"unsubdiv", inPath, "-o", out2, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("repeat run exit=%d stderr=%s", code, stderr.String())
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestUnsubdivCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grid.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "grid", clitest2.MakeCLISubdivFlatGrid(2, 2), math3d.TransformIdentity())
	out := filepath.Join(dir, "out.glb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing args", []string{"unsubdiv"}, clicore.ExitUsage},
		{"two inputs", []string{"unsubdiv", inPath, inPath}, clicore.ExitUsage},
		{"zero iterations", []string{"unsubdiv", inPath, "-iterations", "0", "-o", out}, clicore.ExitUsage},
		{"too many iterations", []string{"unsubdiv", inPath, "-iterations", "11", "-o", out}, clicore.ExitUsage},
		{"bad output extension", []string{"unsubdiv", inPath, "-o", filepath.Join(dir, "out.png")}, clicore.ExitUsage},
		{"missing input file", []string{"unsubdiv", filepath.Join(dir, "does-not-exist.glb"), "-o", out, "-json"}, clicore.ExitFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr); code != tc.wantCode {
				t.Fatalf("exit=%d, want %d (stderr=%s stdout=%s)", code, tc.wantCode, stderr.String(), stdout.String())
			}
		})
	}
}
