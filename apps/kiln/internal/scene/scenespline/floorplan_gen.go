package scenespline

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Footprint presets for BuildFloorplan, sized by FloorplanSpec.Width and Depth.
const (
	FloorplanShapeRect = "rect"
	FloorplanShapeL    = "l"
	FloorplanShapeU    = "u"
	FloorplanShapeT    = "t"
)

// Room types in a floorplan's room graph.
const (
	FloorplanRoomLiving   = "living"
	FloorplanRoomBed      = "bed"
	FloorplanRoomKitchen  = "kitchen"
	FloorplanRoomOffice   = "office"
	FloorplanRoomStorage  = "storage"
	FloorplanRoomCorridor = "corridor"
	FloorplanRoomStair    = "stair"
)

// Defaults and limits for BuildFloorplan.
const (
	DefaultFloorplanShape         = FloorplanShapeRect
	DefaultFloorplanFloors        = 2
	DefaultFloorplanFloorHeight   = 3.2
	DefaultFloorplanWallThickness = 0.15
	DefaultFloorplanDoorWidth     = 0.9
	DefaultFloorplanDoorHeight    = 2.1
	DefaultFloorplanMinRoom       = 2.4
	DefaultFloorplanCorridorWidth = 1.5
	DefaultFloorplanSeed          = int64(1)
	// FloorplanGrid is the grid in metres that footprint corners and walls lie on.
	FloorplanGrid = 0.5
)

const (
	fpExteriorWall = 0.3
	fpSlab         = 0.2
	fpSlabInset    = 0.01
	fpStairWidth   = 1.1
	fpTread        = 0.28
	fpRiser        = 0.18
	fpLanding      = 1.3
	// fpLandingGap keeps the landing's walkable floor clear of the first tread's nosing, within the navigation mesh's step-link tolerance.
	fpLandingGap   = 0.02
	fpParapet      = 0.6
	fpJamb         = 0.15
	fpWindowWidth  = 1.2
	fpWindowGap    = 0.8
	fpSill         = 0.9
	fpApron        = 1.5
	fpDoorZone     = 1.1
	fpMaxFootprint = 100.0
)

// FloorplanShapes returns the footprint presets in canonical order.
func FloorplanShapes() []string {
	return []string{FloorplanShapeRect, FloorplanShapeL, FloorplanShapeU, FloorplanShapeT}
}

// FloorplanSpec configures a walkable multi-storey building interior.
type FloorplanSpec struct {
	// Footprint is the building outline in metres on the XZ plane, axis-aligned edges with corners on FloorplanGrid; empty uses Shape.
	Footprint     [][2]float64 `json:"footprint,omitempty"`
	Shape         string       `json:"shape,omitempty"`
	Width         float64      `json:"width,omitempty"`
	Depth         float64      `json:"depth,omitempty"`
	Floors        int          `json:"floors,omitempty"`
	FloorHeight   float64      `json:"floorHeight,omitempty"`
	Style         string       `json:"style,omitempty"`
	Seed          int64        `json:"seed,omitempty"`
	WallThickness float64      `json:"wallThickness,omitempty"`
	DoorWidth     float64      `json:"doorWidth,omitempty"`
	DoorHeight    float64      `json:"doorHeight,omitempty"`
	MinRoom       float64      `json:"minRoom,omitempty"`
	CorridorWidth float64      `json:"corridorWidth,omitempty"`
	Furnish       bool         `json:"furnish,omitempty"`
}

// FloorplanRoom is one room, corridor or stair core on one floor. Polygon is its clear floor inside the walls, and Anchor a walkable point on it, in front of its first door.
type FloorplanRoom struct {
	ID        string       `json:"id"`
	Floor     int          `json:"floor"`
	Type      string       `json:"type"`
	Polygon   [][2]float64 `json:"polygon"`
	Area      float64      `json:"area"`
	Center    [3]float64   `json:"center"`
	Anchor    [3]float64   `json:"anchor"`
	Furniture []string     `json:"furniture,omitempty"`
}

// FloorplanDoor is a doorway between two rooms on one floor, or the entrance when To is "outside". Position is the middle of its threshold.
type FloorplanDoor struct {
	ID       string     `json:"id"`
	Floor    int        `json:"floor"`
	From     string     `json:"from"`
	To       string     `json:"to"`
	Position [3]float64 `json:"position"`
	Width    float64    `json:"width"`
	Height   float64    `json:"height"`
}

// FloorplanStair is one flight of the stair core, linking its core on one floor to the core on the next.
type FloorplanStair struct {
	ID          string     `json:"id"`
	From        string     `json:"from"`
	To          string     `json:"to"`
	Entry       [3]float64 `json:"entry"`
	Exit        [3]float64 `json:"exit"`
	Steps       int        `json:"steps"`
	RiserHeight float64    `json:"riserHeight"`
}

// FloorplanWindow is an exterior window, inside the wall of the room it lights.
type FloorplanWindow struct {
	Floor  int        `json:"floor"`
	Room   string     `json:"room"`
	Center [3]float64 `json:"center"`
	Normal [3]float64 `json:"normal"`
	Width  float64    `json:"width"`
	Height float64    `json:"height"`
}

// FloorplanGraph is the room graph written next to the model: rooms, doors as edges, and stairs linking floors.
type FloorplanGraph struct {
	Version       int               `json:"version"`
	Seed          int64             `json:"seed"`
	Floors        int               `json:"floors"`
	FloorHeight   float64           `json:"floorHeight"`
	WallThickness float64           `json:"wallThickness"`
	Footprint     [][2]float64      `json:"footprint"`
	Entrance      [3]float64        `json:"entrance"`
	Rooms         []FloorplanRoom   `json:"rooms"`
	Doors         []FloorplanDoor   `json:"doors"`
	Stairs        []FloorplanStair  `json:"stairs"`
	Windows       []FloorplanWindow `json:"windows"`
}

