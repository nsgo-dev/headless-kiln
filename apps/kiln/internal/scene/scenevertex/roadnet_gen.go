package scenevertex

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	roadNetJunctionMargin = 1.0  // straight curb between a fillet's end and an arm's mouth, metres
	roadNetPlateauBlend   = 6.0  // length over which an edge eases from its junction's level to its own grade
	roadNetMinGapDeg      = 15.0 // narrowest angle two arms of a junction may make
	roadNetStraightDeg    = 5.0  // a corner within this of 180 degrees is a straight curb
	roadNetMinEdgeLength  = 1.0  // shortest ribbon an edge may keep between its junctions
	roadNetArcStep        = math.Pi / 36
	roadNetMarkingLift    = 0.006
	roadNetCrosswalkGap   = 0.5 // from the mouth to the crosswalk
	roadNetCrosswalkLen   = 3.0
	roadNetStopLineWidth  = 0.4
	roadNetIslandMound    = 0.25
)

// RoadNetOptions configures BuildRoadNet. Zero values and nil pointers take the network file's defaults, then kiln's.
type RoadNetOptions struct {
	Name         string
	Spec         *RoadNetSpec
	Lanes        int
	LaneWidth    float64
	FilletRadius float64
	Crosswalks   *bool
	StopLines    *bool
	UTurns       *bool
	Roundabouts  bool // make every node of three or more arms a roundabout
	Terrain      *sceneclothedit1.Scene
	Shoulder     *float64
	CurbHeight   *float64
	Lift         *float64
	SmoothGrade  *int
	UVScale      float64
	Color        string
	Roughness    *float64
	CarveTerrain bool
	BlendWidth   *float64
	// IncludeTerrain puts the carved terrain into the returned Scene with the network.
	IncludeTerrain bool
}

// RoadNetStats summarizes a built road network.
type RoadNetStats struct {
	Nodes                  int            `json:"nodes"`
	Edges                  int            `json:"edges"`
	Junctions              map[string]int `json:"junctions"`
	ArcLength              float64        `json:"arcLength"`
	Lanes                  int            `json:"lanes"`
	Connections            int            `json:"connections"`
	Vertices               int            `json:"vertices"`
	Triangles              int            `json:"triangles"`
	Markings               int            `json:"markings,omitempty"`
	ConformedToTerrain     bool           `json:"conformedToTerrain"`
	CarvedTerrain          bool           `json:"carvedTerrain"`
	CarvedVertices         int            `json:"carvedVertices,omitempty"`
	IncludedTerrainInScene bool           `json:"includedTerrainInScene,omitempty"`
}

// RoadNetResult holds the built network scene, the carved terrain when asked for, the lane graph and summary stats.
type RoadNetResult struct {
	Scene         *sceneclothedit1.Scene
	CarvedTerrain *sceneclothedit1.Scene
	LaneGraph     RoadLaneGraph
	Stats         RoadNetStats
	pieces        []*roadNetPiece
}

type rnNode struct {
	id         string
	pos        [3]float64
	roundabout bool
	radius     float64 // roundabout ring outer radius
	island     float64 // roundabout island radius
	fillet     float64
	uTurns     bool
	kind       string
	arms       []*rnArm
	crown      float64
	diskR      float64 // horizontal reach of the junction mesh, for carving
}

func (n *rnNode) junction() bool { return n.roundabout || len(n.arms) >= 2 }

type rnEdge struct {
	id       string
	from, to int
	ctrl     [][3]float64
	lanes    int
	laneW    float64
	norm     normalizedRoadOptions
	profile  []scenewaterbody.RoadProfilePoint
	cL, cR   int // carriageway edge columns of profile
	full     []scenewaterbody.RoadCenterSample
	hlen     []float64 // horizontal arc length of full
	trim     [2]float64
	samples  []scenewaterbody.RoadCenterSample // between the mouths
	mouth    [2]rnRing
	piece    *roadNetPiece
	arms     [2]*rnArm
	markings int
}

func (e *rnEdge) hw() float64 { return e.norm.width * 0.5 }

// rnRing is one cross-section of an edge's ribbon: its centre sample and its vertices in profile order.
type rnRing struct {
	smp scenewaterbody.RoadCenterSample
	pos []math3d.Vec3
	uv  []math3d.Vec2
	col []math3d.Vec4
}

type rnArm struct {
	edge  *rnEdge
	end   int // 0: the edge leaves the node, 1: it arrives
	dir   [2]float64
	angle float64
	trim  float64
}

// ring is the arm's mouth: the edge's ribbon cross-section facing the junction.
func (a *rnArm) ring() *rnRing { return &a.edge.mouth[a.end] }

// sideCols returns the profile columns of the arm's side facing its next arm (plus) or previous arm, from the carriageway edge outward.
func (a *rnArm) sideCols(plus bool) []int {
	e := a.edge
	n := len(e.profile)
	// The road's right vector is the plus side of an arm whose edge arrives and the minus side of one whose edge leaves.
	positive := plus == (a.end == 1)
	var cols []int
	if positive {
		for j := e.cR; j < n; j++ {
			cols = append(cols, j)
		}
	} else {
		for j := e.cL; j >= 0; j-- {
			cols = append(cols, j)
		}
	}
	return cols
}

// carriageCols returns the carriageway columns from the minus side to the plus side.
func (a *rnArm) carriageCols() []int {
	e := a.edge
	var cols []int
	if a.end == 1 {
		for j := e.cL; j <= e.cR; j++ {
			cols = append(cols, j)
		}
	} else {
		for j := e.cR; j >= e.cL; j-- {
			cols = append(cols, j)
		}
	}
	return cols
}

func rnPlus(d [2]float64) [2]float64 { return [2]float64{-d[1], d[0]} }

func rnMinus(d [2]float64) [2]float64 { return [2]float64{d[1], -d[0]} }

