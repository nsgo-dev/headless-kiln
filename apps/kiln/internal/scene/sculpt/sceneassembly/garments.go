package sceneassembly

import (
	"image"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/garment"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/garment/scenegarmentfit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenegarments"
)

// outfitIoU compares the outfit with the concept in each view, band by band of height: the top down to the blouse's hem, the sash, the skirt and the boots. In each band the model's clothing is the pixels its pieces show, and the concept's those of its foreground that are not skin, both less what the model's remaining parts (its hair) cover. It returns each band's IoU in the front and back views, and each view's overlay of the whole outfit: grey where both show clothing, red where only the model does and blue where only the concept does.
func OutfitIoU(views []*scenegarmentfit.ConceptView, parts []MvPart, body *basebody.Body, covered []bool, pieces []garment.Piece, m garment.Measures, sk *basebody.Skeleton) (map[string][2]float64, [2]image.Image) {
	bands := []scenegarments.OutfitBand{
		{Name: "top", Lo: m.BlouseHem, Hi: sk.Pos("Neck")[1]},
		{Name: "sash", Lo: m.SashBottom, Hi: m.BlouseHem},
		{Name: "skirt", Lo: m.BootTop + 0.02, Hi: m.SashBottom},
		{Name: "boots", Lo: math.Inf(-1), Hi: m.BootTop + 0.02},
	}
	out := map[string][2]float64{}
	var over [2]image.Image
	tris := scenegarments.OutfitTris(pieces, false)
	for vi, cv := range views {
		r := NewBodyRaster(cv.Fr, cv.W, cv.H, 1)
		r.DrawParts(parts, true)
		for _, t := range tris {
			r.tri(t[0], t[1], t[2], scenegarments.RasterGarment)
		}
		r.DrawBody(body, covered)
		all, allRef := mediacore.NewMask(cv.W, cv.H), mediacore.NewMask(cv.W, cv.H)
		for _, bd := range bands {
			model, ref := mediacore.NewMask(cv.W, cv.H), mediacore.NewMask(cv.W, cv.H)
			for y := range cv.H {
				if _, wy := cv.Fr.World(0, float64(y)+0.5, 1); wy < bd.Lo || wy >= bd.Hi {
					continue
				}
				for x := range cv.W {
					i := y*cv.W + x
					if r.label[i] == scenecore3.RasterCover {
						continue
					}
					model.Bits[i] = r.label[i] == scenegarments.RasterGarment
					ref.Bits[i] = cv.Fg.Bits[i] && !cv.Skin.Bits[i]
					all.Bits[i] = all.Bits[i] || model.Bits[i]
					allRef.Bits[i] = allRef.Bits[i] || ref.Bits[i]
				}
			}
			v := out[bd.Name]
			v[vi] = scenecore3.Round4Topo(mediacore.CompareMasks(model, ref, 1).IoU)
			out[bd.Name] = v
		}
		c := mediacore.CompareMasks(all, allRef, 8)
		over[vi] = mediacore.DrawSilhouetteOverlay(cv.Img, cv.Img.Bounds(), all, allRef, c)
	}
	return out, over
}
