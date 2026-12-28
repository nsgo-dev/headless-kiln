package mediatexdelight

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
)

// Minimap rendering style constants.
const (
	MinimapStyleTactical = "tactical"
	MinimapStyleTopo     = "topo"
	MinimapStyleRadar    = "radar"
	MinimapStyleHeight   = "height"
)

// Minimap option defaults and bounds.
const (
	DefaultMinimapSize            = 512
	MinimapMinSize                = 16
	MinimapMaxSize                = 4096
	DefaultMinimapPadding         = 0.05
	DefaultMinimapMaxSlopeDeg     = 45.0
	DefaultMinimapMaxStep         = 0.5
	DefaultMinimapContourInterval = 1.0
)

// MinimapTriangle is one world-space triangle (right-handed Y-up: X east, Y up, Z south).
type MinimapTriangle struct {
	A, B, C [3]float64
}

// MinimapOptions configures top-down orthographic minimap rasterization and styling.
type MinimapOptions struct {
	Size        int
	Padding     float64
	Style       string
	MaxSlopeDeg float64
	// MaxStep is the tallest step, in metres, that can be walked up. A surface that rises above the floor beside it by more, such as a wall top or a roof, is not walkable unless a stair or a ramp leads up to it. Zero makes every surface no steeper than MaxSlopeDeg walkable.
	MaxStep         float64
	ContourInterval float64
}

// MinimapMeta holds the exact world-to-pixel and pixel-to-world orthographic projection
// metadata so game HUDs can project world (X, Z) coordinates onto the minimap image.
type MinimapMeta struct {
	WorldMin        [3]float64 `json:"worldMin"`
	WorldMax        [3]float64 `json:"worldMax"`
	OriginXZ        [2]float64 `json:"originXZ"`
	MetersPerPixel  float64    `json:"metersPerPixel"`
	ImageSize       int        `json:"imageSize"`
	WalkablePercent float64    `json:"walkablePercent"`
	// WorldToPixel is a 2x3 row-major affine matrix [a, b, tx, c, d, ty]:
	//   px = a*x + b*z + tx
	//   py = c*x + d*z + ty
	WorldToPixel [6]float64 `json:"worldToPixel"`
	// PixelToWorld is the inverse 2x3 row-major affine matrix [a, b, tx, c, d, ty]:
	//   x = a*px + b*py + tx
	//   z = c*px + d*py + ty
	PixelToWorld [6]float64 `json:"pixelToWorld"`
}

// ProjectWorldToPixel maps world (x, z) coordinates to continuous pixel coordinates (px, py),
// where pixel (ix, iy) has its center at (ix+0.5, iy+0.5).
func (m MinimapMeta) ProjectWorldToPixel(x, z float64) (px, py float64) {
	px = m.WorldToPixel[0]*x + m.WorldToPixel[1]*z + m.WorldToPixel[2]
	py = m.WorldToPixel[3]*x + m.WorldToPixel[4]*z + m.WorldToPixel[5]
	return px, py
}

// ProjectPixelToWorld maps continuous pixel coordinates (px, py) back to world (x, z).
func (m MinimapMeta) ProjectPixelToWorld(px, py float64) (x, z float64) {
	x = m.PixelToWorld[0]*px + m.PixelToWorld[1]*py + m.PixelToWorld[2]
	z = m.PixelToWorld[3]*px + m.PixelToWorld[4]*py + m.PixelToWorld[5]
	return x, z
}

// MinimapResult holds the rasterized minimap image, binary walkable mask, and projection metadata.
type MinimapResult struct {
	Image        *image.RGBA
	WalkableMask *image.Gray
	Meta         MinimapMeta
	ContourCount int
}

// ParseMinimapStyle validates and normalizes a minimap style name.
func ParseMinimapStyle(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", MinimapStyleTactical:
		return MinimapStyleTactical, nil
	case MinimapStyleTopo:
		return MinimapStyleTopo, nil
	case MinimapStyleRadar:
		return MinimapStyleRadar, nil
	case MinimapStyleHeight:
		return MinimapStyleHeight, nil
	default:
		return "", fmt.Errorf("unknown style %q (want tactical, topo, radar or height)", s)
	}
}

