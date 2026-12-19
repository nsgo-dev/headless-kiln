package clitests4

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeDecalStampCubeGLB(t *testing.T, path string) {
	t.Helper()
	v := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	type face struct {
		pts [4]math3d.Vec3
		n   math3d.Vec3
		col int
		row int
	}
	faces := []face{
		{pts: [4]math3d.Vec3{v(-0.5, -0.5, 0.5), v(0.5, -0.5, 0.5), v(0.5, 0.5, 0.5), v(-0.5, 0.5, 0.5)}, n: v(0, 0, 1), col: 0, row: 0},
		{pts: [4]math3d.Vec3{v(0.5, -0.5, -0.5), v(-0.5, -0.5, -0.5), v(-0.5, 0.5, -0.5), v(0.5, 0.5, -0.5)}, n: v(0, 0, -1), col: 1, row: 0},
		{pts: [4]math3d.Vec3{v(0.5, -0.5, 0.5), v(0.5, -0.5, -0.5), v(0.5, 0.5, -0.5), v(0.5, 0.5, 0.5)}, n: v(1, 0, 0), col: 2, row: 0},
		{pts: [4]math3d.Vec3{v(-0.5, -0.5, -0.5), v(-0.5, -0.5, 0.5), v(-0.5, 0.5, 0.5), v(-0.5, 0.5, -0.5)}, n: v(-1, 0, 0), col: 0, row: 1},
		{pts: [4]math3d.Vec3{v(-0.5, 0.5, 0.5), v(0.5, 0.5, 0.5), v(0.5, 0.5, -0.5), v(-0.5, 0.5, -0.5)}, n: v(0, 1, 0), col: 1, row: 1},
		{pts: [4]math3d.Vec3{v(-0.5, -0.5, -0.5), v(0.5, -0.5, -0.5), v(0.5, -0.5, 0.5), v(-0.5, -0.5, 0.5)}, n: v(0, -1, 0), col: 2, row: 1},
	}

	var pos, nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32
	for _, f := range faces {
		base := uint32(len(pos))
		pos = append(pos, f.pts[:]...)
		nrm = append(nrm, f.n, f.n, f.n, f.n)
		u0 := float32(f.col)/3.0 + 0.04
		u1 := float32(f.col+1)/3.0 - 0.04
		v0 := float32(f.row)/2.0 + 0.06
		v1 := float32(f.row+1)/2.0 - 0.06
		uvs = append(uvs,
			math3d.Vec2{X: u0, Y: v1},
			math3d.Vec2{X: u1, Y: v1},
			math3d.Vec2{X: u1, Y: v0},
			math3d.Vec2{X: u0, Y: v0},
		)
		idx = append(idx, base, base+1, base+2, base, base+2, base+3)
	}

	node := scene3d.NewNode("cube")
	built := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{
				Object: "cube",
				Node:   node,
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: pos,
							Normals:   nrm,
							UVs:       uvs,
							Indices:   idx,
						},
						Material: scenemodel.Material{
							Name:      "cube_mat",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1},
							Roughness: 0.7,
						},
					},
				},
			},
		},
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write cube glb: %v", err)
	}
}

func writeTestPNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write png: %v", err)
	}
}

func TestDecalStampCLICustomPNGAndBackfaceCutoff(t *testing.T) {
	dir := t.TempDir()
	cubePath := filepath.Join(dir, "cube.glb")
	writeDecalStampCubeGLB(t, cubePath)

	redImg := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			redImg.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}
	decalPath := filepath.Join(dir, "red.png")
	writeTestPNG(t, decalPath, redImg)

	outPNG := filepath.Join(dir, "stamped.png")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"decalstamp", cubePath,
		"-decal", decalPath,
		"-origin", "0,0,0.5",
		"-dir", "0,0,-1",
		"-size", "0.8",
		"-depth", "4.0",
		"-backface-cutoff", "75",
		"-tex-size", "128",
		"-o", outPNG,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s, stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clidraw.DecalstampResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK {
		t.Fatalf("doc.OK = false, error=%q", doc.Error)
	}
	if doc.HitTriangles != 2 {
		t.Fatalf("hitTriangles = %d, want 2", doc.HitTriangles)
	}
	if doc.StampedPixels <= 0 {
		t.Fatalf("stampedPixels = %d, want > 0", doc.StampedPixels)
	}
	if doc.CoveragePercent <= 0 {
		t.Fatalf("coveragePercent = %v, want > 0", doc.CoveragePercent)
	}

	gotImg, err := clitexpack.ReadPNGImage(outPNG)
	if err != nil {
		t.Fatalf("read output png: %v", err)
	}
	fr, fg, fb, _ := gotImg.At(21, 32).RGBA()
	if fr>>8 < 240 || fg>>8 > 15 || fb>>8 > 15 {
		t.Fatalf("front face pixel = (%d,%d,%d), want red", fr>>8, fg>>8, fb>>8)
	}
	br, bg, bb, _ := gotImg.At(64, 32).RGBA()
	if br>>8 < 180 || bg>>8 < 180 || bb>>8 < 180 {
		t.Fatalf("back face pixel = (%d,%d,%d), want untouched gray", br>>8, bg>>8, bb>>8)
	}
}