// BuildRoadNet builds a road network: every edge swept as a kiln road ribbon between its junctions, a junction mesh at every node where two or more edges meet (curb returns rounded by the fillet radius, or a roundabout's ring, central island and entry flares), optional crosswalks and stop lines, one terrain carve under the whole network, and the lane graph.
func BuildRoadNet(opts RoadNetOptions) (*RoadNetResult, error) {
	if opts.Spec == nil {
		return nil, errors.New("roadnet: no network")
	}
	spec := opts.Spec
	name := opts.Name
	if name == "" {
		name = "roadnet"
	}
	lanes := DefaultRoadNetLanes
	if spec.Defaults.Lanes > 0 {
		lanes = spec.Defaults.Lanes
	}
	if opts.Lanes != 0 {
		lanes = opts.Lanes
	}
	laneW := DefaultRoadNetLaneWidth
	if spec.Defaults.LaneWidth > 0 {
		laneW = spec.Defaults.LaneWidth
	}
	if opts.LaneWidth != 0 {
		laneW = opts.LaneWidth
	}
	fillet := DefaultRoadNetFilletRadius
	if spec.Defaults.FilletRadius > 0 {
		fillet = spec.Defaults.FilletRadius
	}
	if opts.FilletRadius != 0 {
		fillet = opts.FilletRadius
	}
	pick := func(file, flag *bool) bool {
		if flag != nil {
			return *flag
		}
		return file != nil && *file
	}
	crosswalks := pick(spec.Defaults.Crosswalks, opts.Crosswalks)
	stopLines := pick(spec.Defaults.StopLines, opts.StopLines)
	uTurns := pick(spec.Defaults.UTurns, opts.UTurns)
	if lanes < 1 || lanes > roadNetMaxLanes {
		return nil, fmt.Errorf("roadnet: lanes must be in [1, %d], got %d", roadNetMaxLanes, lanes)
	}
	if !sceneterraingen.IsFinitePositive(laneW) || !sceneterraingen.IsFinitePositive(fillet) {
		return nil, fmt.Errorf("roadnet: lane width and fillet radius must be positive, got %v and %v", laneW, fillet)
	}
	if err := spec.Validate(); err != nil {
		return nil, err
	}

	var tq *scenewaterbody.TerrainHeightQuery
	if opts.Terrain != nil {
		var err error
		if tq, err = buildTerrainHeightQuery(opts.Terrain); err != nil {
			return nil, err
		}
	}
	doCarve := opts.Terrain != nil && (opts.CarveTerrain || opts.IncludeTerrain)
	if (opts.CarveTerrain || opts.IncludeTerrain) && opts.Terrain == nil {
		return nil, errors.New("roadnet: terrain carving or -include-terrain requires a terrain mesh")
	}
	blendWidth := scenewaterbody.DefaultRoadBlendWidth
	if opts.BlendWidth != nil {
		blendWidth = *opts.BlendWidth
	}
	if math.IsNaN(blendWidth) || math.IsInf(blendWidth, 0) || blendWidth < 0 {
		return nil, fmt.Errorf("roadnet: blend-width must be finite and >= 0, got %v", blendWidth)
	}

	// Nodes, at the terrain's height when there is one.
	nodes := make([]*rnNode, len(spec.Nodes))
	nodeIdx := map[string]int{}
	for i, sn := range spec.Nodes {
		p, _ := roadNetPoint(sn.Pos)
		if tq != nil {
			if y, ok := tq.SampleY(p[0], p[2]); ok {
				p[1] = y
			}
		}
		n := &rnNode{id: sn.ID, pos: p, roundabout: sn.Junction == RoadNetJunctionRoundabout, radius: sn.Radius, island: sn.Island, fillet: fillet, uTurns: uTurns}
		if sn.FilletRadius > 0 {
			n.fillet = sn.FilletRadius
		}
		if sn.UTurns != nil {
			n.uTurns = *sn.UTurns
		}
		nodes[i] = n
		nodeIdx[sn.ID] = i
	}

	// Edges, sampled as kiln road samples them.
	edges := make([]*rnEdge, len(spec.Edges))
	for i, se := range spec.Edges {
		e := &rnEdge{id: se.ID, from: nodeIdx[se.From], to: nodeIdx[se.To], lanes: lanes}
		if se.Lanes > 0 {
			e.lanes = se.Lanes
		}
		width := float64(2*e.lanes) * laneW
		if se.Width > 0 {
			width = se.Width
		}
		e.laneW = width / float64(2*e.lanes)
		e.ctrl = append(e.ctrl, nodes[e.from].pos)
		for _, p := range se.Points {
			q, _ := roadNetPoint(p)
			e.ctrl = append(e.ctrl, q)
		}
		e.ctrl = append(e.ctrl, nodes[e.to].pos)
		norm, err := normalizeRoadOptions(RoadOptions{
			Name: e.id, Mode: scenewaterbody.RoadModeRoad, Points: e.ctrl, Terrain: opts.Terrain, Width: width,
			Shoulder: opts.Shoulder, CurbHeight: opts.CurbHeight, Lift: opts.Lift, SmoothGrade: opts.SmoothGrade,
			UVScale: opts.UVScale, Color: opts.Color, Roughness: opts.Roughness,
		})
		if err != nil {
			return nil, fmt.Errorf("roadnet: edge %q: %w", e.id, err)
		}
		e.norm = norm
		e.profile = scenewaterbody.BuildRoadProfile(scenewaterbody.RoadModeRoad, norm.width, norm.shoulder, norm.curbHeight)
		e.cL, e.cR = roadNetCarriageCols(e.profile, norm.width*0.5)
		samples, err := scenewaterbody.SampleRoadSplineUniform(e.ctrl, false, 0)
		if err != nil {
			return nil, fmt.Errorf("roadnet: edge %q: %w", e.id, err)
		}
		for k := range samples {
			samples[k].RawY = samples[k].Pos[1]
			if tq != nil {
				if y, ok := tq.SampleY(samples[k].Pos[0], samples[k].Pos[2]); ok {
					samples[k].Pos[1], samples[k].RawY, samples[k].TerrainY, samples[k].HasHit = y, y, y, true
				}
			}
		}
		scenewaterbody.SmoothRoadElevations(samples, false, norm.smoothGrade)
		scenewaterbody.FinalizeRoadFrames(samples, false)
		e.full = samples
		e.hlen = make([]float64, len(samples))
		for k := 1; k < len(samples); k++ {
			e.hlen[k] = e.hlen[k-1] + math.Hypot(samples[k].Pos[0]-samples[k-1].Pos[0], samples[k].Pos[2]-samples[k-1].Pos[2])
		}
		edges[i] = e
		for end, ni := range [2]int{e.from, e.to} {
			a := &rnArm{edge: e, end: end}
			e.arms[end] = a
			nodes[ni].arms = append(nodes[ni].arms, a)
		}
	}

	// Arms: direction, order around each node, kind, and how far each edge stops short of its junctions. A curving arm is aimed at its mouth, which moves with the trim, so the trim is found twice.
	for _, n := range nodes {
		if opts.Roundabouts && len(n.arms) >= 3 {
			n.roundabout = true
		}
		for _, a := range n.arms {
			t := a.edge.full[0].Tangent
			if a.end == 1 {
				t = a.edge.full[len(a.edge.full)-1].Tangent
				t = [3]float64{-t[0], -t[1], -t[2]}
			}
			a.dir = [2]float64{t[0], t[2]}
		}
	}
	for pass := range 2 {
		for _, n := range nodes {
			for _, a := range n.arms {
				a.angle = math.Atan2(a.dir[1], a.dir[0])
			}
			slices.SortStableFunc(n.arms, func(x, y *rnArm) int {
				switch {
				case x.angle < y.angle:
					return -1
				case x.angle > y.angle:
					return 1
				}
				return 0
			})
			if err := roadNetTrims(n); err != nil {
				return nil, err
			}
		}
		if pass == 0 {
			for _, n := range nodes {
				for _, a := range n.arms {
					if a.trim <= 0 {
						continue
					}
					smp := a.edge.sampleAtH(a.edge.armH(a.end, a.trim))
					d := [2]float64{smp.Pos[0] - n.pos[0], smp.Pos[2] - n.pos[2]}
					if l := math.Hypot(d[0], d[1]); l > 1e-9 {
						a.dir = [2]float64{d[0] / l, d[1] / l}
					}
				}
			}
		}
	}
	for _, n := range nodes {
		n.kind = roadNetKind(n)
		for _, a := range n.arms {
			n.crown = max(n.crown, a.edge.profile[(a.edge.cL+a.edge.cR)/2].Dy)
		}
	}

	// Edges level out to their junctions' height before their mouths, so a junction is flat and meets every arm.
	stats := RoadNetStats{Nodes: len(nodes), Edges: len(edges), Junctions: map[string]int{}, ConformedToTerrain: tq != nil}
	for _, e := range edges {
		total := e.hlen[len(e.hlen)-1]
		for end := range 2 {
			e.trim[end] = e.arms[end].trim
		}
		need := roadNetMinEdgeLength
		for end := range 2 {
			if nodes[[2]int{e.from, e.to}[end]].junction() && (crosswalks || stopLines) {
				need += roadNetMarkingReach(crosswalks, stopLines)
			}
		}
		if total-e.trim[0]-e.trim[1] < need {
			return nil, fmt.Errorf("roadnet: edge %q is %.2f m long, too short for its junctions, which take %.2f m and %.2f m of it", e.id, total, e.trim[0], e.trim[1])
		}
		for end, ni := range [2]int{e.from, e.to} {
			n := nodes[ni]
			if !n.junction() {
				continue
			}
			for k := range e.full {
				h := e.hlen[k]
				if end == 1 {
					h = total - h
				}
				switch {
				case h <= e.trim[end]:
					e.full[k].Pos[1] = n.pos[1]
				case h < e.trim[end]+roadNetPlateauBlend:
					e.full[k].Pos[1] = sceneproctex.LerpF64(n.pos[1], e.full[k].Pos[1], sceneproctex.Smoothstep(0, 1, (h-e.trim[end])/roadNetPlateauBlend))
				}
			}
		}
		scenewaterbody.FinalizeRoadFrames(e.full, false)
		stats.ArcLength += e.full[len(e.full)-1].ArcLen
		e.samples = e.trimmedSamples()
	}

	// Ribbons.
	var pieces []*roadNetPiece
	for _, e := range edges {
		mesh, _, _ := sweepRoadRibbon(e.norm, e.samples, e.profile, tq, doCarve)
		nCols := len(e.profile)
		for end := range 2 {
			base := 0
			smp := e.samples[0]
			if end == 1 {
				base = (len(e.samples) - 1) * nCols
				smp = e.samples[len(e.samples)-1]
			}
			e.mouth[end] = rnRing{
				smp: smp,
				pos: slices.Clone(mesh.Positions[base : base+nCols]),
				uv:  slices.Clone(mesh.UVs[base : base+nCols]),
				col: slices.Clone(mesh.LinearColors[base : base+nCols]),
			}
		}
		e.piece = &roadNetPiece{name: "edge_" + e.id, road: mesh, edge: e}
		for r := range len(e.samples) {
			e.piece.outer = append(e.piece.outer, mesh.Positions[r*nCols], mesh.Positions[r*nCols+nCols-1])
		}
		for end, ni := range [2]int{e.from, e.to} {
			if !nodes[ni].junction() {
				e.piece.outer = append(e.piece.outer, e.mouth[end].pos...)
			}
		}
		pieces = append(pieces, e.piece)
	}

	// Junctions.
	for _, n := range nodes {
		stats.Junctions[n.kind]++
		if !n.junction() {
			continue
		}
		var p *roadNetPiece
		var err error
		if n.roundabout {
			p, err = buildRoadNetRoundabout(n, tq, doCarve)
		} else {
			p, err = buildRoadNetJunction(n, tq, doCarve)
		}
		if err != nil {
			return nil, err
		}
		pieces = append(pieces, p)
	}

	// Markings on the ribbons at each junction mouth.
	if crosswalks || stopLines {
		for _, e := range edges {
			for end, ni := range [2]int{e.from, e.to} {
				if nodes[ni].junction() {
					e.addMarkings(end, crosswalks, stopLines)
				}
			}
			stats.Markings += e.markings
		}
	}

	if err := roadNetNormals(pieces); err != nil {
		return nil, err
	}
	for _, p := range pieces {
		stats.Vertices += len(p.road.Positions) + len(p.island.Positions) + len(p.markings.Positions)
		stats.Triangles += (len(p.road.Indices) + len(p.island.Indices) + len(p.markings.Indices)) / 3
	}

	var carved *sceneclothedit1.Scene
	carvedVerts := 0
	if doCarve {
		var err error
		carved, carvedVerts, err = carveRoadNet(opts.Terrain, nodes, edges, blendWidth)
		if err != nil {
			return nil, err
		}
	}
	sc, err := assembleRoadNetScene(name, pieces, edges, opts.IncludeTerrain, carved)
	if err != nil {
		return nil, err
	}

	graph := buildRoadLaneGraph(nodes, edges)
	stats.ArcLength = scenescatter.Round6(stats.ArcLength)
	stats.Lanes = len(graph.Lanes)
	stats.Connections = len(graph.Connections)
	stats.CarvedTerrain = doCarve
	stats.CarvedVertices = carvedVerts
	stats.IncludedTerrainInScene = opts.IncludeTerrain && carved != nil
	return &RoadNetResult{Scene: sc, CarvedTerrain: carved, LaneGraph: graph, Stats: stats, pieces: pieces}, nil
}

