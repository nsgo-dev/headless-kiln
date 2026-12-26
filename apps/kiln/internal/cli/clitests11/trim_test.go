package clitests11

import (
	"bytes"
	"encoding/json"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeTrimTestWallGLB(t *testing.T, dir string) string {
	t.Helper()
	// 4m x 2m x 0.5m wall box.
	pos := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 4, Y: 0, Z: 0},
		{X: 4, Y: 2, Z: 0},
		{X: 0, Y: 2, Z: 0},
		{X: 0, Y: 0, Z: 0.5},
		{X: 4, Y: 0, Z: 0.5},
		{X: 4, Y: 2, Z: 0.5},
		{X: 0, Y: 2, Z: 0.5},
	}
	idx := []uint32{
		4, 5, 6, 4, 6, 7,
		1, 0, 3, 1, 3, 2,
		5, 1, 2, 5, 2, 6,
		0, 4, 7, 0, 7, 3,
		7, 6, 2, 7, 2, 3,
		0, 1, 5, 0, 5, 4,
	}
	node := scene3d.NewNode("Wall")
	b := &scenemodel.Built{
		Objects: map[string]*scene3d.Node{"Wall": node},
		Drawables: []*scenemodel.Drawable{{
			Object: "Wall",
			Node:   node,
			Parts: []scenemodel.Part{{
				Mesh:     render3d.Mesh{Positions: pos, Indices: idx},
				Material: scenemodel.Material{Name: "Concrete"},
			}},
		}},
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	p := filepath.Join(dir, "wall.glb")
	if err := os.WriteFile(p, glbBytes, 0o644); err != nil {
		t.Fatalf("write wall.glb: %v", err)
	}
	return p
}

func writeTrimTestSheet(t *testing.T, dir string) string {
	t.Helper()
	spec := `width: 2.0
size: 1024
padding: 2
strips:
  - {name: top_cap, v0: 0.0, v1: 0.25, match: top}
  - {name: bevel_band, v0: 0.25, v1: 0.45, match: narrow}
  - {name: wall_panel, v0: 0.45, v1: 0.85, match: sides, tileU: true}
  - {name: baseboard, v0: 0.85, v1: 1.0, match: bottom}
`
	p := filepath.Join(dir, "arch.trim.yaml")
	if err := os.WriteFile(p, []byte(spec), 0o644); err != nil {
		t.Fatalf("write arch.trim.yaml: %v", err)
	}
	return p
}

func TestTrimMapCLI(t *testing.T) {
	dir := t.TempDir()
	inGLB := writeTrimTestWallGLB(t, dir)
	sheetPath := writeTrimTestSheet(t, dir)
	outGLB := filepath.Join(dir, "wall-trim.glb")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"trim", "map", inGLB, "-sheet", sheetPath, "-o", outGLB, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln trim map exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc cliuv.TrimMapResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "trim" || doc.Operation != "map" {
		t.Fatalf("unexpected envelope: %+v", doc.JSONResult)
	}
	if doc.File != outGLB || doc.Bytes == 0 {
		t.Fatalf("unexpected output metadata: file=%q bytes=%d", doc.File, doc.Bytes)
	}
	if doc.TotalTriangles != 12 || doc.MappedTriangles != 12 {
		t.Fatalf("unexpected triangle counts: total=%d mapped=%d", doc.TotalTriangles, doc.MappedTriangles)
	}
	if math.Abs(doc.TotalArea-22.0) > 1e-2 {
		t.Fatalf("expected totalArea 22.0, got %v", doc.TotalArea)
	}
	if len(doc.Strips) != 4 {
		t.Fatalf("expected 4 strips in report, got %d", len(doc.Strips))
	}
	if doc.Strips[0].Triangles != 2 || doc.Strips[2].Triangles != 8 || doc.Strips[3].Triangles != 2 {
		t.Fatalf("unexpected per-strip counts: %+v", doc.Strips)
	}

	// Reload exported GLB and confirm valid split vertices and tiled UVs.
	reloaded, ds, err := climesh.LoadMeshInput(outGLB)
	if err != nil || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload exported GLB failed: err=%v diags=%v", err, ds)
	}
	var totalVerts int
	var maxU float32
	for _, d := range reloaded.Built.Drawables {
		for _, p := range d.Parts {
			totalVerts += len(p.Mesh.Positions)
			if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
				t.Fatalf("reloaded UV count %d != positions %d", len(p.Mesh.UVs), len(p.Mesh.Positions))
			}
			for _, uv := range p.Mesh.UVs {
				if uv.X > maxU {
					maxU = uv.X
				}
			}
		}
	}
	if totalVerts < 24 {
		t.Fatalf("expected split vertices in exported GLB (>=24), got %d", totalVerts)
	}
	if maxU < 1.9 {
		t.Fatalf("expected tiled U >= 2.0 on 4m wall with width=2.0, got maxU=%v", maxU)
	}
}

func TestTrimGuideCLI(t *testing.T) {
	dir := t.TempDir()
	sheetPath := writeTrimTestSheet(t, dir)
	outPNG := filepath.Join(dir, "guide.png")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"trim", "guide", sheetPath, "-o", outPNG, "-size", "256", "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln trim guide exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc cliuv.TrimGuideResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "trim" || doc.Operation != "guide" || doc.Size != 256 || doc.PixelSHA256 == "" {
		t.Fatalf("unexpected guide result: %+v", doc)
	}
	if len(doc.Strips) != 4 {
		t.Fatalf("expected 4 strips, got %d", len(doc.Strips))
	}

	f, err := os.Open(outPNG)
	if err != nil {
		t.Fatalf("open guide.png: %v", err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode guide.png: %v", err)
	}
	if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		t.Fatalf("expected 256x256 guide PNG, got %v", img.Bounds())
	}
}

func TestTrimCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"trim"},
		{"trim", "bogus"},
		{"trim", "map", "wall.glb"},
		{"trim", "guide", "arch.trim.yaml", "-size", "16"},
		{"trim", "guide", "arch.trim.yaml", "-sheet", "other.trim.yaml"},
		{"trim", "hotspot", "wall.glb"},
		{"trim", "hotspot", "wall.glb", "-sheet", "arch.trim.yaml", "-islands", "box"},
		{"trim", "map", "wall.glb", "-sheet", "arch.trim.yaml", "-tags", "edge"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want %d (stderr=%s)", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}

func TestTrimHotspotCLI(t *testing.T) {
	dir := t.TempDir()
	inGLB := writeTrimTestWallGLB(t, dir)
	sheet := filepath.Join(dir, "hotspot.trim.yaml")
	spec := `width: 4
size: 256
padding: 2
strips:
  - {name: wall, rect: [0, 0, 1, 0.5], tags: [panel]}
  - {name: cap, rect: [0, 0.5, 1, 0.625], tags: [edge, tileable-u]}
  - {name: end, rect: [0, 0.625, 0.125, 1], tags: [panel]}
`
	if err := os.WriteFile(sheet, []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	outGLB := filepath.Join(dir, "wall-hotspot.glb")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"trim", "hotspot", inGLB, "-sheet", sheet, "-o", outGLB, "-json"}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln trim hotspot exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc cliuv.TrimHotspotResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw=%s", err, stdout.String())
	}
	if !doc.OK || doc.Operation != "hotspot" || doc.File != outGLB || doc.MappedTriangles != 12 || doc.TargetDensity != 64 {
		t.Fatalf("unexpected result: %+v", doc)
	}
	// The 4 x 2 m faces fill the 4 x 2 m wall rect, the 4 x 0.5 m caps tile along the cap strip and the 0.5 x 2 m ends stand in the tall end rect.
	want := map[[2]float64]string{{4, 2}: "wall", {4, 0.5}: "cap", {2, 0.5}: "end"}
	for _, isl := range doc.Islands {
		if got := want[[2]float64{isl.Length, isl.Breadth}]; isl.Rect != got {
			t.Errorf("island %+v, want rect %q", isl, got)
		}
	}
	if doc.Rects[0].Islands != 2 || doc.Rects[1].Islands != 2 || doc.Rects[2].Islands != 2 {
		t.Errorf("rect counts %+v", doc.Rects)
	}
	reloaded, ds, err := climesh.LoadMeshInput(outGLB)
	if err != nil || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload exported GLB failed: err=%v diags=%v", err, ds)
	}
	if p := reloaded.Built.Drawables[0].Parts[0]; len(p.Mesh.UVs) != len(p.Mesh.Positions) || len(p.Mesh.Positions) < 24 {
		t.Fatalf("exported mesh has %d UVs for %d positions", len(p.Mesh.UVs), len(p.Mesh.Positions))
	}

	stdout.Reset()
	if code := cliassetgraph.Run([]string{"trim", "hotspot", inGLB, "-sheet", sheet, "-o", outGLB, "-tags", "edge"}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln trim hotspot -tags exited %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "cap tileu") || strings.Contains(stdout.String(), " wall ") {
		t.Errorf("-tags edge output:\n%s", stdout.String())
	}
}

// TestTrimpackSheetMaps runs kiln trim map -sheet on the sheet kiln gen tex trimpack writes, for every style: the sheet loads strictly, every face of the wall finds a strip, and the top faces take the top strip when the style has one.
func TestTrimpackSheetMaps(t *testing.T) {
	dir := t.TempDir()
	inGLB := writeTrimTestWallGLB(t, dir)
	for _, style := range append(mediatrimsheet.TrimStyles(), mediatrimsheet.WeatheredTrimStyles()...) {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, style)
			var stdout, stderr bytes.Buffer
			if code := cliassetgraph.Run([]string{"gen", "tex", "trimpack", "-style", style, "-size", "64", "-width", "2", "-out-dir", outDir}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
				t.Fatalf("kiln gen tex trimpack exited %d: %s", code, stderr.String())
			}
			stdout.Reset()
			stderr.Reset()
			outGLB := filepath.Join(outDir, "wall-trim.glb")
			code := cliassetgraph.Run([]string{"trim", "map", inGLB, "-sheet", filepath.Join(outDir, "trimsheet.trim.yaml"), "-o", outGLB, "-json"}, strings.NewReader(""), &stdout, &stderr)
			if code != clicore.ExitOK {
				t.Fatalf("kiln trim map exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}
			var doc cliuv.TrimMapResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw=%s", err, stdout.String())
			}
			if !doc.OK || doc.Width != 2 || doc.Size != 64 || doc.TotalTriangles != 12 || doc.MappedTriangles != 12 {
				t.Fatalf("unexpected trim map report: width %v size %d, %d of %d triangles mapped", doc.Width, doc.Size, doc.MappedTriangles, doc.TotalTriangles)
			}
			for _, s := range doc.Strips {
				if s.Match == "top" && s.Triangles != 2 {
					t.Fatalf("top strip %s took %d triangles, want the wall's 2 top ones", s.Name, s.Triangles)
				}
			}
		})
	}
}