type minimapRaster struct {
	size     int
	height   []float64
	normal   [][3]float64
	walkable []bool
	occupied []bool
	minH     float64
	maxH     float64
}

// BakeMinimap rasterizes world-space triangles from an orthographic top-down camera (+Y looking
// down, +X right, +Z down) and renders the chosen minimap style, binary walkable mask, and exact
// coordinate projection metadata.
func BakeMinimap(tris []MinimapTriangle, opts MinimapOptions) (*MinimapResult, error) {
	if len(tris) == 0 {
		return nil, errors.New("minimap: no triangles to rasterize")
	}
	if opts.Size == 0 {
		opts.Size = DefaultMinimapSize
	}
	if opts.Size < MinimapMinSize || opts.Size > MinimapMaxSize {
		return nil, fmt.Errorf("minimap: size must be between %d and %d, got %d", MinimapMinSize, MinimapMaxSize, opts.Size)
	}
	if math.IsNaN(opts.Padding) || math.IsInf(opts.Padding, 0) || opts.Padding < 0 || opts.Padding > 0.45 {
		return nil, fmt.Errorf("minimap: padding must be in [0, 0.45], got %v", opts.Padding)
	}
	style, err := ParseMinimapStyle(opts.Style)
	if err != nil {
		return nil, fmt.Errorf("minimap: %w", err)
	}
	if math.IsNaN(opts.MaxSlopeDeg) || math.IsInf(opts.MaxSlopeDeg, 0) || opts.MaxSlopeDeg < 0 || opts.MaxSlopeDeg >= 90 {
		return nil, fmt.Errorf("minimap: max slope must be in [0, 90), got %v", opts.MaxSlopeDeg)
	}
	if math.IsNaN(opts.MaxStep) || math.IsInf(opts.MaxStep, 0) || opts.MaxStep < 0 {
		return nil, fmt.Errorf("minimap: max step must be >= 0, got %v", opts.MaxStep)
	}
	if math.IsNaN(opts.ContourInterval) || math.IsInf(opts.ContourInterval, 0) || opts.ContourInterval < 0 {
		return nil, fmt.Errorf("minimap: contour interval must be >= 0, got %v", opts.ContourInterval)
	}

	worldMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	worldMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	validCount := 0

	type preparedTri struct {
		a, b, c    [3]float64
		normal     [3]float64
		walkable   bool
		isVertical bool
	}
	cosMaxSlope := math.Cos(opts.MaxSlopeDeg * math.Pi / 180.0)
	prepared := make([]preparedTri, 0, len(tris))

	for _, t := range tris {
		e1 := [3]float64{t.B[0] - t.A[0], t.B[1] - t.A[1], t.B[2] - t.A[2]}
		e2 := [3]float64{t.C[0] - t.A[0], t.C[1] - t.A[1], t.C[2] - t.A[2]}
		nx := e1[1]*e2[2] - e1[2]*e2[1]
		ny := e1[2]*e2[0] - e1[0]*e2[2]
		nz := e1[0]*e2[1] - e1[1]*e2[0]
		nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if nLen < 1e-12 {
			continue
		}
		nx /= nLen
		ny /= nLen
		nz /= nLen
		// Orient normal upward (+Y) for slope and hillshading.
		if ny < 0 {
			nx, ny, nz = -nx, -ny, -nz
		}
		for _, v := range [3][3]float64{t.A, t.B, t.C} {
			for axis := range 3 {
				if v[axis] < worldMin[axis] {
					worldMin[axis] = v[axis]
				}
				if v[axis] > worldMax[axis] {
					worldMax[axis] = v[axis]
				}
			}
		}
		area2D := (t.B[0]-t.A[0])*(t.C[2]-t.A[2]) - (t.B[2]-t.A[2])*(t.C[0]-t.A[0])
		prepared = append(prepared, preparedTri{
			a:          t.A,
			b:          t.B,
			c:          t.C,
			normal:     [3]float64{nx, ny, nz},
			walkable:   ny >= cosMaxSlope-1e-9,
			isVertical: math.Abs(area2D) <= 1e-12,
		})
		validCount++
	}
	if validCount == 0 {
		return nil, errors.New("minimap: all triangles are degenerate")
	}

	spanX := worldMax[0] - worldMin[0]
	spanZ := worldMax[2] - worldMin[2]
	span := math.Max(spanX, spanZ)
	if span < 1e-6 {
		span = 1.0
	}
	usableFrac := 1.0 - 2.0*opts.Padding
	worldExtent := span / usableFrac
	mpp := worldExtent / float64(opts.Size)
	centerX := 0.5 * (worldMin[0] + worldMax[0])
	centerZ := 0.5 * (worldMin[2] + worldMax[2])
	originX := centerX - 0.5*worldExtent
	originZ := centerZ - 0.5*worldExtent
	invMPP := 1.0 / mpp

	meta := MinimapMeta{
		WorldMin:       worldMin,
		WorldMax:       worldMax,
		OriginXZ:       [2]float64{originX, originZ},
		MetersPerPixel: mpp,
		ImageSize:      opts.Size,
		WorldToPixel:   [6]float64{invMPP, 0, -originX * invMPP, 0, invMPP, -originZ * invMPP},
		PixelToWorld:   [6]float64{mpp, 0, originX, 0, mpp, originZ},
	}

	nPix := opts.Size * opts.Size
	r := &minimapRaster{
		size:     opts.Size,
		height:   make([]float64, nPix),
		normal:   make([][3]float64, nPix),
		walkable: make([]bool, nPix),
		occupied: make([]bool, nPix),
	}

	// Pass 1: rasterize all non-vertical triangles onto the top-down height buffer.
	for _, t := range prepared {
		if t.isVertical {
			continue
		}
		ax, ay := meta.ProjectWorldToPixel(t.a[0], t.a[2])
		bx, by := meta.ProjectWorldToPixel(t.b[0], t.b[2])
		cx, cy := meta.ProjectWorldToPixel(t.c[0], t.c[2])

		area := (bx-ax)*(cy-ay) - (by-ay)*(cx-ax)
		if math.Abs(area) < 1e-12 {
			continue
		}
		invArea := 1.0 / area

		minX := int(math.Floor(math.Min(ax, math.Min(bx, cx))))
		maxX := int(math.Ceil(math.Max(ax, math.Max(bx, cx))))
		minY := int(math.Floor(math.Min(ay, math.Min(by, cy))))
		maxY := int(math.Ceil(math.Max(ay, math.Max(by, cy))))
		if minX < 0 {
			minX = 0
		}
		if maxX >= opts.Size {
			maxX = opts.Size - 1
		}
		if minY < 0 {
			minY = 0
		}
		if maxY >= opts.Size {
			maxY = opts.Size - 1
		}

		for py := minY; py <= maxY; py++ {
			sy := float64(py) + 0.5
			row := py * opts.Size
			for px := minX; px <= maxX; px++ {
				sx := float64(px) + 0.5
				w0 := ((bx-sx)*(cy-sy) - (by-sy)*(cx-sx)) * invArea
				w1 := ((cx-sx)*(ay-sy) - (cy-sy)*(ax-sx)) * invArea
				w2 := 1.0 - w0 - w1
				if w0 < -1e-6 || w1 < -1e-6 || w2 < -1e-6 {
					continue
				}
				h := w0*t.a[1] + w1*t.b[1] + w2*t.c[1]
				idx := row + px
				if !r.occupied[idx] || h > r.height[idx] {
					r.occupied[idx] = true
					r.height[idx] = h
					r.normal[idx] = t.normal
					r.walkable[idx] = t.walkable
				}
			}
		}
	}

	if opts.MaxStep > 0 {
		// Two pixels of one slope differ in height by as much as the slope rises over a pixel.
		r.dropRaised(max(opts.MaxStep, mpp*math.Tan(opts.MaxSlopeDeg*math.Pi/180)*1.01))
	}

	// Pass 2: rasterize zero-area vertical wall triangles as crisp 1px segments so thin
	// vertical walls rising above floors are captured in both styled output and walkable mask.
	for _, t := range prepared {
		if !t.isVertical {
			continue
		}
		edges := [3][2][3]float64{{t.a, t.b}, {t.b, t.c}, {t.c, t.a}}
		for _, e := range edges {
			p0, p1 := e[0], e[1]
			x0, y0 := meta.ProjectWorldToPixel(p0[0], p0[2])
			x1, y1 := meta.ProjectWorldToPixel(p1[0], p1[2])
			r.rasterizeVerticalSegment(x0, y0, p0[1], x1, y1, p1[1], t.normal, opts.MaxStep)
		}
	}

	// Compute occupied elevation range and walkable statistics.
	minH := math.Inf(1)
	maxH := math.Inf(-1)
	occupiedCount := 0
	walkableCount := 0
	mask := image.NewGray(image.Rect(0, 0, opts.Size, opts.Size))
	for i := range nPix {
		if !r.occupied[i] {
			continue
		}
		occupiedCount++
		if r.height[i] < minH {
			minH = r.height[i]
		}
		if r.height[i] > maxH {
			maxH = r.height[i]
		}
		if r.walkable[i] {
			walkableCount++
			mask.Pix[i] = 255
		}
	}
	if occupiedCount > 0 {
		r.minH = minH
		r.maxH = maxH
		meta.WalkablePercent = 100.0 * float64(walkableCount) / float64(occupiedCount)
	}

	var img *image.RGBA
	var contourCount int
	switch style {
	case MinimapStyleTactical:
		img = renderTacticalMinimap(r)
	case MinimapStyleTopo:
		img, contourCount = renderTopoMinimap(r, opts.ContourInterval)
	case MinimapStyleRadar:
		img = renderRadarMinimap(r)
	case MinimapStyleHeight:
		img = renderHeightMinimap(r)
	}

	return &MinimapResult{
		Image:        img,
		WalkableMask: mask,
		Meta:         meta,
		ContourCount: contourCount,
	}, nil
}