// roadNetCarriageCols finds the profile columns at the carriageway's left and right edges.
func roadNetCarriageCols(profile []scenewaterbody.RoadProfilePoint, hw float64) (int, int) {
	cL, cR := 0, len(profile)-1
	for j, pp := range profile {
		if pp.Dy == 0 && pp.Offset <= -hw+1e-9 {
			cL = j
		}
	}
	for j := len(profile) - 1; j >= 0; j-- {
		if profile[j].Dy == 0 && profile[j].Offset >= hw-1e-9 {
			cR = j
		}
	}
	return cL, cR
}

func roadNetKind(n *rnNode) string {
	switch {
	case n.roundabout:
		return "roundabout"
	case len(n.arms) <= 1:
		return "end"
	case len(n.arms) == 2:
		return "bend"
	case len(n.arms) == 3:
		for k := range n.arms {
			if math.Abs(n.Gap(k)-math.Pi) <= 25*math.Pi/180 {
				return "t"
			}
		}
		return "y"
	case len(n.arms) == 4:
		return "x"
	}
	return "multi"
}

// gap is the angle from arm k to the next arm around the node, in (0, 2pi].
func (n *rnNode) Gap(k int) float64 {
	if len(n.arms) == 1 {
		return 2 * math.Pi
	}
	next := n.arms[(k+1)%len(n.arms)]
	g := next.angle - n.arms[k].angle
	for g <= 0 {
		g += 2 * math.Pi
	}
	return g
}

// roadNetCorner is the geometry of an inner corner between arm a and the next arm b: the intersection q of their facing carriageway edges, the fillet centre c and its tangent points ta on a and tb on b.
type roadNetCorner struct {
	q, c, ta, tb [2]float64
	da, db       float64 // distance of the tangent points from the node along each arm
}

func roadNetLineHit(p0, d0, p1, d1 [2]float64) ([2]float64, bool) {
	den := d0[0]*d1[1] - d0[1]*d1[0]
	if math.Abs(den) < 1e-12 {
		return [2]float64{}, false
	}
	ox, oz := p1[0]-p0[0], p1[1]-p0[1]
	t := (ox*d1[1] - oz*d1[0]) / den
	return [2]float64{p0[0] + d0[0]*t, p0[1] + d0[1]*t}, true
}

func (n *rnNode) corner(k int) (roadNetCorner, bool) {
	a, b := n.arms[k], n.arms[(k+1)%len(n.arms)]
	theta := n.Gap(k)
	o := [2]float64{n.pos[0], n.pos[2]}
	sa, sb := rnPlus(a.dir), rnMinus(b.dir)
	ha, hb := a.edge.hw(), b.edge.hw()
	pa := [2]float64{o[0] + sa[0]*ha, o[1] + sa[1]*ha}
	pb := [2]float64{o[0] + sb[0]*hb, o[1] + sb[1]*hb}
	q, ok := roadNetLineHit(pa, a.dir, pb, b.dir)
	if !ok {
		return roadNetCorner{}, false
	}
	r := n.fillet
	tanOff := r / math.Tan(theta/2)
	qa := (q[0]-o[0])*a.dir[0] + (q[1]-o[1])*a.dir[1]
	qb := (q[0]-o[0])*b.dir[0] + (q[1]-o[1])*b.dir[1]
	var c roadNetCorner
	c.q = q
	c.da, c.db = qa+tanOff, qb+tanOff
	c.ta = [2]float64{o[0] + a.dir[0]*c.da + sa[0]*ha, o[1] + a.dir[1]*c.da + sa[1]*ha}
	c.tb = [2]float64{o[0] + b.dir[0]*c.db + sb[0]*hb, o[1] + b.dir[1]*c.db + sb[1]*hb}
	c.c = [2]float64{c.ta[0] + sa[0]*r, c.ta[1] + sa[1]*r}
	return c, true
}

func roadNetInner(theta float64) bool {
	return theta < math.Pi-roadNetStraightDeg*math.Pi/180
}

// roadNetTrims sets how far each arm's edge stops short of the node: past the curb returns of a junction, or past a roundabout's entry flares.
func roadNetTrims(n *rnNode) error {
	if !n.junction() {
		for _, a := range n.arms {
			a.trim = 0
		}
		return nil
	}
	if len(n.arms) >= 2 {
		for k := range n.arms {
			if g := n.Gap(k); g < roadNetMinGapDeg*math.Pi/180 {
				return fmt.Errorf("roadnet: node %q: edges %q and %q meet at %.1f degrees, under %.0f", n.id, n.arms[k].edge.id, n.arms[(k+1)%len(n.arms)].edge.id, g*180/math.Pi, roadNetMinGapDeg)
			}
		}
	}
	maxHW := 0.0
	for _, a := range n.arms {
		maxHW = max(maxHW, a.edge.hw())
		if reach := a.edge.profile[len(a.edge.profile)-1].Offset - a.edge.hw(); reach > n.fillet-0.1 {
			return fmt.Errorf("roadnet: node %q: the fillet radius %.2f must exceed edge %q's curb and shoulder (%.2f m) by 0.1 m", n.id, n.fillet, a.edge.id, reach)
		}
	}
	if n.roundabout {
		ringW := maxHW + 1
		if n.radius == 0 {
			n.radius = ringW + max(4, 1.5*maxHW)
		}
		if n.island == 0 {
			n.island = n.radius - ringW
		}
		if n.island < 1 || n.island >= n.radius {
			return fmt.Errorf("roadnet: node %q: the island radius %.2f must be at least 1 and under the ring radius %.2f", n.id, n.island, n.radius)
		}
		if n.radius <= maxHW+0.5 {
			return fmt.Errorf("roadnet: node %q: the roundabout radius %.2f must exceed its widest arm's half width %.2f by 0.5 m", n.id, n.radius, maxHW)
		}
		for _, a := range n.arms {
			a.trim = n.flareX(a) + roadNetJunctionMargin
		}
		// Each gap must leave ring between the flares on either side of it.
		for k := range n.arms {
			c1 := n.flareTangent(n.arms[k], true)
			c2 := n.flareTangent(n.arms[(k+1)%len(n.arms)], false)
			span := math.Atan2(c2[1]-n.pos[2], c2[0]-n.pos[0]) - math.Atan2(c1[1]-n.pos[2], c1[0]-n.pos[0])
			for span < -1e-9 {
				span += 2 * math.Pi
			}
			if len(n.arms) > 1 && span >= n.Gap(k) {
				return fmt.Errorf("roadnet: node %q: the entry flares of edges %q and %q overlap; widen the roundabout or lower the fillet radius", n.id, n.arms[k].edge.id, n.arms[(k+1)%len(n.arms)].edge.id)
			}
		}
		return nil
	}
	for _, a := range n.arms {
		a.trim = maxHW
	}
	for k := range n.arms {
		if !roadNetInner(n.Gap(k)) {
			continue
		}
		c, ok := n.corner(k)
		if !ok {
			continue
		}
		a, b := n.arms[k], n.arms[(k+1)%len(n.arms)]
		a.trim = max(a.trim, c.da)
		b.trim = max(b.trim, c.db)
	}
	for _, a := range n.arms {
		a.trim += roadNetJunctionMargin
	}
	return nil
}

