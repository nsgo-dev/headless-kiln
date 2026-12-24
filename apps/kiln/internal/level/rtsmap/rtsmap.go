// Package rtsmap turns a 3D level into the grid data a real-time strategy or tactics game on NSGo Game runs on, behind `kiln rtsmap`: walkable and buildable cells, cliff levels, start and resource locations and the cells that block vision, written as an NSGo Game Tiled map a game reads with `tilemap.LoadTiled`, the `fog.Fog` snapshot `fog.NewFromTilemap` gives for it, and a top-down minimap of the same grid.
//
// The grid goes in a Tiled map whose tile flags a game turns into a pathfind.Grid. NSGo Game's pkg/rts has a map document now (rts.Map, pkg/rts/map.go:110, read by rts.ParseMap); writing it is pending because it holds cliff levels from -128 to 127 (pkg/rts/map.go:16-18) where kiln gives a cell up to MaxLevel 255 (https://github.com/nsgo-dev/nsgo-game/issues/4454).
//
// The level is seen from above with X as the column and Z as the row, each cell Options.Cell wide. Every cell is sampled on an Options.Samples square of vertical rays: the ground under a sample is the lowest upward face the ray meets, or, when some meshes are terrain, the highest upward terrain face; anything else between Options.ObstacleHeight and Options.AgentHeight above the ground is an obstacle, and an obstacle reaching Options.BlockerHeight blocks vision. Faces too steep for a vertical ray, such as thin walls, are clipped to the cell instead.
package rtsmap

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
)

// Marker kinds.
const (
	KindStart    = "start"
	KindResource = "resource"
)

// MaxCells is the largest grid Build makes.
const MaxCells = 1 << 20

// MaxRays is the most vertical rays Build casts, the cells times Options.Samples squared.
const MaxRays = 1 << 24

// MaxLevel is the highest cliff level Build gives a cell.
const MaxLevel = 255

// Defaults for Options.
const (
	DefaultCell           = 1.0
	DefaultSamples        = 3
	DefaultWalkSlope      = 40.0
	DefaultBuildSlope     = 12.0
	DefaultStep           = 0.4
	DefaultObstacleHeight = 0.3
	DefaultAgentHeight    = 2.0
	DefaultBlockerHeight  = 2.0
	DefaultLevelHeight    = 2.0
	MaxSamples            = 8
)

// steepNormalY is the largest |normal.y| of a face clipped to cells rather than met by vertical rays alone: faces within about 81 degrees of vertical.
const steepNormalY = 0.15

// groundEps is how far above the ground a ray hit must lie to count as something standing on it.
const groundEps = 1e-3

// Options configures Build.
type Options struct {
	// Cell is the side of a cell in world units.
	Cell float64
	// Samples is the number of vertical rays along each side of a cell.
	Samples int
	// WalkSlope is the steepest ground, in degrees, a unit walks on; steeper ground and steps taller than Step and steeper than this are cliffs.
	WalkSlope float64
	// BuildSlope is the steepest ground, in degrees, a building stands on.
	BuildSlope float64
	// Step is the tallest height difference between neighbouring samples a unit steps up without it counting against WalkSlope.
	Step float64
	// ObstacleHeight is how far above the ground geometry must reach to block a cell.
	ObstacleHeight float64
	// AgentHeight is the clearance a unit needs: closed geometry wholly above it, such as a closed tree canopy or bridge, blocks no cell, while a one-sided upward plane counts as solid down to the ground.
	AgentHeight float64
	// BlockerHeight is how far above the ground an obstacle must reach to block vision.
	BlockerHeight float64
	// LevelHeight is the height of one cliff level.
	LevelHeight float64
}

// DefaultOptions returns the defaults.
func DefaultOptions() Options {
	return Options{
		Cell:           DefaultCell,
		Samples:        DefaultSamples,
		WalkSlope:      DefaultWalkSlope,
		BuildSlope:     DefaultBuildSlope,
		Step:           DefaultStep,
		ObstacleHeight: DefaultObstacleHeight,
		AgentHeight:    DefaultAgentHeight,
		BlockerHeight:  DefaultBlockerHeight,
		LevelHeight:    DefaultLevelHeight,
	}
}

