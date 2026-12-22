package clitests3

import (
	"bytes"
	"encoding/json"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func makeCLIBoxMeshWithUVs(lo, hi math3d.Vec3) render3d.Mesh {
	m := clitest2.MakeCLIBoxMesh(lo, hi)
	// Pack 6 faces into a 3x2 non-overlapping UV atlas with margin.
	uvs := make([]math3d.Vec2, len(m.Positions))
	for f := range 6 {
		col := float32(f % 3)
		row := float32(f / 3)
		u0 := (col + 0.05) / 3.0
		u1 := (col + 0.95) / 3.0
		v0 := (row + 0.05) / 2.0
		v1 := (row + 0.95) / 2.0
		base := f * 4
		uvs[base+0] = math3d.Vec2{X: u0, Y: v0}
		uvs[base+1] = math3d.Vec2{X: u1, Y: v0}
		uvs[base+2] = math3d.Vec2{X: u1, Y: v1}
		uvs[base+3] = math3d.Vec2{X: u0, Y: v1}
	}
	m.UVs = uvs
	return m
}

func TestCageCLIUniformAndJSON(t *testing.T) {
	dir := t.TempDir()
	lowPath := filepath.Join(dir, "low.glb")
	cagePath := filepath.Join(dir, "cage.glb")

	clitest2.WriteTransformedTestGLB(t, lowPath, "low",
		makeCLIBoxMeshWithUVs(math3d.Vec3{X: -0.5, Y: -0.5, Z: -0.5}, math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}),
		math3d.TransformIdentity(),
	)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"cage", lowPath, "-offset", "0.05", "-o", cagePath, "-json"}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln cage failed (%d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc cliassetgraph.CageResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal cage JSON: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "cage" {
		t.Fatalf("unexpected envelope: %+v", doc.JSONResult)
	}
	if doc.Parts != 1 || doc.Vertices != 24 || doc.WeldedVertices != 8 {
		t.Fatalf("unexpected counts: parts=%d verts=%d welded=%d", doc.Parts, doc.Vertices, doc.WeldedVertices)
	}
	if math.Abs(doc.MinOffset-0.05) > 1e-6 || math.Abs(doc.MaxOffset-0.05) > 1e-6 || math.Abs(doc.MeanOffset-0.05) > 1e-6 {
		t.Fatalf("unexpected offsets: min=%g max=%g mean=%g", doc.MinOffset, doc.MaxOffset, doc.MeanOffset)
	}
	if doc.EnclosedHighVertsPct != nil {
		t.Fatalf("expected enclosedHighVertsPct omitted without -high, got %v", *doc.EnclosedHighVertsPct)
	}
	if doc.File != cagePath || doc.Bytes == 0 {
		t.Fatalf("unexpected output metadata: file=%q bytes=%d", doc.File, doc.Bytes)
	}
}

