package cmde

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spriteextrude"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

// extrudeImageArgs are the flags kiln extrude -image reads, with whether the ones whose image default differs were set.
type extrudeImageArgs struct {
	path, style, pivot, axis, color, emissive, out string
	cutoff, pixelSize, size, tolerance             float64
	depth, bevel, metallic, roughness              float64
	bevelSteps                                     int
	depthSet, bevelSet, colorSet                   bool
	metallicSet, roughnessSet, asJSON              bool
}

func runExtrudeImage(a *clikit.IO, f extrudeImageArgs) error {
	if f.style != spriteextrude.StylePixel && f.style != spriteextrude.StyleSmooth {
		return clikit.Usagef("-style must be %s or %s, got %q", spriteextrude.StylePixel, spriteextrude.StyleSmooth, f.style)
	}
	if !(f.cutoff > 0 && f.cutoff <= 1) {
		return clikit.Usagef("-alpha-cutoff must be above 0 and at most 1, got %v", f.cutoff)
	}
	if !(f.pixelSize > 0) || math.IsInf(f.pixelSize, 0) {
		return clikit.Usagef("-pixel-size must be > 0, got %v", f.pixelSize)
	}
	if !(f.size >= 0) || math.IsInf(f.size, 0) {
		return clikit.Usagef("-size must be > 0, got %v", f.size)
	}
	if !(f.tolerance >= 0) || math.IsInf(f.tolerance, 0) {
		return clikit.Usagef("-tolerance must be >= 0, got %v", f.tolerance)
	}
	if f.style == spriteextrude.StylePixel && f.bevelSet && f.bevel > 0 {
		return clikit.Usagef("-bevel needs -style smooth; the pixel style keeps square edges")
	}
	pv, err := spriteextrude.ParsePivot(f.pivot)
	if err != nil {
		return clikit.Usagef("-%v", err)
	}
	file, err := os.Open(f.path)
	if err != nil {
		return clikit.Usagef("-image: %v", err)
	}
	img, _, err := image.Decode(file)
	file.Close()
	if err != nil {
		return clikit.Usagef("-image %s: %v", f.path, err)
	}

	opts := spriteextrude.Options{
		Name:        filepath.Base(f.path),
		Style:       f.style,
		AlphaCutoff: f.cutoff,
		PixelSize:   f.pixelSize,
		Pivot:       pv,
		Tolerance:   f.tolerance,
		BevelSteps:  f.bevelSteps,
		Axis:        f.axis,
	}
	if f.size > 0 {
		b := img.Bounds()
		opts.PixelSize = f.size / float64(max(b.Dx(), b.Dy(), 1))
	}
	if f.depthSet {
		opts.Depth = f.depth
	}
	if f.bevelSet {
		opts.Bevel = f.bevel
	}
	mat := spriteextrude.Material{BaseColor: [3]float32{1, 1, 1}, Roughness: 0.8}
	if f.colorSet {
		if mat.BaseColor, err = authorglb.ParseExtrude2DColor(f.color); err != nil {
			return clikit.Usagef("%v", err)
		}
	}
	if f.emissive != "" {
		if mat.Emissive, err = authorglb.ParseExtrude2DColor(f.emissive); err != nil {
			return clikit.Usagef("%v", err)
		}
	}
	if f.metallicSet {
		mat.Metallic = float32(f.metallic)
	}
	if f.roughnessSet {
		mat.Roughness = float32(f.roughness)
	}

	built, rep, err := spriteextrude.Build(img, opts, mat)
	if err != nil {
		return clikit.Usagef("-image %s: %v", f.path, err)
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.out), 0o755); err != nil {
		return err
	}
	if err := mediaexr.WriteFile(f.out, glbBytes); err != nil {
		return err
	}
	doc := extrudeResult{
		Result: clikit.Result{Version: clikit.JSONVersion, Command: "extrude", Diagnostics: []diag.Diagnostic{}},
		File:   f.out,
		Bytes:  len(glbBytes),
		Sprite: &rep,
	}
	return a.FinishReport(f.asJSON, &doc, &doc.Result, func(w io.Writer) {
		fmt.Fprintf(w, "extruded %s (%s, %dx%d px, %d opaque, %.4fm per pixel, depth %.4fm, %d verts, %d tris) -> %s (%d bytes)\n",
			rep.Image, rep.Style, rep.Width, rep.Height, rep.OpaquePixels, rep.PixelSize, rep.Depth, rep.Vertices, rep.Triangles, f.out, len(glbBytes))
	})
}