// Validate reports the first option out of range.
func (o Options) Validate() error {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	switch {
	case !finite(o.Cell) || o.Cell <= 0:
		return fmt.Errorf("cell must be a positive number, got %v", o.Cell)
	case o.Samples < 1 || o.Samples > MaxSamples:
		return fmt.Errorf("samples must lie in 1..%d, got %d", MaxSamples, o.Samples)
	case !finite(o.WalkSlope) || o.WalkSlope <= 0 || o.WalkSlope >= 90:
		return fmt.Errorf("walk slope must lie in (0, 90) degrees, got %v", o.WalkSlope)
	case !finite(o.BuildSlope) || o.BuildSlope < 0 || o.BuildSlope > o.WalkSlope:
		return fmt.Errorf("build slope must lie in [0, walk slope %v] degrees, got %v", o.WalkSlope, o.BuildSlope)
	case !finite(o.Step) || o.Step < 0:
		return fmt.Errorf("step must be at least 0, got %v", o.Step)
	case !finite(o.ObstacleHeight) || o.ObstacleHeight <= 0:
		return fmt.Errorf("obstacle height must be positive, got %v", o.ObstacleHeight)
	case !finite(o.AgentHeight) || o.AgentHeight <= o.ObstacleHeight:
		return fmt.Errorf("agent height must exceed the obstacle height %v, got %v", o.ObstacleHeight, o.AgentHeight)
	case !finite(o.BlockerHeight) || o.BlockerHeight <= o.ObstacleHeight:
		return fmt.Errorf("blocker height must exceed the obstacle height %v, got %v", o.ObstacleHeight, o.BlockerHeight)
	case !finite(o.LevelHeight) || o.LevelHeight <= 0:
		return fmt.Errorf("level height must be positive, got %v", o.LevelHeight)
	}
	return nil
}

// Mesh is the world-space triangles of one object of the level.
type Mesh struct {
	Object string
	// Terrain marks the ground: when any mesh is terrain, only terrain gives ground and everything else stands on it.
	Terrain bool
	Tris    [][3][3]float64
}

// Marker is a start or resource location in the level.
type Marker struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	// Pos is the marker's world position.
	Pos [3]float64 `json:"pos"`
}

// Input is what Build reads.
type Input struct {
	Meshes  []Mesh
	Markers []Marker
	// NavTris, when not nil, are the triangles of a navigation mesh: a cell is walkable only when its centre lies on one within AgentHeight of its ground.
	NavTris [][3][3]float64
}

// Cell is what Build finds in one cell.
type Cell struct {
	// Ground reports whether every ray in the cell met ground.
	Ground bool
	// Height is the mean ground height.
	Height float64
	// Slope is the steepest ground in the cell, in degrees, from its faces and from the height differences between its rays.
	Slope float64
	// Level is the cliff level, the ground's height above the lowest cell's in LevelHeight steps.
	Level int
	// Obstacle reports geometry standing in the cell between ObstacleHeight and AgentHeight.
	Obstacle bool
	// Cliff reports ground too steep to walk.
	Cliff bool
	// OffNav reports a cell off the navigation mesh given.
	OffNav bool
	// VisionBlocker reports an obstacle at least BlockerHeight tall.
	VisionBlocker bool
	// Walkable reports a cell with ground, neither obstacle nor cliff, and on the navigation mesh when there is one.
	Walkable bool
	// Buildable reports a walkable cell no steeper than BuildSlope.
	Buildable bool
}

// Placed is a marker and the cell it falls in.
type Placed struct {
	Marker
	Col int `json:"col"`
	Row int `json:"row"`
}