func (r *minimapRaster) rasterizeVerticalSegment(x0, y0, h0, x1, y1, h1 float64, normal [3]float64, maxStep float64) {
	dx := x1 - x0
	dy := y1 - y0
	steps := int(math.Ceil(math.Max(math.Abs(dx), math.Abs(dy)) * 2.0))
	if steps < 1 {
		steps = 1
	}
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		px := int(math.Floor(x0 + dx*t))
		py := int(math.Floor(y0 + dy*t))
		if px < 0 || px >= r.size || py < 0 || py >= r.size {
			continue
		}
		h := h0 + (h1-h0)*t
		idx := py*r.size + px
		// Only overwrite an existing floor pixel if this wall rises strictly above it,
		// so vertical side faces of a floor slab do not overwrite the floor's top rim.
		// The riser of a step low enough to walk up is not a wall either.
		if r.walkable[idx] && h <= r.height[idx]+maxStep {
			continue
		}
		if !r.occupied[idx] || h > r.height[idx]+1e-4 {
			r.occupied[idx] = true
			r.height[idx] = h
			r.normal[idx] = normal
			r.walkable[idx] = false
		}
	}
}

// raisedFloorShare is how large the floor below a surface must be, as a share of that surface, for the surface to count as raised over it. Below that the lower floor is a pit in a surface that is itself the floor.
const raisedFloorShare = 0.05

