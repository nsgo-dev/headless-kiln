package cli

import (
	"image"
	"image/color"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
)

// writeCADReferencePNG rasterizes a compiled CAD assembly into a black-on-white orthographic PNG
// at the exact view, size, scale and anchor so self-comparison achieves IoU == 1.0.
func writeCADReferencePNG(t *testing.T, path string, asm *cadcompile.CompiledAssembly, view string, w, h int, mpp float64, anchorPx [2]float64, anchorPt math3d.Vec3) {
	t.Helper()
	cam, err := scenecore6.ReferenceCamera(view, w, h, mpp, anchorPx, anchorPt, asm.AABB())
	if err != nil {
		t.Fatal(err)
	}
	bits, _, _ := asm.Silhouette(cam, w, h)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{R: 255, G: 255, B: 255, A: 255}
			if bits[y*w+x] {
				c = color.RGBA{R: 28, G: 32, B: 40, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	if err := writePNGFile(path, img); err != nil {
		t.Fatal(err)
	}
}

func compileTestCAD(t *testing.T, file, src string) *cadcompile.CompiledAssembly {
	t.Helper()
	doc, ds := cadcore.Parse(file, []byte(src))
	if len(ds) > 0 {
		t.Fatalf("parse %s: %v", file, ds)
	}
	asm, ds := cadcompile.Compile(doc)
	if len(ds) > 0 {
		t.Fatalf("compile %s: %v", file, ds)
	}
	return asm
}

func TestCompareCADSelfMatchPartAttributionAndDirectFlags(t *testing.T) {
	dir := t.TempDir()
	baseYAML := `version: 1
name: pedestal
units: mm
params:
  baseW: 100
  baseH: 40
  baseD: 80
  towerW: 40
  towerH: 60
  towerD: 40
parts:
  - name: base
    primitive: box
    size: [baseW, baseH, baseD]
    move: [0, baseH / 2, 0]
  - name: tower
    primitive: box
    size: [towerW, towerH, towerD]
    move: [0, baseH + towerH / 2, 0]
`
	cadPath := writeTestFile(t, filepath.Join(dir, "pedestal.cad.yaml"), baseYAML)
	asm := compileTestCAD(t, cadPath, baseYAML)

	const w, h = 160, 160
	const mpp = 0.001 // 1 mm/px
	anchorPx := [2]float64{80, 140}
	anchorPt := math3d.Vec3{X: 0, Y: 0, Z: 0}

	frontPNG := filepath.Join(dir, "front.png")
	rightPNG := filepath.Join(dir, "right.png")
	writeCADReferencePNG(t, frontPNG, asm, scenecore4.ViewFront, w, h, mpp, anchorPx, anchorPt)
	writeCADReferencePNG(t, rightPNG, asm, scenecore4.ViewRight, w, h, mpp, anchorPx, anchorPt)

	refPath := writeTestFile(t, filepath.Join(dir, "pedestal.reference.yaml"), `version: 1
views:
  - view: front
    image: front.png
    metresPerPixel: 0.001
    anchor: {pixel: [80, 140]}
  - view: right
    image: right.png
    metresPerPixel: 0.001
    anchor: {pixel: [80, 140]}
`)

	// 1. Reference YAML self-match -> IoU >= 0.99 and deterministic PixelSHA256.
	out1 := filepath.Join(dir, "cmp1.png")
	code, doc1, stderr := runCompare(t, cadPath, refPath, "-o", out1)
	if code != ExitOK || !doc1.OK {
		t.Fatalf("compare cad ref: exit %d stderr=%s doc=%+v", code, stderr, doc1)
	}
	if len(doc1.Views) != 2 {
		t.Fatalf("views=%d, want 2", len(doc1.Views))
	}
	for _, v := range doc1.Views {
		if v.IoU < 0.99 || len(v.Regions) != 0 {
			t.Errorf("self-match view %s: iou=%v regions=%+v", v.View, v.IoU, v.Regions)
		}
	}
	out2 := filepath.Join(dir, "cmp2.png")
	code, doc2, _ := runCompare(t, cadPath, refPath, "-o", out2)
	if code != ExitOK || doc2.PixelSHA256 != doc1.PixelSHA256 {
		t.Errorf("determinism: sha1=%s sha2=%s", doc1.PixelSHA256, doc2.PixelSHA256)
	}

	// 2. Direct -ref-front / -ref-side flags without *.reference.yaml -> IoU >= 0.99.
	outDirect := filepath.Join(dir, "cmp-direct.png")
	code, docD, stderr := runCompare(t, cadPath, "-ref-front", frontPNG, "-ref-side", rightPNG, "-o", outDirect)
	if code != ExitOK || !docD.OK {
		t.Fatalf("compare cad direct: exit %d stderr=%s doc=%+v", code, stderr, docD)
	}
	if len(docD.Views) != 2 || docD.Views[0].View != "front" || docD.Views[1].View != "right" {
		t.Fatalf("direct views: %+v", docD.Views)
	}
	for _, v := range docD.Views {
		if v.IoU < 0.99 || v.MetresPerPixel <= 0 {
			t.Errorf("direct self-match view %s: iou=%v mpp=%v", v.View, v.IoU, v.MetresPerPixel)
		}
	}

	// 3. Perturb towerH from 60 -> 80 -> IoU drops and over region attributes to "tower".
	tallYAML := `version: 1
name: pedestal
units: mm
params:
  baseW: 100
  baseH: 40
  baseD: 80
  towerW: 40
  towerH: 80
  towerD: 40
parts:
  - name: base
    primitive: box
    size: [baseW, baseH, baseD]
    move: [0, baseH / 2, 0]
  - name: tower
    primitive: box
    size: [towerW, towerH, towerD]
    move: [0, baseH + towerH / 2, 0]
`
	tallPath := writeTestFile(t, filepath.Join(dir, "tall.cad.yaml"), tallYAML)
	code, docTall, stderr := runCompare(t, tallPath, refPath, "-o", filepath.Join(dir, "cmp-tall.png"))
	if code != ExitOK || !docTall.OK {
		t.Fatalf("compare tall: exit %d stderr=%s", code, stderr)
	}
	for _, v := range docTall.Views {
		if v.IoU >= 0.95 {
			t.Errorf("expected IoU drop on tall tower in %s, got %v", v.View, v.IoU)
		}
		if len(v.Regions) == 0 {
			t.Fatalf("expected over region in %s", v.View)
		}
		r := v.Regions[0]
		if r.Kind != "over" || r.Part == nil || r.Part.Object != "tower" || r.Part.Point == nil {
			t.Errorf("view %s region %+v: want over attributed to tower with point", v.View, r)
		}
	}

	// 4. Direct -ref-front with -ref-height pins physical scale so tall tower is still detected as over.
	code, docPin, stderr := runCompare(t, tallPath, "-ref-front", frontPNG, "-ref-height", "0.10", "-o", filepath.Join(dir, "cmp-pin.png"))
	if code != ExitOK || !docPin.OK {
		t.Fatalf("compare pinned: exit %d stderr=%s", code, stderr)
	}
	if docPin.Views[0].IoU >= 0.95 || len(docPin.Views[0].Regions) == 0 || docPin.Views[0].Regions[0].Part == nil || docPin.Views[0].Regions[0].Part.Object != "tower" {
		t.Errorf("pinned direct compare: %+v", docPin.Views[0])
	}

	// 5. Usage errors for direct ref flags.
	code, _, stderr = runCompare(t, cadPath, "-ref-right", rightPNG, "-ref-side", rightPNG)
	if code != ExitUsage {
		t.Errorf("both -ref-right and -ref-side: exit %d stderr=%s", code, stderr)
	}
	code, _, stderr = runCompare(t, cadPath, refPath, "-ref-front", frontPNG)
	if code != ExitUsage {
		t.Errorf("both refPath and -ref-front: exit %d stderr=%s", code, stderr)
	}
}

func TestCompareStandaloneGLBAndAssembly(t *testing.T) {
	dir := t.TempDir()
	cadYAML := `version: 1
name: unit
units: m
parts:
  - name: base
    primitive: box
    size: [0.8, 0.3, 0.6]
    move: [0, 0.15, 0]
  - name: cap
    primitive: box
    size: [0.4, 0.5, 0.4]
    move: [0, 0.55, 0]
`
	cadPath := writeTestFile(t, filepath.Join(dir, "unit.cad.yaml"), cadYAML)
	asm := compileTestCAD(t, cadPath, cadYAML)

	// Export to .glb via kiln cad.
	glbPath := filepath.Join(dir, "unit.glb")
	code, stdout, stderr := runApp(t, nil, "cad", cadPath, "-o", glbPath, "-json")
	if code != ExitOK {
		t.Fatalf("kiln cad export: exit %d stderr=%s stdout=%s", code, stderr, stdout)
	}

	const w, h = 128, 128
	const mpp = 0.01
	frontPNG := filepath.Join(dir, "front.png")
	rightPNG := filepath.Join(dir, "right.png")
	writeCADReferencePNG(t, frontPNG, asm, scenecore4.ViewFront, w, h, mpp, [2]float64{64, 110}, math3d.Vec3{})
	writeCADReferencePNG(t, rightPNG, asm, scenecore4.ViewRight, w, h, mpp, [2]float64{64, 110}, math3d.Vec3{})

	// 1. Standalone .glb with direct -ref-front / -ref-side flags.
	code, docGLB, stderr := runCompare(t, glbPath, "-ref-front", frontPNG, "-ref-side", rightPNG, "-o", filepath.Join(dir, "glb-cmp.png"))
	if code != ExitOK || !docGLB.OK {
		t.Fatalf("compare glb: exit %d stderr=%s doc=%+v", code, stderr, docGLB)
	}
	for _, v := range docGLB.Views {
		if v.IoU < 0.97 {
			t.Errorf("glb self-match %s: iou=%v", v.View, v.IoU)
		}
	}

	// 2. Hybrid *.assembly.yaml combining two separate CAD parts ("lower" and "upper"), perturbed upper -> attributes to "upper".
	lowerPath := writeTestFile(t, filepath.Join(dir, "lower.cad.yaml"), `version: 1
units: m
parts:
  - name: block
    primitive: box
    size: [0.8, 0.3, 0.6]
    move: [0, 0.15, 0]
`)
	upperPath := writeTestFile(t, filepath.Join(dir, "upper.cad.yaml"), `version: 1
units: m
parts:
  - name: block
    primitive: box
    size: [0.4, 0.7, 0.4]
    move: [0, 0.65, 0]
`)
	asmPath := writeTestFile(t, filepath.Join(dir, "hybrid.assembly.yaml"), `version: 1
name: hybrid
parts:
  - id: lower
    cad: lower.cad.yaml
  - id: upper
    cad: upper.cad.yaml
`)
	refPath := writeTestFile(t, filepath.Join(dir, "unit.reference.yaml"), `version: 1
views:
  - view: front
    image: front.png
    metresPerPixel: 0.01
    anchor: {pixel: [64, 110]}
`)
	_ = lowerPath
	_ = upperPath
	code, docAsm, stderr := runCompare(t, asmPath, refPath, "-o", filepath.Join(dir, "asm-cmp.png"))
	if code != ExitOK || !docAsm.OK {
		t.Fatalf("compare assembly: exit %d stderr=%s doc=%+v", code, stderr, docAsm)
	}
	v := docAsm.Views[0]
	if v.IoU >= 0.95 || len(v.Regions) == 0 {
		t.Fatalf("expected over region on tall assembly upper part: %+v", v)
	}
	if v.Regions[0].Kind != "over" || v.Regions[0].Part == nil || v.Regions[0].Part.Object != "upper" {
		t.Errorf("assembly attribution: got %+v, want over attributed to upper", v.Regions[0])
	}

	// 3. Standalone .obj export also compares cleanly.
	objPath := filepath.Join(dir, "unit.obj")
	code, _, stderr = runApp(t, nil, "cad", cadPath, "-o", objPath, "-json")
	if code != ExitOK {
		t.Fatalf("kiln cad obj export: exit %d stderr=%s", code, stderr)
	}
	code, docOBJ, stderr := runCompare(t, objPath, "-ref-front", frontPNG, "-o", filepath.Join(dir, "obj-cmp.png"))
	if code != ExitOK || !docOBJ.OK || docOBJ.Views[0].IoU < 0.97 {
		t.Errorf("compare obj: exit %d stderr=%s views=%+v", code, stderr, docOBJ.Views)
	}
}