func TestCageCLIAutoFitAndBakemapsEndToEnd(t *testing.T) {
	dir := t.TempDir()
	lowPath := filepath.Join(dir, "low.glb")
	highPath := filepath.Join(dir, "high.glb")
	cagePath := filepath.Join(dir, "cage.glb")
	bakedPath := filepath.Join(dir, "baked.glb")

	clitest2.WriteTransformedTestGLB(t, lowPath, "low",
		makeCLIBoxMeshWithUVs(math3d.Vec3{X: -0.50, Y: -0.50, Z: -0.50}, math3d.Vec3{X: 0.50, Y: 0.50, Z: 0.50}),
		math3d.TransformIdentity(),
	)
	clitest2.WriteTransformedTestGLB(t, highPath, "high",
		makeCLIBoxMeshWithUVs(math3d.Vec3{X: -0.58, Y: -0.58, Z: -0.58}, math3d.Vec3{X: 0.58, Y: 0.58, Z: 0.58}),
		math3d.TransformIdentity(),
	)

	// 1. Generate auto-fitted cage with kiln cage.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"cage", lowPath, "-high", highPath, "-padding", "0.01", "-smooth", "2", "-o", cagePath, "-json"}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln cage -high failed (%d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var cageDoc cliassetgraph.CageResult
	if err := json.Unmarshal(stdout.Bytes(), &cageDoc); err != nil {
		t.Fatalf("unmarshal cage JSON: %v\n%s", err, stdout.String())
	}
	if !cageDoc.OK {
		t.Fatalf("cage not ok: %+v", cageDoc)
	}
	if cageDoc.EnclosedHighVertsPct == nil || *cageDoc.EnclosedHighVertsPct < 99.99 {
		t.Fatalf("expected 100%% high-poly enclosure, got %v", cageDoc.EnclosedHighVertsPct)
	}

	// 2. Plug the generated cage.glb directly into kiln bakemaps -cage.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"bakemaps", highPath,
		"-low", lowPath,
		"-cage", cagePath,
		"-cage-offset", "0.002", // deliberately tiny fallback; relies on cage.glb
		"-size", "64",
		"-maps", "normal,basecolor",
		"-o", bakedPath,
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln bakemaps -cage failed (%d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var bakeDoc clibakemaps.BakemapsResult
	if err := json.Unmarshal(stdout.Bytes(), &bakeDoc); err != nil {
		t.Fatalf("unmarshal bakemaps JSON: %v\n%s", err, stdout.String())
	}
	if !bakeDoc.OK || !bakeDoc.CustomCage {
		t.Fatalf("expected ok=true customCage=true, got %+v", bakeDoc)
	}
	if bakeDoc.RayHitRate < 0.99 || bakeDoc.Misses > 0 {
		t.Fatalf("expected 100%% hit rate with generated cage, got hitRate=%.4f misses=%d", bakeDoc.RayHitRate, bakeDoc.Misses)
	}
}

func TestCageCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"cage"},
		{"cage", "a.glb", "b.glb"},
		{"cage", "a.glb", "-offset", "-0.1"},
		{"cage", "a.glb", "-padding", "-0.01"},
		{"cage", "a.glb", "-smooth", "-1"},
		{"cage", "a.glb", "-o", "out.txt"},
		{"cage", "a.glb", "-max-offset", "-0.5"},
		{"cage", "a.glb", "-max-offset", "NaN"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, bytes.NewReader(nil), &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}

// TestCageCLIRelativeAndMaxOffset covers the flags kiln cage took over from kiln meshcage: -relative reads -offset as a fraction of the low-poly diagonal, and -max-offset caps the auto-fitted offsets.
func TestCageCLIRelativeAndMaxOffset(t *testing.T) {
	dir := t.TempDir()
	lowPath := filepath.Join(dir, "low.glb")
	highPath := filepath.Join(dir, "high.glb")
	clitest2.WriteTransformedTestGLB(t, lowPath, "low",
		makeCLIBoxMeshWithUVs(math3d.Vec3{X: -0.5, Y: -0.5, Z: -0.5}, math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}),
		math3d.TransformIdentity(),
	)
	clitest2.WriteTransformedTestGLB(t, highPath, "high",
		makeCLIBoxMeshWithUVs(math3d.Vec3{X: -0.62, Y: -0.62, Z: -0.62}, math3d.Vec3{X: 0.62, Y: 0.62, Z: 0.62}),
		math3d.TransformIdentity(),
	)

	run := func(args ...string) cliassetgraph.CageResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		args = append([]string{"cage", lowPath, "-json"}, args...)
		if code := cliassetgraph.Run(args, bytes.NewReader(nil), &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("kiln %v failed (%d): stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
		}
		var doc cliassetgraph.CageResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal cage JSON: %v\n%s", err, stdout.String())
		}
		return doc
	}

	rel := run("-offset", "0.1", "-relative", "-o", filepath.Join(dir, "rel.glb"))
	if want := 0.1 * math.Sqrt(3); math.Abs(rel.MinOffset-want) > 1e-6 || math.Abs(rel.MaxOffset-want) > 1e-6 {
		t.Fatalf("-relative offsets = [%g, %g], want %g", rel.MinOffset, rel.MaxOffset, want)
	}

	fit := run("-high", highPath, "-padding", "0.01", "-o", filepath.Join(dir, "fit.glb"))
	if fit.MaxOffset <= 0.1 {
		t.Fatalf("auto-fit max offset = %g, want > 0.1", fit.MaxOffset)
	}
	capped := run("-high", highPath, "-padding", "0.01", "-max-offset", "0.05", "-o", filepath.Join(dir, "capped.glb"))
	if capped.MaxOffset > 0.05+1e-9 {
		t.Fatalf("-max-offset 0.05 max offset = %g", capped.MaxOffset)
	}
	if capped.EnclosedHighVertsPct == nil || *capped.EnclosedHighVertsPct >= *fit.EnclosedHighVertsPct {
		t.Fatalf("capped cage encloses %v%% of the high-poly vertices, want fewer than the uncapped %v%%", capped.EnclosedHighVertsPct, *fit.EnclosedHighVertsPct)
	}
}
