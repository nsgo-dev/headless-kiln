// Package playbounds seals a level's playable area for `kiln playbounds`: blocking volumes along the walkable boundary a player could walk or jump off, a kill-Z plane under the lowest walkable floor, and the regions of `kiln navmesh`'s navigation mesh a player can fall or jump into but never leave, linked by the traversals `kiln navlink` finds.
package playbounds

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

// Version is the version of the report layout.
const Version = 1

// Defaults for Options.
const (
	DefaultAgentRadius     = 0.4
	DefaultJumpHeight      = 1.2
	DefaultJumpDistance    = 3.5
	DefaultMaxDrop         = 20.0
	DefaultVolumeHeight    = 4.0
	DefaultVolumeThickness = 0.5
	DefaultKillMargin      = 5.0
	DefaultSpacing         = 0.25
)

// Options are the player's abilities and the volumes' size. Nav's MaxSlopeDeg, AgentHeight, MaxStep and MinArea build the navigation mesh, eroded by AgentRadius, when Analyze is given none.
type Options struct {
	Nav scenescatter.NavMeshOptions
	// AgentRadius is the player's radius in metres: openings narrower than twice it stay unsealed, and the navigation mesh is eroded by it.
	AgentRadius float64
	// JumpHeight is how high in metres the player's feet rise in a jump; a barrier lower than it and a step leaks.
	JumpHeight float64
	// JumpDistance is the longest horizontal jump in metres between two floors.
	JumpDistance float64
	// MaxDrop is the deepest fall in metres a player survives; a drop onto a floor further down leaks like a drop into the void.
	MaxDrop float64
	// VolumeHeight is how far above the floor edge a blocking volume reaches, and VolumeThickness how deep it is outward from the edge.
	VolumeHeight    float64
	VolumeThickness float64
	// KillMargin is how far in metres the kill-Z plane lies below the lowest walkable floor.
	KillMargin float64
	// Spacing is the distance in metres between the boundary probes.
	Spacing float64
	// Start, when set, is a point on the floor where the player starts; otherwise the player starts in the largest region.
	Start *[3]float64
}

// DefaultOptions returns the defaults: a 0.4 m radius player 1.8 m tall who jumps 1.2 m up and 3.5 m across, steps 0.4 m and survives a 20 m fall.
func DefaultOptions() Options {
	nav := scenescatter.DefaultNavMeshOptions()
	return Options{
		Nav:             nav,
		AgentRadius:     DefaultAgentRadius,
		JumpHeight:      DefaultJumpHeight,
		JumpDistance:    DefaultJumpDistance,
		MaxDrop:         DefaultMaxDrop,
		VolumeHeight:    DefaultVolumeHeight,
		VolumeThickness: DefaultVolumeThickness,
		KillMargin:      DefaultKillMargin,
		Spacing:         DefaultSpacing,
	}
}

// Validate reports the first option out of range, named as its flag.
func (o Options) Validate() error {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	for _, f := range []struct {
		name string
		v    float64
		pos  bool
	}{
		{"agent-radius", o.AgentRadius, false}, {"agent-height", o.Nav.AgentHeight, false}, {"max-step", o.Nav.MaxStep, false}, {"min-area", o.Nav.MinArea, false},
		{"jump-height", o.JumpHeight, true}, {"jump-distance", o.JumpDistance, true}, {"max-drop", o.MaxDrop, true},
		{"height", o.VolumeHeight, true}, {"thickness", o.VolumeThickness, true}, {"kill-margin", o.KillMargin, false}, {"spacing", o.Spacing, true},
	} {
		if !finite(f.v) || f.v < 0 || (f.pos && f.v == 0) {
			if f.pos {
				return fmt.Errorf("-%s must be positive and finite, got %v", f.name, f.v)
			}
			return fmt.Errorf("-%s must be >= 0 and finite, got %v", f.name, f.v)
		}
	}
	if s := o.Nav.MaxSlopeDeg; !finite(s) || s < 0 || s >= 90 {
		return fmt.Errorf("-max-slope must be in [0, 90), got %v", s)
	}
	if o.Start != nil {
		for _, v := range o.Start {
			if !finite(v) {
				return fmt.Errorf("-start must be finite, got %v", *o.Start)
			}
		}
	}
	return nil
}