// FloorplanStats summarizes a generated floorplan model.
type FloorplanStats struct {
	Style       string         `json:"style"`
	Floors      int            `json:"floors"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
	Graph       FloorplanGraph `json:"graph"`
}

type resolvedFloorplanSpec struct {
	poly          [][2]float64
	floors        int
	floorHeight   float64
	style         string
	seed          int64
	wall          float64
	doorWidth     float64
	doorHeight    float64
	minRoom       float64
	corridorWidth float64
	furnish       bool
	palette       buildingStylePalette
}

func fpSnap(v float64) float64 { return math.Round(v/FloorplanGrid) * FloorplanGrid }

func floorplanPreset(shape string, w, d float64) ([][2]float64, error) {
	defW, defD := 12.0, 8.0
	if shape != FloorplanShapeRect {
		defW, defD = 18, 14
		if shape == FloorplanShapeL {
			defW = 16
		}
	}
	if w == 0 {
		w = defW
	}
	if d == 0 {
		d = defD
	}
	if !sceneprop.IsPositiveFinite(w) || !sceneprop.IsPositiveFinite(d) || w > fpMaxFootprint || d > fpMaxFootprint {
		return nil, fmt.Errorf("scene: floorplan width and depth must be positive and at most %g metres, got %vx%v", fpMaxFootprint, w, d)
	}
	hw, hd := fpSnap(w/2), fpSnap(d/2)
	x0, x1, z0, z1 := -hw, hw, -hd, hd
	// arm is the depth of the bar along -Z that the L, U and T wings hang from.
	arm := fpSnap(min(w, d) * 0.6)
	switch shape {
	case FloorplanShapeRect:
		return [][2]float64{{x0, z0}, {x1, z0}, {x1, z1}, {x0, z1}}, nil
	case FloorplanShapeL:
		return [][2]float64{{x0, z0}, {x1, z0}, {x1, z0 + arm}, {x0 + arm, z0 + arm}, {x0 + arm, z1}, {x0, z1}}, nil
	case FloorplanShapeU:
		leg := fpSnap(w * 0.3)
		return [][2]float64{{x0, z0}, {x1, z0}, {x1, z1}, {x1 - leg, z1}, {x1 - leg, z0 + arm}, {x0 + leg, z0 + arm}, {x0 + leg, z1}, {x0, z1}}, nil
	case FloorplanShapeT:
		stem := fpSnap(w * 0.2)
		return [][2]float64{{x0, z0}, {x1, z0}, {x1, z0 + arm}, {stem, z0 + arm}, {stem, z1}, {-stem, z1}, {-stem, z0 + arm}, {x0, z0 + arm}}, nil
	}
	return nil, fmt.Errorf("scene: unsupported floorplan footprint %q (want one of: %s, or a polygon)", shape, strings.Join(FloorplanShapes(), ", "))
}

// fpCleanPolygon checks that poly is a simple polygon with axis-aligned edges on the grid and drops repeated and collinear corners.
func fpCleanPolygon(raw [][2]float64) ([][2]float64, error) {
	var poly [][2]float64
	for _, p := range raw {
		for _, v := range p {
			if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v/FloorplanGrid-math.Round(v/FloorplanGrid)) > 1e-6 {
				return nil, fmt.Errorf("scene: floorplan footprint corner %v is not on the %g m grid", p, FloorplanGrid)
			}
		}
		q := [2]float64{fpSnap(p[0]), fpSnap(p[1])}
		if len(poly) > 0 && poly[len(poly)-1] == q {
			continue
		}
		poly = append(poly, q)
	}
	if len(poly) > 1 && poly[0] == poly[len(poly)-1] {
		poly = poly[:len(poly)-1]
	}
	for changed := true; changed && len(poly) >= 3; {
		changed = false
		for i := range poly {
			a, b, c := poly[(i+len(poly)-1)%len(poly)], poly[i], poly[(i+1)%len(poly)]
			if (a[0] == b[0] && b[0] == c[0]) || (a[1] == b[1] && b[1] == c[1]) {
				poly = slices.Delete(poly, i, i+1)
				changed = true
				break
			}
		}
	}
	if len(poly) < 4 {
		return nil, fmt.Errorf("scene: floorplan footprint needs at least 4 corners, got %d", len(poly))
	}
	n := len(poly)
	minX, maxX, minZ, maxZ := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for i, a := range poly {
		b := poly[(i+1)%n]
		if a[0] != b[0] && a[1] != b[1] {
			return nil, fmt.Errorf("scene: floorplan footprint edge %v-%v is not axis-aligned", a, b)
		}
		minX, maxX = min(minX, a[0]), max(maxX, a[0])
		minZ, maxZ = min(minZ, a[1]), max(maxZ, a[1])
	}
	if maxX-minX > fpMaxFootprint || maxZ-minZ > fpMaxFootprint {
		return nil, fmt.Errorf("scene: floorplan footprint must fit in %gx%g metres, got %gx%g", fpMaxFootprint, fpMaxFootprint, maxX-minX, maxZ-minZ)
	}
	for i := range n {
		a0, a1 := poly[i], poly[(i+1)%n]
		for j := i + 2; j < n; j++ {
			if i == 0 && j == n-1 {
				continue
			}
			if fpSegmentsTouch(a0, a1, poly[j], poly[(j+1)%n]) {
				return nil, fmt.Errorf("scene: floorplan footprint edges %v-%v and %v-%v cross", a0, a1, poly[j], poly[(j+1)%n])
			}
		}
	}
	return poly, nil
}

func fpSegmentsTouch(a0, a1, b0, b1 [2]float64) bool {
	ax0, ax1 := min(a0[0], a1[0]), max(a0[0], a1[0])
	az0, az1 := min(a0[1], a1[1]), max(a0[1], a1[1])
	bx0, bx1 := min(b0[0], b1[0]), max(b0[0], b1[0])
	bz0, bz1 := min(b0[1], b1[1]), max(b0[1], b1[1])
	return ax0 <= bx1 && bx0 <= ax1 && az0 <= bz1 && bz0 <= az1
}

func fpInsidePolygon(poly [][2]float64, x, z float64) bool {
	in := false
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		if (a[1] > z) != (b[1] > z) && x < a[0]+(z-a[1])*(b[0]-a[0])/(b[1]-a[1]) {
			in = !in
		}
	}
	return in
}

func resolveFloorplanSpec(spec FloorplanSpec) (resolvedFloorplanSpec, error) {
	var raw [][2]float64
	if len(spec.Footprint) > 0 {
		raw = spec.Footprint
	} else {
		shape := strings.ToLower(strings.TrimSpace(spec.Shape))
		if shape == "" {
			shape = DefaultFloorplanShape
		}
		var err error
		if raw, err = floorplanPreset(shape, spec.Width, spec.Depth); err != nil {
			return resolvedFloorplanSpec{}, err
		}
	}
	poly, err := fpCleanPolygon(raw)
	if err != nil {
		return resolvedFloorplanSpec{}, err
	}
	style := strings.ToLower(strings.TrimSpace(spec.Style))
	if style == "" {
		style = DefaultBuildingStyle
	}
	if !slices.Contains(BuildingStyles(), style) {
		return resolvedFloorplanSpec{}, fmt.Errorf("scene: unsupported floorplan style %q (want one of: %s)", spec.Style, strings.Join(BuildingStyles(), ", "))
	}
	or := func(v, def float64) float64 {
		if v == 0 {
			return def
		}
		return v
	}
	norm := resolvedFloorplanSpec{
		poly:          poly,
		floors:        spec.Floors,
		floorHeight:   or(spec.FloorHeight, DefaultFloorplanFloorHeight),
		style:         style,
		seed:          spec.Seed,
		wall:          or(spec.WallThickness, DefaultFloorplanWallThickness),
		doorWidth:     or(spec.DoorWidth, DefaultFloorplanDoorWidth),
		doorHeight:    or(spec.DoorHeight, DefaultFloorplanDoorHeight),
		minRoom:       or(spec.MinRoom, DefaultFloorplanMinRoom),
		corridorWidth: or(spec.CorridorWidth, DefaultFloorplanCorridorWidth),
		furnish:       spec.Furnish,
		palette:       paletteForBuildingStyle(style),
	}
	if norm.floors == 0 {
		norm.floors = DefaultFloorplanFloors
	}
	if norm.floors < MinBuildingFloors || norm.floors > MaxBuildingFloors {
		return resolvedFloorplanSpec{}, fmt.Errorf("scene: floorplan floors must be between %d and %d, got %d", MinBuildingFloors, MaxBuildingFloors, spec.Floors)
	}
	checks := []struct {
		name   string
		v      float64
		lo, hi float64
	}{
		{"floor-height", norm.floorHeight, 2.6, 6},
		{"wall-thickness", norm.wall, 0.05, 0.4},
		{"door-width", norm.doorWidth, 0.6, 2},
		{"door-height", norm.doorHeight, 1.9, norm.floorHeight - fpSlab - 0.1},
		{"min-room", norm.minRoom, 1.5, 12},
		{"corridor-width", norm.corridorWidth, 0.9, 4},
	}
	for _, c := range checks {
		if math.IsNaN(c.v) || c.v < c.lo-1e-9 || c.v > c.hi+1e-9 {
			return resolvedFloorplanSpec{}, fmt.Errorf("scene: floorplan %s must be between %.2f and %.2f metres, got %v", c.name, c.lo, c.hi, c.v)
		}
	}
	return norm, nil
}

// fpRectsMinus returns the area of base outside every hole as disjoint rectangles: the plane is cut along every rectangle's edges and the free cells are merged into runs along x, then runs of the same span across z.
func fpRectsMinus(base, holes []scenecore2.FpRect) []scenecore2.FpRect {
	uniq := func(vs []float64) []float64 {
		slices.Sort(vs)
		out := vs[:0]
		for _, v := range vs {
			if len(out) == 0 || v-out[len(out)-1] > 1e-6 {
				out = append(out, v)
			}
		}
		return out
	}
	var xs, zs []float64
	for _, rs := range [][]scenecore2.FpRect{base, holes} {
		for _, r := range rs {
			xs = append(xs, r.X0, r.X1)
			zs = append(zs, r.Z0, r.Z1)
		}
	}
	xs, zs = uniq(xs), uniq(zs)
	type span struct{ i0, i1 int }
	type open struct {
		j0 int
		r  span
	}
	var out []scenecore2.FpRect
	var active []open
	flush := func(o open, j1 int) {
		out = append(out, scenecore2.FpRect{X0: xs[o.r.i0], Z0: zs[o.j0], X1: xs[o.r.i1], Z1: zs[j1]})
	}
	for j := 0; j+1 < len(zs); j++ {
		cz := (zs[j] + zs[j+1]) / 2
		var row []span
		for i := 0; i+1 < len(xs); i++ {
			cx := (xs[i] + xs[i+1]) / 2
			free := slices.ContainsFunc(base, func(r scenecore2.FpRect) bool { return r.Contains(cx, cz) }) &&
				!slices.ContainsFunc(holes, func(r scenecore2.FpRect) bool { return r.Contains(cx, cz) })
			if !free {
				continue
			}
			if n := len(row); n > 0 && row[n-1].i1 == i {
				row[n-1].i1 = i + 1
			} else {
				row = append(row, span{i, i + 1})
			}
		}
		var next []open
		for _, o := range active {
			if slices.Contains(row, o.r) {
				next = append(next, o)
			} else {
				flush(o, j)
			}
		}
		for _, s := range row {
			if !slices.ContainsFunc(next, func(o open) bool { return o.r == s }) {
				next = append(next, open{j0: j, r: s})
			}
		}
		active = next
	}
	for _, o := range active {
		flush(o, len(zs)-1)
	}
	slices.SortFunc(out, func(a, b scenecore2.FpRect) int {
		return cmp.Or(cmp.Compare(a.Z0, b.Z0), cmp.Compare(a.X0, b.X0))
	})
	return out
}

// fpEdge is one footprint edge. Along x, u runs along x and line is its z; otherwise u runs along z and line is its x. out is the sign of its outward normal on the other axis.
type fpEdge struct {
	alongX          bool
	line            float64
	u0, u1          float64
	out             float64
	reflex0, reflx1 bool
}

// fpNode is a room, corridor or stair core on one floor: whole grid cells [x0, x1) x [z0, z1).
type fpNode struct {
	id             string
	floor          int
	kind           string
	x0, z0, x1, z1 int
	clear          scenecore2.FpRect
	// doorRange limits doors to this span of the node (the stair core's landing); empty allows the whole clear floor.
	doorRange scenecore2.FpRect
	anchor    [3]float64
	doors     []int
	pieces    []fpPiece
}

type fpDoor struct {
	floor  int
	a, b   int // node indices; b < 0 is the entrance from outside
	alongX bool
	line   float64
	u0, u1 float64
}

func (d fpDoor) Center(y float64) [3]float64 {
	u := (d.u0 + d.u1) / 2
	if d.alongX {
		return [3]float64{u, y, d.line}
	}
	return [3]float64{d.line, y, u}
}

type fpWindow struct {
	floor  int
	node   int
	edge   int
	u0, u1 float64
	y0, y1 float64
	lit    bool
}

type fpPiece struct {
	piece string
	rect  scenecore2.FpRect
	// origin and fwd place the piece: its local +Z faces fwd.
	origin [3]float64
	fwd    [2]float64
	sc     *sceneclothedit1.Scene
}

// fpCore is the stair core: the same cells on every floor, a landing at one end and the stairwell behind it.
type fpCore struct {
	x0, z0, x1, z1 int
	clear          scenecore2.FpRect
	landing        scenecore2.FpRect
	well           scenecore2.FpRect
	origin         [2]float64
	fwd            [2]float64
	steps          int
	riser          float64
	stairs         *sceneclothedit1.Scene
	exit           [3]float64
	rail           scenecore2.FpRect
}

type fpFloor struct {
	nodes []int
	owner []int
	walls []scenecore2.FpRect
	// runs are the interior walls before the doorways are cut out of them, the solids of the NSGo Game CSG scene.
	runs    []scenecore2.FpRect
	doors   []int
	windows []fpWindow
	core    int
}

type fpPlan struct {
	norm     resolvedFloorplanSpec
	ox, oz   float64
	nx, nz   int
	inside   []bool
	edges    []fpEdge
	wings    []rect2i
	minLeaf  int
	nodes    []fpNode
	doors    []fpDoor
	floors   []fpFloor
	core     *fpCore
	entrance int
	entryAt  [3]float64
	apron    scenecore2.FpRect
	extBands []scenecore2.FpRect
}

func (p *fpPlan) cellInside(i, j int) bool {
	return i >= 0 && j >= 0 && i < p.nx && j < p.nz && p.inside[i*p.nz+j]
}

func (p *fpPlan) Cx(i int) float64 { return p.ox + float64(i)*FloorplanGrid }

func (p *fpPlan) Cz(j int) float64 { return p.oz + float64(j)*FloorplanGrid }

// boundaryPoint reports whether grid point (i, j) touches the outside of the footprint.
func (p *fpPlan) boundaryPoint(i, j int) bool {
	return !p.cellInside(i-1, j-1) || !p.cellInside(i, j-1) || !p.cellInside(i-1, j) || !p.cellInside(i, j)
}

func (p *fpPlan) cellsRect(x0, z0, x1, z1 int) scenecore2.FpRect {
	return scenecore2.FpRect{X0: p.Cx(x0), Z0: p.Cz(z0), X1: p.Cx(x1), Z1: p.Cz(z1)}
}

// clearRect insets cells [x0,x1)x[z0,z1) by the exterior wall on any side that touches the outside and by half an interior wall elsewhere.
func (p *fpPlan) clearRect(x0, z0, x1, z1 int) scenecore2.FpRect {
	half := p.norm.wall / 2
	side := func(outside func(k int) bool, n0, n1 int) float64 {
		for k := n0; k < n1; k++ {
			if outside(k) {
				return fpExteriorWall
			}
		}
		return half
	}
	r := p.cellsRect(x0, z0, x1, z1)
	r.X0 += side(func(j int) bool { return !p.cellInside(x0-1, j) }, z0, z1)
	r.X1 -= side(func(j int) bool { return !p.cellInside(x1, j) }, z0, z1)
	r.Z0 += side(func(i int) bool { return !p.cellInside(i, z0-1) }, x0, x1)
	r.Z1 -= side(func(i int) bool { return !p.cellInside(i, z1) }, x0, x1)
	return r
}

func fpCells(m float64) int { return int(math.Ceil(m/FloorplanGrid - 1e-9)) }

// fpWings splits the footprint cells into rectangles, largest first.
func fpWings(inside []bool, nx, nz int) []rect2i {
	used := make([]bool, len(inside))
	var wings []rect2i
	for {
		best := rect2i{}
		heights := make([]int, nx)
		for j := range nz {
			for i := range nx {
				if inside[i*nz+j] && !used[i*nz+j] {
					heights[i]++
				} else {
					heights[i] = 0
				}
			}
			for i := range nx {
				h := heights[i]
				for k := i; k < nx && h > 0; k++ {
					h = min(h, heights[k])
					if w := k - i + 1; w*h > best.w*best.h {
						best = rect2i{x: i, z: j - h + 1, w: w, h: h}
					}
				}
			}
		}
		if best.w == 0 {
			return wings
		}
		for i := best.x; i < best.x+best.w; i++ {
			for j := best.z; j < best.z+best.h; j++ {
				used[i*nz+j] = true
			}
		}
		wings = append(wings, best)
	}
}

type fpRegion struct {
	r              rect2i
	splitX, splitZ bool
}

// planFloorplan lays out every floor: wings, corridors and the stair core shared by all floors, BSP rooms per floor, doors joining every room, windows and the furniture.
func planFloorplan(norm resolvedFloorplanSpec) (*fpPlan, error) {
	p := &fpPlan{norm: norm, entrance: -1}
	minX, minZ, maxX, maxZ := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, v := range norm.poly {
		minX, maxX = min(minX, v[0]), max(maxX, v[0])
		minZ, maxZ = min(minZ, v[1]), max(maxZ, v[1])
	}
	p.ox, p.oz = minX, minZ
	p.nx = int(math.Round((maxX - minX) / FloorplanGrid))
	p.nz = int(math.Round((maxZ - minZ) / FloorplanGrid))
	p.inside = make([]bool, p.nx*p.nz)
	for i := range p.nx {
		for j := range p.nz {
			p.inside[i*p.nz+j] = fpInsidePolygon(norm.poly, p.Cx(i)+FloorplanGrid/2, p.Cz(j)+FloorplanGrid/2)
		}
	}
	p.BuildEdges()
	p.wings = fpWings(p.inside, p.nx, p.nz)
	p.minLeaf = fpCells(norm.minRoom + 2*fpExteriorWall)
	for _, w := range p.wings {
		if w.w < p.minLeaf || w.h < p.minLeaf {
			return nil, fmt.Errorf("scene: floorplan footprint part %gx%g m at (%g, %g) is narrower than a %g m room and its walls (%g m)", float64(w.w)*FloorplanGrid, float64(w.h)*FloorplanGrid, p.Cx(w.x), p.Cz(w.z), norm.minRoom, float64(p.minLeaf)*FloorplanGrid)
		}
	}

	// Corridors and the regions rooms are split from, the same on every floor.
	corr := fpCells(norm.corridorWidth + norm.wall)
	type fixed struct {
		kind string
		r    rect2i
	}
	var fixedNodes []fixed
	var regions []fpRegion
	var strips []fpStripRef
	for _, w := range p.wings {
		alongX := w.w >= w.h
		short := w.h
		if !alongX {
			short = w.w
		}
		if short < 2*p.minLeaf+corr {
			regions = append(regions, fpRegion{r: w, splitX: true, splitZ: true})
			continue
		}
		off := (short - corr) / 2
		var lo, c, hi rect2i
		if alongX {
			lo = rect2i{x: w.x, z: w.z, w: w.w, h: off}
			c = rect2i{x: w.x, z: w.z + off, w: w.w, h: corr}
			hi = rect2i{x: w.x, z: w.z + off + corr, w: w.w, h: w.h - off - corr}
		} else {
			lo = rect2i{x: w.x, z: w.z, w: off, h: w.h}
			c = rect2i{x: w.x + off, z: w.z, w: corr, h: w.h}
			hi = rect2i{x: w.x + off + corr, z: w.z, w: w.w - off - corr, h: w.h}
		}
		fixedNodes = append(fixedNodes, fixed{FloorplanRoomCorridor, c})
		for k, s := range []rect2i{lo, hi} {
			strips = append(strips, fpStripRef{r: s, alongX: alongX, region: len(regions), high: k == 0})
			// A strip deep enough for two rooms splits across too; the room behind is reached through the one in front.
			deep := min(s.w, s.h) >= 2*p.minLeaf
			regions = append(regions, fpRegion{r: s, splitX: alongX || deep, splitZ: !alongX || deep})
		}
	}

	if norm.floors > 1 {
		if err := p.placeCore(strips, &regions); err != nil {
			return nil, err
		}
		fixedNodes = append(fixedNodes, fixed{FloorplanRoomStair, rect2i{x: p.core.x0, z: p.core.z0, w: p.core.x1 - p.core.x0, h: p.core.z1 - p.core.z0}})
	}

	for f := range norm.floors {
		fl := fpFloor{owner: make([]int, len(p.inside)), core: -1}
		for k := range fl.owner {
			fl.owner[k] = -1
		}
		rng := rand.New(rand.NewPCG(uint64(norm.seed), uint64(f+1)*0x9e3779b97f4a7c15))
		var rects []fixed
		rects = append(rects, fixedNodes...)
		for _, rg := range regions {
			if rg.r.w <= 0 || rg.r.h <= 0 {
				continue
			}
			area := float64(rg.r.w*rg.r.h) * FloorplanGrid * FloorplanGrid
			target := max(1, int(math.Round(area/(2*norm.minRoom*norm.minRoom))))
			for _, lf := range splitBSPLeaves(rg.r, target, p.minLeaf, rg.splitX, rg.splitZ, rng) {
				rects = append(rects, fixed{"", lf})
			}
		}
		slices.SortStableFunc(rects, func(a, b fixed) int {
			return cmp.Or(cmp.Compare(a.r.z, b.r.z), cmp.Compare(a.r.x, b.r.x))
		})
		counts := map[string]int{}
		for _, r := range rects {
			n := fpNode{floor: f, kind: r.kind, x0: r.r.x, z0: r.r.z, x1: r.r.x + r.r.w, z1: r.r.z + r.r.h}
			label := r.kind
			if label == "" {
				label = "room"
			}
			counts[label]++
			n.id = fmt.Sprintf("f%d_%s%d", f, label, counts[label])
			if r.kind == FloorplanRoomStair {
				n.id = fmt.Sprintf("f%d_stair", f)
			}
			n.clear = p.clearRect(n.x0, n.z0, n.x1, n.z1)
			idx := len(p.nodes)
			if r.kind == FloorplanRoomStair {
				fl.core = idx
				n.clear = p.core.clear
				n.doorRange = p.core.landing
			}
			for i := n.x0; i < n.x1; i++ {
				for j := n.z0; j < n.z1; j++ {
					fl.owner[i*p.nz+j] = idx
				}
			}
			fl.nodes = append(fl.nodes, idx)
			p.nodes = append(p.nodes, n)
		}
		p.floors = append(p.floors, fl)
		if err := p.connectFloor(f); err != nil {
			return nil, err
		}
	}
	if err := p.placeEntrance(); err != nil {
		return nil, err
	}
	p.assignRoomTypes()
	for f := range p.floors {
		p.buildInteriorWalls(f)
		p.placeWindows(f)
	}
	p.buildExteriorBands()
	for i := range p.nodes {
		p.setAnchor(i)
	}
	if norm.furnish {
		if err := p.furnish(); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// fpStripRef is a strip of rooms beside a corridor, which lies on its high side across the strip when high is set.
type fpStripRef struct {
	r      rect2i
	alongX bool
	region int
	high   bool
}

func (p *fpPlan) BuildEdges() {
	poly := p.norm.poly
	n := len(poly)
	reflex := make([]bool, n)
	for i, v := range poly {
		count := 0
		for _, d := range [4][2]float64{{1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
			if fpInsidePolygon(poly, v[0]+d[0]*0.01, v[1]+d[1]*0.01) {
				count++
			}
		}
		reflex[i] = count == 3
	}
	for i, a := range poly {
		b := poly[(i+1)%n]
		e := fpEdge{alongX: a[1] == b[1]}
		ua, ub := a[1], b[1]
		if e.alongX {
			e.line, ua, ub = a[1], a[0], b[0]
		} else {
			e.line = a[0]
		}
		ra, rb := reflex[i], reflex[(i+1)%n]
		if ua > ub {
			ua, ub, ra, rb = ub, ua, rb, ra
		}
		e.u0, e.u1, e.reflex0, e.reflx1 = ua, ub, ra, rb
		mid := (ua + ub) / 2
		e.out = 1
		if e.alongX {
			if fpInsidePolygon(poly, mid, e.line+0.01) {
				e.out = -1
			}
		} else if fpInsidePolygon(poly, e.line+0.01, mid) {
			e.out = -1
		}
		p.edges = append(p.edges, e)
	}
}

// edgeBand is the exterior wall along e, inside the footprint, carried past a reflex corner so it meets the other wall.
func (p *fpPlan) edgeBand(e fpEdge) scenecore2.FpRect {
	u0, u1 := e.u0, e.u1
	if e.reflex0 {
		u0 -= fpExteriorWall
	}
	if e.reflx1 {
		u1 += fpExteriorWall
	}
	d0, d1 := e.line, e.line-e.out*fpExteriorWall
	if d0 > d1 {
		d0, d1 = d1, d0
	}
	if e.alongX {
		return scenecore2.FpRect{X0: u0, Z0: d0, X1: u1, Z1: d1}
	}
	return scenecore2.FpRect{X0: d0, Z0: u0, X1: d1, Z1: u1}
}

// stairGeometry returns the even number of steps for one storey, their riser, and the run of each of the two flights.
func (p *fpPlan) stairGeometry() (steps int, riser, run float64) {
	steps = int(math.Ceil(p.norm.floorHeight/fpRiser - 1e-9))
	if steps%2 == 1 {
		steps++
	}
	riser = p.norm.floorHeight / float64(steps)
	return steps, riser, float64(steps/2) * fpTread
}

// placeCore puts the stair core at an end of a side strip of the largest corridor wing, its landing towards the strip's rooms, or else in the corner of the largest wing.
func (p *fpPlan) placeCore(strips []fpStripRef, regions *[]fpRegion) error {
	norm := p.norm
	_, _, run := p.stairGeometry()
	gap := scenescatter.ClampFloat(fpStairWidth*0.12, 0.12, 0.28)
	landing := max(fpLanding, norm.doorWidth+norm.wall/2+fpJamb+0.15)
	across := fpCells(2*fpStairWidth + gap + 0.1 + fpExteriorWall + norm.wall/2)
	along := fpCells(landing + fpLandingGap + run + fpStairWidth + 0.05 + fpExteriorWall + norm.wall/2)

	try := func(r rect2i, alongX bool, region int, full, high bool) bool {
		length, depth := r.w, r.h
		if !alongX {
			length, depth = r.h, r.w
		}
		if length < along || depth < across {
			return false
		}
		coreDepth := depth
		if depth-across >= p.minLeaf {
			coreDepth = across
		}
		coreLen := along
		if length-along < p.minLeaf {
			coreLen = length
		}
		if full && coreLen == length && coreDepth == depth {
			// The core would leave this wing no room.
			return false
		}
		// The core takes the strip's low end, on the corridor's side of it.
		cOff, bOff := 0, coreDepth
		if high {
			cOff, bOff = depth-coreDepth, 0
		}
		var c, rest, beside rect2i
		if alongX {
			c = rect2i{x: r.x, z: r.z + cOff, w: coreLen, h: coreDepth}
			rest = rect2i{x: r.x + coreLen, z: r.z, w: length - coreLen, h: depth}
			beside = rect2i{x: r.x, z: r.z + bOff, w: coreLen, h: depth - coreDepth}
		} else {
			c = rect2i{x: r.x + cOff, z: r.z, w: coreDepth, h: coreLen}
			rest = rect2i{x: r.x, z: r.z + coreLen, w: depth, h: length - coreLen}
			beside = rect2i{x: r.x + bOff, z: r.z, w: depth - coreDepth, h: coreLen}
		}
		core := &fpCore{x0: c.x, z0: c.z, x1: c.x + c.w, z1: c.z + c.h}
		core.clear = p.clearRect(core.x0, core.z0, core.x1, core.z1)
		// The landing is at the core's high end along the strip, so the flights run towards its low end.
		cl := core.clear
		if alongX {
			core.landing = scenecore2.FpRect{X0: cl.X1 - landing, Z0: cl.Z0, X1: cl.X1, Z1: cl.Z1}
			core.well = scenecore2.FpRect{X0: cl.X0, Z0: cl.Z0, X1: cl.X1 - landing + fpLandingGap, Z1: cl.Z1}
			core.fwd = [2]float64{-1, 0}
		} else {
			core.landing = scenecore2.FpRect{X0: cl.X0, Z0: cl.Z1 - landing, X1: cl.X1, Z1: cl.Z1}
			core.well = scenecore2.FpRect{X0: cl.X0, Z0: cl.Z0, X1: cl.X1, Z1: cl.Z1 - landing + fpLandingGap}
			core.fwd = [2]float64{0, -1}
		}
		wellLen := core.well.X1 - core.well.X0
		wellAcross := core.well.Z1 - core.well.Z0
		if !alongX {
			wellLen, wellAcross = wellAcross, wellLen
		}
		if wellLen-fpLandingGap < run+fpStairWidth || wellAcross < 2*fpStairWidth+gap {
			return false
		}
		// The entry sits on the landing edge, with the two flights centred across the core: local x spans [-(w+gap)-w/2, w/2].
		right := [2]float64{core.fwd[1], -core.fwd[0]}
		ccx, ccz := cl.Center()
		half := (fpStairWidth + gap) / 2
		if alongX {
			core.origin = [2]float64{core.well.X1 - fpLandingGap, ccz + half*right[1]}
		} else {
			core.origin = [2]float64{ccx + half*right[0], core.well.Z1 - fpLandingGap}
		}
		p.core = core
		(*regions)[region].r = rest
		if beside.w > 0 && beside.h > 0 {
			*regions = append(*regions, fpRegion{r: beside, splitX: true, splitZ: true})
		}
		if full {
			(*regions)[region].splitX, (*regions)[region].splitZ = true, true
		}
		return true
	}
	for _, s := range strips {
		if try(s.r, s.alongX, s.region, false, s.high) {
			return nil
		}
	}
	for gi, rg := range *regions {
		if rg.splitX && rg.splitZ {
			if try(rg.r, rg.r.w >= rg.r.h, gi, true, false) {
				return nil
			}
		}
	}
	return fmt.Errorf("scene: floorplan footprint has no part that holds a %.1fx%.1f m stair core; widen the footprint or lower -floor-height", float64(along)*FloorplanGrid, float64(across)*FloorplanGrid)
}

// sharedWall returns the wall two nodes share and the span of it a door may take, or ok false when they do not touch.
func (p *fpPlan) sharedWall(a, b *fpNode) (d fpDoor, ok bool) {
	var lo, hi int
	switch {
	case a.x1 == b.x0 || b.x1 == a.x0:
		lo, hi = max(a.z0, b.z0), min(a.z1, b.z1)
		line := a.x1
		if b.x1 == a.x0 {
			line = a.x0
		}
		d = fpDoor{alongX: false, line: p.Cx(line)}
		d.u0, d.u1 = p.Cz(lo)+p.junctionMargin(line, lo), p.Cz(hi)-p.junctionMargin(line, hi)
	case a.z1 == b.z0 || b.z1 == a.z0:
		lo, hi = max(a.x0, b.x0), min(a.x1, b.x1)
		line := a.z1
		if b.z1 == a.z0 {
			line = a.z0
		}
		d = fpDoor{alongX: true, line: p.Cz(line)}
		d.u0, d.u1 = p.Cx(lo)+p.junctionMargin(lo, line), p.Cx(hi)-p.junctionMargin(hi, line)
	default:
		return fpDoor{}, false
	}
	if hi <= lo {
		return fpDoor{}, false
	}
	for _, n := range []*fpNode{a, b} {
		if n.doorRange.Empty() {
			continue
		}
		if d.alongX {
			d.u0, d.u1 = max(d.u0, n.doorRange.X0), min(d.u1, n.doorRange.X1)
		} else {
			d.u0, d.u1 = max(d.u0, n.doorRange.Z0), min(d.u1, n.doorRange.Z1)
		}
	}
	return d, true
}

// junctionMargin is how far a door keeps from the end of a wall at grid point (i, j): clear of the exterior wall there, or of the interior wall that meets it.
func (p *fpPlan) junctionMargin(i, j int) float64 {
	if p.boundaryPoint(i, j) {
		return fpExteriorWall + fpJamb
	}
	return p.norm.wall/2 + fpJamb
}

// connectFloor cuts doors so every node on floor f is reachable: Prim's tree over the shared walls wide enough for a door, taking corridor and core walls first and then the longest walls.
func (p *fpPlan) connectFloor(f int) error {
	fl := &p.floors[f]
	type cand struct {
		a, b int
		d    fpDoor
		pri  int
		span float64
	}
	var cands []cand
	for ai, a := range fl.nodes {
		for _, b := range fl.nodes[ai+1:] {
			d, ok := p.sharedWall(&p.nodes[a], &p.nodes[b])
			if !ok || d.u1-d.u0 < p.norm.doorWidth-1e-9 {
				continue
			}
			pri := 2
			switch {
			case p.nodes[a].kind == FloorplanRoomCorridor || p.nodes[b].kind == FloorplanRoomCorridor:
				pri = 0
			case p.nodes[a].kind == FloorplanRoomStair || p.nodes[b].kind == FloorplanRoomStair:
				pri = 1
			}
			cands = append(cands, cand{a: a, b: b, d: d, pri: pri, span: d.u1 - d.u0})
		}
	}
	slices.SortStableFunc(cands, func(x, y cand) int {
		return cmp.Or(cmp.Compare(x.pri, y.pri), cmp.Compare(y.span, x.span), cmp.Compare(x.a, y.a), cmp.Compare(x.b, y.b))
	})
	root := fl.nodes[0]
	if fl.core >= 0 {
		root = fl.core
	} else {
		for _, n := range fl.nodes {
			if p.nodes[n].kind == FloorplanRoomCorridor {
				root = n
				break
			}
		}
	}
	in := map[int]bool{root: true}
	for len(in) < len(fl.nodes) {
		added := false
		for _, c := range cands {
			if in[c.a] == in[c.b] {
				continue
			}
			mid := (c.d.u0 + c.d.u1) / 2
			c.d.u0, c.d.u1 = mid-p.norm.doorWidth/2, mid+p.norm.doorWidth/2
			c.d.floor, c.d.a, c.d.b = f, c.a, c.b
			p.addDoor(c.d)
			in[c.a], in[c.b] = true, true
			added = true
			break
		}
		if !added {
			for _, n := range fl.nodes {
				if !in[n] {
					nd := p.nodes[n]
					return fmt.Errorf("scene: floorplan floor %d: %s (%gx%g m) shares no wall wide enough for a %g m door with the rest of the floor; lower -door-width or raise -min-room", f, nd.id, nd.clear.X1-nd.clear.X0, nd.clear.Z1-nd.clear.Z0, p.norm.doorWidth)
				}
			}
		}
	}
	return nil
}

func (p *fpPlan) addDoor(d fpDoor) {
	idx := len(p.doors)
	p.doors = append(p.doors, d)
	p.floors[d.floor].doors = append(p.floors[d.floor].doors, idx)
	p.nodes[d.a].doors = append(p.nodes[d.a].doors, idx)
	if d.b >= 0 {
		p.nodes[d.b].doors = append(p.nodes[d.b].doors, idx)
	}
}

// placeEntrance opens the ground floor to the outside: at the end of a corridor farthest from the stair core, or else in the longest outside wall of the largest room.
func (p *fpPlan) placeEntrance() error {
	fl := &p.floors[0]
	type opt struct {
		node   int
		edge   int
		u0, u1 float64
		score  float64
	}
	var best *opt
	coreX, coreZ := 0.0, 0.0
	if p.core != nil {
		coreX, coreZ = p.core.clear.Center()
	}
	for _, ni := range fl.nodes {
		n := &p.nodes[ni]
		if n.kind == FloorplanRoomStair {
			continue
		}
		for ei, e := range p.edges {
			// The run of this edge the node's cells line.
			var lo, hi int
			if e.alongX {
				j := int(math.Round((e.line - p.oz) / FloorplanGrid))
				if (e.out > 0 && n.z1 != j) || (e.out < 0 && n.z0 != j) {
					continue
				}
				lo = max(n.x0, int(math.Round((e.u0-p.ox)/FloorplanGrid)))
				hi = min(n.x1, int(math.Round((e.u1-p.ox)/FloorplanGrid)))
			} else {
				i := int(math.Round((e.line - p.ox) / FloorplanGrid))
				if (e.out > 0 && n.x1 != i) || (e.out < 0 && n.x0 != i) {
					continue
				}
				lo = max(n.z0, int(math.Round((e.u0-p.oz)/FloorplanGrid)))
				hi = min(n.z1, int(math.Round((e.u1-p.oz)/FloorplanGrid)))
			}
			if hi <= lo {
				continue
			}
			base := p.ox
			if !e.alongX {
				base = p.oz
			}
			u0 := base + float64(lo)*FloorplanGrid + fpExteriorWall + fpJamb
			u1 := base + float64(hi)*FloorplanGrid - fpExteriorWall - fpJamb
			if u1-u0 < p.norm.doorWidth {
				continue
			}
			mid := (u0 + u1) / 2
			var px, pz float64
			if e.alongX {
				px, pz = mid, e.line
			} else {
				px, pz = e.line, mid
			}
			score := (n.clear.X1 - n.clear.X0) * (n.clear.Z1 - n.clear.Z0)
			if n.kind == FloorplanRoomCorridor {
				score = 1e6 + math.Hypot(px-coreX, pz-coreZ)
			}
			if best == nil || score > best.score+1e-9 {
				best = &opt{node: ni, edge: ei, u0: mid - p.norm.doorWidth/2, u1: mid + p.norm.doorWidth/2, score: score}
			}
		}
	}
	if best == nil {
		return fmt.Errorf("scene: floorplan ground floor has no outside wall wide enough for a %g m entrance", p.norm.doorWidth)
	}
	e := p.edges[best.edge]
	p.entrance = len(p.doors)
	p.addDoor(fpDoor{floor: 0, a: best.node, b: -1, alongX: e.alongX, line: e.line, u0: best.u0, u1: best.u1})
	mid := (best.u0 + best.u1) / 2
	far := e.line + e.out*fpApron
	if e.alongX {
		p.entryAt = [3]float64{mid, 0, e.line + e.out*fpApron/2}
		p.apron = scenecore2.FpRect{X0: best.u0, Z0: min(e.line, far), X1: best.u1, Z1: max(e.line, far)}
	} else {
		p.entryAt = [3]float64{e.line + e.out*fpApron/2, 0, mid}
		p.apron = scenecore2.FpRect{X0: min(e.line, far), Z0: best.u0, X1: max(e.line, far), Z1: best.u1}
	}
	return nil
}

// assignRoomTypes deals room types out by area, largest first: living room and kitchen on the ground floor, bedrooms above, and offices and storage after them.
func (p *fpPlan) assignRoomTypes() {
	for f, fl := range p.floors {
		var rooms []int
		for _, ni := range fl.nodes {
			if p.nodes[ni].kind == "" {
				rooms = append(rooms, ni)
			}
		}
		area := func(i int) float64 {
			c := p.nodes[i].clear
			return (c.X1 - c.X0) * (c.Z1 - c.Z0)
		}
		slices.SortStableFunc(rooms, func(a, b int) int { return cmp.Compare(area(b), area(a)) })
		var seq, cycle []string
		switch {
		case p.norm.floors == 1:
			seq = []string{FloorplanRoomLiving, FloorplanRoomKitchen, FloorplanRoomBed, FloorplanRoomOffice, FloorplanRoomStorage}
			cycle = []string{FloorplanRoomBed, FloorplanRoomOffice}
		case f == 0:
			seq = []string{FloorplanRoomLiving, FloorplanRoomKitchen, FloorplanRoomOffice, FloorplanRoomStorage}
			cycle = []string{FloorplanRoomOffice, FloorplanRoomStorage}
		default:
			seq = []string{FloorplanRoomBed, FloorplanRoomBed, FloorplanRoomOffice, FloorplanRoomStorage}
			cycle = []string{FloorplanRoomBed, FloorplanRoomOffice}
		}
		for k, ni := range rooms {
			t := ""
			if k < len(seq) {
				t = seq[k]
			} else {
				t = cycle[(k-len(seq))%len(cycle)]
			}
			p.nodes[ni].kind = t
		}
	}
}

// buildInteriorWalls collects the interior wall bands of floor f: every grid line between cells of different nodes, carried half a wall past corners so they meet, held back from the facade, and cut at the doors.
func (p *fpPlan) buildInteriorWalls(f int) {
	fl := &p.floors[f]
	half := p.norm.wall / 2
	owner := func(i, j int) int {
		if !p.cellInside(i, j) {
			return -1
		}
		return fl.owner[i*p.nz+j]
	}
	emit := func(alongX bool, line float64, s0, s1 float64, b0, b1 bool) {
		ext := func(boundary bool) float64 {
			if boundary {
				return -fpExteriorWall / 2
			}
			return half
		}
		s0 -= ext(b0)
		s1 += ext(b1)
		if s1-s0 > 1e-6 {
			if alongX {
				fl.runs = append(fl.runs, scenecore2.FpRect{X0: s0, Z0: line - half, X1: s1, Z1: line + half})
			} else {
				fl.runs = append(fl.runs, scenecore2.FpRect{X0: line - half, Z0: s0, X1: line + half, Z1: s1})
			}
		}
		var cuts [][2]float64
		for _, di := range fl.doors {
			d := p.doors[di]
			if d.b >= 0 && d.alongX == alongX && math.Abs(d.line-line) < 1e-6 && d.u1 > s0 && d.u0 < s1 {
				cuts = append(cuts, [2]float64{d.u0, d.u1})
			}
		}
		slices.SortFunc(cuts, func(a, b [2]float64) int { return cmp.Compare(a[0], b[0]) })
		at := s0
		for _, c := range append(cuts, [2]float64{s1, s1}) {
			if c[0]-at > 1e-6 {
				if alongX {
					fl.walls = append(fl.walls, scenecore2.FpRect{X0: at, Z0: line - half, X1: c[0], Z1: line + half})
				} else {
					fl.walls = append(fl.walls, scenecore2.FpRect{X0: line - half, Z0: at, X1: line + half, Z1: c[0]})
				}
			}
			at = max(at, c[1])
		}
	}
	// Lines of constant x, walls running along z.
	for i := 1; i < p.nx; i++ {
		for j := 0; j < p.nz; {
			a, b := owner(i-1, j), owner(i, j)
			if a < 0 || b < 0 || a == b {
				j++
				continue
			}
			j0 := j
			for j < p.nz {
				a, b = owner(i-1, j), owner(i, j)
				if a < 0 || b < 0 || a == b {
					break
				}
				j++
			}
			emit(false, p.Cx(i), p.Cz(j0), p.Cz(j), p.boundaryPoint(i, j0), p.boundaryPoint(i, j))
		}
	}
	for j := 1; j < p.nz; j++ {
		for i := 0; i < p.nx; {
			a, b := owner(i, j-1), owner(i, j)
			if a < 0 || b < 0 || a == b {
				i++
				continue
			}
			i0 := i
			for i < p.nx {
				a, b = owner(i, j-1), owner(i, j)
				if a < 0 || b < 0 || a == b {
					break
				}
				i++
			}
			emit(true, p.Cz(j), p.Cx(i0), p.Cx(i), p.boundaryPoint(i0, j), p.boundaryPoint(i, j))
		}
	}
}

func (p *fpPlan) buildExteriorBands() {
	for _, e := range p.edges {
		p.extBands = append(p.extBands, p.edgeBand(e))
	}
}

// placeWindows puts windows on floor f in the outside wall of each room and corridor, kept off the walls that meet the facade, the corners and the entrance, so no interior wall runs into a window.
func (p *fpPlan) placeWindows(f int) {
	fl := &p.floors[f]
	rng := sceneprop.NewPropRNG(p.norm.seed*7919 + int64(f)*104729 + 17)
	y := float64(f) * p.norm.floorHeight
	head := y + min(2.2, p.norm.floorHeight-fpSlab-0.3)
	for ei, e := range p.edges {
		base, step := p.ox, func(k int) float64 { return p.ox + float64(k)*FloorplanGrid }
		if !e.alongX {
			base, step = p.oz, func(k int) float64 { return p.oz + float64(k)*FloorplanGrid }
		}
		k0 := int(math.Round((e.u0 - base) / FloorplanGrid))
		k1 := int(math.Round((e.u1 - base) / FloorplanGrid))
		lineK := int(math.Round((e.line - p.oz) / FloorplanGrid))
		if !e.alongX {
			lineK = int(math.Round((e.line - p.ox) / FloorplanGrid))
		}
		cellOwner := func(k int) int {
			if e.alongX {
				j := lineK
				if e.out > 0 {
					j--
				}
				return fl.owner[k*p.nz+j]
			}
			i := lineK
			if e.out > 0 {
				i--
			}
			return fl.owner[i*p.nz+k]
		}
		for k := k0; k < k1; {
			o := cellOwner(k)
			r0 := k
			for k < k1 && cellOwner(k) == o {
				k++
			}
			if o < 0 || p.nodes[o].kind == FloorplanRoomStair {
				continue
			}
			m0, m1 := p.norm.wall/2+fpJamb+0.1, p.norm.wall/2+fpJamb+0.1
			if r0 == k0 {
				m0 = fpExteriorWall + fpJamb + 0.1
			}
			if k == k1 {
				m1 = fpExteriorWall + fpJamb + 0.1
			}
			spans := [][2]float64{{step(r0) + m0, step(k) - m1}}
			if f == 0 && p.entrance >= 0 {
				d := p.doors[p.entrance]
				if d.alongX == e.alongX && math.Abs(d.line-e.line) < 1e-6 {
					var cut [][2]float64
					for _, s := range spans {
						if d.u1+0.3 <= s[0] || d.u0-0.3 >= s[1] {
							cut = append(cut, s)
							continue
						}
						cut = append(cut, [2]float64{s[0], d.u0 - 0.3}, [2]float64{d.u1 + 0.3, s[1]})
					}
					spans = cut
				}
			}
			for _, s := range spans {
				length := s[1] - s[0]
				winW := min(fpWindowWidth, length)
				if winW < 0.6 {
					continue
				}
				n := max(1, int((length+fpWindowGap)/(winW+fpWindowGap)))
				for w := range n {
					c := s[0] + length*(float64(w)+0.5)/float64(n)
					fl.windows = append(fl.windows, fpWindow{floor: f, node: o, edge: ei, u0: c - winW/2, u1: c + winW/2, y0: y + fpSill, y1: head, lit: rng.Float64() < 0.3})
				}
			}
		}
	}
}

// setAnchor picks a walkable point on node i: in front of its first door for a room, the middle of a corridor, the middle of the core's landing.
func (p *fpPlan) setAnchor(i int) {
	n := &p.nodes[i]
	y := float64(n.floor) * p.norm.floorHeight
	switch {
	case n.kind == FloorplanRoomStair:
		x, z := p.core.landing.Center()
		n.anchor = [3]float64{x, y, z}
	case n.kind == FloorplanRoomCorridor || len(n.doors) == 0:
		x, z := n.clear.Center()
		n.anchor = [3]float64{x, y, z}
	default:
		x, z := p.doorFront(i, n.doors[0], 0.6)
		n.anchor = [3]float64{x, y, z}
	}
}

// doorFront is the point depth metres into node i in front of door di.
func (p *fpPlan) doorFront(i, di int, depth float64) (float64, float64) {
	n := p.nodes[i]
	d := p.doors[di]
	u := (d.u0 + d.u1) / 2
	cx, cz := n.clear.Center()
	if d.alongX {
		if cz > d.line {
			return u, n.clear.Z0 + depth
		}
		return u, n.clear.Z1 - depth
	}
	if cx > d.line {
		return n.clear.X0 + depth, u
	}
	return n.clear.X1 - depth, u
}

// doorZone is the floor in front of door di inside node i that furniture keeps clear.
func (p *fpPlan) doorZone(i, di int) scenecore2.FpRect {
	n := p.nodes[i]
	d := p.doors[di]
	c := n.clear
	cx, cz := c.Center()
	if d.alongX {
		r := scenecore2.FpRect{X0: d.u0 - 0.3, Z0: c.Z1 - fpDoorZone, X1: d.u1 + 0.3, Z1: c.Z1}
		if cz > d.line {
			r.Z0, r.Z1 = c.Z0, c.Z0+fpDoorZone
		}
		return r
	}
	r := scenecore2.FpRect{X0: c.X1 - fpDoorZone, Z0: d.u0 - 0.3, X1: c.X1, Z1: d.u1 + 0.3}
	if cx > d.line {
		r.X0, r.X1 = c.X0, c.X0+fpDoorZone
	}
	return r
}

func floorplanFurnitureStyle(style string) string {
	switch style {
	case BuildingStyleMedieval, BuildingStyleTower:
		return sceneobject.FurnitureStyleMedieval
	case BuildingStyleSciFi:
		return sceneobject.FurnitureStyleSciFi
	}
	return sceneobject.FurnitureStyleModern
}

func floorplanStairsStyle(style string) string {
	switch style {
	case BuildingStyleMedieval:
		return sceneobject.StairsStyleWood
	case BuildingStyleSciFi:
		return sceneobject.StairsStyleSciFi
	case BuildingStyleWarehouse:
		return sceneobject.StairsStyleMetal
	case BuildingStyleTower:
		return sceneobject.StairsStyleStone
	}
	return sceneobject.StairsStyleConcrete
}

var floorplanFurnitureByType = map[string][]string{
	FloorplanRoomLiving:  {sceneobject.FurniturePieceRug, sceneobject.FurniturePieceCouch, sceneobject.FurniturePieceBookshelf, sceneobject.FurniturePieceLamp, sceneobject.FurniturePieceCabinet},
	FloorplanRoomBed:     {sceneobject.FurniturePieceBed, sceneobject.FurniturePieceCabinet, sceneobject.FurniturePieceLamp},
	FloorplanRoomKitchen: {sceneobject.FurniturePieceCabinet, sceneobject.FurniturePieceTable, sceneobject.FurniturePieceCabinet, sceneobject.FurniturePieceChair},
	FloorplanRoomOffice:  {sceneobject.FurniturePieceDesk, sceneobject.FurniturePieceBookshelf, sceneobject.FurniturePieceChair, sceneobject.FurniturePieceLamp},
	FloorplanRoomStorage: {sceneobject.FurniturePieceCabinet, sceneobject.FurniturePieceBookshelf, sceneobject.FurniturePieceCabinet, sceneobject.FurniturePieceBookshelf},
}

// furnish stands each room's pieces against its walls, clear of its doors, of windows when taller than the sill, and of each other; a room with more than one door only takes shallow pieces, so the way through stays open.
func (p *fpPlan) furnish() error {
	style := floorplanFurnitureStyle(p.norm.style)
	type built struct {
		sc *sceneclothedit1.Scene
		b  scenecore4.Box
	}
	cache := map[string]built{}
	get := func(piece string, seed int64) (built, error) {
		key := fmt.Sprintf("%s/%d", piece, seed)
		if b, ok := cache[key]; ok {
			return b, nil
		}
		sc, st, err := sceneobject.BuildFurniture(sceneobject.FurnitureSpec{Piece: piece, Style: style, Scale: 1, Seed: seed})
		if err != nil {
			return built{}, err
		}
		cache[key] = built{sc, st.Bounds}
		return cache[key], nil
	}
	const gap = 0.04
	for ni := range p.nodes {
		n := &p.nodes[ni]
		pieces := floorplanFurnitureByType[n.kind]
		if len(pieces) == 0 {
			continue
		}
		rng := sceneprop.NewPropRNG(p.norm.seed*1_000_003 + int64(ni)*7907 + 1)
		c := n.clear
		var keepOut []scenecore2.FpRect
		for _, di := range n.doors {
			keepOut = append(keepOut, p.doorZone(ni, di))
		}
		var occupied []scenecore2.FpRect
		for k, piece := range pieces {
			b, err := get(piece, p.norm.seed+int64(ni)*31+int64(k))
			if err != nil {
				return err
			}
			w := b.b.Max[0] - b.b.Min[0]
			d := b.b.Max[2] - b.b.Min[2]
			h := b.b.Max[1] - b.b.Min[1]
			y := float64(n.floor) * p.norm.floorHeight
			if piece == sceneobject.FurniturePieceRug {
				cx, cz := c.Center()
				fwd := [2]float64{0, 1}
				if c.X1-c.X0 > c.Z1-c.Z0 {
					fwd = [2]float64{1, 0}
					w, d = d, w
				}
				r := scenecore2.FpRect{X0: cx - w/2, Z0: cz - d/2, X1: cx + w/2, Z1: cz + d/2}
				if r.X0 < c.X0+0.9 || r.X1 > c.X1-0.9 || r.Z0 < c.Z0+0.9 || r.Z1 > c.Z1-0.9 {
					continue
				}
				n.pieces = append(n.pieces, fpPiece{piece: piece, rect: r, origin: [3]float64{cx, y, cz}, fwd: fwd, sc: b.sc})
				continue
			}
			if len(n.doors) > 1 && d > 0.7 {
				continue
			}
			var blocks []scenecore2.FpRect
			blocks = append(blocks, keepOut...)
			if h > fpSill-0.05 {
				blocks = append(blocks, p.windowZones(ni)...)
			}
			sides := []int{0, 1, 2, 3}
			start := rng.Intn(4)
			placed := false
			for s := 0; s < 4 && !placed; s++ {
				side := sides[(start+s)%4]
				// fwd faces into the room from the wall on side: -Z, +Z, -X, +X.
				fwd := [4][2]float64{{0, 1}, {0, -1}, {1, 0}, {-1, 0}}[side]
				along, deep := w, d
				lo, hi := c.X0+gap, c.X1-gap
				if side >= 2 {
					lo, hi = c.Z0+gap, c.Z1-gap
				}
				for at := lo; at+along <= hi+1e-9 && !placed; at += 0.1 {
					var r scenecore2.FpRect
					switch side {
					case 0:
						r = scenecore2.FpRect{X0: at, Z0: c.Z0 + gap, X1: at + along, Z1: c.Z0 + gap + deep}
					case 1:
						r = scenecore2.FpRect{X0: at, Z0: c.Z1 - gap - deep, X1: at + along, Z1: c.Z1 - gap}
					case 2:
						r = scenecore2.FpRect{X0: c.X0 + gap, Z0: at, X1: c.X0 + gap + deep, Z1: at + along}
					case 3:
						r = scenecore2.FpRect{X0: c.X1 - gap - deep, Z0: at, X1: c.X1 - gap, Z1: at + along}
					}
					if slices.ContainsFunc(blocks, r.Overlaps) || slices.ContainsFunc(occupied, func(o scenecore2.FpRect) bool { return o.Grow(gap).Overlaps(r) }) {
						continue
					}
					cx, cz := r.Center()
					// Centre the piece's bounds on r: local (lx, lz) maps to origin + lx*right + lz*fwd.
					lcx, lcz := (b.b.Min[0]+b.b.Max[0])/2, (b.b.Min[2]+b.b.Max[2])/2
					right := [2]float64{fwd[1], -fwd[0]}
					origin := [3]float64{cx - lcx*right[0] - lcz*fwd[0], y, cz - lcx*right[1] - lcz*fwd[1]}
					occupied = append(occupied, r)
					n.pieces = append(n.pieces, fpPiece{piece: piece, rect: r, origin: origin, fwd: fwd, sc: b.sc})
					placed = true
				}
			}
		}
	}
	return nil
}

// windowZones are the strips in front of node i's windows.
func (p *fpPlan) windowZones(i int) []scenecore2.FpRect {
	n := p.nodes[i]
	var out []scenecore2.FpRect
	for _, w := range p.floors[n.floor].windows {
		if w.node != i {
			continue
		}
		e := p.edges[w.edge]
		inner := e.line - e.out*fpExteriorWall
		d0, d1 := inner, inner-e.out*0.6
		if d0 > d1 {
			d0, d1 = d1, d0
		}
		if e.alongX {
			out = append(out, scenecore2.FpRect{X0: w.u0 - 0.1, Z0: d0, X1: w.u1 + 0.1, Z1: d1})
		} else {
			out = append(out, scenecore2.FpRect{X0: d0, Z0: w.u0 - 0.1, X1: d1, Z1: w.u1 + 0.1})
		}
	}
	return out
}

// BuildFloorplan generates a walkable multi-storey building interior from a footprint: rooms and corridors split per floor, doorways joining every room, a U-shaped stair core stacked through the floors with openings in the slabs, interior walls, exterior windows that each light one room, optional furniture by room type, and the room graph. Each storey is a node of its own, floor0 up, under the building node, with the roof in roof.
func BuildFloorplan(spec FloorplanSpec) (*sceneclothedit1.Scene, FloorplanStats, error) {
	_, sc, stats, err := buildFloorplan(spec)
	return sc, stats, err
}

// buildFloorplan is BuildFloorplan that also returns the plan the model was built from.
func buildFloorplan(spec FloorplanSpec) (*fpPlan, *sceneclothedit1.Scene, FloorplanStats, error) {
	norm, err := resolveFloorplanSpec(spec)
	if err != nil {
		return nil, nil, FloorplanStats{}, err
	}
	p, err := planFloorplan(norm)
	if err != nil {
		return nil, nil, FloorplanStats{}, err
	}
	if p.core != nil {
		if err := p.buildStairs(); err != nil {
			return nil, nil, FloorplanStats{}, err
		}
	}
	groups, stats, err := p.BuildParts()
	if err != nil {
		return nil, nil, FloorplanStats{}, err
	}
	stats.Graph = p.graph()

	nodeName := "floorplan_" + norm.style
	root := scene3d.NewNode("main")
	building := scene3d.NewNode(nodeName)
	if err := root.AddChild(building); err != nil {
		return nil, nil, FloorplanStats{}, err
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: building},
	}
	matNames := map[uint32]string{}
	for gi, parts := range groups {
		if len(parts) == 0 {
			continue
		}
		name := p.groupName(gi)
		node := scene3d.NewNode(name)
		if err := building.AddChild(node); err != nil {
			return nil, nil, FloorplanStats{}, err
		}
		built.Objects[name] = node
		built.Drawables = append(built.Drawables, &scenemodel.Drawable{Node: node, Object: name, Parts: parts})
		built.Meshes += len(parts)
		built.Materials += len(parts)
		for _, pt := range parts {
			matNames[pt.MaterialID] = pt.Material.Name
		}
	}
	return p, &sceneclothedit1.Scene{Path: nodeName + ".glb", Built: built, MaterialNames: matNames}, stats, nil
}

func (p *fpPlan) buildStairs() error {
	steps, riser, _ := p.stairGeometry()
	norm, err := sceneobject.ResolveStairsSpec(sceneobject.StairsSpec{
		Type:       sceneobject.StairsTypeUShaped,
		Style:      floorplanStairsStyle(p.norm.style),
		Height:     p.norm.floorHeight,
		Width:      fpStairWidth,
		StepHeight: riser,
		StepDepth:  fpTread,
		Railings:   sceneobject.StairsRailingsNone,
		Turn:       sceneobject.StairsTurnRight,
	})
	if err != nil {
		return err
	}
	norm.Stacked = true
	vis, _, st, err := sceneobject.BuildStairsResolved(norm)
	if err != nil {
		return err
	}
	if st.StepCount != steps {
		return fmt.Errorf("scene: floorplan stairs have %d steps, want %d", st.StepCount, steps)
	}
	c := p.core
	c.stairs, c.steps, c.riser = vis, steps, riser
	c.exit = st.ExitAnchor
	// A rail across the top floor's landing edge, over the first flight and the well gap, out to the core wall.
	gap := scenescatter.ClampFloat(fpStairWidth*0.12, 0.12, 0.28)
	across := c.clear.X1 - c.clear.X0
	if c.fwd[0] != 0 {
		across = c.clear.Z1 - c.clear.Z0
	}
	margin := (across - 2*fpStairWidth - gap) / 2
	a := fpLocal(c, -fpStairWidth/2-gap, 0.01)
	b := fpLocal(c, fpStairWidth/2+margin, 0.06)
	c.rail = scenecore2.FpRect{X0: min(a[0], b[0]), Z0: min(a[1], b[1]), X1: max(a[0], b[0]), Z1: max(a[1], b[1])}
	return nil
}

// fpLocal maps the stairs' local (x, z) to the plan.
func fpLocal(c *fpCore, lx, lz float64) [2]float64 {
	right := [2]float64{c.fwd[1], -c.fwd[0]}
	return [2]float64{c.origin[0] + lx*right[0] + lz*c.fwd[0], c.origin[1] + lx*right[1] + lz*c.fwd[1]}
}

func fpBake(dst *sceneprop.ArchMeshBuilder, m render3d.Mesh, origin [3]float64, fwd [2]float64) {
	right := [2]float64{fwd[1], -fwd[0]}
	base := uint32(len(dst.Pos))
	rot := func(v math3d.Vec3) (float64, float64, float64) {
		x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
		return x*right[0] + z*fwd[0], y, x*right[1] + z*fwd[1]
	}
	for k, v := range m.Positions {
		x, y, z := rot(v)
		dst.Pos = append(dst.Pos, math3d.Vec3{X: float32(origin[0] + x), Y: float32(origin[1] + y), Z: float32(origin[2] + z)})
		nx, ny, nz := 0.0, 1.0, 0.0
		if k < len(m.Normals) {
			nx, ny, nz = rot(m.Normals[k])
		}
		dst.Nrm = append(dst.Nrm, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
		uv := math3d.Vec2{}
		if k < len(m.UVs) {
			uv = m.UVs[k]
		}
		dst.Uv = append(dst.Uv, uv)
	}
	for _, i := range m.Indices {
		dst.Idx = append(dst.Idx, base+i)
	}
}

func (p *fpPlan) wingRects() []scenecore2.FpRect {
	var out []scenecore2.FpRect
	for _, w := range p.wings {
		out = append(out, p.cellsRect(w.x, w.z, w.x+w.w, w.z+w.h))
	}
	return out
}

// walkRegion is floor f's walkable floor: the footprint less its walls, the stairwell and furniture, so every floor triangle has headroom.
func (p *fpPlan) walkRegion(f int) (walk, under []scenecore2.FpRect) {
	fl := p.floors[f]
	var holes []scenecore2.FpRect
	for ei, band := range p.extBands {
		if f == 0 && p.entrance >= 0 {
			d := p.doors[p.entrance]
			e := p.edges[ei]
			if d.alongX == e.alongX && math.Abs(d.line-e.line) < 1e-6 {
				// The entrance gap through the wall is walkable.
				if e.alongX {
					holes = append(holes, scenecore2.FpRect{X0: band.X0, Z0: band.Z0, X1: d.u0, Z1: band.Z1}, scenecore2.FpRect{X0: d.u1, Z0: band.Z0, X1: band.X1, Z1: band.Z1})
				} else {
					holes = append(holes, scenecore2.FpRect{X0: band.X0, Z0: band.Z0, X1: band.X1, Z1: d.u0}, scenecore2.FpRect{X0: band.X0, Z0: d.u1, X1: band.X1, Z1: band.Z1})
				}
				continue
			}
		}
		holes = append(holes, band)
	}
	holes = append(holes, fl.walls...)
	if p.core != nil {
		holes = append(holes, p.core.well)
		if f == 0 {
			under = append(under, p.core.well)
		}
	}
	for _, ni := range fl.nodes {
		// A rug too: the undersides of its trim sit inside it, so the floor under it fails the headroom test.
		for _, pc := range p.nodes[ni].pieces {
			holes = append(holes, pc.rect)
			under = append(under, pc.rect)
		}
	}
	return fpRectsMinus(p.wingRects(), holes), under
}

// fpGroup is the geometry of one storey, or of the roof: a node of its own in the model, so a game or a cutaway render can hide the storeys above the one in view.
type fpGroup struct {
	slots                 buildingSlots
	floor, walls, ceiling sceneprop.ArchMeshBuilder
	extra                 map[string]*sceneprop.ArchMeshBuilder
	extraOrder            []string
	extraMats             map[string]scenemodel.Material
}

// bake adds a generated part, the stairs' or a furniture piece's, under prefix and its material name.
func (g *fpGroup) Bake(prefix string, pt scenemodel.Part, origin [3]float64, fwd [2]float64) {
	name := prefix + pt.Material.Name
	if g.extra == nil {
		g.extra = map[string]*sceneprop.ArchMeshBuilder{}
		g.extraMats = map[string]scenemodel.Material{}
	}
	if g.extra[name] == nil {
		g.extra[name] = &sceneprop.ArchMeshBuilder{}
		g.extraOrder = append(g.extraOrder, name)
		g.extraMats[name] = pt.Material
	}
	fpBake(g.extra[name], pt.Mesh, origin, fwd)
}

// groupName names group i: floor0 is the ground floor and the last group is the roof.
func (p *fpPlan) groupName(i int) string {
	if i == p.norm.floors {
		return "roof"
	}
	return fmt.Sprintf("floor%d", i)
}

func (p *fpPlan) BuildParts() ([][]scenemodel.Part, FloorplanStats, error) {
	norm := p.norm
	fh := norm.floorHeight
	top := float64(norm.floors) * fh
	groups := make([]fpGroup, norm.floors+1)
	groupAt := func(y float64) *fpGroup {
		return &groups[min(max(int(math.Floor(y/fh+1e-9)), 0), norm.floors)]
	}

	// Floors, slabs and the roof: the slab a storey stands on belongs to it.
	wings := p.wingRects()
	// A slab ends just inside the facade, which hides its edge.
	var skin []scenecore2.FpRect
	for _, e := range p.edges {
		b := p.edgeBand(e)
		near, far := &b.Z0, &b.Z1
		if !e.alongX {
			near, far = &b.X0, &b.X1
		}
		if e.out > 0 {
			*near = e.line - fpSlabInset
		} else {
			*far = e.line + fpSlabInset
		}
		skin = append(skin, b)
	}
	for level := 0; level <= norm.floors; level++ {
		g := &groups[level]
		y := float64(level) * fh
		rects := wings
		if p.core != nil && level > 0 && level < norm.floors {
			rects = fpRectsMinus(wings, []scenecore2.FpRect{p.core.well})
		}
		for _, r := range fpRectsMinus(rects, skin) {
			g.ceiling.AddOpenBox(r.X0, r.X1, y-fpSlab, y, r.Z0, r.Z1, false, true)
		}
		if level == norm.floors {
			for _, r := range rects {
				g.slots.roof.AddFloorRect(r, y)
			}
		}
		if level == norm.floors {
			continue
		}
		walk, under := p.walkRegion(level)
		for _, r := range walk {
			g.floor.AddFloorRect(r, y)
		}
		// The floor under the stairs and furniture sits a little lower, so the walkable floor's edges there stay open for the navigation mesh's step links onto the first tread or a rug.
		for _, r := range under {
			g.floor.AddFloorRect(r, y-0.005)
		}
		ceil := y + fh - fpSlab
		for _, r := range p.floors[level].walls {
			g.walls.AddOpenBox(r.X0, r.X1, y, ceil, r.Z0, r.Z1, false, false)
		}
		// Lintels over the doorways.
		half := norm.wall / 2
		for _, di := range p.floors[level].doors {
			d := p.doors[di]
			if d.b < 0 {
				continue
			}
			if d.alongX {
				g.walls.AddOpenBox(d.u0, d.u1, y+norm.doorHeight, ceil, d.line-half, d.line+half, false, true)
			} else {
				g.walls.AddOpenBox(d.line-half, d.line+half, y+norm.doorHeight, ceil, d.u0, d.u1, false, true)
			}
		}
	}
	if !p.apron.Empty() {
		groups[0].slots.facade.AddBox(p.apron.X0, p.apron.X1, -fpSlab, 0, p.apron.Z0, p.apron.Z1)
	}

	// Exterior walls with their window and entrance openings, cut at every floor so each storey keeps its own.
	for ei, e := range p.edges {
		band := p.edgeBand(e)
		u0, u1 := band.X0, band.X1
		d0, d1 := band.Z0, band.Z1
		if !e.alongX {
			u0, u1, d0, d1 = band.Z0, band.Z1, band.X0, band.X1
		}
		type hole struct{ u0, u1, y0, y1 float64 }
		var holes []hole
		for f := range p.floors {
			for _, w := range p.floors[f].windows {
				if w.edge == ei {
					holes = append(holes, hole{w.u0, w.u1, w.y0, w.y1})
				}
			}
		}
		if p.entrance >= 0 {
			d := p.doors[p.entrance]
			if d.alongX == e.alongX && math.Abs(d.line-e.line) < 1e-6 {
				holes = append(holes, hole{d.u0, d.u1, -fpSlab, norm.doorHeight})
				p.addEntranceFrame(&groups[0].slots, e, d)
			}
		}
		ys := []float64{-fpSlab, top + fpParapet}
		for f := 1; f <= norm.floors; f++ {
			ys = append(ys, float64(f)*fh)
		}
		for _, h := range holes {
			ys = append(ys, h.y0, h.y1)
		}
		slices.Sort(ys)
		ys = slices.Compact(ys)
		for k := 0; k+1 < len(ys); k++ {
			ya, yb := ys[k], ys[k+1]
			facade := &groupAt(ya).slots.facade
			var cuts [][2]float64
			for _, h := range holes {
				if h.y0 <= ya+1e-9 && h.y1 >= yb-1e-9 {
					cuts = append(cuts, [2]float64{h.u0, h.u1})
				}
			}
			slices.SortFunc(cuts, func(a, b [2]float64) int { return cmp.Compare(a[0], b[0]) })
			at := u0
			for _, c := range append(cuts, [2]float64{u1, u1}) {
				if c[0]-at > 1e-6 {
					if e.alongX {
						facade.AddBox(at, c[0], ya, yb, d0, d1)
					} else {
						facade.AddBox(d0, d1, ya, yb, at, c[0])
					}
				}
				at = max(at, c[1])
			}
		}
		face := fpEdgeFace(e)
		for f := range p.floors {
			for _, w := range p.floors[f].windows {
				if w.edge == ei {
					addWallWindow(&groups[f].slots, face, e.line-e.out*fpWindowRecess, (w.u0+w.u1)/2, w.y0, w.y1, w.u1-w.u0, fpWindowRecess, w.lit, true)
				}
			}
		}
	}

	// The stair core: one U-shaped flight per storey, and a rail over the open stairwell on the top floor.
	if c := p.core; c != nil {
		for f := 0; f+1 < norm.floors; f++ {
			for _, d := range c.stairs.Built.Drawables {
				for _, pt := range d.Parts {
					groups[f].Bake("stairs_", pt, [3]float64{c.origin[0], float64(f) * fh, c.origin[1]}, c.fwd)
				}
			}
		}
		y := float64(norm.floors-1) * fh
		r := c.rail
		groups[norm.floors-1].slots.trim.AddBox(r.X0, r.X1, y, y+1.0, r.Z0, r.Z1)
	}

	// Furniture.
	for _, n := range p.nodes {
		for _, pc := range n.pieces {
			for _, d := range pc.sc.Built.Drawables {
				for _, pt := range d.Parts {
					groups[n.floor].Bake("furniture_", pt, pc.origin, pc.fwd)
				}
			}
		}
	}

	var baseMats []scenemodel.Material
	for _, m := range p.materials() {
		c, _ := scenescatter.ParseCurveColor(m.color)
		mat := scenemodel.Material{Name: m.name, BaseColor: c, Roughness: m.roughness, Metallic: m.metallic}
		if m.emissive > 0 {
			mat.Emissive = math3d.Vec3{X: c.X * m.emissive, Y: c.Y * m.emissive, Z: c.Z * m.emissive}
		}
		baseMats = append(baseMats, mat)
	}

	stats := FloorplanStats{Style: norm.style, Floors: norm.floors, HasTangents: true, Bounds: scenecore4.Box{
		Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}}
	out := make([][]scenemodel.Part, len(groups))
	id := uint32(1)
	for gi := range groups {
		g := &groups[gi]
		builders := []*sceneprop.ArchMeshBuilder{&g.slots.facade.ArchMeshBuilder, &g.slots.trim.ArchMeshBuilder, &g.slots.glass.ArchMeshBuilder, &g.slots.emissive.ArchMeshBuilder, &g.slots.roof.ArchMeshBuilder, &g.floor, &g.walls, &g.ceiling}
		mats := slices.Clone(baseMats)
		for _, name := range g.extraOrder {
			builders = append(builders, g.extra[name])
			m := g.extraMats[name]
			m.Name = name
			mats = append(mats, m)
		}
		for k, b := range builders {
			if len(b.Idx) == 0 {
				continue
			}
			mesh := sceneuvupright.Mesh(render3d.Mesh{Positions: b.Pos, Normals: b.Nrm, UVs: b.Uv, Indices: b.Idx})
			if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
				return nil, FloorplanStats{}, fmt.Errorf("scene: floorplan %s %s tangents: %w", p.groupName(gi), mats[k].Name, err)
			}
			if len(mesh.Tangents) != len(mesh.Positions) {
				stats.HasTangents = false
			}
			for _, v := range mesh.Positions {
				for a, c := range [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} {
					stats.Bounds.Min[a] = min(stats.Bounds.Min[a], c)
					stats.Bounds.Max[a] = max(stats.Bounds.Max[a], c)
				}
			}
			out[gi] = append(out[gi], scenemodel.Part{Mesh: mesh, MeshID: id, MaterialID: id, Material: mats[k]})
			if !slices.Contains(stats.Materials, mats[k].Name) {
				stats.Materials = append(stats.Materials, mats[k].Name)
			}
			stats.Vertices += len(mesh.Positions)
			stats.Triangles += len(mesh.Indices) / 3
			id++
		}
	}
	return out, stats, nil
}

// addEntranceFrame frames the entrance on the outside face of its wall.
func (p *fpPlan) addEntranceFrame(slots *buildingSlots, e fpEdge, d fpDoor) {
	for _, b := range p.entranceFrameBoxes(e, d) {
		slots.builder(b.slot).AddBox(b.x0, b.x1, b.y0, b.y1, b.z0, b.z1)
	}
}

// entranceFrameBoxes returns the trim boxes addEntranceFrame draws: the two jambs and the head.
func (p *fpPlan) entranceFrameBoxes(e fpEdge, d fpDoor) []slotBox {
	const fw, depth = 0.08, 0.06
	h := p.norm.doorHeight
	d0, d1 := e.line, e.line+e.out*depth
	if d0 > d1 {
		d0, d1 = d1, d0
	}
	var out []slotBox
	for _, b := range [][4]float64{{d.u0 - fw, d.u0, 0, h + fw}, {d.u1, d.u1 + fw, 0, h + fw}, {d.u0, d.u1, h, h + fw}} {
		if e.alongX {
			out = append(out, slotBox{"trim", b[0], b[1], b[2], b[3], d0, d1})
		} else {
			out = append(out, slotBox{"trim", d0, d1, b[2], b[3], b[0], b[1]})
		}
	}
	return out
}

// fpMaterial is one of a floorplan's own materials: its sRGB colour, and its emission as a multiple of that colour.
type fpMaterial struct {
	name                string
	color               string
	roughness, metallic float32
	emissive            float32
}

// materials returns the floorplan's materials in the order of its parts: the building slots, then the floor, wall and ceiling.
func (p *fpPlan) materials() []fpMaterial {
	pal := p.norm.palette
	return []fpMaterial{
		{name: "facade", color: pal.facadeColor, roughness: pal.facadeRoughness, metallic: pal.facadeMetallic},
		{name: "trim", color: pal.trimColor, roughness: pal.trimRoughness, metallic: pal.trimMetallic},
		{name: "glass", color: pal.glassColor, roughness: buildingGlassRoughness, metallic: buildingGlassMetallic},
		{name: "emissive", color: pal.emissiveColor, roughness: buildingEmissiveRoughness, emissive: buildingEmissiveStrength},
		{name: "roof", color: pal.roofColor, roughness: pal.roofRoughness, metallic: pal.roofMetallic},
		{name: "floor", color: "#a2825f", roughness: 0.7},
		{name: "wall", color: "#e4ded3", roughness: 0.9},
		{name: "ceiling", color: "#efebe4", roughness: 0.92},
	}
}

func fpPolygon(r scenecore2.FpRect) [][2]float64 {
	return [][2]float64{{r.X0, r.Z0}, {r.X1, r.Z0}, {r.X1, r.Z1}, {r.X0, r.Z1}}
}

func (p *fpPlan) graph() FloorplanGraph {
	norm := p.norm
	g := FloorplanGraph{
		Version:       1,
		Seed:          norm.seed,
		Floors:        norm.floors,
		FloorHeight:   norm.floorHeight,
		WallThickness: norm.wall,
		Footprint:     norm.poly,
		Entrance:      p.entryAt,
		Rooms:         []FloorplanRoom{},
		Doors:         []FloorplanDoor{},
		Stairs:        []FloorplanStair{},
		Windows:       []FloorplanWindow{},
	}
	for _, n := range p.nodes {
		y := float64(n.floor) * norm.floorHeight
		cx, cz := n.clear.Center()
		r := FloorplanRoom{
			ID:      n.id,
			Floor:   n.floor,
			Type:    n.kind,
			Polygon: fpPolygon(n.clear),
			Area:    (n.clear.X1 - n.clear.X0) * (n.clear.Z1 - n.clear.Z0),
			Center:  [3]float64{cx, y, cz},
			Anchor:  n.anchor,
		}
		for _, pc := range n.pieces {
			r.Furniture = append(r.Furniture, pc.piece)
		}
		g.Rooms = append(g.Rooms, r)
	}
	for i, d := range p.doors {
		to := "outside"
		if d.b >= 0 {
			to = p.nodes[d.b].id
		}
		g.Doors = append(g.Doors, FloorplanDoor{
			ID:       fmt.Sprintf("door%d", i+1),
			Floor:    d.floor,
			From:     p.nodes[d.a].id,
			To:       to,
			Position: d.Center(float64(d.floor) * norm.floorHeight),
			Width:    d.u1 - d.u0,
			Height:   norm.doorHeight,
		})
	}
	if c := p.core; c != nil {
		ex := fpLocal(c, c.exit[0], c.exit[2])
		for f := 0; f+1 < norm.floors; f++ {
			y := float64(f) * norm.floorHeight
			g.Stairs = append(g.Stairs, FloorplanStair{
				ID:          fmt.Sprintf("stairs%d", f+1),
				From:        p.nodes[p.floors[f].core].id,
				To:          p.nodes[p.floors[f+1].core].id,
				Entry:       [3]float64{c.origin[0], y, c.origin[1]},
				Exit:        [3]float64{ex[0], y + norm.floorHeight, ex[1]},
				Steps:       c.steps,
				RiserHeight: c.riser,
			})
		}
	}
	for _, fl := range p.floors {
		for _, w := range fl.windows {
			e := p.edges[w.edge]
			u := (w.u0 + w.u1) / 2
			y := (w.y0 + w.y1) / 2
			win := FloorplanWindow{Floor: w.floor, Room: p.nodes[w.node].id, Width: w.u1 - w.u0, Height: w.y1 - w.y0}
			if e.alongX {
				win.Center, win.Normal = [3]float64{u, y, e.line}, [3]float64{0, 0, e.out}
			} else {
				win.Center, win.Normal = [3]float64{e.line, y, u}, [3]float64{e.out, 0, 0}
			}
			g.Windows = append(g.Windows, win)
		}
	}
	return g
}
