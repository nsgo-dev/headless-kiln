package scenesculpt

// SculptNearest is a primitive near a point of a sculpt, as NearestPrimitives ranks them.
type SculptNearest struct {
	// Path is the primitive's field path: "primitives[i]", or "primitives[i]#j" for the j-th copy of a repeat.
	Path string `json:"path"`
	// Line is where the primitive is written in the file, filled in by the caller that has the file (SculptFieldLine).
	Line int `json:"line,omitempty"`
	// Mirrored is whether the primitive's mirrored reflection, not the primitive itself, is the nearer.
	Mirrored bool `json:"mirrored,omitempty"`
	// Distance is the primitive's own signed distance at the point in metres, negative inside it, before any blend.
	Distance float64 `json:"distance"`
}

// SculptFieldLine is the line and column of a sculpt field path in data, a repeated copy ("primitives[i]#j") placed on its repeat.
func SculptFieldLine(data []byte, field string) (line, col int) {
	return SculptFindField(data, field)
}
