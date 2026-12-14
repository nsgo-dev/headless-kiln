package scene

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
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

// RenderUVLayout renders the 2D [0,1]x[0,1] UV wireframe layout of s (or objectID and its descendants when non-empty) to a square size x size RGBA image and computes per-object UV audit statistics.
func RenderUVLayout(s *Scene, objectID string, size int) (*image.RGBA, map[string]UVObjectStats, error) {
	return RenderUVLayoutWithOptions(s, objectID, UVLayoutOptions{
		Size:    size,
		UVSize:  DefaultUVSize,
		Heatmap: "coverage",
	})
}

// RenderUVLayoutWithOptions renders the 2D [0,1]x[0,1] UV layout PNG according to opts and computes per-object UV audit and stretch statistics.
func RenderUVLayoutWithOptions(s *Scene, objectID string, opts UVLayoutOptions) (*image.RGBA, map[string]UVObjectStats, error) {
	if s == nil || s.Built == nil {
		return nil, nil, fmt.Errorf("scene is not built")
	}
	size := opts.Size
	if size < 16 {
		return nil, nil, fmt.Errorf("size must be at least 16, got %d", size)
	}
	uvSize := opts.UVSize
	if uvSize <= 0 {
		uvSize = DefaultUVSize
	}
	heatmap := opts.Heatmap
	if heatmap == "" {
		heatmap = "coverage"
	}
	if heatmap != "coverage" && heatmap != "stretch" {
		return nil, nil, fmt.Errorf("unknown heatmap mode %q (want coverage or stretch)", heatmap)
	}
	if opts.Channel != 0 && opts.Channel != 1 {
		return nil, nil, fmt.Errorf("unknown UV channel %d (want 0 or 1)", opts.Channel)
	}
	var root *scene3d.Node
	if objectID != "" {
		root = s.Built.Objects[objectID]
		if root == nil {
			return nil, nil, fmt.Errorf("unknown object id %q", objectID)
		}
	}

	img := image.NewRGBA(image.Rect(0, 0, size, size))
	// Dark UV editor canvas background.
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i+0], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 26, 29, 36, 255
	}
	// Draw subtle 16x16 sub-grid and 4x4 major grid lines.
	drawGridLine := func(v int, horiz bool, col color.RGBA) {
		if v < 0 || v >= size {
			return
		}
		for k := range size {
			x, y := k, v
			if !horiz {
				x, y = v, k
			}
			off := img.PixOffset(x, y)
			img.Pix[off+0], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = col.R, col.G, col.B, 255
		}
	}
	subCol := color.RGBA{R: 36, G: 40, B: 48, A: 255}
	majCol := color.RGBA{R: 54, G: 60, B: 72, A: 255}
	for i := 1; i < 16; i++ {
		pos := i * size / 16
		col := subCol
		if i%4 == 0 {
			col = majCol
		}
		drawGridLine(pos, true, col)
		drawGridLine(pos, false, col)
	}

	type uvTriDraw struct {
		x0, y0, x1, y1, x2, y2 float64
		triIdx                 int
	}
	type uvAcc struct {
		tris        int
		hasUV       bool
		oob         int
		zero        int
		haveB       bool
		minU        float64
		minV        float64
		maxU        float64
		maxV        float64
		hitCnt      []uint16
		edgeSeg     [][5]float64 // x0,y0,x1,y1,oobFlag
		stretchTris []uvStretchTri
		drawTris    []uvTriDraw
		udimSet     map[int]struct{}
		uv2Meshes   []render3d.Mesh
	}
	byObj := make(map[string]*uvAcc)
	var objOrder []string
	totalHits := make([]uint16, size*size)

	for _, d := range s.Built.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !isDescendantOrSelf(d.Node, root) {
			continue
		}
		id := d.Object
		if id == "" {
			id = d.Node.Name
		}
		if id == "" {
			continue
		}
		st := byObj[id]
		if st == nil {
			st = &uvAcc{hitCnt: make([]uint16, size*size), udimSet: make(map[int]struct{})}
			byObj[id] = st
			objOrder = append(objOrder, id)
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			if len(m.Positions) < 3 {
				continue
			}
			indexed := len(m.Indices) >= 3
			triCount := len(m.Positions) / 3
			if indexed {
				triCount = len(m.Indices) / 3
			}
			uvSlice := m.UVs
			if opts.Channel == 1 {
				uvSlice = m.UV2s
			}
			hasUV := len(uvSlice) == len(m.Positions) && len(uvSlice) > 0
			if hasUV {
				st.hasUV = true
				if opts.Channel == 1 {
					st.uv2Meshes = append(st.uv2Meshes, m)
				}
			}
			for ti := range triCount {
				var i0, i1, i2 int
				if indexed {
					i0, i1, i2 = int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])
				} else {
					i0, i1, i2 = ti*3, ti*3+1, ti*3+2
				}
				if i0 >= len(m.Positions) || i1 >= len(m.Positions) || i2 >= len(m.Positions) {
					continue
				}
				st.tris++
				w0 := wm.TransformPoint(m.Positions[i0])
				w1 := wm.TransformPoint(m.Positions[i1])
				w2 := wm.TransformPoint(m.Positions[i2])
				sTri := uvStretchTri{
					p0:    [3]float64{float64(w0.X), float64(w0.Y), float64(w0.Z)},
					p1:    [3]float64{float64(w1.X), float64(w1.Y), float64(w1.Z)},
					p2:    [3]float64{float64(w2.X), float64(w2.Y), float64(w2.Z)},
					hasUV: hasUV,
				}
				if !hasUV {
					st.stretchTris = append(st.stretchTris, sTri)
					continue
				}
				uv0, uv1, uv2 := uvSlice[i0], uvSlice[i1], uvSlice[i2]
				u0, v0 := float64(uv0.X), float64(uv0.Y)
				u1, v1 := float64(uv1.X), float64(uv1.Y)
				u2, v2 := float64(uv2.X), float64(uv2.Y)
				sTri.u0 = [2]float64{u0, v0}
				sTri.u1 = [2]float64{u1, v1}
				sTri.u2 = [2]float64{u2, v2}
				triIdx := len(st.stretchTris)
				st.stretchTris = append(st.stretchTris, sTri)

				for _, uv := range [3][2]float64{{u0, v0}, {u1, v1}, {u2, v2}} {
					if !st.haveB {
						st.minU, st.maxU, st.minV, st.maxV = uv[0], uv[0], uv[1], uv[1]
						st.haveB = true
					} else {
						st.minU = math.Min(st.minU, uv[0])
						st.maxU = math.Max(st.maxU, uv[0])
						st.minV = math.Min(st.minV, uv[1])
						st.maxV = math.Max(st.maxV, uv[1])
					}
				}
				oob := u0 < -1e-4 || u0 > 1+1e-4 || v0 < -1e-4 || v0 > 1+1e-4 ||
					u1 < -1e-4 || u1 > 1+1e-4 || v1 < -1e-4 || v1 > 1+1e-4 ||
					u2 < -1e-4 || u2 > 1+1e-4 || v2 < -1e-4 || v2 > 1+1e-4
				if oob {
					st.oob++
				}
				area2 := math.Abs((u1-u0)*(v2-v0) - (v1-v0)*(u2-u0))
				if area2 < 2e-8 {
					st.zero++
				}
				cu, cv := (u0+u1+u2)/3.0, (v0+v1+v2)/3.0
				if area2 < 2e-8 {
					if cu > 0 && cu == math.Floor(cu) {
						cu -= 1e-6
					}
					if cv > 0 && cv == math.Floor(cv) {
						cv -= 1e-6
					}
				}
				if tile, ok := UDIMTileForUV(cu, cv); ok {
					st.udimSet[tile] = struct{}{}
				}

				// Map UV [0,1]^2 to image coordinates (v=0 at top, matching glTF convention).
				sf := float64(size - 1)
				x0, y0 := u0*sf, v0*sf
				x1, y1 := u1*sf, v1*sf
				x2, y2 := u2*sf, v2*sf
				rasterizeUVTri(st.hitCnt, totalHits, size, x0, y0, x1, y1, x2, y2)
				if heatmap == "stretch" {
					st.drawTris = append(st.drawTris, uvTriDraw{x0, y0, x1, y1, x2, y2, triIdx})
				}

				oobFlag := 0.0
				if oob {
					oobFlag = 1.0
				}
				st.edgeSeg = append(st.edgeSeg,
					[5]float64{x0, y0, x1, y1, oobFlag},
					[5]float64{x1, y1, x2, y2, oobFlag},
					[5]float64{x2, y2, x0, y0, oobFlag},
				)
			}
		}
	}

	// Compute per-object stretch metrics.
	stretchByObj := make(map[string]UVMeshStretch, len(byObj))
	for _, id := range objOrder {
		stretchByObj[id] = computeUVStretch(byObj[id].stretchTris)
	}

	if heatmap == "stretch" {
		stretchMax := make([]float32, size*size)
		stretchHit := make([]bool, size*size)
		for _, id := range objOrder {
			st := byObj[id]
			ms := stretchByObj[id]
			for _, dt := range st.drawTris {
				val := float32(ms.Triangles[dt.triIdx].Combined)
				rasterizeUVTriStretch(stretchMax, stretchHit, size, dt.x0, dt.y0, dt.x1, dt.y1, dt.x2, dt.y2, val)
			}
		}
		for y := range size {
			for x := range size {
				idx := y*size + x
				if !stretchHit[idx] {
					continue
				}
				fill := StretchHeatmapColor(float64(stretchMax[idx]))
				off := img.PixOffset(x, y)
				// Blend 75% over grid so heatmap colors read clearly while grid remains faintly visible.
				img.Pix[off+0] = uint8((int(img.Pix[off+0])*25 + int(fill.R)*75) / 100)
				img.Pix[off+1] = uint8((int(img.Pix[off+1])*25 + int(fill.G)*75) / 100)
				img.Pix[off+2] = uint8((int(img.Pix[off+2])*25 + int(fill.B)*75) / 100)
			}
		}
	} else {
		// Paint coverage / overlap fill onto img.
		for y := range size {
			for x := range size {
				c := totalHits[y*size+x]
				if c == 0 {
					continue
				}
				var fill color.RGBA
				if c == 1 {
					fill = color.RGBA{R: 54, G: 118, B: 178, A: 255}
				} else {
					fill = color.RGBA{R: 224, G: 136, B: 42, A: 255}
				}
				off := img.PixOffset(x, y)
				// Blend 60% over grid so grid remains faintly visible.
				img.Pix[off+0] = uint8((int(img.Pix[off+0])*4 + int(fill.R)*6) / 10)
				img.Pix[off+1] = uint8((int(img.Pix[off+1])*4 + int(fill.G)*6) / 10)
				img.Pix[off+2] = uint8((int(img.Pix[off+2])*4 + int(fill.B)*6) / 10)
			}
		}
	}

	// Draw crisp wireframe edges on top (cyan-white for valid UVs, bright red for out-of-bounds triangles).
	edgeOK := color.RGBA{R: 215, G: 238, B: 255, A: 255}
	edgeOOB := color.RGBA{R: 255, G: 72, B: 72, A: 255}
	for _, id := range objOrder {
		st := byObj[id]
		for _, seg := range st.edgeSeg {
			col := edgeOK
			if seg[4] > 0.5 {
				col = edgeOOB
			}
			drawUVLine(img, size, seg[0], seg[1], seg[2], seg[3], col)
		}
	}

	// Border around [0,1]^2.
	borderCol := color.RGBA{R: 96, G: 108, B: 126, A: 255}
	drawGridLine(0, true, borderCol)
	drawGridLine(size-1, true, borderCol)
	drawGridLine(0, false, borderCol)
	drawGridLine(size-1, false, borderCol)

	stats := make(map[string]UVObjectStats, len(byObj))
	totalPix := float64(size * size)
	for _, id := range objOrder {
		st := byObj[id]
		ms := stretchByObj[id]
		var covered, overlapped int
		for _, c := range st.hitCnt {
			if c > 0 {
				covered++
				if c > 1 {
					overlapped++
				}
			}
		}
		var overlapRatio float64
		if covered > 0 {
			overlapRatio = float64(overlapped) / float64(covered)
		}
		var texelDensity float64
		if st.hasUV && ms.TotalArea3D > 1e-18 && ms.TotalAreaUV > 1e-18 {
			texelDensity = float64(uvSize) * math.Sqrt(ms.TotalAreaUV/ms.TotalArea3D)
		}
		info := UVObjectStats{
			Triangles:            st.tris,
			HasUV:                st.hasUV,
			Coverage:             round4Topo(float64(covered) / totalPix),
			OverlapRatio:         round4Topo(overlapRatio),
			OutOfBoundsTriangles: st.oob,
			ZeroAreaUVTriangles:  st.zero,
			AreaStretch:          round4Topo(ms.AreaStretch),
			AngleDistortion:      round4Topo(ms.AngleDistortion),
			TexelDensity:         round4Topo(texelDensity),
		}
		if opts.Channel == 1 {
			if st.hasUV {
				charts, minMargin := auditUV2ChartMetrics(st.uv2Meshes, uvSize)
				info.Charts = charts
				info.MinChartMarginPx = minMargin
			}
			ready := st.hasUV && st.oob == 0 && st.zero == 0 && info.OverlapRatio <= 0.01
			info.LightmapReady = &ready
		}
		if st.haveB {
			b := [4]float64{round4Topo(st.minU), round4Topo(st.minV), round4Topo(st.maxU), round4Topo(st.maxV)}
			info.Bounds = &b
		}
		if len(st.udimSet) > 0 {
			tiles := make([]int, 0, len(st.udimSet))
			for tile := range st.udimSet {
				tiles = append(tiles, tile)
			}
			slices.Sort(tiles)
			info.UDIMTiles = tiles
		}
		stats[id] = info
	}
	return img, stats, nil
}

func rasterizeUVTriStretch(stretchMax []float32, stretchHit []bool, size int, x0, y0, x1, y1, x2, y2 float64, val float32) {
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

func rasterizeUVTri(objHits, totalHits []uint16, size int, x0, y0, x1, y1, x2, y2 float64) {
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

func drawUVLine(img *image.RGBA, size int, x0, y0, x1, y1 float64, col color.RGBA) {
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