// raisedEdgeShare is how much of a surface's edge must fall straight to a lower floor, and not run into a slope too steep to walk, for the surface to count as raised. A landscape's steep slopes are here and there narrower than a pixel, which must not drop the plateau above them.
const raisedEdgeShare = 0.05

// dropRaised makes the surfaces that cannot be walked up to unwalkable: the tops of walls and furniture, and roofs. It splits the walkable pixels into surfaces within which neighbours differ in height by at most step, and drops each surface that stands above the floor beside it, directly, on another dropped surface or behind a parapet: a wall top smaller than the surface, that rises less above it than it stands above the floor on the wall's other side, and goes most of the way around. Slopes too steep to walk separate surfaces without a drop between two neighbouring pixels, so a plateau in a landscape, which has them nearly all around, stays walkable.
func (r *minimapRaster) dropRaised(step float64) {
	n := r.size
	surface := make([]int32, n*n)
	area := []int{0}
	sum := []float64{0}
	var stack []int
	neighbours := func(idx int, visit func(int)) {
		x, y := idx%n, idx/n
		if x > 0 {
			visit(idx - 1)
		}
		if x+1 < n {
			visit(idx + 1)
		}
		if y > 0 {
			visit(idx - n)
		}
		if y+1 < n {
			visit(idx + n)
		}
	}
	for i := range surface {
		if !r.walkable[i] || surface[i] != 0 {
			continue
		}
		id := int32(len(area))
		area, sum = append(area, 0), append(sum, 0)
		surface[i] = id
		stack = append(stack[:0], i)
		for len(stack) > 0 {
			at := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			area[id]++
			sum[id] += r.height[at]
			neighbours(at, func(to int) {
				if r.walkable[to] && surface[to] == 0 && math.Abs(r.height[to]-r.height[at]) <= step {
					surface[to] = id
					stack = append(stack, to)
				}
			})
		}
	}

	// drops[a][b] counts the pixels along which surface a stands above surface b, less those along which b stands above a.
	drops := make([]map[int32]int, len(area))
	// steep counts the pixels along which a surface borders a slope too steep to walk.
	steep := make([]int, len(area))
	for i, a := range surface {
		if a == 0 {
			continue
		}
		neighbours(i, func(to int) {
			b := surface[to]
			if b == 0 && r.occupied[to] {
				steep[a]++
			}
			if b == 0 || a == b {
				return
			}
			if drops[a] == nil {
				drops[a] = map[int32]int{}
			}
			if r.height[i] > r.height[to] {
				drops[a][b]++
			} else {
				drops[a][b]--
			}
		})
	}

	mean := func(a int32) float64 { return sum[a] / float64(area[a]) }
	order := make([]int32, 0, len(area)-1)
	for id := 1; id < len(area); id++ {
		order = append(order, int32(id))
	}
	slices.SortStableFunc(order, func(a, b int32) int { return cmp.Compare(mean(a), mean(b)) })
	// under[a] is the area of the floor that a dropped surface a stands above, 0 for one that is not dropped.
	under := make([]int, len(area))
	for _, a := range order {
		floor, through, edge := 0, 0, 0
		beyond, parapet := 0, 0
		for b, over := range drops[a] {
			switch {
			case over > 0 && under[b] > 0:
				edge += over
				through = max(through, under[b])
			case over > 0:
				edge += over
				floor += area[b]
			case over < 0 && area[b] < area[a]:
				for c, n := range drops[b] {
					if n > 0 && c != a && mean(b)-mean(a) < mean(a)-mean(c) {
						beyond = max(beyond, area[c], under[c])
						parapet -= over
						over = 0
					}
				}
			}
		}
		if 2*parapet > edge+steep[a] {
			// The parapet goes most of the way around, as it does on a roof.
			edge += parapet
			through = max(through, beyond)
		}
		floor = max(floor, through)
		if edge > 0 && float64(floor) >= raisedFloorShare*float64(area[a]) && float64(edge) >= raisedEdgeShare*float64(edge+steep[a]) {
			under[a] = floor
		}
	}
	for i, a := range surface {
		if under[a] > 0 {
			r.walkable[i] = false
		}
	}
}