func TestDecalStampCLIPresetBulletHoleAndOutGLB(t *testing.T) {
	dir := t.TempDir()
	cubePath := filepath.Join(dir, "cube.glb")
	writeDecalStampCubeGLB(t, cubePath)

	outPNG := filepath.Join(dir, "bullet.png")
	outGLB := filepath.Join(dir, "stamped.glb")
	outNorm := filepath.Join(dir, "normal.png")
	outORM := filepath.Join(dir, "orm.png")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"decalstamp", cubePath,
		"-preset", "bullet-hole",
		"-size", "0.7",
		"-tex-size", "128",
		"-o", outPNG,
		"-out-normal", outNorm,
		"-out-orm", outORM,
		"-out-glb", outGLB,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s, stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clidraw.DecalstampResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if !doc.OK || doc.StampedPixels <= 0 || doc.OutGLB != outGLB || doc.Bytes <= 0 {
		t.Fatalf("unexpected result: %+v", doc)
	}

	for _, p := range []string{outPNG, outNorm, outORM} {
		img, err := clitexpack.ReadPNGImage(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
			t.Fatalf("%s bounds = %v, want 128x128", p, img.Bounds())
		}
	}

	// Reload the exported GLB and verify the stamped albedo texture is embedded.
	reloaded, ds, err := climesh.LoadMeshInput(outGLB)
	if err != nil || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload out-glb failed: err=%v ds=%v", err, ds)
	}
	foundTex := false
	for _, d := range reloaded.Built.Drawables {
		for _, p := range d.Parts {
			if p.Material.BaseColorTexture != nil && p.Material.BaseColorTexture.Image != nil {
				b := p.Material.BaseColorTexture.Image.Bounds()
				if b.Dx() == 128 && b.Dy() == 128 {
					foundTex = true
				}
			}
		}
	}
	if !foundTex {
		t.Fatal("reloaded -out-glb did not contain the 128x128 embedded stamped BaseColorTexture")
	}
}

func TestDecalStampCLIRepeatableStampAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	cubePath := filepath.Join(dir, "cube.glb")
	writeDecalStampCubeGLB(t, cubePath)

	runOnce := func(outPath string) []byte {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{
			"decalstamp", cubePath,
			"-tex-size", "96",
			"-stamp", "preset=bullet-hole;origin=-0.15,0.15,0.5;size=0.35;roll=0",
			"-stamp", "preset=scorch;origin=0.15,-0.15,0.5;size=0.45;roll=90;opacity=0.8;blend=multiply",
			"-o", outPath,
			"-json",
		}, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("exit %d, stderr=%s, stdout=%s", code, stderr.String(), stdout.String())
		}
		var doc clidraw.DecalstampResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		if doc.StampCount != 2 || doc.StampedPixels <= 0 {
			t.Fatalf("unexpected report: %+v", doc.DecalStampReport)
		}
		raw, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read %s: %v", outPath, err)
		}
		return raw
	}

	b1 := runOnce(filepath.Join(dir, "run1.png"))
	b2 := runOnce(filepath.Join(dir, "run2.png"))
	if !bytes.Equal(b1, b2) {
		t.Fatal("CLI decalstamp output PNG is not byte-identical across runs")
	}
}
