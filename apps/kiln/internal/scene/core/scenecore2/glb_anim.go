package scenecore2

// GLBNodeChannel is one sampled node track of a GLBNodeAnimation: Path "rotation" holds four values (x, y, z, w) per time, "translation" and "scale" three, and "weights" one scalar per morph target.
type GLBNodeChannel struct {
	Node   int
	Path   string
	Values []float32
	// Times overrides the shared sample grid for an authored curve. Cubic keys store an incoming tangent, value and outgoing tangent.
	Times         []float32
	Interpolation string
}

// GLBClipEvent is a named event at Time seconds into a GLBNodeAnimation, with an optional payload and structured data.
type GLBClipEvent struct {
	Time    float32        `json:"time"`
	Name    string         `json:"name"`
	Payload string         `json:"payload,omitempty"`
	Data    map[string]any `json:"data,omitempty"`
}
