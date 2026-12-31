package clitexpack

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

// referenceCols is how many tiles each view of a -ref reference takes: the concept, the model through the same camera, and the silhouettes over each other.
const referenceCols = 3

// referenceWorst is how many regions of each view the text output names; the document lists them all.
const referenceWorst = 3

// referenceSheet is a -ref reference held against a model.
type referenceSheet struct {
	Views  []clibakemaps.CompareView
	Tiles  []*image.RGBA
	Labels []string
	// Shown are the orthographic views the rows already show.
	Shown map[string]bool
}

// compareModel opens the model at path for its silhouettes: a sculpt and a CAD file by their exact shapes, a sculpt with separate shells by its mesh when fast is set, and anything else as sc draws it, with the preview rasterizer when fast is set.
func compareModel(path, target string, vars clicore.ModelVars, sc *sceneclothedit1.Scene, fast bool) (clibakemaps.CompareModel, []diag.Diagnostic, error) {
	switch {
	case clibakemaps.IsSculptFile(path) && target == "":
		// Its findings are the sculpt's own, which the sheet reports already.
		m, ds, err := clibakemaps.LoadSculptModelVars(path, vars.SceneVars())
		sm, ok := m.(*clibakemaps.SculptModel)
		if !ok {
			return m, ds, err
		}
		if fast {
			return sm.OverMesh(path, sc)
		}
		return sm, nil, nil
	case clicore.IsCADFile(path):
		m, ds, err := clibakemaps.LoadCADModel(path, target, vars.Params)
		if m != nil {
			ds = nil
		}
		return m, ds, err
	}
	m, ds, err := clibakemaps.NewSceneCompareModel(path, sc, target, nil)
	if sm, ok := m.(*clibakemaps.SceneModel); ok {
		sm.Fast = fast
	}
	return m, ds, err
}

// referenceRows compares the model at path, drawn as sc, with the views of the reference file ref and draws a row of tile-sized pictures for each.
func referenceRows(path, target, ref string, vars clicore.ModelVars, sc *sceneclothedit1.Scene, shading string, fast bool, tile clicore.Size) (*referenceSheet, []diag.Diagnostic, error) {
	if ext := strings.ToLower(filepath.Ext(ref)); ext != ".yaml" && ext != ".yml" {
		return nil, nil, clicore.Usagef("-ref takes a *.reference.yaml file, got %s: kiln reference writes one from a concept image", ref)
	}
	src, views, ds, err := clibakemaps.LoadReference(ref)
	if err != nil || views == nil || diag.HasErrors(ds) {
		return nil, ds, err
	}
	if target != "" {
		src.Subject = fmt.Sprintf("%q", target)
	}
	m, mds, err := compareModel(path, target, vars, sc, fast)
	ds = append(ds, mds...)
	if err != nil || m == nil {
		return nil, ds, err
	}
	defer m.Close()
	src.Paint = func() (*sceneclothedit1.Scene, []diag.Diagnostic, error) { return sc, nil, nil }
	src.WholeScene = target == "" && strings.Contains(path, ".scene.")
	cmps, cds, err := clibakemaps.CompareReference(m, views, src)
	ds = append(ds, cds...)
	if err != nil {
		return nil, ds, err
	}
	if renderlookdev.ValidateFastShading(shading) != nil {
		shading = rendercore.ShadingLit
	}
	out := &referenceSheet{Views: []clibakemaps.CompareView{}, Shown: map[string]bool{}}
	for _, c := range cmps {
		rect := c.Reference.Rect
		w, h := fitTile(rect.Dx(), rect.Dy(), tile)
		img, _, err := renderanime.FastPreview(sc.Built, c.Cam, renderlookdev.FastPreviewOptions{W: w, H: h, Shading: shading})
		if img == nil {
			return nil, ds, fmt.Errorf("reference view %s: %w", c.View.View, err)
		}
		concept := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
		draw.Draw(concept, concept.Rect, image.NewUniform(color.White), image.Point{}, draw.Src)
		// The colour image says more than the image, which may be a bare mask; without it the image does.
		colour, _ := clibakemaps.ReferenceColor(ref, src.Data, c.Reference)
		if colour != nil {
			draw.Draw(concept, concept.Rect, colour, colour.Bounds().Min, draw.Over)
		} else {
			draw.Draw(concept, concept.Rect, c.Reference.Img, rect.Min, draw.Over)
		}
		// The regions are numbered after the overlay is scaled, so the numbers stay legible.
		plain := *c.Masks
		plain.Regions = nil
		over := centreTile(resizeTo(mediacore.DrawSilhouetteOverlay(c.Reference.Img, rect, c.Mask, c.Reference.Mask, &plain), w, h), tile)
		for i, r := range c.Masks.Regions {
			at := image.Pt((tile.W-w)/2+r.Deepest.X*w/rect.Dx()-6, (tile.H-h)/2+r.Deepest.Y*h/rect.Dy()-8)
			mediacore.DrawLabel(over, image.Pt(min(max(at.X, 0), tile.W-24), min(max(at.Y, 0), tile.H-20)), fmt.Sprint(i+1), 2, color.RGBA{R: 255, G: 255, B: 255, A: 255}, color.RGBA{R: 28, G: 32, B: 36, A: 255})
		}
		name := strings.ToUpper(c.View.View)
		seen, model := centreTile(resizeTo(concept, w, h), tile), centreTile(img, tile)
		if cc := c.View.Colors; cc != nil {
			at := image.Rect(0, 0, w, h).Add(image.Pt((tile.W-w)/2, (tile.H-h)/2))
			clibakemaps.LabelColors(seen, at, rect.Dx(), rect.Dy(), cc.Regions)
			clibakemaps.LabelColors(model, at, rect.Dx(), rect.Dy(), cc.Regions)
		}
		out.Tiles = append(out.Tiles, seen, model, over)
		out.Labels = append(out.Labels, name+" REF", name, fmt.Sprintf("IOU %.2f", c.Masks.IoU))
		out.Views = append(out.Views, c.View)
		out.Shown[c.View.View] = true
	}
	return out, ds, nil
}

