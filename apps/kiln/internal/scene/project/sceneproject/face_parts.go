package sceneproject

import (
	"errors"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/faceart"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/toon/scenetoonmaterial"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// AddFaceParts replaces the model's face with the parts design's: a head template fitted to the model's head, its eyes, lashes, brows and mouth drawn from the concept's front view, concept, as meshes of their own on a crisp atlas, moved by the shapes of sets on themselves alone; blush paints the concept's blush on the skin. The model's hair and body stay; the face triangles the template covers go.
func AddFaceParts(b *scenemodel.Built, concept image.Image, sets []string, blush bool) ([]scenecore3.AddedShape, *sceneface.FacePartsReport, error) {
	f, err := fitFaceKit(b, concept, blush)
	if err != nil {
		return nil, nil, err
	}
	m, r, cf, fr, kit, rep, chin, hairline, faceIdx, hairIdx, skin := f.M, f.R, f.Cf, f.Fr, f.Kit, f.Rep, f.Chin, f.Hairline, f.FaceIdx, f.HairIdx, f.Skin
	rest := make([][]faceart.V3, len(kit.Parts))
	for i, p := range kit.Parts {
		rest[i] = p.Pos
	}
	boxes := [][4]float64{sceneface.EyeRegion(cf, fr), sceneface.MouthRegion(cf, fr)}
	for i := range m.Parts {
		switch i {
		case faceIdx:
			rep.Removed += sceneface.RemoveCoveredFace(m.Parts[i], m.World[i], kit.Head, chin, boxes, true)
			if sceneassembly.HasTemplateBody(b) {
				rep.Removed += sceneface.RemoveUnderChin(m.Parts[i], m.World[i], kit.Head, chin)
			}
		case hairIdx:
			rep.Removed += sceneface.RemoveStrayHair(m.Parts[i], m.World[i], sceneface.PartColor(r, hairIdx), kit.Head.Spec.Origin, boxes[0])
		default:
			// The model's split into parts by colour may give the face's edges to the skin: what lies on the template's eyes and mouth goes too.
			rep.Removed += sceneface.RemoveCoveredFace(m.Parts[i], m.World[i], kit.Head, chin, boxes, false)
		}
	}
	face := m.Parts[faceIdx].D.Parts[m.Parts[faceIdx].Pi].Material
	// The skin colour is read before the face's triangles go, from the raster drawn with them.
	parts, err := sceneface.AddFacePartsDrawable(b, kit, skin, face, r, faceIdx, hairIdx, hairline, boxes)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range parts {
		rep.Triangles += len(p.Part.Mesh.Indices) / 3
	}
	rep.Atlas = fmt.Sprintf("%dx%d", faceart.AtlasSize, faceart.AtlasSize)
	shapes := sceneface.FacePartsShapes(kit, rest, parts, sets)
	added, err := sceneface.AddShapeDeltas(b, shapes, true)
	if err != nil {
		return nil, nil, err
	}
	return added, rep, nil
}

// fitFaceKit registers the concept's front view to the model's head and fits the head template to it, leaving b unchanged.
func fitFaceKit(b *scenemodel.Built, concept image.Image, blush bool) (*sceneface.FaceFit, error) {
	cf, err := faceart.Detect(concept)
	if err != nil {
		return nil, fmt.Errorf("face parts: the concept's face: %w", err)
	}
	cf.Symmetrize()
	cf.LowerBrows()
	cf.RoundInnerCorners()
	if !blush {
		cf.BlushR = 0
	}
	m := sceneface.RestFaceMesh(b)
	hf, err := sceneface.PaintedHead(b, m.World)
	if err != nil {
		return nil, fmt.Errorf("face parts: %w", err)
	}
	hgt := hf.Top - hf.Neck
	px := hgt / 720
	half := 0.75 * hgt
	top := hf.Top + 0.02*hgt
	w, h := int(math.Ceil(2*half/px)), int(math.Ceil((top-hf.Neck+sceneface.RasterBelow*hgt)/px))
	r := sceneface.NewFaceRaster(hf.Cx-half, top, px, w, h)
	r.Draw(m, hf.Neck-sceneface.RasterBelow*hgt, top, false)
	faceIdx, hairIdx := sceneface.FrontParts(r, hf)
	if faceIdx < 0 {
		return nil, errors.New("face parts: no surface faces forward between the eyes")
	}
	if hairIdx >= 0 {
		cf.TintBrows(sceneface.PartColor(r, hairIdx))
	}
	// The face alone, wherever the hair hides it, for the head's depth: with the toon look, every part that draws the face's, as a face texture splits the face's front from the rest of it.
	only := &sceneface.FaceMesh{}
	looks := scenetoonmaterial.PartToonLooks(b, nil)
	lookOf := func(dp scenecore3.DrawablePart) string { return looks[dp.D.Parts[dp.Pi].MaterialID].Look.Part }
	for k := range m.Parts {
		if k == faceIdx || lookOf(m.Parts[k]) != "" && lookOf(m.Parts[k]) == lookOf(m.Parts[faceIdx]) {
			only.Parts, only.World, only.Normals = append(only.Parts, m.Parts[k]), append(only.World, m.World[k]), append(only.Normals, m.Normals[k])
		}
	}
	rf := sceneface.NewFaceRaster(r.X0, r.Y0, px, w, h)
	rf.Draw(only, hf.Neck-sceneface.RasterBelow*hgt, top, false)
	rep := &sceneface.FacePartsReport{}
	fr, iou, err := registerConceptHead(r, rf, concept, cf, hf)
	if err != nil {
		return nil, err
	}
	// The silhouettes place the face's height and size; across, the eyes straddle the head joint, as on any character built facing front, however the hair falls to one side.
	mid := (fr.World(cf.Eyes[0].Center())[0] + fr.World(cf.Eyes[1].Center())[0]) / 2
	fr.A[2] += hf.Cx - mid
	rep.Frame, rep.IoU = fr.A, scenecore3.Round4Topo(iou)
	shape, chin, crown, hairline, err := sceneface.MeasureHeadShape(r, rf, fr, cf, hf)
	if err != nil {
		return nil, err
	}
	rep.Chin, rep.Crown, rep.Hairline = scenelod.R6s(chin), scenelod.R6s(crown), scenelod.R6s(hairline)
	// The eyes open wider and taller than the concept's fissures measure: its lash lines, drawn over the lids, take a share of the opening the measure leaves to the skin, and a 3D eye seen at any angle but straight on reads smaller than a drawn one.
	for e := range cf.Eyes {
		cf.Eyes[e].Grow(sceneface.EyeGrowAcross, sceneface.EyeGrowUp)
	}
	kit, err := faceart.NewKit(faceart.KitSpec{Face: cf, Frame: fr, Shape: shape})
	if err != nil {
		return nil, fmt.Errorf("face parts: %w", err)
	}
	if err := kit.Fits(); err != nil {
		return nil, err
	}
	for k, at := range []*[2]float64{&rep.EyeRight, &rep.EyeLeft} {
		c := fr.World(cf.Eyes[k].Center())
		*at = [2]float64{scenelod.R6s(c[0]), scenelod.R6s(c[1])}
	}
	mc := fr.World(cf.Mouth.Center)
	rep.Mouth = [2]float64{scenelod.R6s(mc[0]), scenelod.R6s(mc[1])}
	skin := slices.Clone(kit.Parts[0].Pos)
	if hairIdx >= 0 {
		rep.Conformed = sceneface.ConformUnderHair(skin, kit.Head.Spec.Origin, m.World[hairIdx], m.Parts[hairIdx])
	}
	return &sceneface.FaceFit{M: m, R: r, Cf: cf, Fr: fr, Kit: kit, Rep: rep, Chin: chin, Hairline: hairline, FaceIdx: faceIdx, HairIdx: hairIdx, Skin: skin}, nil
}

// registerConceptHead lines the concept's head, its figure from the top down to its chin, up with the model's seen from the front, and returns the map from concept pixels to the world.
func registerConceptHead(r, rf *sceneface.FaceRaster, concept image.Image, cf *faceart.Face, hf sceneface.HeadFrame) (faceart.Frame, float64, error) {
	mask, _ := mediacore.KeyMask(concept, concept.Bounds(), mediacore.KeyAuto, nil, mediacore.ReferenceBackgroundTolerance)
	mediacore.DropSmallParts(mask, 0.05)
	cb := concept.Bounds()
	cw, ch := cb.Dx(), cb.Dy()
	// The model's chin: down the centre line, where the face's surface steps back to the neck below it.
	col := int((hf.Cx - r.X0) / r.Px)
	chinRow := -1
	for j := r.H - 2; j > 0; j-- {
		at := j*r.W + col
		if rf.Part[at] < 0 || math.IsInf(rf.Depth[at], -1) {
			continue
		}
		if chinRow < 0 {
			chinRow = j
		}
		above := rf.Depth[at-r.W]
		if !math.IsInf(above, -1) && above-rf.Depth[at] > 6*r.Px {
			chinRow = j - 1
			break
		}
	}
	topRow := -1
	for j := 0; j < r.H && topRow < 0; j++ {
		for i := range r.W {
			if r.Part[j*r.W+i] >= 0 {
				topRow = j
				break
			}
		}
	}
	if chinRow <= topRow || topRow < 0 {
		return faceart.Frame{}, 0, errors.New("face parts: no chin on the model's head")
	}
	ctop, cchin := cf.Top.Y, cf.Chin.Y
	s0 := float64(chinRow-topRow) / (cchin - ctop)
	// initial maps a concept pixel into the raster's pixels, its top and chin on the model's.
	initial := func(p faceart.Pt) (float64, float64) {
		return float64(col) + 0.5 + (p.X-cf.Chin.X)*s0, float64(topRow) + (p.Y-ctop)*s0
	}
	model := make([]bool, r.W*r.H)
	img := make([]bool, r.W*r.H)
	for j := topRow; j <= chinRow; j++ {
		for i := range r.W {
			model[j*r.W+i] = r.Part[j*r.W+i] >= 0
			x := int(math.Floor(cf.Chin.X + (float64(i)+0.5-float64(col)-0.5)/s0))
			y := int(math.Floor(ctop + (float64(j)+0.5-float64(topRow))/s0))
			if x >= 0 && y >= 0 && x < cw && y < ch && y <= int(cchin) {
				img[j*r.W+i] = mask.Bits[y*mask.W+x]
			}
		}
	}
	reg, _, iou := registerView(model, img, r.W, r.H, ProjectOptions{}.WithDefaults())
	world := func(p faceart.Pt) faceart.V2 {
		x, y := initial(p)
		mx, my := reg.Inverse(x, y)
		return faceart.V2{r.X0 + mx*r.Px, r.Y0 - my*r.Px}
	}
	o, ex, ey := world(faceart.Pt{}), world(faceart.Pt{X: 1}), world(faceart.Pt{Y: 1})
	return faceart.Frame{A: [6]float64{ex[0] - o[0], ey[0] - o[0], o[0], ex[1] - o[1], ey[1] - o[1], o[1]}}, iou, nil
}