// flareX is how far from a roundabout's centre an arm's entry fillets meet its carriageway edges.
func (n *rnNode) flareX(a *rnArm) float64 {
	r, hw := n.fillet, a.edge.hw()
	return math.Sqrt((n.radius+r)*(n.radius+r) - (hw+r)*(hw+r))
}

// flareCentre is the centre of the entry fillet on an arm's plus or minus side.
func (n *rnNode) flareCentre(a *rnArm, plus bool) [2]float64 {
	s := rnMinus(a.dir)
	if plus {
		s = rnPlus(a.dir)
	}
	x, off := n.flareX(a), a.edge.hw()+n.fillet
	return [2]float64{n.pos[0] + a.dir[0]*x + s[0]*off, n.pos[2] + a.dir[1]*x + s[1]*off}
}

// flareTangent is where an arm's entry fillet meets the ring's outer edge.
func (n *rnNode) flareTangent(a *rnArm, plus bool) [2]float64 {
	c := n.flareCentre(a, plus)
	d := [2]float64{c[0] - n.pos[0], c[1] - n.pos[2]}
	l := math.Hypot(d[0], d[1])
	return [2]float64{n.pos[0] + d[0]/l*n.radius, n.pos[2] + d[1]/l*n.radius}
}

// armH converts a distance from an arm's node into the edge's horizontal arc length.
func (e *rnEdge) armH(end int, d float64) float64 {
	if end == 0 {
		return d
	}
	return e.hlen[len(e.hlen)-1] - d
}

// sampleAtH interpolates the edge's full samples at horizontal arc length h.
func (e *rnEdge) sampleAtH(h float64) scenewaterbody.RoadCenterSample {
	n := len(e.full)
	h = scenesculpt.ClampF64(h, 0, e.hlen[n-1])
	k, _ := slices.BinarySearch(e.hlen, h)
	if k == 0 {
		return e.full[0]
	}
	if k >= n {
		return e.full[n-1]
	}
	a, b := e.full[k-1], e.full[k]
	span := e.hlen[k] - e.hlen[k-1]
	t := 0.0
	if span > 1e-12 {
		t = (h - e.hlen[k-1]) / span
	}
	if t >= 1 {
		return b
	}
	out := a
	out.Pos = scenecore1.CVecLerp(a.Pos, b.Pos, t)
	out.RawY = sceneproctex.LerpF64(a.RawY, b.RawY, t)
	out.TerrainY = sceneproctex.LerpF64(a.TerrainY, b.TerrainY, t)
	out.ArcLen = sceneproctex.LerpF64(a.ArcLen, b.ArcLen, t)
	tx, tz := sceneproctex.LerpF64(a.Tangent[0], b.Tangent[0], t), sceneproctex.LerpF64(a.Tangent[2], b.Tangent[2], t)
	if l := math.Hypot(tx, tz); l > 1e-12 {
		tx, tz = tx/l, tz/l
		out.Tangent = [3]float64{tx, 0, tz}
		out.Right = [3]float64{tz, 0, -tx}
	}
	return out
}

// trimmedSamples returns the samples between the edge's two mouths, with a sample exactly at each mouth.
func (e *rnEdge) trimmedSamples() []scenewaterbody.RoadCenterSample {
	total := e.hlen[len(e.hlen)-1]
	h0, h1 := e.trim[0], total-e.trim[1]
	const gap = 0.05
	out := []scenewaterbody.RoadCenterSample{e.sampleAtH(h0)}
	for k, h := range e.hlen {
		if h > h0+gap && h < h1-gap {
			out = append(out, e.full[k])
		}
	}
	return append(out, e.sampleAtH(h1))
}

// roadNetMarkingReach is how far past a mouth the markings reach.
func roadNetMarkingReach(crosswalks, stopLines bool) float64 {
	d := 0.0
	if crosswalks {
		d += roadNetCrosswalkGap + roadNetCrosswalkLen
	}
	if stopLines {
		d += 0.5 + roadNetStopLineWidth
	}
	return d
}

// roadNetPiece is one drawable of the network: an edge's ribbon or a junction, each with its road surface and, where it has them, an island top and markings.
type roadNetPiece struct {
	name     string
	road     render3d.Mesh
	island   render3d.Mesh
	markings render3d.Mesh
	edge     *rnEdge
	node     *rnNode
	// outer holds the positions of the road surface's open border: the shoulders' outer edges and dead ends.
	outer []math3d.Vec3
}

// rnMesh accumulates a mesh.
type rnMesh struct {
	pos []math3d.Vec3
	uv  []math3d.Vec2
	col []math3d.Vec4
	idx []uint32
}

func (m *rnMesh) Add(p math3d.Vec3, uv math3d.Vec2, c math3d.Vec4) uint32 {
	m.pos = append(m.pos, p)
	m.uv = append(m.uv, uv)
	m.col = append(m.col, c)
	return uint32(len(m.pos) - 1)
}

// triUp adds triangle a, b, c facing up.
func (m *rnMesh) triUp(a, b, c uint32) {
	if a == b || b == c || a == c {
		return
	}
	pa, pb, pc := m.pos[a], m.pos[b], m.pos[c]
	ny := float64(pb.Z-pa.Z)*float64(pc.X-pa.X) - float64(pb.X-pa.X)*float64(pc.Z-pa.Z)
	if ny < 0 {
		b, c = c, b
	}
	m.idx = append(m.idx, a, b, c)
}

func (m *rnMesh) Mesh() render3d.Mesh {
	return render3d.Mesh{Positions: m.pos, UVs: m.uv, Indices: m.idx, LinearColors: m.col}
}

func rnVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func rnColor(c [4]float32) math3d.Vec4 { return math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: c[3]} }

// rnPathPoint is a point of a junction's carriageway edge between two mouths, with the outward normal its curb is swept along.
type rnPathPoint struct {
	p [2]float64
	n [2]float64 // offset per metre of curb profile; unit except at a mitred outer corner
}

// roadNetArc samples the arc of circle centre c from a to b the short way, without its end points, with normals toward the centre (inward) or away from it.
func roadNetArc(c, a, b [2]float64, towardCentre bool) []rnPathPoint {
	a0 := math.Atan2(a[1]-c[1], a[0]-c[0])
	a1 := math.Atan2(b[1]-c[1], b[0]-c[0])
	d := a1 - a0
	for d > math.Pi {
		d -= 2 * math.Pi
	}
	for d < -math.Pi {
		d += 2 * math.Pi
	}
	r := math.Hypot(a[0]-c[0], a[1]-c[1])
	steps := max(2, int(math.Ceil(math.Abs(d)/roadNetArcStep)))
	var out []rnPathPoint
	for i := 1; i < steps; i++ {
		ang := a0 + d*float64(i)/float64(steps)
		u := [2]float64{math.Cos(ang), math.Sin(ang)}
		pt := rnPathPoint{p: [2]float64{c[0] + u[0]*r, c[1] + u[1]*r}, n: u}
		if towardCentre {
			pt.n = [2]float64{-u[0], -u[1]}
		}
		out = append(out, pt)
	}
	return out
}

