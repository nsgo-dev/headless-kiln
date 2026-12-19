package sceneclothproxy

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenebodyshapes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/surface/scenesurfacedeform"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// PropagateMorphShapes carries the body's morph targets names onto outfit, each a same-named morph target written as TransferMorphShapes writes it, binding every outfit vertex to the body's surface at rest, so the outfit follows the body's sliders without poking through; offsets are the bone offsets that play with the targets, by name, as BodyShapeOffsets gives them. It then measures, at rest and with each target and its offsets at weight 1 on both, how deep the outfit's vertices lie inside the body, by the signed distance kiln clothmask's backstop uses.
func PropagateMorphShapes(outfit, body *scenemodel.Built, names []string, offsets map[string][]scenebodyshapes.BodyBoneOffset, bindMaxDist float64) (sceneface.PropagateShapeReport, error) {
	var rep sceneface.PropagateShapeReport
	tr, st, err := sceneface.InternalTransferMorphShapes(outfit, body, sceneface.TransferShapeOptions{Shapes: names, BindMaxDist: bindMaxDist, BoneOffsets: offsets})
	if err != nil {
		return rep, err
	}
	rep.TransferShapeReport = tr
	var clear []bool
	rep.Rest, clear = penetration("", st.Tgt, st.Tgt.Rest, st.Rest, nil)
	for k, name := range st.Names {
		sp, _ := penetration(name, st.Tgt, st.Src[k], st.Dst[k], clear)
		rep.Penetration = append(rep.Penetration, sp)
	}
	return rep, nil
}

// penetration is how deep the points pts, those only that only marks when it is not nil, lie inside the body tgt's triangles make with its vertices at bodyPos, and which points lie outside it.
func penetration(name string, tgt *scenesurfacedeform.SdefTarget, bodyPos, pts [][3]float64, only []bool) (sceneface.ShapePenetration, []bool) {
	tris := make([][3][3]float64, len(tgt.Tris))
	for i, t := range tgt.Tris {
		tris[i] = [3][3]float64{bodyPos[t[0]], bodyPos[t[1]], bodyPos[t[2]]}
	}
	sp := sceneface.ShapePenetration{Name: name}
	outside := make([]bool, len(pts))
	for i, d := range signedSurfaceDistances(scenecore8.NewSurfaceBVH(tris), pts) {
		outside[i] = d >= 0
		if d < 0 && (only == nil || only[i]) {
			sp.InsideVertices++
			sp.MaxPenetration = max(sp.MaxPenetration, -d)
		}
	}
	sp.MaxPenetration = scenesurfacedeform.SdefRound(sp.MaxPenetration)
	return sp, outside
}
