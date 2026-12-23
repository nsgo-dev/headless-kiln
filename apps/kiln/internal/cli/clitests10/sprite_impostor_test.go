package clitests10

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
)

func decodeRGBAFile(t *testing.T, path string) *image.RGBA {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			out.Set(x, y, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return out
}

func assertAlphaAligned(t *testing.T, label string, beauty, companion *image.RGBA) {
	t.Helper()
	if beauty.Bounds() != companion.Bounds() {
		t.Fatalf("%s: bounds %v != beauty %v", label, companion.Bounds(), beauty.Bounds())
	}
	w, h := beauty.Bounds().Dx(), beauty.Bounds().Dy()
	opaqueCount := 0
	transparentCount := 0
	for y := range h {
		for x := range w {
			ba := beauty.RGBAAt(x, y).A
			ca := companion.RGBAAt(x, y).A
			if ba != ca {
				t.Fatalf("%s: alpha mismatch at (%d,%d): beauty=%d companion=%d", label, x, y, ba, ca)
			}
			if ba == 0 {
				transparentCount++
				c := companion.RGBAAt(x, y)
				if c.R != 0 || c.G != 0 || c.B != 0 {
					t.Fatalf("%s: transparent pixel (%d,%d) has non-zero RGB %v", label, x, y, c)
				}
			} else {
				opaqueCount++
			}
		}
	}
	if opaqueCount == 0 || transparentCount == 0 {
		t.Fatalf("%s: expected both opaque (%d) and transparent (%d) pixels", label, opaqueCount, transparentCount)
	}
}

func TestSpriteCompanionNormalAndDepthAtlases(t *testing.T) {
	dir, scenePath, _ := clitest4.NewCharacter(t)

	// 1. Standard spritesheet with -normal-map and -depth-map in TexturePacker format.
	doc, _, atlasData := clitest4.BakeAtlas(t, dir, "comp", "-size", "32x32", "-dirs", "4", "-normal-map", "-depth-map", scenePath)
	wantNormal := spritesheet.NormalAtlasPath(doc.File)
	wantDepth := spritesheet.DepthAtlasPath(doc.File)
	if doc.NormalAtlas != wantNormal {
		t.Fatalf("doc.NormalAtlas = %q, want %q", doc.NormalAtlas, wantNormal)
	}
	if doc.DepthAtlas != wantDepth {
		t.Fatalf("doc.DepthAtlas = %q, want %q", doc.DepthAtlas, wantDepth)
	}
	var tp struct {
		Meta struct {
			NormalAtlas string `json:"normalAtlas"`
			DepthAtlas  string `json:"depthAtlas"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(atlasData, &tp); err != nil {
		t.Fatalf("unmarshal texturepacker atlas: %v", err)
	}
	if tp.Meta.NormalAtlas != filepath.Base(wantNormal) || tp.Meta.DepthAtlas != filepath.Base(wantDepth) {
		t.Fatalf("texturepacker meta normalAtlas=%q depthAtlas=%q, want %q %q", tp.Meta.NormalAtlas, tp.Meta.DepthAtlas, filepath.Base(wantNormal), filepath.Base(wantDepth))
	}

	beauty := decodeRGBAFile(t, doc.File)
	normal := decodeRGBAFile(t, doc.NormalAtlas)
	depth := decodeRGBAFile(t, doc.DepthAtlas)
	assertAlphaAligned(t, "normal", beauty, normal)
	assertAlphaAligned(t, "depth", beauty, depth)

	// Check that normal map has varied camera-space normals and depth map has non-uniform depth values.
	normalColors := map[[3]uint8]bool{}
	depthVals := map[uint8]bool{}
	for y := range normal.Bounds().Dy() {
		for x := range normal.Bounds().Dx() {
			nc := normal.RGBAAt(x, y)
			if nc.A == 255 {
				normalColors[[3]uint8{nc.R, nc.G, nc.B}] = true
			}
			dc := depth.RGBAAt(x, y)
			if dc.A == 255 {
				depthVals[dc.R] = true
			}
		}
	}
	if len(normalColors) < 4 {
		t.Errorf("expected varied normal colors on opaque pixels, got only %d distinct colors", len(normalColors))
	}
	if len(depthVals) < 4 {
		t.Errorf("expected varied depth values on opaque pixels, got only %d distinct values", len(depthVals))
	}

	// 2. Determinism: second CPU run produces bit-exact identical beauty, normal and depth PNGs.
	doc2, png2, _ := clitest4.BakeAtlas(t, dir, "comp2", "-size", "32x32", "-dirs", "4", "-normal-map", "-depth-map", scenePath)
	png1, _ := os.ReadFile(doc.File)
	norm1, _ := os.ReadFile(doc.NormalAtlas)
	norm2, _ := os.ReadFile(doc2.NormalAtlas)
	dep1, _ := os.ReadFile(doc.DepthAtlas)
	dep2, _ := os.ReadFile(doc2.DepthAtlas)
	if !bytes.Equal(png1, png2) || !bytes.Equal(norm1, norm2) || !bytes.Equal(dep1, dep2) {
		t.Fatal("companion normal/depth sprite baking is not bit-exact deterministic under -device cpu")
	}

	// 3. Trimmed + POT packing keeps companion normal & depth atlases pixel-aligned with beauty, and Kiln atlas format records paths.
	docTrim, _, kilnData := clitest4.BakeAtlas(t, dir, "comp_trim", "-size", "32x32", "-dirs", "4", "-trim", "-pow2", "-normal-map", "-depth-map", "-atlas-format", "kiln", scenePath)
	var ka spritesheet.Atlas
	if err := json.Unmarshal(kilnData, &ka); err != nil {
		t.Fatalf("unmarshal kiln atlas: %v", err)
	}
	if ka.NormalAtlas != filepath.Base(docTrim.NormalAtlas) || ka.DepthAtlas != filepath.Base(docTrim.DepthAtlas) {
		t.Fatalf("kiln atlas normalAtlas=%q depthAtlas=%q", ka.NormalAtlas, ka.DepthAtlas)
	}
	assertAlphaAligned(t, "trimmed-normal", decodeRGBAFile(t, docTrim.File), decodeRGBAFile(t, docTrim.NormalAtlas))
	assertAlphaAligned(t, "trimmed-depth", decodeRGBAFile(t, docTrim.File), decodeRGBAFile(t, docTrim.DepthAtlas))
}

func TestSpriteOctahedralImpostor(t *testing.T) {
	dir, scenePath, _ := clitest4.NewCharacter(t)

	// Hemisphere 4x4 octahedral impostor with companion normal and depth maps.
	docHemi, _, atlasHemi := clitest4.BakeAtlas(t, dir, "imp_hemi", "-size", "24x24", "-impostor", "4", "-impostor-mode", "hemi", "-normal-map", "-depth-map", "-atlas-format", "kiln", scenePath)
	if docHemi.Width != 96 || docHemi.Height != 96 {
		t.Fatalf("hemi impostor size = %dx%d, want 96x96", docHemi.Width, docHemi.Height)
	}
	if docHemi.Frames != 16 || docHemi.Directions != 16 {
		t.Fatalf("hemi impostor frames=%d directions=%d, want 16/16", docHemi.Frames, docHemi.Directions)
	}
	if docHemi.Impostor == nil {
		t.Fatal("docHemi.Impostor is nil")
	}
	if docHemi.Impostor.Grid != 4 || docHemi.Impostor.Mode != "hemi" || docHemi.Impostor.BoundingRadius <= 0 || len(docHemi.Impostor.Directions) != 16 {
		t.Fatalf("unexpected hemi impostor metadata: %+v", docHemi.Impostor)
	}
	for i, d := range docHemi.Impostor.Directions {
		l := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
		if math.Abs(l-1) > 1e-4 {
			t.Errorf("hemi dir[%d] = %v not unit (len=%v)", i, d, l)
		}
		if d[1] < -1e-5 {
			t.Errorf("hemi dir[%d] = %v has negative Y", i, d)
		}
	}
	var ka spritesheet.Atlas
	if err := json.Unmarshal(atlasHemi, &ka); err != nil {
		t.Fatalf("unmarshal kiln impostor atlas: %v", err)
	}
	if ka.Impostor == nil || ka.Impostor.Grid != 4 || len(ka.Frames) != 16 || ka.Frames[0].Name != "oct_00_00" || ka.Frames[15].Name != "oct_03_03" {
		t.Fatalf("unexpected kiln impostor atlas: impostor=%+v frames=%d", ka.Impostor, len(ka.Frames))
	}
	assertAlphaAligned(t, "impostor-normal", decodeRGBAFile(t, docHemi.File), decodeRGBAFile(t, docHemi.NormalAtlas))
	assertAlphaAligned(t, "impostor-depth", decodeRGBAFile(t, docHemi.File), decodeRGBAFile(t, docHemi.DepthAtlas))

	// Full-sphere 4x4 octahedral impostor in default TexturePacker format.
	docFull, _, atlasFull := clitest4.BakeAtlas(t, dir, "imp_full", "-size", "24x24", "-impostor", "4", "-impostor-mode", "full", scenePath)
	if docFull.Impostor == nil || docFull.Impostor.Mode != "full" || len(docFull.Impostor.Directions) != 16 {
		t.Fatalf("unexpected full impostor metadata: %+v", docFull.Impostor)
	}
	hasPosY, hasNegY := false, false
	for _, d := range docFull.Impostor.Directions {
		if d[1] > 0.1 {
			hasPosY = true
		}
		if d[1] < -0.1 {
			hasNegY = true
		}
	}
	if !hasPosY || !hasNegY {
		t.Fatalf("full impostor directions should span both hemispheres: posY=%v negY=%v", hasPosY, hasNegY)
	}
	var tp struct {
		Meta struct {
			Impostor *spritesheet.ImpostorInfo `json:"impostor"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(atlasFull, &tp); err != nil {
		t.Fatalf("unmarshal texturepacker impostor atlas: %v", err)
	}
	if tp.Meta.Impostor == nil || tp.Meta.Impostor.Grid != 4 || tp.Meta.Impostor.Mode != "full" {
		t.Fatalf("texturepacker meta.impostor = %+v, want grid=4 mode=full", tp.Meta.Impostor)
	}

	// Determinism check for impostor mode under -device cpu.
	docHemi2, pngHemi2, _ := clitest4.BakeAtlas(t, dir, "imp_hemi2", "-size", "24x24", "-impostor", "4", "-impostor-mode", "hemi", "-normal-map", "-depth-map", "-atlas-format", "kiln", scenePath)
	pngHemi1, _ := os.ReadFile(docHemi.File)
	if !bytes.Equal(pngHemi1, pngHemi2) || docHemi.PixelSHA256 != docHemi2.PixelSHA256 {
		t.Fatal("octahedral impostor baking is not bit-exact deterministic under -device cpu")
	}

	// Validation errors.
	badCases := [][]string{
		{"sprite", "-impostor", "1", scenePath},
		{"sprite", "-impostor", "64", scenePath},
		{"sprite", "-impostor", "4", "-impostor-mode", "cube", scenePath},
		{"sprite", "-impostor", "4", "-trim", scenePath},
		{"sprite", "-impostor", "4", "-mirror", scenePath},
		{"sprite", "-impostor", "4", "-ortho=false", scenePath},
	}
	for _, args := range badCases {
		code, _, _ := clitest1.RunCapture(t, append(args, "-device", "cpu", "-o", filepath.Join(dir, "bad.png"))...)
		if code != clicore.ExitUsage {
			t.Errorf("args %v: exit = %d, want ExitUsage (%d)", args, code, clicore.ExitUsage)
		}
	}
}