// roadNetRingArc samples the circle of radius r about o from angle a0 up to a1, without its end points, with outward normals.
func roadNetRingArc(o [2]float64, r, a0, a1 float64) []rnPathPoint {
	for a1 <= a0 {
		a1 += 2 * math.Pi
	}
	steps := max(1, int(math.Ceil((a1-a0)/roadNetArcStep)))
	var out []rnPathPoint
	for i := 1; i < steps; i++ {
		ang := a0 + (a1-a0)*float64(i)/float64(steps)
		u := [2]float64{math.Cos(ang), math.Sin(ang)}
		out = append(out, rnPathPoint{p: [2]float64{o[0] + u[0]*r, o[1] + u[1]*r}, n: u})
	}
	return out
}

func rnDist(a, b [2]float64) float64 { return math.Hypot(a[0]-b[0], a[1]-b[1]) }

func rnXZ(v math3d.Vec3) [2]float64 { return [2]float64{float64(v.X), float64(v.Z)} }

// cornerPath returns the carriageway edge from arm k's mouth to the next arm's, without the mouth corners themselves.
func (n *rnNode) cornerPath(k int) []rnPathPoint {
	a, b := n.arms[k], n.arms[(k+1)%len(n.arms)]
	ma := rnXZ(a.ring().pos[a.sideCols(true)[0]])
	mb := rnXZ(b.ring().pos[b.sideCols(false)[0]])
	sa, sb := rnPlus(a.dir), rnMinus(b.dir)
	var path []rnPathPoint
	if n.roundabout {
		o := [2]float64{n.pos[0], n.pos[2]}
		xa, xb := n.flareX(a), n.flareX(b)
		ta := [2]float64{o[0] + a.dir[0]*xa + sa[0]*a.edge.hw(), o[1] + a.dir[1]*xa + sa[1]*a.edge.hw()}
		tb := [2]float64{o[0] + b.dir[0]*xb + sb[0]*b.edge.hw(), o[1] + b.dir[1]*xb + sb[1]*b.edge.hw()}
		c1, c2 := n.flareCentre(a, true), n.flareCentre(b, false)
		r1, r2 := n.flareTangent(a, true), n.flareTangent(b, false)
		path = append(path, rnPathPoint{p: ta, n: sa})
		path = append(path, roadNetArc(c1, ta, r1, true)...)
		u1 := [2]float64{(r1[0] - o[0]) / n.radius, (r1[1] - o[1]) / n.radius}
		u2 := [2]float64{(r2[0] - o[0]) / n.radius, (r2[1] - o[1]) / n.radius}
		path = append(path, rnPathPoint{p: r1, n: u1})
		path = append(path, roadNetRingArc(o, n.radius, math.Atan2(u1[1], u1[0]), math.Atan2(u2[1], u2[0]))...)
		path = append(path, rnPathPoint{p: r2, n: u2})
		path = append(path, roadNetArc(c2, r2, tb, true)...)
		path = append(path, rnPathPoint{p: tb, n: sb})
		return path
	}
	theta := n.Gap(k)
	switch {
	case roadNetInner(theta):
		c, ok := n.corner(k)
		if !ok {
			return nil
		}
		if rnDist(ma, c.ta) > 1e-4 {
			path = append(path, rnPathPoint{p: c.ta, n: sa})
		}
		path = append(path, roadNetArc(c.c, c.ta, c.tb, true)...)
		if rnDist(mb, c.tb) > 1e-4 {
			path = append(path, rnPathPoint{p: c.tb, n: sb})
		}
	case theta > math.Pi+roadNetStraightDeg*math.Pi/180:
		// An outer corner: the two carriageway edges carried back to where they meet, the curb mitred there.
		p, ok := roadNetLineHit(ma, a.dir, mb, b.dir)
		if ok {
			d := 1 + sa[0]*sb[0] + sa[1]*sb[1]
			path = append(path, rnPathPoint{p: p, n: [2]float64{(sa[0] + sb[0]) / d, (sa[1] + sb[1]) / d}})
		}
	}
	return path
}

// junctionMesh accumulates a junction: its outer carriageway loop and curbs, and the zones its patch takes UVs from.
type junctionMesh struct {
	n      *rnNode
	road   rnMesh
	island rnMesh
	tq     *scenewaterbody.TerrainHeightQuery
	carve  bool
	outer  []math3d.Vec3
}

// loopVert is a vertex of a junction's patch outline: its position and, for a mouth vertex, the arm and profile column it was copied from.
type loopVert struct {
	p     math3d.Vec3
	arm   int // -1 when generated
	col   int
	angle float64 // unwrapped polar angle about the node
}

func (j *junctionMesh) level() float64 { return j.n.pos[1] + j.n.arms[0].edge.norm.lift }

// curbVertex places outer-profile column pp at offset off from carriageway edge point p along normal nrm.
func (j *junctionMesh) curbVertex(p, nrm [2]float64, off float64, pp scenewaterbody.RoadProfilePoint) math3d.Vec3 {
	x, z := p[0]+nrm[0]*off, p[1]+nrm[1]*off
	lift := j.n.arms[0].edge.norm.lift
	y := j.n.pos[1] + pp.Dy + lift
	if j.tq != nil && !j.carve && pp.EdgeWeight > 0 {
		if hitY, ok := j.tq.SampleY(x, z); ok {
			y = sceneproctex.LerpF64(y, hitY+pp.Dy+lift, pp.EdgeWeight)
		}
	}
	return rnVec3(x, y, z)
}

// sweepCurb sweeps the outer profile along a corner from arm a's plus side to arm b's minus side; its first and last rows are the two mouths' own vertices. It returns the carriageway edge vertices of the path's interior rows.
func (j *junctionMesh) sweepCurb(a, b *rnArm, path []rnPathPoint) []math3d.Vec3 {
	colsA, colsB := a.sideCols(true), b.sideCols(false)
	nc := len(colsA)
	ea, eb := a.edge, b.edge
	edge := make([]math3d.Vec3, len(path))
	for i, pt := range path {
		edge[i] = j.curbVertex(pt.p, pt.n, 0, scenewaterbody.RoadProfilePoint{})
	}
	if nc < 2 {
		j.outer = append(j.outer, edge...)
		return edge
	}
	// Cumulative length along the path, mouth to mouth, for V and for easing one arm's curb profile into the other's.
	pts := []([2]float64){rnXZ(a.ring().pos[colsA[0]])}
	for _, pt := range path {
		pts = append(pts, pt.p)
	}
	pts = append(pts, rnXZ(b.ring().pos[colsB[0]]))
	cum := make([]float64, len(pts))
	for i := 1; i < len(pts); i++ {
		cum[i] = cum[i-1] + rnDist(pts[i], pts[i-1])
	}
	total := max(cum[len(cum)-1], 1e-9)
	v0 := float64(a.ring().uv[colsA[0]].Y)
	rows := make([][]uint32, len(pts))
	for i := range pts {
		row := make([]uint32, nc)
		v := float32(v0 + cum[i]/ea.norm.width*ea.norm.uvScale)
		for c := range nc {
			ppA, ppB := ea.profile[colsA[c]], eb.profile[colsB[c]]
			uv := math3d.Vec2{X: float32(ppA.U), Y: v}
			switch {
			case i == 0:
				row[c] = j.road.Add(a.ring().pos[colsA[c]], uv, a.ring().col[colsA[c]])
			case i == len(pts)-1:
				row[c] = j.road.Add(b.ring().pos[colsB[c]], uv, b.ring().col[colsB[c]])
			default:
				t := cum[i] / total
				pp := ppA
				pp.Dy = sceneproctex.LerpF64(ppA.Dy, ppB.Dy, t)
				off := sceneproctex.LerpF64(math.Abs(ppA.Offset)-ea.hw(), math.Abs(ppB.Offset)-eb.hw(), t)
				pos := edge[i-1]
				if c > 0 {
					pos = j.curbVertex(path[i-1].p, path[i-1].n, off, pp)
				}
				row[c] = j.road.Add(pos, uv, rnColor(ppA.Color))
			}
		}
		j.outer = append(j.outer, j.road.pos[row[nc-1]])
		rows[i] = row
	}
	// Rows run along the path and columns outward, to the path's right, as a ribbon's do.
	for i := range len(rows) - 1 {
		for c := range nc - 1 {
			v00, v01 := rows[i][c], rows[i][c+1]
			v10, v11 := rows[i+1][c], rows[i+1][c+1]
			j.road.idx = append(j.road.idx, v00, v10, v11, v00, v11, v01)
		}
	}
	return edge
}

