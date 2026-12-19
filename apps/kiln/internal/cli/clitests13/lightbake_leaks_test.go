package clitests13

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// lbQuad is an upward-facing quad over [x0, x1] x [z0, z1] at height y with its UV2 rectangle u0, v0, u1, v1.
func lbQuad(x0, z0, x1, z1, y float32, uv [4]float32, n math3d.Vec3) render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{{X: x0, Y: y, Z: z0}, {X: x0, Y: y, Z: z1}, {X: x1, Y: y, Z: z1}, {X: x1, Y: y, Z: z0}},
		Normals:   []math3d.Vec3{n, n, n, n},
		UV2s:      []math3d.Vec2{{X: uv[0], Y: uv[1]}, {X: uv[2], Y: uv[1]}, {X: uv[2], Y: uv[3]}, {X: uv[0], Y: uv[3]}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
}

// lbWallMesh is a closed box over [x0, x1] x [y0, y1] x [z0, z1] facing out, its faces packed into UV2 u in [0.64, 0.98].
func lbWallMesh(x0, y0, z0, x1, y1, z1 float32) render3d.Mesh {
	v := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	faces := []struct {
		pts [4]math3d.Vec3
		n   math3d.Vec3
	}{
		{[4]math3d.Vec3{v(x0, y1, z0), v(x0, y1, z1), v(x1, y1, z1), v(x1, y1, z0)}, math3d.Vec3{Y: 1}},
		{[4]math3d.Vec3{v(x0, y0, z0), v(x1, y0, z0), v(x1, y0, z1), v(x0, y0, z1)}, math3d.Vec3{Y: -1}},
		{[4]math3d.Vec3{v(x0, y0, z1), v(x1, y0, z1), v(x1, y1, z1), v(x0, y1, z1)}, math3d.Vec3{Z: 1}},
		{[4]math3d.Vec3{v(x1, y0, z0), v(x0, y0, z0), v(x0, y1, z0), v(x1, y1, z0)}, math3d.Vec3{Z: -1}},
		{[4]math3d.Vec3{v(x1, y0, z1), v(x1, y0, z0), v(x1, y1, z0), v(x1, y1, z1)}, math3d.Vec3{X: 1}},
		{[4]math3d.Vec3{v(x0, y0, z0), v(x0, y0, z1), v(x0, y1, z1), v(x0, y1, z0)}, math3d.Vec3{X: -1}},
	}
	var m render3d.Mesh
	for i, f := range faces {
		base := uint32(len(m.Positions))
		u, w := 0.64+float32(i%2)*0.17, 0.02+float32(i/2)*0.32
		m.Positions = append(m.Positions, f.pts[:]...)
		m.Normals = append(m.Normals, f.n, f.n, f.n, f.n)
		m.UV2s = append(m.UV2s, math3d.Vec2{X: u, Y: w}, math3d.Vec2{X: u + 0.15, Y: w}, math3d.Vec2{X: u + 0.15, Y: w + 0.3}, math3d.Vec2{X: u, Y: w + 0.3})
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func writeLeakGLB(t *testing.T, path string, meshes ...render3d.Mesh) {
	t.Helper()
	b := &scenemodel.Built{}
	for i, m := range meshes {
		m.UVs = m.UV2s // the GLB exporter writes TEXCOORD_1 only beside a TEXCOORD_0
		name := string(rune('a' + i))
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Object: name, Node: scene3d.NewNode(name), Parts: []scenemodel.Part{{MeshID: uint32(i), Mesh: m}}})
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func decodeLightbake(t *testing.T, stdout string) climatops.LightbakeResult {
	t.Helper()
	var doc climatops.LightbakeResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	return doc
}

// TestLightbakeLeaksCLI runs kiln lightbake's leak and seam flags on a wall standing through a floor and on two overlapping charts, holding the exit codes: findings that are warnings exit 0, overlapping charts exit 1 and bad flag values exit 2.
func TestLightbakeLeaksCLI(t *testing.T) {
	dir := t.TempDir()
	wall := filepath.Join(dir, "wall.glb")
	writeLeakGLB(t, wall,
		lbQuad(-2, -2, 2, 2, 0, [4]float32{0.02, 0.02, 0.6, 0.6}, math3d.Vec3{Y: 1}),
		lbWallMesh(-0.2, -0.5, -2.5, 0.2, 1.5, 2.5))
	base := []string{"lightbake", wall, "-size", "32", "-sun-dir", "1,1,0.2", "-samples", "4", "-ao-samples", "8"}

	code, stdout, stderr := clitest1.RunCapture(t, append(base, "-o", filepath.Join(dir, "plain.png"), "-leaks", "-json")...)
	if code != clicore.ExitOK {
		t.Fatalf("-leaks exited %d: %s", code, stderr)
	}
	doc := decodeLightbake(t, stdout)
	if doc.Leaks == nil || doc.Leaks.InsideTexels == 0 || doc.Leaks.StraddleTexels == 0 {
		t.Fatalf("leak report %+v, want texels inside and straddling the wall", doc.Leaks)
	}
	warned := map[string]bool{}
	for _, d := range doc.Diagnostics {
		warned[d.Code] = d.Severity == diag.Warning
	}
	if !warned[diag.CodeLightmapLeak] || !warned[diag.CodeLightmapStraddle] {
		t.Fatalf("diagnostics %+v, want lightmap-leak and lightmap-straddle warnings", doc.Diagnostics)
	}

	overlay := filepath.Join(dir, "overlay.png")
	code, stdout, stderr = clitest1.RunCapture(t, append(base, "-o", filepath.Join(dir, "fixed.png"), "-fix-leaks", "-stitch-seams", "-leak-overlay", overlay, "-json")...)
	if code != clicore.ExitOK {
		t.Fatalf("-fix-leaks exited %d: %s", code, stderr)
	}
	doc = decodeLightbake(t, stdout)
	if doc.Leaks.PushedTexels+doc.Leaks.FilledTexels != doc.Leaks.InsideTexels || doc.Seams == nil || doc.OverlayFile != overlay {
		t.Fatalf("-fix-leaks report %+v, seams %+v, overlay %q", doc.Leaks, doc.Seams, doc.OverlayFile)
	}
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeLightmapLeak {
			t.Errorf("leak left after -fix-leaks: %s", d.Message)
		}
	}
	f, err := os.Open(overlay)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil || img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 {
		t.Fatalf("overlay: %v, %v", err, img.Bounds())
	}

	overlap := filepath.Join(dir, "overlap.glb")
	writeLeakGLB(t, overlap,
		lbQuad(0, 0, 1, 1, 0, [4]float32{0.05, 0.05, 0.45, 0.45}, math3d.Vec3{Y: 1}),
		lbQuad(2, 0, 3, 1, 0, [4]float32{0.25, 0.25, 0.65, 0.65}, math3d.Vec3{Y: 1}))
	code, stdout, _ = clitest1.RunCapture(t, "lightbake", overlap, "-size", "32", "-samples", "1", "-ao-samples", "0", "-o", filepath.Join(dir, "overlap.png"), "-leaks", "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("overlapping charts exited %d, want %d", code, clicore.ExitFailed)
	}
	doc = decodeLightbake(t, stdout)
	if doc.OK || doc.Leaks.OverlappingChartPairs != 1 {
		t.Fatalf("overlap doc ok=%v leaks %+v", doc.OK, doc.Leaks)
	}

	for _, args := range [][]string{
		{"-leak-distance", "-1"},
		{"-texels-per-unit", "NaN"},
		{"-leak-overlay", filepath.Join(dir, "overlay.jpg")},
	} {
		if code, _, _ := clitest1.RunCapture(t, append(append([]string{"lightbake", wall}, args...), "-o", filepath.Join(dir, "bad.png"))...); code != clicore.ExitUsage {
			t.Errorf("lightbake %v exited %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}