func (r *minimapRaster) elev(idx int) float64 {
	span := r.maxH - r.minH
	if span <= 1e-9 {
		return 0.5
	}
	v := (r.height[idx] - r.minH) / span
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func (r *minimapRaster) cliffThreshold() float64 {
	span := r.maxH - r.minH
	t := span * 0.08
	if t < 0.25 {
		t = 0.25
	}
	return t
}

func (r *minimapRaster) isBoundaryEdge(x, y int) bool {
	idx := y*r.size + x
	if !r.occupied[idx] {
		return false
	}
	for _, d := range [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		nx, ny := x+d[0], y+d[1]
		if nx < 0 || nx >= r.size || ny < 0 || ny >= r.size || !r.occupied[ny*r.size+nx] {
			return true
		}
	}
	return false
}

func (r *minimapRaster) isWalkableEdge(x, y int, cliffThresh float64) bool {
	idx := y*r.size + x
	if !r.occupied[idx] || !r.walkable[idx] {
		return false
	}
	h := r.height[idx]
	for _, d := range [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		nx, ny := x+d[0], y+d[1]
		if nx < 0 || nx >= r.size || ny < 0 || ny >= r.size {
			return true
		}
		nidx := ny*r.size + nx
		if !r.occupied[nidx] || !r.walkable[nidx] {
			return true
		}
		if math.Abs(r.height[nidx]-h) > cliffThresh {
			return true
		}
	}
	return false
}

func (r *minimapRaster) isCliffEdge(x, y int, cliffThresh float64) bool {
	idx := y*r.size + x
	if !r.occupied[idx] {
		return false
	}
	h := r.height[idx]
	for _, d := range [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		nx, ny := x+d[0], y+d[1]
		if nx < 0 || nx >= r.size || ny < 0 || ny >= r.size {
			continue
		}
		nidx := ny*r.size + nx
		if r.occupied[nidx] && math.Abs(r.height[nidx]-h) > cliffThresh {
			return true
		}
	}
	return false
}

// hillshade computes a directional NW-top Lambertian shading factor in [0, 1].
func hillshade(n [3]float64) float64 {
	// Normalized NW-top light vector (-0.45, 0.78, -0.43).
	const lx, ly, lz = -0.4505, 0.7809, -0.4305
	d := n[0]*lx + n[1]*ly + n[2]*lz
	if d < 0 {
		return 0
	}
	if d > 1 {
		return 1
	}
	return d
}

func renderTacticalMinimap(r *minimapRaster) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, r.size, r.size))
	bg := color.RGBA{R: 18, G: 22, B: 30, A: 255}
	outline := color.RGBA{R: 10, G: 13, B: 18, A: 255}
	cliffThresh := r.cliffThreshold()

	for y := 0; y < r.size; y++ {
		for x := 0; x < r.size; x++ {
			idx := y*r.size + x
			if !r.occupied[idx] {
				img.SetRGBA(x, y, bg)
				continue
			}
			if r.isBoundaryEdge(x, y) || r.isCliffEdge(x, y, cliffThresh) {
				img.SetRGBA(x, y, outline)
				continue
			}
			e := r.elev(idx)
			shade := 0.88 + 0.18*hillshade(r.normal[idx])
			if r.walkable[idx] {
				if r.isWalkableEdge(x, y, cliffThresh) {
					img.SetRGBA(x, y, outline)
					continue
				}
				// Stylized tactical floor slate modulated by elevation.
				cr := clampByte((76.0 + 66.0*e) * shade)
				cg := clampByte((90.0 + 70.0*e) * shade)
				cb := clampByte((106.0 + 72.0*e) * shade)
				img.SetRGBA(x, y, color.RGBA{R: cr, G: cg, B: cb, A: 255})
			} else {
				// Impassable wall / steep slope silhouette.
				cr := clampByte((40.0 + 22.0*e) * shade)
				cg := clampByte((44.0 + 20.0*e) * shade)
				cb := clampByte((54.0 + 22.0*e) * shade)
				img.SetRGBA(x, y, color.RGBA{R: cr, G: cg, B: cb, A: 255})
			}
		}
	}
	return img
}