// outerLoop builds the curbs of every corner and returns the patch outline: each mouth's carriageway vertices and the carriageway edge between mouths, in increasing polar angle about the node.
func (j *junctionMesh) outerLoop() []loopVert {
	n := j.n
	var loop []loopVert
	for k, a := range n.arms {
		for _, c := range a.carriageCols() {
			loop = append(loop, loopVert{p: a.ring().pos[c], arm: k, col: c})
		}
		b := n.arms[(k+1)%len(n.arms)]
		path := n.cornerPath(k)
		for _, p := range j.sweepCurb(a, b, path) {
			loop = append(loop, loopVert{p: p, arm: -1})
		}
	}
	// Unwrap polar angles from the first vertex.
	prev := 0.0
	for i := range loop {
		ang := math.Atan2(float64(loop[i].p.Z)-n.pos[2], float64(loop[i].p.X)-n.pos[0])
		if i > 0 {
			ang += 2 * math.Pi * math.Round((prev-ang)/(2*math.Pi))
		}
		loop[i].angle = ang
		prev = ang
	}
	return loop
}

// zip triangulates between an outline and an inner loop (or a single centre vertex), both in increasing polar angle, advancing whichever comes first. It returns triangles as indices into outer (>= 0) and inner (encoded -1-i), with the wrap-around copies of the first vertices as len(outer) and -1-len(inner).
func roadNetZip(outer, inner []float64) [][3]int {
	no, ni := len(outer), len(inner)
	oa := func(i int) float64 { return outer[i%no] + 2*math.Pi*float64(i/no) }
	ia := func(i int) float64 { return inner[i%ni] + 2*math.Pi*float64(i/ni) }
	var tris [][3]int
	i, k := 0, 0
	for i < no || k < ni {
		if k >= ni || (i < no && oa(i+1) <= ia(k+1)) {
			tris = append(tris, [3]int{i, i + 1, -1 - k})
			i++
		} else {
			tris = append(tris, [3]int{i, -1 - (k + 1), -1 - k})
			k++
		}
	}
	return tris
}

// patch triangulates the junction's surface between its outline and the inner loop, giving each triangle UVs from the arm whose sector holds it, or from the ring of a roundabout.
func (j *junctionMesh) Patch(loop, inner []loopVert) {
	n := j.n
	no := len(loop)
	outerAng := make([]float64, no)
	for i, v := range loop {
		outerAng[i] = v.angle
	}
	innerAng := make([]float64, len(inner))
	for i, v := range inner {
		innerAng[i] = v.angle
	}
	tris := roadNetZip(outerAng, innerAng)
	vert := func(code int) (math3d.Vec3, float64, int, int) {
		v, i, ang := loop, code, outerAng
		if code < 0 {
			v, i, ang = inner, -1-code, innerAng
		}
		w := v[i%len(v)]
		return w.p, ang[i%len(v)] + 2*math.Pi*float64(i/len(v)), w.arm, w.col
	}
	type key struct{ code, zone int }
	cache := map[key]uint32{}
	ref := n.arms[0].edge
	same := func(a, b int) bool {
		if (a >= 0) != (b >= 0) {
			return false
		}
		if a >= 0 {
			return a%no == b%no
		}
		return (-1-a)%len(inner) == (-1-b)%len(inner)
	}
	for _, t := range tris {
		if same(t[0], t[1]) || same(t[1], t[2]) || same(t[0], t[2]) {
			continue
		}
		var ps [3]math3d.Vec3
		var cx, cz float64
		for q := range 3 {
			ps[q], _, _, _ = vert(t[q])
			cx += float64(ps[q].X) / 3
			cz += float64(ps[q].Z) / 3
		}
		dx, dz := cx-n.pos[0], cz-n.pos[2]
		zone := -1 // the ring
		if !n.roundabout || math.Hypot(dx, dz) > n.radius {
			zone = n.nearestArm(math.Atan2(dz, dx))
		}
		var ids [3]uint32
		for q := range 3 {
			kk := key{t[q], zone}
			if id, ok := cache[kk]; ok {
				ids[q] = id
				continue
			}
			p, ang, arm, col := vert(t[q])
			var uv math3d.Vec2
			var c math3d.Vec4
			if zone < 0 {
				r := math.Hypot(float64(p.X)-n.pos[0], float64(p.Z)-n.pos[2])
				f := scenesculpt.ClampF64((r-n.island)/(n.radius-n.island), 0, 1)
				hw := ref.hw()
				u, cc := ref.carriageAttr(sceneproctex.LerpF64(-hw, hw, f))
				mid := (n.island + n.radius) / 2
				uv = math3d.Vec2{X: float32(u), Y: float32(-mid * ang / ref.norm.width * ref.norm.uvScale)}
				c = cc
			} else {
				a := n.arms[zone]
				if arm == zone {
					uv, c = a.ring().uv[col], a.ring().col[col]
				} else {
					uv, c = a.patchAttr(p)
				}
			}
			ids[q] = j.road.Add(p, uv, c)
			cache[kk] = ids[q]
		}
		j.road.triUp(ids[0], ids[1], ids[2])
	}
}

// nearestArm returns the arm whose direction is closest to polar angle ang.
func (n *rnNode) nearestArm(ang float64) int {
	best, bestD := 0, math.Inf(1)
	for k, a := range n.arms {
		d := math.Abs(math.Remainder(ang-a.angle, 2*math.Pi))
		if d < bestD {
			best, bestD = k, d
		}
	}
	return best
}

// carriageAttr interpolates the carriageway's U and COLOR_0 at road offset off, clamped to the carriageway.
func (e *rnEdge) carriageAttr(off float64) (float64, math3d.Vec4) {
	cols := e.profile[e.cL : e.cR+1]
	off = scenesculpt.ClampF64(off, cols[0].Offset, cols[len(cols)-1].Offset)
	for i := range len(cols) - 1 {
		a, b := cols[i], cols[i+1]
		if off <= b.Offset || i == len(cols)-2 {
			t := 0.0
			if b.Offset-a.Offset > 1e-12 {
				t = scenesculpt.ClampF64((off-a.Offset)/(b.Offset-a.Offset), 0, 1)
			}
			c := math3d.Vec4{
				X: float32(sceneproctex.LerpF64(float64(a.Color[0]), float64(b.Color[0]), t)),
				Y: float32(sceneproctex.LerpF64(float64(a.Color[1]), float64(b.Color[1]), t)),
				Z: float32(sceneproctex.LerpF64(float64(a.Color[2]), float64(b.Color[2]), t)),
				W: float32(sceneproctex.LerpF64(float64(a.Color[3]), float64(b.Color[3]), t)),
			}
			return sceneproctex.LerpF64(a.U, b.U, t), c
		}
	}
	return cols[0].U, rnColor(cols[0].Color)
}

// carriageDy interpolates the carriageway's height above the centreline at road offset off.
func (e *rnEdge) carriageDy(off float64) float64 {
	cols := e.profile[e.cL : e.cR+1]
	off = scenesculpt.ClampF64(off, cols[0].Offset, cols[len(cols)-1].Offset)
	for i := range len(cols) - 1 {
		a, b := cols[i], cols[i+1]
		if off <= b.Offset || i == len(cols)-2 {
			t := 0.0
			if b.Offset-a.Offset > 1e-12 {
				t = scenesculpt.ClampF64((off-a.Offset)/(b.Offset-a.Offset), 0, 1)
			}
			return sceneproctex.LerpF64(a.Dy, b.Dy, t)
		}
	}
	return cols[0].Dy
}

// patchAttr continues the arm's ribbon UVs from its mouth into the junction: V on along the road, U from the offset across it, clamped to the carriageway.
func (a *rnArm) patchAttr(p math3d.Vec3) (math3d.Vec2, math3d.Vec4) {
	e := a.edge
	smp := a.ring().smp
	dx, dz := float64(p.X)-smp.Pos[0], float64(p.Z)-smp.Pos[2]
	off := dx*smp.Right[0] + dz*smp.Right[2]
	along := dx*smp.Tangent[0] + dz*smp.Tangent[2]
	u, c := e.carriageAttr(off)
	v := (smp.ArcLen + along) / e.norm.width * e.norm.uvScale
	return math3d.Vec2{X: float32(u), Y: float32(v)}, c
}

