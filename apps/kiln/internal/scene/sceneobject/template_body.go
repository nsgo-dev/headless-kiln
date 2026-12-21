package sceneobject

import (
	"errors"
	"fmt"
	"image"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/garment"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/garment/scenegarmentfit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/garment/scenegarmentref"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenegarments"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneautorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/toon/scenetoonmaterial"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TemplateBodyReport says what AddTemplateBody built.
type TemplateBodyReport struct {
	// AddedChains are the fitted skirt chains appended to the rig report.
	AddedChains []sceneautorig.AutoRigChain `json:"-"`
	// Joints counts the skin's joints, Added those the template body and outfit added.
	Joints int `json:"joints"`
	Added  int `json:"added"`
	// Quads and Triangles count the body's faces once the covered ones are gone; QuadRatio is the share of them that are quads.
	Quads     int     `json:"quads"`
	Triangles int     `json:"triangles"`
	QuadRatio float64 `json:"quadRatio"`
	// Covered counts the quads under opaque clothing the body dropped, Replaced the model's skin triangles the body replaced, and Reweighted the clothing vertices that took the body's weights.
	Covered    int `json:"covered"`
	Replaced   int `json:"replaced"`
	Reweighted int `json:"reweighted"`
	// Hands counts the model's hands the template's replaced, with TemplateHands.
	Hands int `json:"hands,omitempty"`
	// Skin is the body's skin colour, sRGB #rrggbb.
	Skin string `json:"skin"`
	// Fit is how the body's visible skin matches the concept's, when it was fitted.
	Fit *sceneassembly.BodyFitReport `json:"fit,omitempty"`
	// Overlays are the front and back views' skin compared, the model's over the concept's, when the body was fitted.
	Overlays [2]image.Image `json:"-"`
	// Cloth is what rebuilding the model's clothing did, when ClothFrom asked for it.
	Cloth *ClothReport `json:"cloth,omitempty"`
	// Outfit is what the outfit built, when Outfit named pieces.
	Outfit *scenegarments.OutfitReport `json:"outfit,omitempty"`
	// OutfitOverlays are the front and back views' clothing compared with the concept's, as Overlays are, when the outfit was fitted.
	OutfitOverlays [2]image.Image `json:"-"`
}

// AddTemplateBody replaces the rigged model's body with the parts design's template body: a quad ring loft with the full VRM humanoid skeleton below the face, on the rig's landmarks, sized to the concept's visible skin. The model's skin it replaces goes, its clothing stays as shells bound to the body's weights near it, and the body's faces under opaque clothing go too, so no skin shows through. sc must be rigged by AutoRig, its parts named by kiln mesh -toon.
func AddTemplateBody(sc *sceneclothedit1.Scene, o sceneassembly.TemplateBodyOptions) (TemplateBodyReport, error) {
	var rep TemplateBodyReport
	if sc == nil || sc.Built == nil {
		return rep, errors.New("template body: no model")
	}
	b := sc.Built
	var skin *scenemodel.Skin
	var host *scenemodel.Drawable
	for _, d := range b.Drawables {
		if d != nil && d.Skin != nil && d.Node != nil && scenecore4.NodeChainVisible(d.Node) {
			skin, host = d.Skin, d
			break
		}
	}
	if skin == nil {
		return rep, errors.New("template body: the model has no skin; rig it first")
	}
	lm := map[string]basebody.V3{}
	for k, v := range o.Landmarks {
		lm[k] = v
	}
	sk, err := basebody.NewSkeletonFor(o.Template, lm)
	if err != nil {
		return rep, fmt.Errorf("template body: %w", err)
	}
	looks := scenetoonmaterial.PartToonLooks(b, nil)
	var parts []sceneassembly.MvPart
	var skinMat *scenemodel.Material
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || d.Skin != skin {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			name := p.Material.Name
			if tm, ok := looks[p.MaterialID]; ok {
				name = tm.Name
			}
			mp := sceneassembly.MvPart{D: d, Pi: pi, Kind: sceneassembly.ToonPartKind(name)}
			for _, v := range p.Mesh.Positions {
				w := wm.TransformPoint(v)
				mp.World = append(mp.World, [3]float64{float64(w.X), float64(w.Y), float64(w.Z)})
			}
			if mp.Kind == "skin" && skinMat == nil {
				m := p.Material
				skinMat = &m
			}
			parts = append(parts, mp)
		}
	}
	if skinMat == nil {
		return rep, errors.New("template body: the model has no skin part; give it toon parts with kiln mesh -toon first")
	}
	if o.KeepSurface && o.TemplateHands {
		// The template's hands start at the model's own wrists, which the rig's may lie past.
		for _, sfx := range []string{".L", ".R"} {
			if p, ok := sceneassembly.ModelWrist(parts, lm["elbow"+sfx], lm["wrist"+sfx]); ok {
				lm["wrist"+sfx] = p
			}
		}
		if sk, err = basebody.NewSkeletonFor(o.Template, lm); err != nil {
			return rep, fmt.Errorf("template body: %w", err)
		}
	}
	tubes := basebody.Layout(sk)
	var views []*scenegarmentfit.ConceptView
	if o.Front != nil && o.Back != nil {
		if sk, tubes, rep.Fit, views, err = sceneproject.FitBodyToConcept(lm, parts, o); err != nil {
			return rep, err
		}
	}
	if o.KeepSurface {
		if len(o.Outfit) > 0 || o.ClothFrom != "" {
			return rep, errors.New("template body: keeping the model's surface takes neither an outfit nor rebuilt clothing")
		}
		return rigModelSurface(rep, b, skin, sk, tubes, parts, o.CompactFingers, o.TemplateHands)
	}
	if o.ClothFrom == ClothFromMesh {
		hips, chest := sk.Pos("Hips")[1], sk.Pos("Chest")[1]
		neck := sk.Pos("Neck")[1] + 0.02*sk.Height/1.55
		fromHair := clothFromHair(parts, neck)
		// The waist, where the skirt starts under the sash, most of the way from the hips to the chest.
		rep.Cloth = rebuildCloth(parts, views, neck, hips+0.8*(chest-hips), hips, sk.Pos("LeftLowerLeg")[1])
		rep.Cloth.FromHair = fromHair
		rep.Cloth.smoothCollar(parts)
	}
	// Which of the model's skin the body replaces, read off the body before it is kept inside the clothing; the skin it leaves, spilt onto the clothing, covers the body as the clothing does.
	first, err := basebody.Build(tubes)
	if err != nil {
		return rep, err
	}
	replaced, kept := sceneassembly.ReplacedSkin(parts, sceneassembly.NewBodySurface(first, nil, nil, nil), sceneassembly.TriangleTubes(first, tubes), sceneassembly.SleeveEnds(parts, sk), sk.Pos("Head")[1], views)
	if rep.Cloth != nil {
		rep.Cloth.SkinOnCloth = keepUnderCloth(parts, replaced, kept, sk.Pos("Hips")[1])
	}
	var pieces []garment.Piece
	var outfitM garment.Measures
	var outfitTop [][3][3]float64
	// Rebuilt clothing takes the library's accessories in place of the model's own.
	if rep.Cloth != nil {
		var meas scenegarmentfit.OutfitMeasures
		if pieces, outfitM, meas, err = buildClothAccessories(parts, replaced, sk, tubes, views); err != nil {
			return rep, err
		}
		rep.Outfit = &scenegarments.OutfitReport{Measures: meas}
		rep.Cloth.Accessories = replacedByAccessories(parts, replaced, pieces, sk.Pos("LeftLowerLeg")[1]+0.03)
		if pl := pearlsFromBlobs(parts, replaced, kept, sk.Pos("Hips")[1], sk.Pos("Neck")[1]+0.02*sk.Height/1.55, outfitM.Pearl, pieces); len(pl.Parts) > 0 {
			pieces = append(pieces, pl)
		}
		if c, r, ok := broochAt(pieces); ok {
			rep.Cloth.Filled = rep.Cloth.fillUnder(parts, replaced, c, r)
			rep.Cloth.Flattened = rep.Cloth.flattenUnder(parts, c, r, sceneassembly.NewBodySurface(first, nil, nil, nil))
		}
		seatTrinkets(pieces, newClothReference(parts, replaced), sk.Pos("Hips")[2])
		outfitTop = scenegarments.OutfitTris(pieces, true)
	}
	// The outfit's pieces stand in for the model's clothing: they hide the body, and the model's clothing goes but for what a generated piece keeps.
	if len(o.Outfit) > 0 {
		var meas scenegarmentfit.OutfitMeasures
		var ref garment.Reference
		if o.OutfitFit == scenegarmentref.OutfitFitMesh {
			if r := newClothReference(parts, replaced); r != nil {
				ref = r
			}
		}
		if pieces, outfitM, meas, err = scenegarments.BuildOutfit(o.Outfit, sk, tubes, views, ref); err != nil {
			return rep, err
		}
		rep.Outfit = &scenegarments.OutfitReport{Measures: meas}
		rep.Outfit.GeneratedKept = replacedClothing(parts, replaced, pieces, slices.Contains(o.Outfit, scenegarments.PieceGenerated), sk.Pos("Neck")[1]+0.02*sk.Height/1.55)
		kept = make([][]bool, len(parts))
		outfitTop = scenegarments.OutfitTris(pieces, true)
	}
	cover := sceneassembly.CoverSurface(parts, replaced, outfitTop)
	sceneassembly.KeepInside(tubes, cover)
	body, err := basebody.Build(tubes)
	if err != nil {
		return rep, err
	}
	infl, err := basebody.Weights(body, sk)
	if err != nil {
		return rep, err
	}
	had := len(skin.Joints)
	joints := sk.Joints
	if o.SkirtChains && len(pieces) > 0 {
		joints, rep.AddedChains, err = scenegarments.OutfitSkirtJoints(skin, sk, pieces, o.CompactSkirt)
		if err != nil {
			return rep, err
		}
	}
	jointOf, added, err := sceneface.AddBodyJoints(skin, joints, o.CompactFingers)
	if err != nil {
		return rep, err
	}
	if o.CompactFingers {
		sceneassembly.MergeCompactInfluences(infl, jointOf)
	}
	rep.Added = added
	rep.Joints = len(skin.Joints)
	covered := sceneassembly.CoveredQuads(body, cover)
	sceneassembly.HideShodFeet(body, tubes, views, covered)
	// The body's surface whole, weighted, before the covered faces go: the clothing reads its weights.
	surf := sceneassembly.NewBodySurface(body, infl, jointOf, covered)
	rep.Reweighted = sceneassembly.ReweighClothing(parts, skin, surf, had, nil)
	if rep.Cloth != nil {
		kept = rep.Cloth.paintKept(parts, kept)
	}
	sceneassembly.RecolourKept(parts, kept)
	if rep.Outfit != nil {
		for pi, mp := range parts {
			if mp.Kind == "cloth" {
				for _, r := range replaced[pi] {
					if r {
						rep.Outfit.GeneratedDropped++
					}
				}
			}
		}
	}
	var cut []sceneassembly.MeshPiece
	nCut := 0
	if rep.Cloth != nil {
		cut, nCut = rep.Cloth.cutSplits(parts, replaced)
	}
	rep.Replaced = sceneassembly.RemoveSkin(parts, replaced) - nCut
	rep.Covered = 0
	for _, c := range covered {
		if c {
			rep.Covered++
		}
	}
	if rep.Fit != nil {
		iou, over := sceneassembly.BodySkinIoU(views, parts, body, covered, lm["head"][1], scenegarments.OutfitTris(pieces, false))
		rep.Fit.IoUFront, rep.Fit.IoUBack = iou[0], iou[1]
		rep.Overlays = over
		if rep.Outfit != nil {
			rep.Outfit.IoU, rep.OutfitOverlays = sceneassembly.OutfitIoU(views, parts, body, covered, pieces, outfitM, sk)
		}
	}
	col := sceneassembly.SkinColour(parts)
	rep.Skin = sceneassembly.HexRGB(col)
	if err := sceneface.AddBodyDrawable(b, host, body, infl, jointOf, covered, *skinMat, col); err != nil {
		return rep, err
	}
	if rep.Outfit != nil {
		cloth := *skinMat
		for _, mp := range parts {
			if mp.Kind == "cloth" {
				cloth = mp.D.Parts[mp.Pi].Material
				break
			}
		}
		if err := sceneface.AddOutfit(b, host, pieces, cut, surf, cloth, rep.Outfit, o.CompactSkirt); err != nil {
			return rep, err
		}
	}
	sceneassembly.DropEmptyParts(b)
	rep.Quads = len(body.Quads) - rep.Covered
	rep.QuadRatio = 1
	return rep, nil
}