func renderTopoMinimap(r *minimapRaster, contourInterval float64) (*image.RGBA, int) {
	img := image.NewRGBA(image.Rect(0, 0, r.size, r.size))
	bg := color.RGBA{R: 24, G: 30, B: 36, A: 255}
	borderCol := color.RGBA{R: 16, G: 20, B: 24, A: 255}

	interval := contourInterval
	if interval <= 0 {
		span := r.maxH - r.minH
		if span > 1e-6 {
			interval = span / 10.0
		} else {
			interval = DefaultMinimapContourInterval
		}
	}

	contourCount := 0
	for y := 0; y < r.size; y++ {
		for x := 0; x < r.size; x++ {
			idx := y*r.size + x
			if !r.occupied[idx] {
				img.SetRGBA(x, y, bg)
				continue
			}
			if r.isBoundaryEdge(x, y) {
				img.SetRGBA(x, y, borderCol)
				continue
			}
			e := r.elev(idx)
			br, bgc, bb := hypsometricColor(e)
			shade := 0.62 + 0.50*hillshade(r.normal[idx])
			cr := br * shade
			cg := bgc * shade
			cb := bb * shade

			// Detect iso-elevation contour crossings against right and bottom occupied neighbors.
			// Offset by a tiny epsilon so flat plateaus sitting on exact multiples of interval
			// do not flicker across bands due to barycentric rounding.
			band := int(math.Floor(r.height[idx]/interval + 1e-7))
			isContour := false
			isMajor := false
			if x+1 < r.size {
				nidx := y*r.size + (x + 1)
				if r.occupied[nidx] {
					nb := int(math.Floor(r.height[nidx]/interval + 1e-7))
					if nb != band {
						isContour = true
						hi := band
						if nb > hi {
							hi = nb
						}
						if hi%5 == 0 {
							isMajor = true
						}
					}
				}
			}
			if y+1 < r.size {
				nidx := (y+1)*r.size + x
				if r.occupied[nidx] {
					nb := int(math.Floor(r.height[nidx]/interval + 1e-7))
					if nb != band {
						isContour = true
						hi := band
						if nb > hi {
							hi = nb
						}
						if hi%5 == 0 {
							isMajor = true
						}
					}
				}
			}

			if isContour {
				contourCount++
				if isMajor {
					cr = cr*0.18 + 38.0*0.82
					cg = cg*0.18 + 30.0*0.82
					cb = cb*0.18 + 22.0*0.82
				} else {
					cr = cr*0.45 + 64.0*0.55
					cg = cg*0.45 + 52.0*0.55
					cb = cb*0.45 + 40.0*0.55
				}
			}
			img.SetRGBA(x, y, color.RGBA{
				R: clampByte(cr),
				G: clampByte(cg),
				B: clampByte(cb),
				A: 255,
			})
		}
	}
	return img, contourCount
}

