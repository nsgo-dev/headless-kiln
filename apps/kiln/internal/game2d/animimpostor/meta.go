package animimpostor

import "math"

// Metadata is impostor.json: everything a game shader needs to pick a view and a frame of the baked atlases and to place the card.
//
// A cell's texture coordinates are Frames[f].UVOffset + Views[v].UVOffset + uv * Cell.UVScale on page Frames[f].Page, uv in [0, 1]^2 with v growing down. The card is Cell.WorldWidth by Cell.WorldHeight metres facing the view, with Cell.Pivot, the character's ground point, at the entity's position.
type Metadata struct {
	Version int `json:"version"`
	// Layout is yaw (Views around the vertical axis at Elevation), hemi (an upper-hemisphere octahedral grid) or octa (a full-sphere octahedral grid).
	Layout string `json:"layout"`
	// Grid is the octahedral grid's N for hemi and octa: N x N views.
	Grid int `json:"grid,omitempty"`
	// Elevation is the yaw views' elevation in degrees.
	Elevation float64    `json:"elevation"`
	Cell      Cell       `json:"cell"`
	Atlas     Atlas      `json:"atlas"`
	Pivot     Pivot      `json:"pivot"`
	Bounds    Bounds     `json:"bounds"`
	Root      RootMotion `json:"rootMotion"`
	Views     []View     `json:"views"`
	Clips     []Clip     `json:"clips"`
	Frames    []Frame    `json:"frames"`
	// Mesh is the card glTF and Scene the NSGo Game scene that plays the clips, both relative to the JSON.
	Mesh     string   `json:"mesh,omitempty"`
	Scene    string   `json:"scene,omitempty"`
	Renderer Renderer `json:"renderer"`
	// PixelSHA256 hashes the first albedo page's pixels.
	PixelSHA256 string `json:"pixelSha256"`
}

// Cell is the size and framing every cell shares, so the character neither rescales nor swims between views and frames.
type Cell struct {
	Width  int `json:"width"`
	Height int `json:"height"`
	// WorldWidth and WorldHeight are the metres the cell spans.
	WorldWidth     float64 `json:"worldWidth"`
	WorldHeight    float64 `json:"worldHeight"`
	PixelsPerMetre float64 `json:"pixelsPerMetre"`
	Margin         int     `json:"margin"`
	// Pivot is where the pivot falls in every cell, as fractions of its width and height from the top left.
	Pivot [2]float64 `json:"pivot"`
	// UVScale is the cell's size in atlas texture coordinates.
	UVScale [2]float64 `json:"uvScale"`
}

// Atlas is how the cells are packed: each frame is a block of ViewCols x ViewRows cells, one per view, and a page holds BlockCols x BlockRows blocks in row-major order. Pages beyond the first are the layers of a texture array.
type Atlas struct {
	Width     int `json:"width"`
	Height    int `json:"height"`
	Pages     int `json:"pages"`
	ViewCols  int `json:"viewCols"`
	ViewRows  int `json:"viewRows"`
	BlockCols int `json:"blockCols"`
	BlockRows int `json:"blockRows"`
	// Albedo, Normal and Depth name each page's PNG; Normal holds camera-space normals (+X right, +Y up, +Z toward the camera) and Depth linear depth through Bounds.
	Albedo []string `json:"albedo"`
	Normal []string `json:"normal,omitempty"`
	Depth  []string `json:"depth,omitempty"`
	// KTX2 names each page's UASTC KTX2 copies, in the order albedo, normal, depth.
	KTX2 []string `json:"ktx2,omitempty"`
}

// Pivot is the character's ground point: the root's rest position on the X and Z axes at the lowest posed vertex.
type Pivot struct {
	World [3]float64 `json:"world"`
}

// Bounds is the sphere holding every baked pose; a depth texel d lies (1 - 2d) * Radius in front of Center along the view, in the frame's in-place space.
type Bounds struct {
	Center [3]float64 `json:"center"`
	Radius float64    `json:"radius"`
}

// RootMotion says how the root's travel was baked: in-place removed its X and Z motion from every cell, which Clips[].RootMotion gives back to the entity; keep left it in the cells.
type RootMotion struct {
	Mode string `json:"mode"`
	// Node is the root node measured, empty when no clip moves one.
	Node string `json:"node,omitempty"`
}

// View is one camera direction of the bake.
type View struct {
	Index int `json:"index"`
	Col   int `json:"col"`
	Row   int `json:"row"`
	// Direction points from the character toward the camera; Right and Up are the camera's axes, the cell's +u and -v.
	Direction [3]float64 `json:"direction"`
	Right     [3]float64 `json:"right"`
	Up        [3]float64 `json:"up"`
	// Azimuth is the yaw view's angle in degrees about +Y from the front (+Z), counter-clockwise seen from above.
	Azimuth float64 `json:"azimuth,omitempty"`
	// OctUV is the octahedral coordinate the hemi and octa views are decoded from.
	OctUV    *[2]float64 `json:"octUV,omitempty"`
	UVOffset [2]float64  `json:"uvOffset"`
}

// Clip is one baked clip, its frames FirstFrame to FirstFrame+Frames-1 of Frames.
type Clip struct {
	Name       string  `json:"name"`
	FirstFrame int     `json:"firstFrame"`
	Frames     int     `json:"frames"`
	FPS        float64 `json:"fps"`
	Duration   float64 `json:"duration"`
	Loop       bool    `json:"loop"`
	// RootMotion is each frame's root travel on X and Z from the clip's first frame, in metres.
	RootMotion [][2]float64 `json:"rootMotion"`
	// CycleMotion is the travel over the whole clip, which a looping clip adds each cycle, and Speed its length over Duration.
	CycleMotion [2]float64 `json:"cycleMotion"`
	Speed       float64    `json:"speed"`
}

// Frame is one baked frame: a block of cells, one per view.
type Frame struct {
	Index    int        `json:"index"`
	Clip     string     `json:"clip"`
	Frame    int        `json:"frame"`
	Time     float64    `json:"time"`
	Page     int        `json:"page"`
	UVOffset [2]float64 `json:"uvOffset"`
}

// Renderer records what drew the cells.
type Renderer struct {
	Device        string `json:"device"`
	DeviceBackend string `json:"deviceBackend,omitempty"`
	DeviceAdapter string `json:"deviceAdapter,omitempty"`
	GOARCH        string `json:"goarch"`
}

func round6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func round6v(x, y, z float32) [3]float64 {
	return [3]float64{round6(float64(x)), round6(float64(y)), round6(float64(z))}
}
