package clitests12

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeTestUVQuadsGLB(t *testing.T, dir, filename string, quads [][4][2]float32) string {
	t.Helper()
	var (
		positions []math3d.Vec3
		normals   []math3d.Vec3
		uvs       []math3d.Vec2
		indices   []uint32
	)
	for qi, q := range quads {
		base := uint32(len(positions))
		z := float32(qi) * 2.0
		positions = append(positions,
			math3d.Vec3{X: 0, Y: 0, Z: z},
			math3d.Vec3{X: 1, Y: 0, Z: z},
			math3d.Vec3{X: 1, Y: 1, Z: z},
			math3d.Vec3{X: 0, Y: 1, Z: z},
		)
		for range 4 {
			normals = append(normals, math3d.Vec3{X: 0, Y: 0, Z: 1})
		}
		for k := range 4 {
			uvs = append(uvs, math3d.Vec2{X: q[k][0], Y: q[k][1]})
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}
	node := scene3d.NewNode("panel")
	built := &scenemodel.Built{
		Objects: map[string]*scene3d.Node{"panel": node},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "panel",
				Node:   node,
				Parts: []scenemodel.Part{{
					Mesh: render3d.Mesh{
						Positions: positions,
						Normals:   normals,
						UVs:       uvs,
						Indices:   indices,
					},
				}},
			},
		},
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	outPath := filepath.Join(dir, filename)
	if err := os.WriteFile(outPath, glb, 0o644); err != nil {
		t.Fatalf("write %s: %v", outPath, err)
	}
	return outPath
}