func buildRoadNetJunction(n *rnNode, tq *scenewaterbody.TerrainHeightQuery, carve bool) (*roadNetPiece, error) {
	j := &junctionMesh{n: n, tq: tq, carve: carve}
	loop := j.outerLoop()
	centre := loopVert{p: rnVec3(n.pos[0], j.level()+n.crown, n.pos[2]), arm: -1, angle: loop[0].angle}
	j.Patch(loop, []loopVert{centre})
	return j.piece(), nil
}

func buildRoadNetRoundabout(n *rnNode, tq *scenewaterbody.TerrainHeightQuery, carve bool) (*roadNetPiece, error) {
	j := &junctionMesh{n: n, tq: tq, carve: carve}
	loop := j.outerLoop()
	// The ring between the island and a circle a little inside its outer edge is a strip of its own, so the flares end at the ring rather than fanning across it.
	steps := max(32, int(math.Ceil(2*math.Pi*n.radius/1.0)))
	mid := make([]loopVert, steps)
	island := make([]loopVert, steps)
	inner := make([]math3d.Vec3, steps)
	innerAng := make([]float64, steps)
	base := loop[0].angle
	midR := n.radius - 0.25*(n.radius-n.island)
	for i := range steps {
		ang := base + 2*math.Pi*(float64(i)+0.5)/float64(steps)
		mid[i] = loopVert{p: rnVec3(n.pos[0]+math.Cos(ang)*midR, j.level(), n.pos[2]+math.Sin(ang)*midR), arm: -1, angle: ang}
		island[i] = loopVert{p: rnVec3(n.pos[0]+math.Cos(ang)*n.island, j.level(), n.pos[2]+math.Sin(ang)*n.island), arm: -1, angle: ang}
		inner[i], innerAng[i] = island[i].p, ang
	}
	j.Patch(loop, mid)
	j.Patch(mid, island)
	j.islandMesh(inner, innerAng)
	return j.piece(), nil
}

// islandMesh sweeps the curb around the island, its columns facing the centre, and covers its top with a low mound.
func (j *junctionMesh) islandMesh(ring []math3d.Vec3, ringAng []float64) {
	n := j.n
	e := n.arms[0].edge
	var cols []scenewaterbody.RoadProfilePoint
	for c := e.cR; c < len(e.profile); c++ {
		pp := e.profile[c]
		if c > e.cR && pp.Dy == 0 {
			break // the shoulder slopes down to the terrain; an island keeps its curb top
		}
		pp.EdgeWeight = 0
		cols = append(cols, pp)
	}
	nr := len(ring)
	rows := make([][]uint32, nr+1)
	for i := 0; i <= nr; i++ {
		p := ring[i%nr]
		ang := ringAng[i%nr] + 2*math.Pi*float64(i/nr)
		inward := [2]float64{-math.Cos(ang), -math.Sin(ang)}
		v := float32(-n.island * ang / e.norm.width * e.norm.uvScale)
		row := make([]uint32, len(cols))
		for c, pp := range cols {
			pos := p
			if c > 0 {
				pos = j.curbVertex(rnXZ(p), inward, pp.Offset-e.hw(), pp)
			}
			row[c] = j.road.Add(pos, math3d.Vec2{X: float32(pp.U), Y: v}, rnColor(pp.Color))
		}
		rows[i] = row
	}
	// Going round the island the other way puts the columns, which face its centre, on the path's right.
	for i := nr; i > 0; i-- {
		for c := range len(cols) - 1 {
			v00, v01 := rows[i][c], rows[i][c+1]
			v10, v11 := rows[i-1][c], rows[i-1][c+1]
			j.road.idx = append(j.road.idx, v00, v10, v11, v00, v11, v01)
		}
	}
	// The top: the curb's inner edge fanned to a mound at the centre.
	last := len(cols) - 1
	top := float64(cols[last].Dy)
	white := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	centre := j.island.Add(rnVec3(n.pos[0], j.level()+top+roadNetIslandMound, n.pos[2]), math3d.Vec2{X: 0.5, Y: 0.5}, white)
	first := uint32(0)
	for i := range nr {
		p := j.road.pos[rows[i][last]]
		ang := ringAng[i]
		id := j.island.Add(p, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))}, white)
		if i == 0 {
			first = id
		} else {
			j.island.triUp(centre, id-1, id)
		}
	}
	j.island.triUp(centre, uint32(len(j.island.pos)-1), first)
}

func (j *junctionMesh) piece() *roadNetPiece {
	for _, v := range append(slices.Clone(j.road.pos), j.island.pos...) {
		j.n.diskR = max(j.n.diskR, math.Hypot(float64(v.X)-j.n.pos[0], float64(v.Z)-j.n.pos[2]))
	}
	p := &roadNetPiece{name: "junction_" + j.n.id, road: j.road.Mesh(), node: j.n, outer: j.outer}
	if len(j.island.pos) > 0 {
		p.island = j.island.Mesh()
	}
	return p
}

// addMarkings paints, on the ribbon just outside the mouth at end, a zebra crosswalk across the carriageway and a stop line across the lanes arriving at the junction.
func (e *rnEdge) addMarkings(end int, crosswalks, stopLines bool) {
	var m rnMesh
	m.pos, m.uv, m.col, m.idx = e.piece.markings.Positions, e.piece.markings.UVs, e.piece.markings.LinearColors, e.piece.markings.Indices
	hw := e.hw()
	at := func(d float64) scenewaterbody.RoadCenterSample {
		return e.sampleAtH(e.armH(end, e.trim[end]+d))
	}
	white := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	quad := func(d0, d1, o0, o1 float64) {
		offs := []float64{o0}
		if o0 < 0 && o1 > 0 {
			offs = append(offs, 0) // follow the crown
		}
		offs = append(offs, o1)
		var rows [2][]uint32
		for r, d := range [2]float64{d0, d1} {
			s := at(d)
			for _, o := range offs {
				p := rnVec3(s.Pos[0]+s.Right[0]*o, s.Pos[1]+e.carriageDy(o)+e.norm.lift+roadNetMarkingLift, s.Pos[2]+s.Right[2]*o)
				rows[r] = append(rows[r], m.Add(p, math3d.Vec2{X: float32((o - o0) / (o1 - o0)), Y: float32(r)}, white))
			}
		}
		for c := range len(offs) - 1 {
			m.triUp(rows[0][c], rows[1][c], rows[1][c+1])
			m.triUp(rows[0][c], rows[1][c+1], rows[0][c+1])
		}
		e.markings++
	}
	d := 0.0
	if crosswalks {
		d0, d1 := roadNetCrosswalkGap, roadNetCrosswalkGap+roadNetCrosswalkLen
		for o := -hw + 0.25; o+0.5 <= hw-0.25+1e-9; o += 1.0 {
			quad(d0, d1, o, o+0.5)
		}
		d = d1
	}
	if stopLines {
		// Lanes arriving at a node at the edge's end drive forward, on the side opposite the road's right vector.
		o0, o1 := 0.1, hw-0.1
		if end == 1 {
			o0, o1 = -hw+0.1, -0.1
		}
		quad(d+0.5, d+0.5+roadNetStopLineWidth, o0, o1)
	}
	e.piece.markings = m.Mesh()
}

// roadNetNormals gives every road surface smooth normals welded across pieces by position, so the seams between ribbons and junctions shade as one surface, then tangents per piece.
func roadNetNormals(pieces []*roadNetPiece) error {
	type pk struct {
		X, Y, Z float32 `json:"-" yaml:"-" xml:"-"`
	}
	weld := map[pk]int{}
	var all render3d.Mesh
	var vertToWeld []int
	for _, p := range pieces {
		base := uint32(len(all.Positions))
		for _, v := range p.road.Positions {
			k := pk{v.X, v.Y, v.Z}
			w, ok := weld[k]
			if !ok {
				w = len(weld)
				weld[k] = w
			}
			vertToWeld = append(vertToWeld, w)
		}
		all.Positions = append(all.Positions, p.road.Positions...)
		for _, i := range p.road.Indices {
			all.Indices = append(all.Indices, base+i)
		}
	}
	scenemesh.RecomputeSmoothNormals(&all, vertToWeld, len(weld))
	off := 0
	for _, p := range pieces {
		nv := len(p.road.Positions)
		p.road.Normals = slices.Clone(all.Normals[off : off+nv])
		off += nv
		if err := sceneuvpack.RegeneratePartTangents(&p.road); err != nil {
			return fmt.Errorf("roadnet: %s tangents: %w", p.name, err)
		}
		for _, m := range []*render3d.Mesh{&p.island, &p.markings} {
			if len(m.Positions) == 0 {
				continue
			}
			w, nw := scenemesh.SmoothGroups(*m)
			scenemesh.RecomputeSmoothNormals(m, w, nw)
			if err := sceneuvpack.RegeneratePartTangents(m); err != nil {
				return fmt.Errorf("roadnet: %s tangents: %w", p.name, err)
			}
		}
	}
	return nil
}

