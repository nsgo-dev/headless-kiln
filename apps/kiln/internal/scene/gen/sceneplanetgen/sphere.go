// Package sceneplanetgen builds the planets of kiln gen kit planet: a spherified cube split into quadtree tiles, seeded fBm or ridged relief with an ocean covering a requested share of the surface, latitude, altitude and slope biome weights in kiln splat's rule grammar, per-tile LOD chains whose skirts hide the cracks between neighbours at different LODs, and the NSGo Game scene and manifest that tie them together.
package sceneplanetgen

import (
	"math"
)

// Face is one of the six faces of the cube the planet is built on.
type Face int

const (
	FacePX Face = iota
	FaceNX
	FacePY
	FaceNY
	FacePZ
	FaceNZ
)

var faceNames = [6]string{"px", "nx", "py", "ny", "pz", "nz"}

func (f Face) String() string { return faceNames[f] }

// faceAxes holds each face's outward normal, its east axis U (face coordinate s) and its north axis V (face coordinate t), unit axis vectors with U x V equal to the normal, so cells wound (00, 10, 11) face outward on every face.
var faceAxes = [6][3][3]float64{
	{{1, 0, 0}, {0, 0, -1}, {0, 1, 0}},
	{{-1, 0, 0}, {0, 0, 1}, {0, 1, 0}},
	{{0, 1, 0}, {1, 0, 0}, {0, 0, -1}},
	{{0, -1, 0}, {1, 0, 0}, {0, 0, 1}},
	{{0, 0, 1}, {1, 0, 0}, {0, 1, 0}},
	{{0, 0, -1}, {-1, 0, 0}, {0, 1, 0}},
}

// cubePoint returns the point of face f at face coordinates s and t. Every component is a copy, a negation or zero, never a sum, so a point on an edge or corner that several faces share comes out bit-identical from each of them.
func cubePoint(f Face, s, t float64) [3]float64 {
	ax := faceAxes[f]
	var c [3]float64
	for k := range 3 {
		switch {
		case ax[0][k] != 0:
			c[k] = ax[0][k]
		case ax[1][k] != 0:
			c[k] = ax[1][k] * s
		case ax[2][k] != 0:
			c[k] = ax[2][k] * t
		}
	}
	return c
}

// Spherify maps a point on the surface of the cube [-1, 1]^3 onto the unit sphere with the spherified cube mapping, x' = x*sqrt(1 - y²/2 - z²/2 + y²z²/3) and its permutations. Unlike normalizing the cube point, which crowds cells toward the face corners until the largest cell of a face covers about 5 times the area of the smallest, it keeps them within about 1.3x of each other (TestSpherifiedCubeKeepsCellAreasEven), and because it is a function of the canonical cube point alone, faces meet without seams.
func Spherify(c [3]float64) [3]float64 {
	x2, y2, z2 := c[0]*c[0], c[1]*c[1], c[2]*c[2]
	d := [3]float64{
		c[0] * math.Sqrt(math.Max(0, 1-y2/2-z2/2+y2*z2/3)),
		c[1] * math.Sqrt(math.Max(0, 1-z2/2-x2/2+z2*x2/3)),
		c[2] * math.Sqrt(math.Max(0, 1-x2/2-y2/2+x2*y2/3)),
	}
	return unit(d)
}

// faceDir is the unit direction of vertex (i, j) of a face grid of cells x cells. Face coordinates are (2i - cells)/cells, exact for the power-of-two grids planets use, so the vertices of a coarser LOD are exactly those of the finer one at every other index.
func faceDir(f Face, i, j, cells int) [3]float64 {
	s := float64(2*i-cells) / float64(cells)
	t := float64(2*j-cells) / float64(cells)
	return Spherify(cubePoint(f, s, t))
}

// locate returns the face whose square a point in cube space projects onto, and the point's face coordinates there.
func locate(c [3]float64) (Face, float64, float64) {
	k := 0
	for a := 1; a < 3; a++ {
		if math.Abs(c[a]) > math.Abs(c[k]) {
			k = a
		}
	}
	f := Face(2 * k)
	if c[k] < 0 {
		f++
	}
	m := math.Abs(c[k])
	ax := faceAxes[f]
	return f, dot(c, ax[1]) / m, dot(c, ax[2]) / m
}

// neighborTile returns the tile next to tile (tx, ty) of face f, n tiles per face edge, one tile east (dx 1), west (dx -1), north (dy 1) or south (dy -1), crossing onto the adjacent face at the cube's edges.
func neighborTile(f Face, tx, ty, dx, dy, n int) (Face, int, int) {
	s := float64(2*tx+1)/float64(n) - 1 + float64(2*dx)/float64(n)
	t := float64(2*ty+1)/float64(n) - 1 + float64(2*dy)/float64(n)
	if s > -1 && s < 1 && t > -1 && t < 1 {
		return f, tx + dx, ty + dy
	}
	ax := faceAxes[f]
	var c [3]float64
	for k := range 3 {
		c[k] = ax[0][k] + s*ax[1][k] + t*ax[2][k]
	}
	nf, ns, nt := locate(c)
	clampTile := func(v float64) int {
		return min(max(int(math.Floor((v+1)/2*float64(n))), 0), n-1)
	}
	return nf, clampTile(ns), clampTile(nt)
}

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func scale(a [3]float64, k float64) [3]float64 { return [3]float64{a[0] * k, a[1] * k, a[2] * k} }

func length(a [3]float64) float64 { return math.Sqrt(dot(a, a)) }

func unit(a [3]float64) [3]float64 {
	l := length(a)
	if l == 0 {
		return a
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}
