package scene

import (
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// ShapePenetration is how far an outfit's vertices sink into the body: at rest, every vertex; with one of the body's morph targets at weight 1 on both, the vertices clear of the body at rest, so it measures what the slider does rather than what the outfit already does. MaxPenetration is the deepest one's depth below the body's surface, InsideVertices how many lie inside.
type ShapePenetration struct {
	Name           string  `json:"name"`
	MaxPenetration float64 `json:"maxPenetration"`
	InsideVertices int     `json:"insideVertices"`
}

// PropagateShapeReport summarises PropagateMorphShapes: the transfer, and the outfit's penetration of the body at rest and under each carried morph target.
type PropagateShapeReport struct {
	TransferShapeReport
	Rest        ShapePenetration   `json:"rest"`
	Penetration []ShapePenetration `json:"penetration"`
}

// PropagateMorphShapes carries the body's morph targets names onto outfit, each a same-named morph target written as TransferMorphShapes writes it, binding every outfit vertex to the body's surface at rest, so the outfit follows the body's sliders without poking through; offsets are the bone offsets that play with the targets, by name, as BodyShapeOffsets gives them. It then measures, at rest and with each target and its offsets at weight 1 on both, how deep the outfit's vertices lie inside the body, by the signed distance kiln clothmask's backstop uses.
func PropagateMorphShapes(outfit, body *scenemodel.Built, names []string, offsets map[string][]BodyBoneOffset, bindMaxDist float64) (PropagateShapeReport, error) {
	var rep PropagateShapeReport
	tr, st, err := transferMorphShapes(outfit, body, TransferShapeOptions{Shapes: names, BindMaxDist: bindMaxDist, BoneOffsets: offsets})
	if err != nil {
		return rep, err
	}
	rep.TransferShapeReport = tr
	var clear []bool
	rep.Rest, clear = penetration("", st.tgt, st.tgt.rest, st.rest, nil)
	for k, name := range st.names {
		sp, _ := penetration(name, st.tgt, st.src[k], st.dst[k], clear)
		rep.Penetration = append(rep.Penetration, sp)
	}
	return rep, nil
}

// penetration is how deep the points pts, those only that only marks when it is not nil, lie inside the body tgt's triangles make with its vertices at bodyPos, and which points lie outside it.
func penetration(name string, tgt *sdefTarget, bodyPos, pts [][3]float64, only []bool) (ShapePenetration, []bool) {
	tris := make([][3][3]float64, len(tgt.tris))
	for i, t := range tgt.tris {
		tris[i] = [3][3]float64{bodyPos[t[0]], bodyPos[t[1]], bodyPos[t[2]]}
	}
	sp := ShapePenetration{Name: name}
	outside := make([]bool, len(pts))
	for i, d := range signedSurfaceDistances(newSurfaceBVH(tris), pts) {
		outside[i] = d >= 0
		if d < 0 && (only == nil || only[i]) {
			sp.InsideVertices++
			sp.MaxPenetration = max(sp.MaxPenetration, -d)
		}
	}
	sp.MaxPenetration = sdefRound(sp.MaxPenetration)
	return sp, outside
}