// rigModelSurface gives the model's own skin and clothing the fitted body's skeleton and weights without building the body's surface: the joints the body adds (UpperChest, fingers, toes) join the skin, the clothing near the body takes its weights as with a built body, and the model's skin takes them outright where it lies on the body, so its painted texture stays while its limbs, hands and feet bend as the template's do.
func rigModelSurface(rep TemplateBodyReport, b *scenemodel.Built, skin *scenemodel.Skin, sk *basebody.Skeleton, tubes []basebody.Tube, parts []sceneassembly.MvPart, compact, hands bool) (TemplateBodyReport, error) {
	var cut *sceneassembly.HandSurgery
	if hands {
		cut = sceneassembly.CutModelHands(parts, sk, tubes)
		// The hands bend where the template's start.
		for _, side := range []string{"Left", "Right"} {
			sceneassembly.MoveSkinJoint(skin, side+"Hand", sk.Pos(side+"Hand"))
		}
	}
	removed := make([][]bool, len(parts))
	if cut != nil {
		removed = cut.Removed(len(parts))
	}
	// Inside the model's skin and clothing, so the weights the surfaces read come from the body just under them; the hands the template's replace do not hold theirs in.
	sceneassembly.KeepInside(tubes, sceneassembly.CoverSurface(parts, removed, nil))
	if cut != nil {
		cut.FitWrists(parts, tubes)
	}
	body, err := basebody.Build(tubes)
	if err != nil {
		return rep, err
	}
	infl, err := basebody.Weights(body, sk)
	if err != nil {
		return rep, err
	}
	had := len(skin.Joints)
	jointOf, added, err := sceneface.AddBodyJoints(skin, sk.Joints, compact)
	if err != nil {
		return rep, err
	}
	if compact {
		sceneassembly.MergeCompactInfluences(infl, jointOf)
	}
	rep.Added, rep.Joints = added, len(skin.Joints)
	surf := sceneassembly.NewBodySurface(body, infl, jointOf, nil)
	// The clothing between the hips and the knees, the skirt's layers over the thighs, keeps the rig's weights: taking the thighs' would swing it with each stride into the skirt chains' swing, and swell the thighs' colliders the chains swing clear of.
	hips, knee := sk.Pos("Hips")[1], max(sk.Pos("LeftLowerLeg")[1], sk.Pos("RightLowerLeg")[1])
	rep.Reweighted = sceneassembly.ReweighClothing(parts, skin, surf, had, func(p [3]float64) bool { return p[1] < hips && p[1] > knee }) + sceneassembly.ReweighSkin(parts, skin, surf)
	rep.Skin = sceneassembly.HexRGB(sceneassembly.SkinColour(parts))
	if cut != nil {
		rep.Hands, rep.Replaced = cut.ReplaceHands(b, parts, body, infl, jointOf)
	}
	return rep, nil
}