// Leak kinds: where the player walks off the floor's edge, or jumps over a barrier lower than JumpHeight plus a step.
const (
	LeakWalkOff  = "walk-off"
	LeakJumpOver = "jump-over"
)

// Result is the report of Analyze.
type Result struct {
	Version int `json:"version"`
	// KillZ is the height of the kill plane, KillMargin under LowestFloor, the lowest walkable floor.
	KillZ       float64 `json:"killZ"`
	LowestFloor float64 `json:"lowestFloor"`
	// StartRegion is the region the player starts in.
	StartRegion int      `json:"startRegion"`
	Boundary    Boundary `json:"boundary"`
	// Sealed is false when VolumeHeight is too low for the volumes to stop a jumping player.
	Sealed      bool     `json:"sealed"`
	Volumes     []Volume `json:"volumes"`
	OutOfBounds []Leak   `json:"outOfBounds"`
	Regions     []Region `json:"regions"`
	Links       []Link   `json:"links"`
	// Stuck are the regions the player reaches from StartRegion but cannot return from.
	Stuck []int `json:"stuck"`
	// Unreachable are the regions the player never reaches from StartRegion.
	Unreachable []int `json:"unreachable"`
}

// Boundary is the length in metres of the walkable boundary by what lies beyond it: a wall, a drop or climb onto a floor, a leak out of the level, or a pit or obstacle enclosed by the floor around it.
type Boundary struct {
	Total    float64 `json:"total"`
	Wall     float64 `json:"wall"`
	Drop     float64 `json:"drop"`
	WalkOff  float64 `json:"walkOff"`
	JumpOver float64 `json:"jumpOver"`
	Pit      float64 `json:"pit"`
}

// Volume is a blocking box standing outward from a leaking stretch of floor edge: Size is its length along the edge, its height and its thickness, and Yaw the turn in radians about +Y taking +X onto the edge.
type Volume struct {
	Name   string     `json:"name"`
	Center [3]float64 `json:"center"`
	Size   [3]float64 `json:"size"`
	Yaw    float64    `json:"yaw"`
}

// Leak is a stretch of floor edge, from A to B, where the player leaves the level. Barrier is the height above the floor of the barrier a jump-over clears; Landing the height where the player lands, nil for the void.
type Leak struct {
	Kind    string     `json:"kind"`
	Region  int        `json:"region"`
	A       [3]float64 `json:"a"`
	B       [3]float64 `json:"b"`
	Length  float64    `json:"length"`
	Barrier float64    `json:"barrier,omitempty"`
	Landing *float64   `json:"landing,omitempty"`
	// Volume is the index in Volumes of the volume sealing the leak.
	Volume int `json:"volume"`
}

// Region is a connected walkable region of the navigation mesh.
type Region struct {
	ID        int        `json:"id"`
	Area      float64    `json:"area"`
	Centroid  [3]float64 `json:"centroid"`
	Reachable bool       `json:"reachable"`
	// Return is whether the player gets back to the start region from it.
	Return bool `json:"return"`
}

// Link is a one-way traversal from region From to region To: navlink's jump-gap, drop-down, vault or climb-up, or a drop or climb off the boundary. At is where it starts.
type Link struct {
	From int        `json:"from"`
	To   int        `json:"to"`
	Kind string     `json:"kind"`
	At   [3]float64 `json:"at"`
}