// carveRoadNet flattens the terrain under the whole network: along every edge's centreline to its shoulders' reach, and over every junction to its mesh's reach, blending out over blendWidth.
func carveRoadNet(terrain *sceneclothedit1.Scene, nodes []*rnNode, edges []*rnEdge, blendWidth float64) (*sceneclothedit1.Scene, int, error) {
	type prim struct {
		x0, y0, z0 float64
		dx, dy, dz float64
		inv        float64
		half       float64
		lo, hi     [2]float64
	}
	var prims []prim
	minX, minZ := math.Inf(1), math.Inf(1)
	maxX, maxZ := math.Inf(-1), math.Inf(-1)
	add := func(p prim) {
		p.lo = [2]float64{min(p.x0, p.x0+p.dx) - p.half - blendWidth, min(p.z0, p.z0+p.dz) - p.half - blendWidth}
		p.hi = [2]float64{max(p.x0, p.x0+p.dx) + p.half + blendWidth, max(p.z0, p.z0+p.dz) + p.half + blendWidth}
		minX, minZ = min(minX, p.lo[0]), min(minZ, p.lo[1])
		maxX, maxZ = max(maxX, p.hi[0]), max(maxZ, p.hi[1])
		prims = append(prims, p)
	}
	// Junctions first, so a tie goes to the junction's level.
	for _, n := range nodes {
		if n.diskR > 0 {
			add(prim{x0: n.pos[0], y0: n.pos[1], z0: n.pos[2], half: n.diskR})
		}
	}
	for _, e := range edges {
		half := e.profile[len(e.profile)-1].Offset
		for k := range len(e.full) - 1 {
			p0, p1 := e.full[k].Pos, e.full[k+1].Pos
			dx, dz := p1[0]-p0[0], p1[2]-p0[2]
			inv := 0.0
			if l2 := dx*dx + dz*dz; l2 > 1e-18 {
				inv = 1 / l2
			}
			add(prim{x0: p0[0], y0: p0[1], z0: p0[2], dx: dx, dy: p1[1] - p0[1], dz: dz, inv: inv, half: half})
		}
	}
	carve := func(x, z float64) (float64, float64, bool) {
		bestKey, bestY, found := math.Inf(1), 0.0, false
		for _, p := range prims {
			if x < p.lo[0] || x > p.hi[0] || z < p.lo[1] || z > p.hi[1] {
				continue
			}
			t := 0.0
			if p.inv > 0 {
				t = scenesculpt.ClampF64(((x-p.x0)*p.dx+(z-p.z0)*p.dz)*p.inv, 0, 1)
			}
			key := math.Hypot(x-(p.x0+t*p.dx), z-(p.z0+t*p.dz)) - p.half
			if key < bestKey {
				bestKey, bestY, found = key, p.y0+t*p.dy, true
			}
		}
		if !found {
			return 0, 0, false
		}
		w := 1.0
		if bestKey > 0 {
			if blendWidth <= 1e-12 {
				return 0, 0, false
			}
			w = 1 - sceneproctex.Smoothstep(0, 1, bestKey/blendWidth)
		}
		if w <= 0 {
			return 0, 0, false
		}
		return bestY, w, true
	}
	return carveTerrainWith(terrain, minX, maxX, minZ, maxZ, carve)
}

// assembleRoadNetScene puts each piece on a node of its own, after the carved terrain when it is included.
func assembleRoadNetScene(name string, pieces []*roadNetPiece, edges []*rnEdge, includeTerrain bool, carved *sceneclothedit1.Scene) (*sceneclothedit1.Scene, error) {
	root := scene3d.NewNode("main")
	objects := map[string]*scene3d.Node{}
	var drawables []*scenemodel.Drawable
	matNames := map[uint32]string{}
	nextMesh, nextMat := uint32(1), uint32(1)
	if includeTerrain && carved != nil {
		matMap := map[uint32]uint32{}
		for _, d := range carved.Built.Drawables {
			node := scene3d.NewNode(d.Object)
			if err := root.AddChild(node); err != nil {
				return nil, err
			}
			objects[d.Object] = node
			parts := make([]scenemodel.Part, 0, len(d.Parts))
			for _, p := range d.Parts {
				mid, ok := matMap[p.MaterialID]
				if !ok {
					mid = nextMat
					nextMat++
					matMap[p.MaterialID] = mid
					matNames[mid] = carved.MaterialNames[p.MaterialID]
				}
				parts = append(parts, scenemodel.Part{Mesh: scenecore2.CloneMesh(p.Mesh), MeshID: nextMesh, MaterialID: mid, Material: p.Material, VertexColors: slices.Clone(p.VertexColors)})
				nextMesh++
			}
			drawables = append(drawables, &scenemodel.Drawable{Node: node, Object: d.Object, Parts: parts})
		}
	}
	e0 := edges[0]
	baseColor, err := scenescatter.ParseCurveColor(e0.norm.color)
	if err != nil {
		return nil, err
	}
	islandColor, _ := scenescatter.ParseCurveColor(DefaultRoadNetIslandColor)
	markColor, _ := scenescatter.ParseCurveColor(DefaultRoadNetMarkingColor)
	roadMat := scenemodel.Material{Name: name + "_road", BaseColor: baseColor, Roughness: float32(e0.norm.roughness)}
	islandMat := scenemodel.Material{Name: name + "_island", BaseColor: islandColor, Roughness: 0.95}
	markMat := scenemodel.Material{Name: name + "_markings", BaseColor: markColor, Roughness: 0.6}
	roadID, islandID, markID := nextMat, nextMat+1, nextMat+2
	matNames[roadID], matNames[islandID], matNames[markID] = roadMat.Name, islandMat.Name, markMat.Name
	usedIsland, usedMark := false, false
	for _, p := range pieces {
		node := scene3d.NewNode(p.name)
		if err := root.AddChild(node); err != nil {
			return nil, err
		}
		objects[p.name] = node
		parts := []scenemodel.Part{{Mesh: roadMaskMesh(p.road), MeshID: nextMesh, MaterialID: roadID, Material: roadMat}}
		nextMesh++
		if len(p.island.Positions) > 0 {
			parts = append(parts, scenemodel.Part{Mesh: p.island, MeshID: nextMesh, MaterialID: islandID, Material: islandMat})
			nextMesh++
			usedIsland = true
		}
		if len(p.markings.Positions) > 0 {
			parts = append(parts, scenemodel.Part{Mesh: p.markings, MeshID: nextMesh, MaterialID: markID, Material: markMat})
			nextMesh++
			usedMark = true
		}
		drawables = append(drawables, &scenemodel.Drawable{Node: node, Object: p.name, Parts: parts})
	}
	if !usedIsland {
		delete(matNames, islandID)
	}
	if !usedMark {
		delete(matNames, markID)
	}
	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    int(nextMesh - 1),
		Materials: len(matNames),
	}
	return &sceneclothedit1.Scene{Path: name + ".roadnet.glb", Built: built, MaterialNames: matNames}, nil
}

// roadMaskMesh moves m's cross-section mask (R centre to edge, G curb and shoulder, B 0, A edge fade) from its colours into the RoadNetMaskAttribute custom attribute. glTF multiplies COLOR_0 into the base colour, so a mask written there tints the carriageway red and its shoulders green in every viewer.
func roadMaskMesh(m render3d.Mesh) render3d.Mesh {
	if len(m.LinearColors) == 0 {
		return m
	}
	data := make([]float32, 0, 4*len(m.LinearColors))
	for _, c := range m.LinearColors {
		data = append(data, c.X, c.Y, c.Z, c.W)
	}
	custom := make(map[string]render3d.VertexAttribute, len(m.Custom)+1)
	maps.Copy(custom, m.Custom)
	custom[RoadNetMaskAttribute] = render3d.VertexAttribute{Format: render3d.VertexAttributeFloat, Components: 4, Data: data}
	m.Custom, m.LinearColors = custom, nil
	return m
}