// fitTile is the largest size of w:h's proportions inside tile.
func fitTile(w, h int, tile clicore.Size) (int, int) {
	if w*tile.H > h*tile.W {
		return tile.W, max(1, h*tile.W/w)
	}
	return max(1, w*tile.H/h), tile.H
}

func resizeTo(img image.Image, w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Rect, mediatexpack.ResizeTextureNRGBA(img, w, h), image.Point{}, draw.Src)
	return out
}

// centreTile centres img, no larger than tile, on a tile of the sheet's own colour.
func centreTile(img *image.RGBA, tile clicore.Size) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, tile.W, tile.H))
	draw.Draw(out, out.Rect, image.NewUniform(color.RGBA{R: 16, G: 18, B: 24, A: 255}), image.Point{}, draw.Src)
	at := image.Pt((tile.W-img.Rect.Dx())/2, (tile.H-img.Rect.Dy())/2)
	draw.Draw(out, img.Rect.Sub(img.Rect.Min).Add(at), img, img.Rect.Min, draw.Src)
	return out
}

// regionLine says where the model leaves the reference in one region and what it is part of there: the region's number on the sheet, how deep it is, its place, and the part or the primitive with its line.
func regionLine(r clibakemaps.CompareRegion) string {
	side := "sticks out"
	if r.Kind == mediacore.RegionUnder {
		side = "falls short"
	}
	var at []string
	for _, a := range clicore.SortedKeys(r.Centroid) {
		at = append(at, fmt.Sprintf("%s %.3g", a, r.Centroid[a]))
	}
	s := fmt.Sprintf("  %d: %s %.3g m around %s", r.ID, side, r.Depth, strings.Join(at, ", "))
	if p := r.Part; p != nil {
		switch {
		case p.Object != "":
			s += ", at " + p.Object
		case len(p.Primitives) > 0:
			s += fmt.Sprintf(", at %s, line %d", p.Primitives[0].Path, p.Primitives[0].Line)
		}
	}
	return s
}