// Map is a level's grid.
type Map struct {
	Cols, Rows int
	// Cell is the side of a cell in world units.
	Cell float64
	// OriginX and OriginZ are the world X and Z of cell (0, 0)'s corner; columns grow along +X and rows along +Z.
	OriginX, OriginZ float64
	// BaseHeight is the ground height of cliff level 0.
	BaseHeight float64
	// LevelHeight is the height of one cliff level.
	LevelHeight float64
	// Cells are the cells, row by row.
	Cells []Cell
	// Markers are the markers with their cells, starts first, each kind in the order given.
	Markers []Placed
}

// At returns the cell at (col, row).
func (m *Map) At(col, row int) *Cell { return &m.Cells[row*m.Cols+col] }

// CellOf returns the cell world (x, z) falls in, clamped to the grid.
func (m *Map) CellOf(x, z float64) (col, row int) {
	col = min(max(int(math.Floor((x-m.OriginX)/m.Cell)), 0), m.Cols-1)
	row = min(max(int(math.Floor((z-m.OriginZ)/m.Cell)), 0), m.Rows-1)
	return col, row
}

// MaxLevel returns the highest cliff level.
func (m *Map) MaxLevel() int {
	top := 0
	for _, c := range m.Cells {
		top = max(top, c.Level)
	}
	return top
}

// tri is one triangle with what the sampling needs.
type tri struct {
	v          [3][3]float64
	nx, ny, nz float64 // unit normal
	terrain    bool
	steep      bool
	ray        bool // has XZ area, so vertical rays can meet it
}

// hit is a vertical ray meeting a triangle.
type hit struct {
	y       float64
	ny      float64
	terrain bool
}

// sample is what one vertical ray finds.
type sample struct {
	ground   bool
	g        float64
	slope    float64
	obstacle bool
	tall     bool
}

// Build samples the level in into a grid.
func Build(in Input, o Options) (*Map, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	terrainMode := false
	var tris []tri
	for _, m := range in.Meshes {
		terrainMode = terrainMode || m.Terrain
		for _, v := range m.Tris {
			t, ok := newTri(v)
			if !ok {
				continue
			}
			t.terrain = m.Terrain
			tris = append(tris, t)
		}
	}
	if len(tris) == 0 {
		return nil, errors.New("the level has no triangles")
	}
	minX, minZ := math.Inf(1), math.Inf(1)
	maxX, maxZ := math.Inf(-1), math.Inf(-1)
	grow := func(p [3]float64) {
		minX, maxX = min(minX, p[0]), max(maxX, p[0])
		minZ, maxZ = min(minZ, p[2]), max(maxZ, p[2])
	}
	for _, t := range tris {
		for _, p := range t.v {
			grow(p)
		}
	}
	for _, mk := range in.Markers {
		// A non-finite position, as an overflowing world transform gives, would turn the grid bounds into NaN or Inf.
		if !finite(mk.Pos) {
			return nil, fmt.Errorf("marker %s has a non-finite position %v", mk.Name, mk.Pos)
		}
		grow(mk.Pos)
	}
	m := &Map{Cell: o.Cell, LevelHeight: o.LevelHeight}
	m.OriginX = math.Floor(minX/o.Cell) * o.Cell
	m.OriginZ = math.Floor(minZ/o.Cell) * o.Cell
	// The extent is checked as a float first: converting one out of int's range to int is implementation-defined and differs between architectures.
	cols := max(1, math.Ceil((maxX-m.OriginX)/o.Cell-1e-9))
	rows := max(1, math.Ceil((maxZ-m.OriginZ)/o.Cell-1e-9))
	if math.IsNaN(cols*rows) || cols*rows > MaxCells {
		return nil, fmt.Errorf("the level is %.0fx%.0f cells, over %d; raise the cell size", cols, rows, MaxCells)
	}
	if rays := cols * rows * float64(o.Samples*o.Samples); rays > MaxRays {
		return nil, fmt.Errorf("the level is %.0fx%.0f cells of %d rays, over %d rays; lower the samples or raise the cell size", cols, rows, o.Samples*o.Samples, MaxRays)
	}
	m.Cols, m.Rows = int(cols), int(rows)
	m.Cells = make([]Cell, m.Cols*m.Rows)

	bins := m.bin(tris)
	samples := m.sampleAll(tris, bins, terrainMode, o)
	m.classify(tris, bins, samples, terrainMode, o)
	if in.NavTris != nil {
		m.applyNav(in.NavTris, o)
	}
	if err := m.levels(o); err != nil {
		return nil, err
	}
	m.place(in.Markers)
	return m, nil
}