func TestUVFixOverlapsAndMarginAuditCLI(t *testing.T) {
	dir := t.TempDir()
	srcGLB := writeTestUVQuadsGLB(t, dir, "overlap.glb", [][4][2]float32{
		{{0.05, 0.05}, {0.70, 0.05}, {0.70, 0.70}, {0.05, 0.70}},
		{{0.30, 0.30}, {0.95, 0.30}, {0.95, 0.95}, {0.30, 0.95}},
	})

	// 1. Margin audit on overlapping GLB must fail with non-zero exit and passed=false.
	failPNG := filepath.Join(dir, "audit-fail.png")
	code, stdout, _ := clitest1.RunCapture(t, "uv", srcGLB, "-margin-audit", "-tex-size", "1024", "-min-gutter-px", "4", "-size", "64", "-o", failPNG, "-json")
	if code == clicore.ExitOK {
		t.Fatalf("expected non-zero exit for failing -margin-audit, got ExitOK: %s", stdout)
	}
	var failDoc cliuv.UvResult
	clitest1.DecodeOne(t, stdout, &failDoc)
	if failDoc.OK || failDoc.MarginAudit == nil || failDoc.MarginAudit.Passed {
		t.Fatalf("expected failed margin audit in JSON, got %+v", failDoc)
	}
	if len(failDoc.MarginAudit.IslandViolations) == 0 {
		t.Errorf("expected island violations for overlapping UVs, got %+v", failDoc.MarginAudit)
	}

	// 2. Fix overlaps with 8px margin, then audit at 6px -> must pass with 0 overlaps.
	fixedGLB := filepath.Join(dir, "fixed.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "uv", srcGLB, "-fix-overlaps", "-margin", "8", "-tex-size", "1024", "-margin-audit", "-min-gutter-px", "6", "-o", fixedGLB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv -fix-overlaps: exit %d, stderr=%s, stdout=%s", code, stderr, stdout)
	}
	var fixDoc cliuv.UvResult
	clitest1.DecodeOne(t, stdout, &fixDoc)
	if !fixDoc.FixedOverlaps || fixDoc.OverlapFix == nil {
		t.Fatalf("expected overlap fix report, got %+v", fixDoc)
	}
	if fixDoc.OverlapFix.OverlapsBefore == 0 || fixDoc.OverlapFix.OverlapsAfter != 0 {
		t.Errorf("expected overlaps >0 -> 0, got %+v", fixDoc.OverlapFix)
	}
	if fixDoc.MarginAudit == nil || !fixDoc.MarginAudit.Passed {
		t.Errorf("expected margin audit to pass after -fix-overlaps, got %+v", fixDoc.MarginAudit)
	}

	// 3. Reload exported GLB and verify -margin-audit passes in text mode too.
	passPNG := filepath.Join(dir, "audit-pass.png")
	code, textOut, stderr := clitest1.RunCapture(t, "uv", fixedGLB, "-margin-audit", "-tex-size", "1024", "-min-gutter-px", "6", "-size", "64", "-o", passPNG)
	if code != clicore.ExitOK {
		t.Fatalf("reloaded -margin-audit text: exit %d, stderr=%s", code, stderr)
	}
	if !strings.Contains(textOut, "margin-audit: passed=true") {
		t.Errorf("expected text summary with passed=true, got:\n%s", textOut)
	}

	// 4. Determinism: running -fix-overlaps twice produces identical GLB bytes.
	fixedGLB2 := filepath.Join(dir, "fixed2.glb")
	code, _, stderr = clitest1.RunCapture(t, "uv", srcGLB, "-fix-overlaps", "-margin", "8", "-tex-size", "1024", "-o", fixedGLB2, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("second -fix-overlaps: exit %d, stderr=%s", code, stderr)
	}
	b1, err := os.ReadFile(fixedGLB)
	if err != nil {
		t.Fatalf("read fixed.glb: %v", err)
	}
	b2, err := os.ReadFile(fixedGLB2)
	if err != nil {
		t.Fatalf("read fixed2.glb: %v", err)
	}
	if string(b1) != string(b2) {
		t.Errorf("fixed GLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestUVAlignIslandsCLI(t *testing.T) {
	dir := t.TempDir()
	cx, cy := 0.5, 0.5
	hw, hh := 0.2, 0.05
	angle := math.Pi / 4.0
	cosA, sinA := math.Cos(angle), math.Sin(angle)
	corners := [4][2]float64{{-hw, -hh}, {hw, -hh}, {hw, hh}, {-hw, hh}}
	var quad [4][2]float32
	for i, c := range corners {
		quad[i] = [2]float32{
			float32(cx + cosA*c[0] - sinA*c[1]),
			float32(cy + sinA*c[0] + cosA*c[1]),
		}
	}
	srcGLB := writeTestUVQuadsGLB(t, dir, "diag.glb", [][4][2]float32{quad})

	alignedGLB := filepath.Join(dir, "aligned.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "uv", srcGLB, "-align-islands", "-o", alignedGLB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv -align-islands: exit %d, stderr=%s", code, stderr)
	}
	var doc cliuv.UvResult
	clitest1.DecodeOne(t, stdout, &doc)
	if !doc.AlignedIslands || doc.AlignReport == nil || doc.AlignReport.AlignedIslands != 1 {
		t.Fatalf("unexpected align report: %+v", doc)
	}
	if math.Abs(math.Abs(doc.AlignReport.Details[0].AngleDeg)-45.0) > 0.1 {
		t.Errorf("expected ~45 deg alignment, got %+v", doc.AlignReport.Details[0])
	}

	// Reload aligned GLB and verify a second -align-islands is a no-op (0 aligned).
	alignedGLB2 := filepath.Join(dir, "aligned2.glb")
	code, stdout2, stderr := clitest1.RunCapture(t, "uv", alignedGLB, "-align-islands", "-o", alignedGLB2, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("second -align-islands: exit %d, stderr=%s", code, stderr)
	}
	var doc2 cliuv.UvResult
	clitest1.DecodeOne(t, stdout2, &doc2)
	if doc2.AlignReport == nil || doc2.AlignReport.AlignedIslands != 0 {
		t.Errorf("reloaded aligned GLB should require 0 rotations, got %+v", doc2.AlignReport)
	}
}

func TestUVToolsFlagValidation(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	badCases := [][]string{
		{"uv", spinScene, "-tex-size", "16"},
		{"uv", spinScene, "-tex-size", "16384"},
		{"uv", spinScene, "-min-gutter-px", "-1"},
	}
	for _, args := range badCases {
		code, _, _ := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Errorf("args %v: exit %d, want ExitUsage (%d)", args, code, clicore.ExitUsage)
		}
	}
}
