package clitest1

import (
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// writeCADReferencePNG rasterizes a compiled CAD assembly into a black-on-white orthographic PNG
// at the exact view, size, scale and anchor so self-comparison achieves IoU == 1.0.
func WriteCADReferencePNG(t *testing.T, path string, asm *cadcompile.CompiledAssembly, view string, w, h int, mpp float64, anchorPx [2]float64, anchorPt math3d.Vec3) {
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
	if err := climesh.WritePNGFile(path, img); err != nil {
		t.Fatal(err)
	}
}

func CompileTestCAD(t *testing.T, file, src string) *cadcompile.CompiledAssembly {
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