// finite reports whether every coordinate of p is a number other than ±Inf.
func finite(p [3]float64) bool {
	for _, c := range p {
		if math.IsNaN(c) || math.IsInf(c, 0) {
			return false
		}
	}
	return true
}

func newTri(v [3][3]float64) (tri, bool) {
	for _, p := range v {
		if !finite(p) {
			return tri{}, false
		}
	}
	e1 := sub(v[1], v[0])
	e2 := sub(v[2], v[0])
	n := [3]float64{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
	l := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
	if l < 1e-15 {
		return tri{}, false
	}
	ny := n[1] / l
	return tri{v: v, nx: n[0] / l, ny: ny, nz: n[2] / l, steep: math.Abs(ny) < steepNormalY, ray: math.Abs(n[1]) > 1e-12}, true
}

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

// bin lists, for every cell, the triangles whose XZ bounds, grown by edgeBand, overlap it, so a face on a cell boundary is in the bins of the cells on both sides.
func (m *Map) bin(tris []tri) [][]int32 {
	bins := make([][]int32, len(m.Cells))
	band := m.edgeBand()
	for i, t := range tris {
		lx, hx := math.Min(t.v[0][0], math.Min(t.v[1][0], t.v[2][0])), math.Max(t.v[0][0], math.Max(t.v[1][0], t.v[2][0]))
		lz, hz := math.Min(t.v[0][2], math.Min(t.v[1][2], t.v[2][2])), math.Max(t.v[0][2], math.Max(t.v[1][2], t.v[2][2]))
		c0, r0 := m.CellOf(lx-band, lz-band)
		c1, r1 := m.CellOf(hx+band, hz+band)
		for r := r0; r <= r1; r++ {
			for c := c0; c <= c1; c++ {
				bins[r*m.Cols+c] = append(bins[r*m.Cols+c], int32(i))
			}
		}
	}
	return bins
}

// edgeBand is how close to a cell boundary a steep face counts as lying on it.
func (m *Map) edgeBand() float64 { return m.Cell * 1e-4 }

// rayHits returns where the vertical line through (x, z) meets the triangles of bin.
func rayHits(tris []tri, bin []int32, x, z float64, out []hit) []hit {
	out = out[:0]
	for _, i := range bin {
		t := &tris[i]
		if !t.ray {
			continue
		}
		if y, ok := verticalHit(t.v, x, z); ok {
			out = append(out, hit{y: y, ny: t.ny, terrain: t.terrain})
		}
	}
	return out
}

// verticalHit returns the height at which the vertical line through (x, z) meets the triangle v, edges included.
func verticalHit(v [3][3]float64, x, z float64) (float64, bool) {
	ax, az := v[0][0], v[0][2]
	bx, bz := v[1][0], v[1][2]
	cx, cz := v[2][0], v[2][2]
	d := (bz-cz)*(ax-cx) + (cx-bx)*(az-cz)
	if math.Abs(d) < 1e-15 {
		return 0, false
	}
	w0 := ((bz-cz)*(x-cx) + (cx-bx)*(z-cz)) / d
	w1 := ((cz-az)*(x-cx) + (ax-cx)*(z-cz)) / d
	w2 := 1 - w0 - w1
	const eps = -1e-9
	if w0 < eps || w1 < eps || w2 < eps {
		return 0, false
	}
	return w0*v[0][1] + w1*v[1][1] + w2*v[2][1], true
}

func (m *Map) sampleAll(tris []tri, bins [][]int32, terrainMode bool, o Options) []sample {
	s := o.Samples
	sw, sh := m.Cols*s, m.Rows*s
	d := o.Cell / float64(s)
	out := make([]sample, sw*sh)
	var hits []hit
	for sj := range sh {
		for si := range sw {
			x := m.OriginX + (float64(si)+0.5)*d
			z := m.OriginZ + (float64(sj)+0.5)*d
			hits = rayHits(tris, bins[(sj/s)*m.Cols+si/s], x, z, hits)
			out[sj*sw+si] = sampleRay(hits, terrainMode, o)
		}
	}
	return out
}

// sampleRay finds the ground among hits and what stands on it.
func sampleRay(hits []hit, terrainMode bool, o Options) sample {
	var smp sample
	for _, h := range hits {
		if h.ny <= 0 || (terrainMode && !h.terrain) {
			continue
		}
		better := !smp.ground || (terrainMode && h.y > smp.g) || (!terrainMode && h.y < smp.g)
		if better {
			smp.ground, smp.g = true, h.y
			smp.slope = math.Acos(math.Min(1, h.ny)) * 180 / math.Pi
		}
	}
	if !smp.ground {
		return smp
	}
	slices.SortFunc(hits, func(a, b hit) int {
		if c := cmp.Compare(b.y, a.y); c != 0 {
			return c
		}
		return cmp.Compare(b.ny, a.ny)
	})
	g := smp.g
	check := func(lo, hi float64) {
		if hi > g+o.ObstacleHeight && lo < g+o.AgentHeight {
			smp.obstacle = true
			if hi >= g+o.BlockerHeight {
				smp.tall = true
			}
		}
	}
	// Walking down from the top, an upward face enters solid geometry and the next downward face leaves it; solid still open at the ground stands on it.
	inside, top := false, 0.0
	for _, h := range hits {
		if h.y <= g+groundEps {
			break
		}
		switch {
		case h.ny > 0 && !inside:
			inside, top = true, h.y
		case h.ny < 0 && inside:
			check(h.y, top)
			inside = false
		case h.ny < 0:
			check(h.y, h.y)
		}
	}
	if inside {
		check(g, top)
	}
	return smp
}

// classify gathers each cell's samples, clips steep faces to it and finds cliffs from the height differences between neighbouring samples.
func (m *Map) classify(tris []tri, bins [][]int32, samples []sample, terrainMode bool, o Options) {
	s := o.Samples
	sw := m.Cols * s
	d := o.Cell / float64(s)
	gmin := make([]float64, len(m.Cells))
	gmax := make([]float64, len(m.Cells))
	faceSlope := make([]float64, len(m.Cells))
	for r := range m.Rows {
		for c := range m.Cols {
			i := r*m.Cols + c
			cell := &m.Cells[i]
			cell.Ground = true
			lo, hi, sum := math.Inf(1), math.Inf(-1), 0.0
			for sj := r * s; sj < (r+1)*s; sj++ {
				for si := c * s; si < (c+1)*s; si++ {
					smp := samples[sj*sw+si]
					if !smp.ground {
						cell.Ground = false
						continue
					}
					sum += smp.g
					lo, hi = min(lo, smp.g), max(hi, smp.g)
					faceSlope[i] = max(faceSlope[i], smp.slope)
					cell.Obstacle = cell.Obstacle || smp.obstacle
					cell.VisionBlocker = cell.VisionBlocker || smp.tall
				}
			}
			if cell.Ground {
				cell.Height = sum / float64(s*s)
				cell.Slope = faceSlope[i]
			}
			gmin[i], gmax[i] = lo, hi
		}
	}
	// Steep faces, such as walls a ray slips past, clipped to each cell. A face lying on a cell boundary, such as a fence snapped to whole units, counts for the cell behind it, against its normal: for a box's side that is the box's own cell, which its top already blocks, and for a single-quad fence it is one row of cells, so nothing crosses it.
	band := m.edgeBand()
	for r := range m.Rows {
		for c := range m.Cols {
			i := r*m.Cols + c
			cell := &m.Cells[i]
			if !cell.Ground {
				continue
			}
			cx0, cz0 := m.OriginX+float64(c)*o.Cell, m.OriginZ+float64(r)*o.Cell
			cx1, cz1 := cx0+o.Cell, cz0+o.Cell
			for _, ti := range bins[i] {
				t := &tris[ti]
				if !t.steep || (terrainMode && t.terrain) {
					continue
				}
				lo, hi, ok := clipHeights(t.v, cx0+band, cz0+band, cx1-band, cz1-band)
				if !ok {
					lo, hi, ok = boundaryHeights(t, cx0, cz0, cx1, cz1, band)
				}
				if !ok || hi <= gmax[i]+o.ObstacleHeight || lo >= gmin[i]+o.AgentHeight {
					continue
				}
				cell.Obstacle = true
				if hi >= gmin[i]+o.BlockerHeight {
					cell.VisionBlocker = true
				}
			}
		}
	}
	// Height differences between neighbouring samples count against the cell of the higher one.
	tanWalk := math.Tan(o.WalkSlope * math.Pi / 180)
	edge := func(a, b int) {
		sa, sb := samples[a], samples[b]
		if !sa.ground || !sb.ground {
			return
		}
		hiIdx := a
		if sb.g > sa.g {
			hiIdx = b
		}
		dh := math.Abs(sa.g - sb.g)
		if dh == 0 {
			return
		}
		si, sj := hiIdx%sw, hiIdx/sw
		cell := &m.Cells[(sj/s)*m.Cols+si/s]
		cell.Slope = max(cell.Slope, math.Atan(dh/d)*180/math.Pi)
		if dh > o.Step && dh > tanWalk*d {
			cell.Cliff = true
		}
	}
	sh := m.Rows * s
	for sj := range sh {
		for si := range sw {
			if si+1 < sw {
				edge(sj*sw+si, sj*sw+si+1)
			}
			if sj+1 < sh {
				edge(sj*sw+si, (sj+1)*sw+si)
			}
		}
	}
	for i := range m.Cells {
		cell := &m.Cells[i]
		if cell.Ground && faceSlope[i] > o.WalkSlope {
			cell.Cliff = true
		}
		cell.Walkable = cell.Ground && !cell.Obstacle && !cell.Cliff
		cell.Buildable = cell.Walkable && cell.Slope <= o.BuildSlope
	}
}

// boundaryHeights returns the heights of the part of the steep face t lying along one side of the cell [x0, x1] x [z0, z1], within band of it, when the cell is behind the face on that side: the face runs along the side for more than band and its normal points out of the cell.
func boundaryHeights(t *tri, x0, z0, x1, z1, band float64) (lo, hi float64, ok bool) {
	sides := []struct {
		axis   int
		bound  float64
		facing bool
	}{
		{0, x0, t.nx < 0},
		{0, x1, t.nx > 0},
		{2, z0, t.nz < 0},
		{2, z1, t.nz > 0},
	}
	for _, s := range sides {
		if !s.facing {
			continue
		}
		bx0, bz0, bx1, bz1 := x0+band, z0+band, x1-band, z1-band
		along := 2
		if s.axis == 0 {
			bx0, bx1 = s.bound-band, s.bound+band
		} else {
			bz0, bz1 = s.bound-band, s.bound+band
			along = 0
		}
		poly := clipPoly(t.v, bx0, bz0, bx1, bz1)
		if len(poly) == 0 {
			continue
		}
		amin, amax := math.Inf(1), math.Inf(-1)
		for _, p := range poly {
			amin, amax = min(amin, p[along]), max(amax, p[along])
		}
		if amax-amin <= band {
			continue
		}
		if !ok {
			lo, hi, ok = math.Inf(1), math.Inf(-1), true
		}
		for _, p := range poly {
			lo, hi = min(lo, p[1]), max(hi, p[1])
		}
	}
	return lo, hi, ok
}

// clipHeights clips the triangle v to the XZ rectangle and returns the lowest and highest height of what is left.
func clipHeights(v [3][3]float64, x0, z0, x1, z1 float64) (lo, hi float64, ok bool) {
	poly := clipPoly(v, x0, z0, x1, z1)
	if len(poly) == 0 {
		return 0, 0, false
	}
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, p := range poly {
		lo, hi = min(lo, p[1]), max(hi, p[1])
	}
	return lo, hi, true
}

// clipPoly clips the triangle v to the XZ rectangle and returns what is left.
func clipPoly(v [3][3]float64, x0, z0, x1, z1 float64) [][3]float64 {
	poly := [][3]float64{v[0], v[1], v[2]}
	clip := func(axis int, bound float64, keepBelow bool) {
		if len(poly) == 0 {
			return
		}
		inside := func(p [3]float64) bool {
			if keepBelow {
				return p[axis] <= bound
			}
			return p[axis] >= bound
		}
		var out [][3]float64
		for i, cur := range poly {
			prev := poly[(i+len(poly)-1)%len(poly)]
			ci, pi := inside(cur), inside(prev)
			if ci != pi {
				t := (bound - prev[axis]) / (cur[axis] - prev[axis])
				out = append(out, [3]float64{prev[0] + t*(cur[0]-prev[0]), prev[1] + t*(cur[1]-prev[1]), prev[2] + t*(cur[2]-prev[2])})
			}
			if ci {
				out = append(out, cur)
			}
		}
		poly = out
	}
	clip(0, x0, false)
	clip(0, x1, true)
	clip(2, z0, false)
	clip(2, z1, true)
	return poly
}

// applyNav takes cells whose centre lies on no navigation triangle near their ground out of the walkable ones.
func (m *Map) applyNav(nav [][3][3]float64, o Options) {
	var tris []tri
	for _, v := range nav {
		if t, ok := newTri(v); ok && t.ray {
			tris = append(tris, t)
		}
	}
	bins := m.bin(tris)
	for r := range m.Rows {
		for c := range m.Cols {
			i := r*m.Cols + c
			cell := &m.Cells[i]
			x := m.OriginX + (float64(c)+0.5)*o.Cell
			z := m.OriginZ + (float64(r)+0.5)*o.Cell
			on := false
			for _, ti := range bins[i] {
				if y, ok := verticalHit(tris[ti].v, x, z); ok && math.Abs(y-cell.Height) <= o.AgentHeight {
					on = true
					break
				}
			}
			if !on {
				cell.OffNav = true
				cell.Walkable, cell.Buildable = false, false
			}
		}
	}
}

// levels sets each cell's cliff level from its height above the lowest ground.
func (m *Map) levels(o Options) error {
	base := math.Inf(1)
	for _, c := range m.Cells {
		if c.Ground {
			base = min(base, c.Height)
		}
	}
	if math.IsInf(base, 1) {
		return nil
	}
	m.BaseHeight = base
	for i := range m.Cells {
		if c := &m.Cells[i]; c.Ground {
			l := math.Round((c.Height - base) / o.LevelHeight)
			if l > MaxLevel {
				return fmt.Errorf("the ground rises %g above its lowest cell, over %d cliff levels of %g; raise the level height", c.Height-base, MaxLevel, o.LevelHeight)
			}
			c.Level = int(l)
		}
	}
	return nil
}

// place puts each marker in its cell, starts first.
func (m *Map) place(markers []Marker) {
	m.Markers = m.Markers[:0]
	for _, kind := range []string{KindStart, KindResource} {
		for _, mk := range markers {
			if mk.Kind != kind {
				continue
			}
			c, r := m.CellOf(mk.Pos[0], mk.Pos[2])
			m.Markers = append(m.Markers, Placed{Marker: mk, Col: c, Row: r})
		}
	}
}
