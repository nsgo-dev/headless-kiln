package scenesculpt

import (
	"fmt"
	"math"
)

// Owner views of a sculpt's mesh, which kiln sculpt -preview-by colours the preview by.
const (
	SculptOwnerPrimitive = "primitive"
	SculptOwnerGroup     = "group"
	SculptOwnerMaterial  = "material"
	SculptOwnerBone      = "bone"
)

// SculptOwnerUse is one primitive and the vertices of the final mesh it owns: those where its share of the shape weights (shapeBlend: Blend's fold over k in which every primitive but a paint takes its share) is the largest, so a paint, whatever it binds, owns no vertex and a cut owns the surface it cuts.
type SculptOwnerUse struct {
	// Primitive is the index in the file's primitives list and Field the primitive's path, "primitives[i]" or "primitives[i]#j" for copy j of a repeated one, followed by its name in brackets when it has one; Name is that name and Line the line of the primitive in the file.
	Primitive   int     `json:"primitive"`
	Field       string  `json:"field"`
	Name        string  `json:"name,omitempty"`
	Line        int     `json:"line,omitempty"`
	Vertices    int     `json:"vertices"`
	VertexShare float64 `json:"vertexShare"`
}

// SculptFragment is a piece of the main solid's surface that does not connect to its largest piece: the primitive that owns it (an index into the compiled primitives) at its centroid, its triangles, the longest side of its bounds, its centroid in sculpt space, and its gap, the shortest distance from its vertices to the largest piece's.
type SculptFragment struct {
	Owner     int
	Triangles int
	Size      float64
	Gap       float64
	Centroid  [3]float64
}

// argmax is the index of the largest value of w, the first on ties, or -1 for an empty w.
func Argmax(w []float64) int {
	best := -1
	for i, v := range w {
		if best < 0 || v > w[best] {
			best = i
		}
	}
	return best
}

// shellGap is the shortest distance between a vertex of frag, whose bounds are lo and hi, and a vertex of main. A main vertex farther from the bounds than the best distance so far cannot beat it, so only the vertices near the fragment are compared one by one.
func ShellGap(frag [][3]float64, lo, hi [3]float64, main [][3]float64) float64 {
	best := math.Inf(1)
	for _, p := range main {
		var box float64
		for c := range 3 {
			if e := math.Max(lo[c]-p[c], p[c]-hi[c]); e > 0 {
				box += e * e
			}
		}
		if box >= best {
			continue
		}
		for _, q := range frag {
			if d := Sq(p[0]-q[0]) + Sq(p[1]-q[1]) + Sq(p[2]-q[2]); d < best {
				best = d
			}
		}
	}
	return math.Sqrt(best)
}

func AbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// SculptLegendEntry is one owner of a -preview-by view: its id in the view, name, line in the sculpt file (0 for none), colour in the preview, share of the mesh's vertices, and the mean of its vertices' positions in the preview, in pixels from the top-left corner.
type SculptLegendEntry struct {
	ID             int        `json:"id"`
	Name           string     `json:"name"`
	Line           int        `json:"line,omitempty"`
	Colour         string     `json:"colour"`
	VertexShare    float64    `json:"vertexShare"`
	ScreenCentroid [2]float64 `json:"screenCentroid"`
}

// sculptOwnerPalette is the fixed table of preview colours, sRGB, which owner id k takes entry k mod its length of; sculptNoOwnerColour is the colour of id -1.
var sculptOwnerPalette = [...][3]uint8{
	{230, 25, 75}, {60, 180, 75}, {67, 99, 216}, {245, 130, 49}, {145, 30, 180},
	{66, 212, 244}, {240, 50, 230}, {191, 239, 69}, {250, 190, 212}, {70, 153, 144},
	{220, 190, 255}, {154, 99, 36}, {255, 250, 200}, {128, 0, 0}, {170, 255, 195},
	{128, 128, 0}, {255, 216, 177}, {0, 0, 117}, {255, 225, 25}, {255, 255, 255},
}

var sculptNoOwnerColour = [3]uint8{128, 128, 128}

// SculptOwnerRGB is the sRGB preview colour of owner id.
func SculptOwnerRGB(id int) [3]uint8 {
	if id < 0 {
		return sculptNoOwnerColour
	}
	return sculptOwnerPalette[id%len(sculptOwnerPalette)]
}

// SculptOwnerColour is SculptOwnerRGB as "#rrggbb".
func SculptOwnerColour(id int) string {
	c := SculptOwnerRGB(id)
	return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2])
}
