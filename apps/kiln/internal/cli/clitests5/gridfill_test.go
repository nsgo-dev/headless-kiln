package clitests5

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

func TestGridFillCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "rings.glb")
	out := filepath.Join(dir, "filled.glb")
	clitest4.MbrgCLIWriteTwoRingsGLB(t, in, 12)

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"gridfill", in, "-span", "2", "-offset", "1", "-json", "-o", out}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("gridfill exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc climatops.GfillResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gridfill" || doc.DetectedLoops != 2 || doc.FilledLoops != 2 || doc.AddedQuads != 16 || doc.AddedTriangles != 32 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	rep, err := authormeshcolorbake.AuditManifoldGLB(out, "", authormeshcolorbake.DefaultManifoldOptions())
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	if !rep.Watertight || !rep.Manifold || rep.InconsistentEdges != 0 {
		t.Fatalf("filled output not watertight: %+v", rep)
	}

	stdout.Reset()
	if code := cliassetgraph.Run([]string{"gridfill", in, "-loop", "0", "-o", filepath.Join(dir, "one.glb")}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("gridfill -loop exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "1 of 2 loops filled, +9 quads") || !strings.Contains(stdout.String(), "3x3 grid") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestGridFillCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "rings.glb")
	odd := filepath.Join(dir, "odd.glb")
	out := filepath.Join(dir, "out.glb")
	clitest4.MbrgCLIWriteTwoRingsGLB(t, in, 12)
	clitest4.MbrgCLIWriteTwoRingsGLB(t, odd, 7)

	for _, args := range [][]string{
		{"gridfill"},
		{"gridfill", in},
		{"gridfill", in, "-span", "-1", "-o", out},
		{"gridfill", in, "-loop", "-2", "-o", out},
		{"meshbridge", in, "-merge", "-merge-factor", "2", "-o", out},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("%v: exit %d, want usage", args, code)
		}
	}
	for _, args := range [][]string{
		{"gridfill", odd, "-o", out},
		{"gridfill", in, "-span", "6", "-o", out},
		{"gridfill", in, "-loop", "2", "-o", out},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitFailed {
			t.Fatalf("%v: exit %d, want failure; stderr=%s", args, code, stderr.String())
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatalf("failed runs must not write %s", out)
	}
}

func TestMeshBridgeCLIMerge(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "rings.glb")
	out := filepath.Join(dir, "merged.glb")
	clitest4.MbrgCLIWriteTwoRingsGLB(t, in, 12)
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"meshbridge", in, "-merge", "-o", out}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("meshbridge -merge exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "1 pairs merged, 24 vertices moved") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
	rep, err := authormeshcolorbake.AuditManifoldGLB(out, "", authormeshcolorbake.DefaultManifoldOptions())
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	if !rep.Watertight || !rep.Manifold {
		t.Fatalf("merged output not watertight: %+v", rep)
	}
}
