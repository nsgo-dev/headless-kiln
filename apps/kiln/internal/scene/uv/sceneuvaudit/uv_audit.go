package sceneuvaudit

import (
	"image"
	"image/color"
	"math"
)

// UVObjectStats reports 2D UV layout coverage, overlap, stretch and validity metrics for one object.
type UVObjectStats struct {
	Triangles            int         `json:"triangles"`
	HasUV                bool        `json:"hasUV"`
	Coverage             float64     `json:"coverage"`
	OverlapRatio         float64     `json:"overlapRatio"`
	OutOfBoundsTriangles int         `json:"outOfBoundsTriangles"`
	ZeroAreaUVTriangles  int         `json:"zeroAreaUVTriangles"`
	AreaStretch          float64     `json:"areaStretch"`
	AngleDistortion      float64     `json:"angleDistortion"`
	TexelDensity         float64     `json:"texelDensity"`
	Charts               int         `json:"charts,omitempty"`
	MinChartMarginPx     float64     `json:"minChartMarginPx,omitempty"`
	LightmapReady        *bool       `json:"lightmapReady,omitempty"`
	Bounds               *[4]float64 `json:"bounds,omitempty"`
	UDIMTiles            []int       `json:"udimTiles,omitempty"`
}

// UVLayoutOptions configures RenderUVLayoutWithOptions.
type UVLayoutOptions struct {
	// Size is the output square PNG size in pixels (min 16).
	Size int
	// UVSize is the reference texture size in pixels per side used to report TexelDensity in px/m and MinChartMarginPx (defaults to DefaultUVSize = 1024).
	UVSize int
	// Heatmap selects the fill visualization: "" or "coverage" (default coverage/overlap), or "stretch" (Blender-style blue-to-red stretch heatmap).
	Heatmap string
	// Channel selects which UV attribute to audit and render: 0 for TEXCOORD_0 (UVs, default) or 1 for TEXCOORD_1 (UV2s).
	Channel int
}

func RasterizeUVTriStretch(stretchMax []float32, stretchHit []bool, size int, x0, y0, x1, y1, x2, y2 float64, val float32) {
	area := (x1-x0)*(y2-y0) - (y1-y0)*(x2-x0)
	if math.Abs(area) < 1e-6 {
		return
	}
	invA := 1.0 / area
	minX := max(0, int(math.Floor(min(x0, min(x1, x2)))))
	maxX := min(size-1, int(math.Ceil(max(x0, max(x1, x2)))))
	minY := max(0, int(math.Floor(min(y0, min(y1, y2)))))
	maxY := min(size-1, int(math.Ceil(max(y0, max(y1, y2)))))
	if minX > maxX || minY > maxY {
		return
	}
	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		row := y * size
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			w0 := ((x1-px)*(y2-py) - (y1-py)*(x2-px)) * invA
			w1 := ((x2-px)*(y0-py) - (y2-py)*(x0-px)) * invA
			w2 := 1 - w0 - w1
			if w0 >= -1e-4 && w1 >= -1e-4 && w2 >= -1e-4 {
				idx := row + x
				if !stretchHit[idx] || val > stretchMax[idx] {
					stretchMax[idx] = val
					stretchHit[idx] = true
				}
			}
		}
	}
}

// RasterizeUVTri counts the pixels whose centres the triangle covers in objHits and totalHits. A centre on a side two triangles share belongs to one of them, so triangles side by side never count as overlapping.
func RasterizeUVTri(objHits, totalHits []uint16, size int, x0, y0, x1, y1, x2, y2 float64) {
	area := (x1-x0)*(y2-y0) - (y1-y0)*(x2-x0)
	if math.Abs(area) < 1e-6 {
		return
	}
	if area < 0 {
		x1, y1, x2, y2 = x2, y2, x1, y1
	}
	minX := max(0, int(math.Floor(min(x0, min(x1, x2)))))
	maxX := min(size-1, int(math.Ceil(max(x0, max(x1, x2)))))
	minY := max(0, int(math.Floor(min(y0, min(y1, y2)))))
	maxY := min(size-1, int(math.Ceil(max(y0, max(y1, y2)))))
	if minX > maxX || minY > maxY {
		return
	}
	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		row := y * size
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			if leftOf(x0, y0, x1, y1, px, py) && leftOf(x1, y1, x2, y2, px, py) && leftOf(x2, y2, x0, y0, px, py) {
				idx := row + x
				if objHits[idx] < math.MaxUint16 {
					objHits[idx]++
				}
				if totalHits[idx] < math.MaxUint16 {
					totalHits[idx]++
				}
			}
		}
	}
}

// leftOf reports whether (px, py) is left of the line from (ax, ay) to (bx, by), a point on it being left of just one of its two directions. It computes both directions alike, so rounding cannot put a point on both sides or on neither.
func leftOf(ax, ay, bx, by, px, py float64) bool {
	back := ax > bx || ax == bx && ay > by
	if back {
		ax, ay, bx, by = bx, by, ax, ay
	}
	return ((bx-ax)*(py-ay)-(by-ay)*(px-ax) >= 0) != back
}

func DrawUVLine(img *image.RGBA, size int, x0, y0, x1, y1 float64, col color.RGBA) {
	ix0, iy0 := int(math.Round(x0)), int(math.Round(y0))
	ix1, iy1 := int(math.Round(x1)), int(math.Round(y1))
	dx := ix1 - ix0
	sx := 1
	if dx < 0 {
		dx, sx = -dx, -1
	}
	dy := iy1 - iy0
	sy := 1
	if dy < 0 {
		dy, sy = -dy, -1
	}
	err := dx - dy
	x, y := ix0, iy0
	// Guard against extreme out-of-bounds UV coordinates causing huge line loops.
	maxSteps := size * 4
	for range maxSteps {
		if x >= 0 && x < size && y >= 0 && y < size {
			off := img.PixOffset(x, y)
			img.Pix[off+0], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = col.R, col.G, col.B, 255
		}
		if x == ix1 && y == iy1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x += sx
		}
		if e2 < dx {
			err += dx
			y += sy
		}
	}
}
