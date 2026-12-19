package sceneface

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