// hypsometricColor maps normalized elevation [0, 1] onto a classic topographic palette.
func hypsometricColor(t float64) (r, g, b float64) {
	type stop struct {
		t       float64
		r, g, b float64
	}
	stops := []stop{
		{0.00, 66, 108, 78},
		{0.35, 122, 152, 98},
		{0.65, 186, 172, 128},
		{0.85, 172, 148, 126},
		{1.00, 224, 222, 218},
	}
	if t <= stops[0].t {
		return stops[0].r, stops[0].g, stops[0].b
	}
	for i := 1; i < len(stops); i++ {
		if t <= stops[i].t {
			u := (t - stops[i-1].t) / (stops[i].t - stops[i-1].t)
			return stops[i-1].r + u*(stops[i].r-stops[i-1].r),
				stops[i-1].g + u*(stops[i].g-stops[i-1].g),
				stops[i-1].b + u*(stops[i].b-stops[i-1].b)
		}
	}
	last := stops[len(stops)-1]
	return last.r, last.g, last.b
}

func renderRadarMinimap(r *minimapRaster) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, r.size, r.size))
	cliffThresh := r.cliffThreshold()

	gridStep := r.size / 8
	if gridStep < 16 {
		gridStep = 16
	}

	// Base dark HUD background, subtle grid lines + ticks, and interior fills.
	for y := 0; y < r.size; y++ {
		onGridY := y%gridStep == 0
		for x := 0; x < r.size; x++ {
			idx := y*r.size + x
			onGridX := x%gridStep == 0

			var cr, cg, cb float64
			if !r.occupied[idx] {
				cr, cg, cb = 7, 13, 20
			} else if r.walkable[idx] {
				e := r.elev(idx)
				cr = 12 + 8*e
				cg = 30 + 18*e
				cb = 44 + 22*e
			} else {
				cr, cg, cb = 36, 24, 16
			}

			// Grid lines and intersection crosshair ticks.
			if onGridX || onGridY {
				cr += 8
				cg += 18
				cb += 24
			}
			dxTick := x % gridStep
			if dxTick > gridStep/2 {
				dxTick = gridStep - dxTick
			}
			dyTick := y % gridStep
			if dyTick > gridStep/2 {
				dyTick = gridStep - dyTick
			}
			if (dxTick == 0 && dyTick <= 3) || (dyTick == 0 && dxTick <= 3) {
				cr += 16
				cg += 36
				cb += 48
			}

			img.SetRGBA(x, y, color.RGBA{
				R: clampByte(cr),
				G: clampByte(cg),
				B: clampByte(cb),
				A: 255,
			})
		}
	}

	// Collect glowing cyan walkable edges and amber wall/obstacle edges.
	type edgePt struct {
		x, y  int
		amber bool
	}
	var edges []edgePt
	for y := 0; y < r.size; y++ {
		for x := 0; x < r.size; x++ {
			idx := y*r.size + x
			if !r.occupied[idx] {
				continue
			}
			if r.walkable[idx] {
				if r.isWalkableEdge(x, y, cliffThresh) {
					edges = append(edges, edgePt{x: x, y: y, amber: false})
				}
			} else if r.isBoundaryEdge(x, y) || r.isCliffEdge(x, y, cliffThresh) || hasWalkableNeighbor(r, x, y) {
				edges = append(edges, edgePt{x: x, y: y, amber: true})
			}
		}
	}

	// Accumulate soft glow halo into float buffers, then composite additively.
	nPix := r.size * r.size
	glowR := make([]float64, nPix)
	glowG := make([]float64, nPix)
	glowB := make([]float64, nPix)

	const glowRadius = 3
	for _, ep := range edges {
		for dy := -glowRadius; dy <= glowRadius; dy++ {
			ny := ep.y + dy
			if ny < 0 || ny >= r.size {
				continue
			}
			for dx := -glowRadius; dx <= glowRadius; dx++ {
				nx := ep.x + dx
				if nx < 0 || nx >= r.size {
					continue
				}
				dist := math.Sqrt(float64(dx*dx + dy*dy))
				if dist > glowRadius {
					continue
				}
				w := 1.0 - dist/float64(glowRadius+0.5)
				w = w * w
				nidx := ny*r.size + nx
				if ep.amber {
					if 255*w > glowR[nidx] {
						glowR[nidx] = 255 * w
					}
					if 175*w > glowG[nidx] {
						glowG[nidx] = 175 * w
					}
					if 40*w > glowB[nidx] {
						glowB[nidx] = 40 * w
					}
				} else {
					if 40*w > glowR[nidx] {
						glowR[nidx] = 40 * w
					}
					if 235*w > glowG[nidx] {
						glowG[nidx] = 235 * w
					}
					if 255*w > glowB[nidx] {
						glowB[nidx] = 255 * w
					}
				}
			}
		}
	}

	for y := 0; y < r.size; y++ {
		for x := 0; x < r.size; x++ {
			idx := y*r.size + x
			if glowR[idx] == 0 && glowG[idx] == 0 && glowB[idx] == 0 {
				continue
			}
			c := img.RGBAAt(x, y)
			img.SetRGBA(x, y, color.RGBA{
				R: clampByte(float64(c.R) + glowR[idx]),
				G: clampByte(float64(c.G) + glowG[idx]),
				B: clampByte(float64(c.B) + glowB[idx]),
				A: 255,
			})
		}
	}
	return img
}

func hasWalkableNeighbor(r *minimapRaster, x, y int) bool {
	for _, d := range [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		nx, ny := x+d[0], y+d[1]
		if nx >= 0 && nx < r.size && ny >= 0 && ny < r.size {
			nidx := ny*r.size + nx
			if r.occupied[nidx] && r.walkable[nidx] {
				return true
			}
		}
	}
	return false
}

func renderHeightMinimap(r *minimapRaster) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, r.size, r.size))
	span := r.maxH - r.minH
	for y := 0; y < r.size; y++ {
		for x := 0; x < r.size; x++ {
			idx := y*r.size + x
			if !r.occupied[idx] {
				img.SetRGBA(x, y, color.RGBA{R: 0, G: 0, B: 0, A: 255})
				continue
			}
			var v uint8
			if span <= 1e-9 {
				v = 128
			} else {
				v = clampByte(math.Round(r.elev(idx) * 255.0))
			}
			img.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return img
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}