// Analyze seals the level made of tris. nm is its navigation mesh, built from tris eroded by o.AgentRadius when nil.
func Analyze(tris [][3][3]float64, nm *scenescatter.NavMeshData, o Options) (*Result, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	if nm == nil {
		nav := o.Nav
		nav.MaxPolyVerts = scenescatter.DefaultNavMaxPolyVerts
		nav.MergeMaxAngleDeg = scenescatter.DefaultNavMergeMaxAngleDeg
		nav.AgentRadius = o.AgentRadius
		var err error
		if nm, err = sceneobject.BuildNavMeshTriangles(tris, nav); err != nil {
			return nil, err
		}
	}
	if len(nm.Polys) == 0 {
		return nil, errors.New("playbounds: the level has no walkable floor")
	}
	for _, p := range nm.Polys {
		if p.RegionID < 0 || p.RegionID >= len(nm.Regions) {
			return nil, fmt.Errorf("playbounds: polygon %d is in region %d of %d", p.ID, p.RegionID, len(nm.Regions))
		}
		for _, v := range p.Vertices {
			if v < 0 || v >= len(nm.Vertices) {
				return nil, fmt.Errorf("playbounds: polygon %d has vertex %d of %d", p.ID, v, len(nm.Vertices))
			}
		}
	}
	a := &analysis{o: o, nm: nm, idx: newPolyIndex(nm)}
	for _, t := range tris {
		n := triNormal(t)
		if n == ([3]float64{}) {
			continue
		}
		a.tris = append(a.tris, t)
		a.normals = append(a.normals, n)
	}
	a.bvh = scenecore8.NewSurfaceBVH(a.tris)
	a.cosSlope = math.Cos(o.Nav.MaxSlopeDeg * math.Pi / 180)

	res := &Result{Version: Version, Volumes: []Volume{}, OutOfBounds: []Leak{}, Links: []Link{}, Stuck: []int{}, Unreachable: []int{}}
	res.LowestFloor = math.Inf(1)
	for _, p := range nm.Polys {
		for _, v := range p.Vertices {
			res.LowestFloor = math.Min(res.LowestFloor, nm.Vertices[v][1])
		}
	}
	res.KillZ = res.LowestFloor - o.KillMargin
	res.Sealed = o.VolumeHeight > o.JumpHeight+o.Nav.MaxStep

	runs := a.boundary(&res.Boundary)
	a.seal(res, runs)
	if err := a.connect(res, runs); err != nil {
		return nil, err
	}
	return res, nil
}

type analysis struct {
	o        Options
	nm       *scenescatter.NavMeshData
	idx      *polyIndex
	tris     [][3][3]float64
	normals  [][3]float64
	bvh      *scenecore7.SurfaceBVH
	cosSlope float64
}

func triNormal(t [3][3]float64) [3]float64 {
	e1 := [3]float64{t[1][0] - t[0][0], t[1][1] - t[0][1], t[1][2] - t[0][2]}
	e2 := [3]float64{t[2][0] - t[0][0], t[2][1] - t[0][1], t[2][2] - t[0][2]}
	c := [3]float64{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
	l := math.Sqrt(c[0]*c[0] + c[1]*c[1] + c[2]*c[2])
	if l <= 1e-12 {
		return [3]float64{}
	}
	return [3]float64{c[0] / l, c[1] / l, c[2] / l}
}

// Probe classes of a boundary sample.
type class int

const (
	classWall class = iota
	classDrop
	classWalkOff
	classJumpOver
	classPit
)

// run is a stretch of one boundary segment whose probes agree.
type run struct {
	a, b    [3]float64
	n       [2]float64
	region  int
	class   class
	barrier float64
	// landing is the lowest landing height, NaN for the void.
	landing float64
	// to is the region a drop lands in, -1 for none.
	to int
}

// boundary probes the walkable boundary every Spacing metres and returns its stretches of one class, adding their lengths to b.
func (a *analysis) boundary(b *Boundary) []run {
	inset := a.nm.AgentRadius
	var runs []run
	for _, s := range scenescatter.NavBoundary(a.nm, a.o.Nav.MaxStep+1e-5) {
		dx, dz := s.B[0]-s.A[0], s.B[2]-s.A[2]
		l := math.Hypot(dx, dz)
		if l < 1e-6 {
			continue
		}
		poly := &a.nm.Polys[s.Poly]
		n := [2]float64{-dz / l, dx / l}
		mx, mz := 0.5*(s.A[0]+s.B[0]), 0.5*(s.A[2]+s.B[2])
		if (mx-poly.Centroid[0])*n[0]+(mz-poly.Centroid[2])*n[1] < 0 {
			n = [2]float64{-n[0], -n[1]}
		}
		// An eroded mesh stops inset short of the floor's edge, where the probes and volumes belong.
		pa := [3]float64{s.A[0] + n[0]*inset, s.A[1], s.A[2] + n[1]*inset}
		pb := [3]float64{s.B[0] + n[0]*inset, s.B[1], s.B[2] + n[1]*inset}
		k := max(1, int(math.Ceil(l/a.o.Spacing)))
		lerp := func(t float64) [3]float64 {
			return [3]float64{pa[0] + t*(pb[0]-pa[0]), pa[1] + t*(pb[1]-pa[1]), pa[2] + t*(pb[2]-pa[2])}
		}
		var cur *run
		for i := range k {
			t0, t1 := float64(i)/float64(k), float64(i+1)/float64(k)
			p := lerp(0.5 * (t0 + t1))
			c, barrier, landing, to := a.probe(p, n, poly.RegionID)
			if cur != nil && cur.class == c && cur.to == to {
				cur.b = lerp(t1)
				cur.barrier = math.Max(cur.barrier, barrier)
				cur.landing = lowest(cur.landing, landing)
				continue
			}
			runs = append(runs, run{a: lerp(t0), b: lerp(t1), n: n, region: poly.RegionID, class: c, barrier: barrier, landing: landing, to: to})
			cur = &runs[len(runs)-1]
		}
	}
	for _, r := range runs {
		l := r.length()
		b.Total += l
		switch r.class {
		case classWall:
			b.Wall += l
		case classDrop:
			b.Drop += l
		case classWalkOff:
			b.WalkOff += l
		case classJumpOver:
			b.JumpOver += l
		case classPit:
			b.Pit += l
		}
	}
	return runs
}

func (r *run) length() float64 { return math.Hypot(r.b[0]-r.a[0], r.b[2]-r.a[2]) }

// lowest is the lower of two landing heights, NaN, the void, being lowest.
func lowest(a, b float64) float64 {
	if math.IsNaN(a) || math.IsNaN(b) {
		return math.NaN()
	}
	return math.Min(a, b)
}

// probe classifies the boundary at floor point p, n pointing out of region: it measures the barrier beyond p with horizontal rays from a step up to a jump and a step up, then drops a ray where a player clearing it would come down.
func (a *analysis) probe(p [3]float64, n [2]float64, region int) (c class, barrier, landing float64, to int) {
	o := a.o
	step := o.Nav.MaxStep
	reach := o.JumpHeight + step
	dir := [3]float64{n[0], 0, n[1]}
	probeLen := o.AgentRadius + 0.3
	const back = 0.02
	low := step + 0.05
	hitAt := func(h float64) (float64, bool) {
		org := [3]float64{p[0] - n[0]*back, p[1] + h, p[2] - n[1]*back}
		_, t, ok := a.bvh.ClosestHit(org, dir, 0, probeLen+back, -1)
		return t - back, ok
	}
	first, ok := hitAt(low)
	if !ok {
		c = classWalkOff
	} else {
		barrier = low
		for h := low + 0.25; ; h += 0.25 {
			h = math.Min(h, reach)
			if _, ok := hitAt(h); !ok {
				break
			}
			barrier = h
			if h >= reach {
				return classWall, 0, 0, -1
			}
		}
		c = classJumpOver
	}
	// Where a player who walks off or clears the barrier comes down.
	out := 0.1
	if c == classJumpOver {
		out = math.Max(first, 0) + 0.1
	}
	q := [3]float64{p[0] + n[0]*out, p[1] + reach + 0.05, p[2] + n[1]*out}
	landing, to = math.NaN(), -1
	if ti, t, ok := a.bvh.ClosestHit(q, [3]float64{0, -1, 0}, 0, math.Inf(1), -1); ok {
		landing = q[1] - t
		pt := [3]float64{q[0], landing, q[2]}
		if to = a.idx.region(pt, a.nm.AgentRadius+0.25, step+0.1); to >= 0 && landing >= p[1]-o.MaxDrop {
			return classDrop, barrier, landing, to
		}
		to = -1
		// A slope too steep to stand on above the floor slides the player back.
		if nrm := a.normals[ti]; math.Abs(nrm[1]) < a.cosSlope && landing > p[1]+step {
			return classWall, 0, 0, -1
		}
	}
	if a.enclosed(p, n, region) {
		if c == classJumpOver {
			// The top of an obstacle the floor surrounds: the player only gets back down.
			return classWall, 0, 0, -1
		}
		return classPit, 0, landing, -1
	}
	return c, barrier, landing, -1
}

// enclosed reports whether the floor of region continues beyond p in direction n: p borders a pit or an obstacle, not the level's outside.
func (a *analysis) enclosed(p [3]float64, n [2]float64, region int) bool {
	b := a.nm.Regions[region].Bounds
	span := math.Hypot(b.Max[0]-b.Min[0], b.Max[2]-b.Min[2])
	for d := 0.25 + a.nm.AgentRadius; d <= span+a.nm.AgentRadius; d += 0.25 {
		if a.idx.inRegionXZ(p[0]+n[0]*d, p[2]+n[1]*d, region) {
			return true
		}
	}
	return false
}

// seal turns the leaking runs into Leaks and the volumes sealing them. Leaks touching each other end to end form an opening; one narrower than the player stays open.
func (a *analysis) seal(res *Result, runs []run) {
	var leaks []run
	for _, r := range runs {
		if r.class == classWalkOff || r.class == classJumpOver {
			leaks = append(leaks, r)
		}
	}
	// Merge collinear neighbours of one class into one stretch.
	near := func(p, q [3]float64, tol float64) bool {
		return math.Abs(p[0]-q[0]) <= tol && math.Abs(p[2]-q[2]) <= tol && math.Abs(p[1]-q[1]) <= a.o.Nav.MaxStep+1e-3
	}
	for merged := true; merged; {
		merged = false
		for i := 0; i < len(leaks) && !merged; i++ {
			for j := range leaks {
				x, y := &leaks[i], &leaks[j]
				if i == j || x.class != y.class || x.region != y.region || x.n[0]*y.n[0]+x.n[1]*y.n[1] < 0.9995 {
					continue
				}
				switch {
				case near(x.b, y.a, 1e-4):
					x.b = y.b
				case near(x.b, y.b, 1e-4):
					x.b = y.a
				case near(x.a, y.b, 1e-4):
					x.a = y.a
				case near(x.a, y.a, 1e-4):
					x.a = y.b
				default:
					continue
				}
				x.barrier = math.Max(x.barrier, y.barrier)
				x.landing = lowest(x.landing, y.landing)
				leaks = slices.Delete(leaks, j, j+1)
				merged = true
				break
			}
		}
	}
	// Openings: leaks whose ends meet, within the gap erosion opens at a corner.
	parent := make([]int, len(leaks))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	tol := 2*a.nm.AgentRadius + 1e-3
	for i := range leaks {
		for j := i + 1; j < len(leaks); j++ {
			x, y := &leaks[i], &leaks[j]
			if near(x.a, y.a, tol) || near(x.a, y.b, tol) || near(x.b, y.a, tol) || near(x.b, y.b, tol) {
				parent[find(i)] = find(j)
			}
		}
	}
	width := map[int]float64{}
	for i := range leaks {
		width[find(i)] += leaks[i].length()
	}
	for i, r := range leaks {
		if width[find(i)] < 2*a.o.AgentRadius {
			continue
		}
		l := r.length()
		d := [2]float64{(r.b[0] - r.a[0]) / l, (r.b[2] - r.a[2]) / l}
		t := a.o.VolumeThickness
		bottom := math.Min(r.a[1], r.b[1]) - t
		top := math.Max(r.a[1], r.b[1]) + a.o.VolumeHeight
		v := Volume{
			Name: fmt.Sprintf("playbounds_%03d", len(res.Volumes)),
			Center: [3]float64{
				0.5*(r.a[0]+r.b[0]) + r.n[0]*t/2,
				0.5 * (bottom + top),
				0.5*(r.a[2]+r.b[2]) + r.n[1]*t/2,
			},
			Size: [3]float64{l, top - bottom, t},
			Yaw:  math.Atan2(-d[1], d[0]),
		}
		lk := Leak{Kind: LeakWalkOff, Region: r.region, A: r.a, B: r.b, Length: l, Volume: len(res.Volumes)}
		if r.class == classJumpOver {
			lk.Kind, lk.Barrier = LeakJumpOver, r.barrier
		}
		if !math.IsNaN(r.landing) {
			y := r.landing
			lk.Landing = &y
		}
		res.Volumes = append(res.Volumes, v)
		res.OutOfBounds = append(res.OutOfBounds, lk)
	}
}

// connect builds the region graph from navlink's traversals and the boundary's drops and climbs, and finds the regions the player gets stuck in or never reaches.
func (a *analysis) connect(res *Result, runs []run) error {
	o := a.o
	nm := a.nm
	set, err := scenelighting.BuildNavLinksTriangles(a.tris, scenelighting.NavLinkOptions{
		CellSize:      scenelighting.DefaultNavLinkCellSize,
		MaxDrop:       o.MaxDrop,
		MaxJumpDist:   o.JumpDistance,
		MaxJumpHeight: o.JumpHeight,
		MaxClimb:      o.JumpHeight,
		MinSpacing:    scenelighting.DefaultNavLinkMinSpacing,
		MaxSlopeDeg:   o.Nav.MaxSlopeDeg,
		AgentHeight:   o.Nav.AgentHeight,
		AgentRadius:   math.Max(o.AgentRadius, 1e-3),
		MaxStep:       math.Max(o.Nav.MaxStep, 1e-3),
	})
	if err != nil {
		return err
	}
	type key struct{ from, to int }
	seen := map[key]bool{}
	add := func(from, to int, kind string, at [3]float64) {
		if from < 0 || to < 0 || from == to || seen[key{from, to}] {
			return
		}
		seen[key{from, to}] = true
		res.Links = append(res.Links, Link{From: from, To: to, Kind: kind, At: at})
	}
	tol := nm.AgentRadius + scenelighting.DefaultNavLinkCellSize
	for _, l := range set.Links {
		from := a.idx.region(l.Start, tol, o.Nav.MaxStep+0.1)
		to := a.idx.region(l.End, tol, o.Nav.MaxStep+0.1)
		add(from, to, string(l.Type), l.Start)
		if l.Bidirectional {
			add(to, from, string(l.Type), l.End)
		}
	}
	for _, r := range runs {
		if r.class == classDrop {
			kind := "drop"
			if r.landing > 0.5*(r.a[1]+r.b[1]) {
				kind = "climb"
			}
			add(r.region, r.to, kind, [3]float64{0.5 * (r.a[0] + r.b[0]), 0.5 * (r.a[1] + r.b[1]), 0.5 * (r.a[2] + r.b[2])})
		}
	}
	slices.SortFunc(res.Links, func(x, y Link) int {
		return cmp.Or(cmp.Compare(x.From, y.From), cmp.Compare(x.To, y.To))
	})

	res.StartRegion = -1
	if o.Start != nil {
		res.StartRegion = a.idx.region(*o.Start, math.Max(tol, 1), math.Max(o.Nav.MaxStep, 0.5))
		if res.StartRegion < 0 {
			return fmt.Errorf("-start %v is not on the walkable floor", *o.Start)
		}
	} else {
		for _, r := range nm.Regions {
			if res.StartRegion < 0 || r.Area > nm.Regions[res.StartRegion].Area {
				res.StartRegion = r.ID
			}
		}
	}
	nr := len(nm.Regions)
	fwd, rev := make([][]int, nr), make([][]int, nr)
	for _, l := range res.Links {
		fwd[l.From] = append(fwd[l.From], l.To)
		rev[l.To] = append(rev[l.To], l.From)
	}
	walk := func(adj [][]int) []bool {
		seen := make([]bool, nr)
		seen[res.StartRegion] = true
		queue := []int{res.StartRegion}
		for len(queue) > 0 {
			r := queue[0]
			queue = queue[1:]
			for _, s := range adj[r] {
				if !seen[s] {
					seen[s] = true
					queue = append(queue, s)
				}
			}
		}
		return seen
	}
	reach, back := walk(fwd), walk(rev)
	for _, r := range nm.Regions {
		res.Regions = append(res.Regions, Region{ID: r.ID, Area: r.Area, Centroid: r.Centroid, Reachable: reach[r.ID], Return: back[r.ID]})
		switch {
		case !reach[r.ID]:
			res.Unreachable = append(res.Unreachable, r.ID)
		case !back[r.ID]:
			res.Stuck = append(res.Stuck, r.ID)
		}
	}
	return nil
}
