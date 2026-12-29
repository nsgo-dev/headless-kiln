// Package spawns places gameplay markers (team spawns, respawns, pickups and objectives) on any level: candidates come from the walkable waypoint graph of the tactical analysis behind `kiln patrol`, every marker is checked against the navigation mesh of `kiln navmesh`, and spacing, enemy sightlines and per-team path distance to the objectives decide which candidates win.
package spawns

import (
	"cmp"
	"container/heap"
	"errors"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/navarea"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"math"
	"math/rand/v2"
	"slices"
)

// Version is the version of the report layout.
const Version = 1

// Defaults for Options.
const (
	DefaultTeams           = 2
	DefaultSpawnsPerTeam   = 4
	DefaultRespawnsPerTeam = 2
	DefaultPickups         = 6
	DefaultObjectives      = 1
	DefaultMinSpacing      = 4.0
	DefaultEyeHeight       = 1.6
	DefaultTolerance       = 0.1
	// DefaultWaypointSpacing is denser than patrol's, since every waypoint is a candidate marker.
	DefaultWaypointSpacing = 2.0
	MaxTeams               = 8
	MaxPerKind             = 64
)

// Kind is a marker kind.
type Kind string

// Marker kinds, in report order.
const (
	KindObjective Kind = "objective"
	KindSpawn     Kind = "spawn"
	KindRespawn   Kind = "respawn"
	KindPickup    Kind = "pickup"
)

var kindOrder = map[Kind]int{KindObjective: 0, KindSpawn: 1, KindRespawn: 2, KindPickup: 3}

// Options configures Place.
type Options struct {
	Teams           int
	SpawnsPerTeam   int
	RespawnsPerTeam int
	Pickups         int
	Objectives      int
	// MinSpacing is the least distance in metres between any two markers.
	MinSpacing float64
	// EyeHeight lifts both ends of a sightline above the floor, in metres.
	EyeHeight float64
	// Tolerance is the largest accepted spread of the teams' mean spawn path distance to the objectives, as a fraction of the largest mean.
	Tolerance float64
	Seed      int64
	Tactical  scenelighting.TacticalAIOptions
	// AreaMap says which materials are floor though they are liquids, or none though they are not, as navarea.Ground reads it.
	AreaMap []navarea.MapRule
}

// DefaultOptions returns the defaults of `kiln spawns`.
func DefaultOptions() Options {
	t := scenelighting.DefaultTacticalAIOptions()
	t.WaypointSpacing = DefaultWaypointSpacing
	return Options{
		Teams:           DefaultTeams,
		SpawnsPerTeam:   DefaultSpawnsPerTeam,
		RespawnsPerTeam: DefaultRespawnsPerTeam,
		Pickups:         DefaultPickups,
		Objectives:      DefaultObjectives,
		MinSpacing:      DefaultMinSpacing,
		EyeHeight:       DefaultEyeHeight,
		Tolerance:       DefaultTolerance,
		Seed:            1,
		Tactical:        t,
	}
}

func (o Options) validate() error {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	switch {
	case o.Teams < 1 || o.Teams > MaxTeams:
		return fmt.Errorf("spawns: teams must be 1-%d, got %d", MaxTeams, o.Teams)
	case o.SpawnsPerTeam < 1 || o.SpawnsPerTeam > MaxPerKind:
		return fmt.Errorf("spawns: spawns per team must be 1-%d, got %d", MaxPerKind, o.SpawnsPerTeam)
	case o.RespawnsPerTeam < 0 || o.RespawnsPerTeam > MaxPerKind:
		return fmt.Errorf("spawns: respawns per team must be 0-%d, got %d", MaxPerKind, o.RespawnsPerTeam)
	case o.Pickups < 0 || o.Pickups > MaxPerKind:
		return fmt.Errorf("spawns: pickups must be 0-%d, got %d", MaxPerKind, o.Pickups)
	case o.Objectives < 0 || o.Objectives > MaxPerKind:
		return fmt.Errorf("spawns: objectives must be 0-%d, got %d", MaxPerKind, o.Objectives)
	case !finite(o.MinSpacing) || o.MinSpacing < 0:
		return fmt.Errorf("spawns: min spacing must be >= 0 and finite, got %v", o.MinSpacing)
	case !finite(o.EyeHeight) || o.EyeHeight <= 0:
		return fmt.Errorf("spawns: eye height must be positive and finite, got %v", o.EyeHeight)
	case !finite(o.Tolerance) || o.Tolerance < 0:
		return fmt.Errorf("spawns: tolerance must be >= 0 and finite, got %v", o.Tolerance)
	}
	return nil
}

// Marker is one placed gameplay marker, a socket empty node in the output model.
type Marker struct {
	Name  string `json:"name"`
	Kind  Kind   `json:"kind"`
	Team  int    `json:"team"` // -1 for neutral objectives and pickups
	Index int    `json:"index"`
	// Position is on the walkable floor, in glTF Y-up metres.
	Position [3]float64 `json:"position"`
	// Yaw turns the marker's +Z forward about +Y, in radians: spawns and respawns face along their path to the nearest objective.
	Yaw      float64    `json:"yaw"`
	Rotation [4]float64 `json:"rotation"`
	// PathToObjective is the mean walking distance to the objectives (to the level centre without any), in metres.
	PathToObjective float64 `json:"pathToObjective"`
	CoverNearby     int     `json:"coverNearby,omitempty"`
	PickupKind      string  `json:"pickupKind,omitempty"`
	// RouteTraffic counts the main routes (spawn to objective, base to base) a pickup lies on.
	RouteTraffic int `json:"routeTraffic,omitempty"`
}

// TeamBalance is one team's spawn distances to the objectives.
type TeamBalance struct {
	Team                int     `json:"team"`
	Spawns              int     `json:"spawns"`
	Respawns            int     `json:"respawns"`
	MeanPathToObjective float64 `json:"meanPathToObjective"`
	MinPathToObjective  float64 `json:"minPathToObjective"`
	MaxPathToObjective  float64 `json:"maxPathToObjective"`
}

// Checks are the rules measured on the placed markers.
type Checks struct {
	MinSpawnSpacing  float64 `json:"minSpawnSpacing"`
	MinMarkerSpacing float64 `json:"minMarkerSpacing"`
	// EnemySightlines counts pairs of spawns or respawns of different teams that see each other at eye height.
	EnemySightlines int `json:"enemySightlines"`
	// Unreachable counts markers without a navigation mesh path to the level centre.
	Unreachable int `json:"unreachable"`
	// BalanceSpread is (max - min) / max of the teams' mean spawn path distance to the objectives.
	BalanceSpread float64 `json:"balanceSpread"`
	Balanced      bool    `json:"balanced"`
}

// Result is the placement and the report written beside the model.
type Result struct {
	Version    int                           `json:"version"`
	Source     string                        `json:"source,omitempty"`
	Coordinate string                        `json:"coordinate"`
	Seed       int64                         `json:"seed"`
	Teams      int                           `json:"teams"`
	MinSpacing float64                       `json:"minSpacing"`
	EyeHeight  float64                       `json:"eyeHeight"`
	Tolerance  float64                       `json:"tolerance"`
	Centre     [3]float64                    `json:"centre"`
	Candidates int                           `json:"candidates"`
	NavPolys   int                           `json:"navPolys"`
	Markers    []Marker                      `json:"markers"`
	Balance    []TeamBalance                 `json:"balance"`
	Checks     Checks                        `json:"checks"`
	Tactical   scenelighting.TacticalAIStats `json:"tactical"`
	Notes      []string                      `json:"notes,omitempty"`
	// Liquids are the materials taken for liquids, where no marker goes.
	Liquids []navarea.Liquid `json:"liquids,omitempty"`

	// floor holds the polygons of the navigation mesh region the markers stand on in X and Z, for Preview.
	floor [][][2]float64
}

// Place analyses sc and places its markers; the same scene, options and seed always give the same result.
func Place(sc *sceneclothedit1.Scene, o Options) (*Result, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("spawns: nil built scene")
	}
	if err := o.validate(); err != nil {
		return nil, err
	}
	in, err := sceneobject.NavMeshInputOf(sc)
	if err != nil {
		return nil, err
	}
	kinds, liquids := navarea.Ground(in, o.AreaMap)
	tact, err := scenelighting.AnalyzeTacticalAIGround(in.Tris, kinds, o.Tactical)
	if err != nil {
		return nil, err
	}
	nmo := scenescatter.DefaultNavMeshOptions()
	nmo.MaxSlopeDeg = tact.MaxSlopeDeg
	// Headroom is held by the tactical floor sampling every candidate comes from, so the mesh checks connectivity only. Turning the mesh's own headroom test on would change which floor waypoints locate onto its main region, and so where markers go.
	nmo.AgentHeight = 0
	if o.Tactical.MaxStep > 0 {
		nmo.MaxStep = o.Tactical.MaxStep
	}
	nm, err := sceneobject.BuildNavMeshGround(in.Tris, kinds, nmo)
	if err != nil {
		return nil, err
	}
	p := newPlacer(o, tact, nm, scenetemple.NewSightlines(sc))
	if p.g.n() == 0 {
		return nil, errors.New("spawns: the level has no walkable floor to place markers on" + navarea.Outside(liquids))
	}
	p.run()
	res := p.result()
	res.Tactical, res.Liquids = tact.Stats, liquids
	res.NavPolys = len(nm.Polys)
	for _, poly := range nm.Polys {
		if poly.RegionID != p.region {
			continue
		}
		pts := make([][2]float64, len(poly.Vertices))
		for i, v := range poly.Vertices {
			pts[i] = [2]float64{nm.Vertices[v][0], nm.Vertices[v][2]}
		}
		res.floor = append(res.floor, pts)
	}
	return res, nil
}

// ---- graph ----

type edge struct {
	to int
	w  float64
}

// graph is the part of the tactical waypoint graph markers may go on, nodes in waypoint order.
type graph struct {
	pos [][3]float64
	adj [][]edge
}

func (g *graph) n() int { return len(g.pos) }

// components returns the connected components of the waypoints keep accepts, each sorted, in order of their first waypoint.
func components(wps []scenelighting.PatrolWaypoint, keep func(int) bool) [][]int {
	comp := make([]int, len(wps))
	for i := range comp {
		comp[i] = -1
		if !keep(i) {
			comp[i] = -2
		}
	}
	var out [][]int
	for s := range wps {
		if comp[s] != -1 {
			continue
		}
		members := []int{s}
		comp[s] = s
		for q := 0; q < len(members); q++ {
			for _, nb := range wps[members[q]].Neighbors {
				if nb >= 0 && nb < len(wps) && comp[nb] == -1 {
					comp[nb] = s
					members = append(members, nb)
				}
			}
		}
		slices.Sort(members)
		out = append(out, members)
	}
	return out
}

func largest(comps [][]int) []int {
	var best []int
	for _, c := range comps {
		if len(c) > len(best) {
			best = c
		}
	}
	return best
}

func buildGraph(wps []scenelighting.PatrolWaypoint, members []int) *graph {
	idx := make(map[int]int, len(members))
	g := &graph{pos: make([][3]float64, len(members)), adj: make([][]edge, len(members))}
	for i, w := range members {
		idx[w] = i
		g.pos[i] = wps[w].Position
	}
	for i, w := range members {
		for _, nb := range wps[w].Neighbors {
			if j, ok := idx[nb]; ok {
				g.adj[i] = append(g.adj[i], edge{to: j, w: dist3(g.pos[i], g.pos[j])})
			}
		}
	}
	return g
}

// floorGraph picks the level's floor: the lowest connected walkable surface holding at least a quarter of the waypoints of the largest one, since an upper floor cut off from the ground may be the larger. Of its waypoints it keeps those on the navigation mesh region most of them stand on, which it returns too, so every marker has a navmesh path to every other.
func floorGraph(wps []scenelighting.PatrolWaypoint, nm *scenescatter.NavMeshData, tol float64) (g *graph, navRegion int) {
	comps := components(wps, func(int) bool { return true })
	most := len(largest(comps))
	var floor []int
	floorY := math.Inf(1)
	for _, c := range comps {
		if 4*len(c) < most {
			continue
		}
		y := 0.0
		for _, w := range c {
			y += wps[w].Position[1] / float64(len(c))
		}
		if y < floorY-1e-6 {
			floor, floorY = c, y
		}
	}
	region := make(map[int]int, len(floor))
	votes := map[int]int{}
	for _, w := range floor {
		poly, q := nm.Locate(wps[w].Position)
		if poly < 0 || dist3(q, wps[w].Position) > tol {
			continue
		}
		region[w] = nm.Polys[poly].RegionID
		votes[region[w]]++
	}
	main, mainVotes := -1, 0
	for r, n := range votes {
		if n > mainVotes || (n == mainVotes && r < main) {
			main, mainVotes = r, n
		}
	}
	inFloor := make(map[int]bool, len(floor))
	for _, w := range floor {
		if r, ok := region[w]; ok && r == main {
			inFloor[w] = true
		}
	}
	return buildGraph(wps, largest(components(wps, func(i int) bool { return inFloor[i] }))), main
}

type item struct {
	node int
	d    float64
}

type pq []item

func (h pq) Len() int { return len(h) }
func (h pq) Less(i, j int) bool {
	if h[i].d != h[j].d {
		return h[i].d < h[j].d
	}
	return h[i].node < h[j].node
}
func (h pq) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *pq) Push(x any)   { *h = append(*h, x.(item)) }
func (h *pq) Pop() any {
	old := *h
	it := old[len(old)-1]
	*h = old[:len(old)-1]
	return it
}

// dijkstra returns walking distances from the nearest of srcs and, per node, the next node towards it.
func (g *graph) dijkstra(srcs ...int) ([]float64, []int) {
	d := make([]float64, g.n())
	next := make([]int, g.n())
	for i := range d {
		d[i] = math.Inf(1)
		next[i] = -1
	}
	h := &pq{}
	for _, s := range srcs {
		d[s] = 0
		heap.Push(h, item{s, 0})
	}
	for h.Len() > 0 {
		it := heap.Pop(h).(item)
		if it.d > d[it.node] {
			continue
		}
		for _, e := range g.adj[it.node] {
			nd := it.d + e.w
			if nd < d[e.to]-1e-12 {
				d[e.to] = nd
				next[e.to] = it.node
				heap.Push(h, item{e.to, nd})
			}
		}
	}
	return d, next
}

// ---- placement ----

type placer struct {
	o      Options
	g      *graph
	nm     *scenescatter.NavMeshData
	los    *scenetemple.Sightlines
	cover  [][3]float64
	chokes [][3]float64
	vant   [][3]float64
	jitter []float64
	rng    *rand.Rand
	tol    float64

	centre  int
	dCentre []float64
	refs    []int // objective nodes, or the centre without objectives
	dRef    [][]float64
	nextRef [][]int
	dObj    []float64
	anchors []int
	dAnchor [][]float64
	nextAnc [][]int
	owner   []int

	reach   map[int]bool
	used    []bool
	markers []Marker
	nodes   []int
	// region is the navigation mesh region the markers stand on.
	region int
	notes  []string
}

func newPlacer(o Options, tact *scenelighting.TacticalAIData, nm *scenescatter.NavMeshData, los *scenetemple.Sightlines) *placer {
	p := &placer{o: o, nm: nm, los: los, reach: map[int]bool{}, tol: 0.5 + tact.CellSize}
	p.g, p.region = floorGraph(tact.Waypoints, nm, p.tol)
	for _, c := range tact.CoverPoints {
		p.cover = append(p.cover, c.Position)
	}
	for _, c := range tact.ChokePoints {
		p.chokes = append(p.chokes, c.Position)
	}
	for _, v := range tact.VantagePoints {
		p.vant = append(p.vant, v.Position)
	}
	p.rng = rand.New(rand.NewPCG(uint64(o.Seed), 0x6b696c6e7370776e))
	p.jitter = make([]float64, p.g.n())
	for i := range p.jitter {
		p.jitter[i] = p.rng.Float64()
	}
	p.used = make([]bool, p.g.n())
	return p
}

func (p *placer) run() {
	p.findCentre()
	p.placeObjectives()
	p.refs = nil
	for i, m := range p.markers {
		if m.Kind == KindObjective {
			p.refs = append(p.refs, p.nodes[i])
		}
	}
	if len(p.refs) == 0 {
		p.refs = []int{p.centre}
	}
	p.dObj = make([]float64, p.g.n())
	for _, r := range p.refs {
		d, next := p.g.dijkstra(r)
		p.dRef = append(p.dRef, d)
		p.nextRef = append(p.nextRef, next)
		for v := range d {
			p.dObj[v] += d[v] / float64(len(p.refs))
		}
	}
	p.chooseAnchors()
	target := 0.0
	for _, a := range p.anchors {
		target += p.dObj[a] / float64(len(p.anchors))
	}
	p.placeTeam(KindSpawn, p.o.SpawnsPerTeam, target)
	p.placeTeam(KindRespawn, p.o.RespawnsPerTeam, 0.8*target)
	p.placePickups()
}

// findCentre takes the middle of the walkable graph's diameter, so a centre objective sits as far from every end of the level as it can.
func (p *placer) findCentre() {
	g := p.g
	var cx, cz float64
	for _, q := range g.pos {
		cx += q[0] / float64(g.n())
		cz += q[2] / float64(g.n())
	}
	start := argmin(g.n(), func(v int) float64 { return math.Hypot(g.pos[v][0]-cx, g.pos[v][2]-cz) })
	d0, _ := g.dijkstra(start)
	a := argmin(g.n(), func(v int) float64 { return -d0[v] })
	da, _ := g.dijkstra(a)
	b := argmin(g.n(), func(v int) float64 { return -da[v] })
	db, _ := g.dijkstra(b)
	p.centre = argmin(g.n(), func(v int) float64 { return math.Max(da[v], db[v]) + 1e-6*math.Abs(da[v]-db[v]) })
	p.dCentre, _ = g.dijkstra(p.centre)
}

func (p *placer) reachable(v int) bool {
	if r, ok := p.reach[v]; ok {
		return r
	}
	a, b := p.g.pos[v], p.g.pos[p.centre]
	path := p.nm.FindPath(a, b)
	ok := path.Found && len(path.Waypoints) > 0 && dist3(path.Waypoints[0], a) <= p.tol && dist3(path.Waypoints[len(path.Waypoints)-1], b) <= p.tol
	p.reach[v] = ok
	return ok
}

func (p *placer) spaced(v int) bool {
	for _, m := range p.markers {
		if dist3(m.Position, p.g.pos[v]) < p.o.MinSpacing-1e-9 {
			return false
		}
	}
	return true
}

func (p *placer) eye(q [3]float64) [3]float64 { return [3]float64{q[0], q[1] + p.o.EyeHeight, q[2]} }

// sightlines counts the placed spawns and respawns of other teams that v sees.
func (p *placer) sightlines(v, team int) int {
	n := 0
	for _, m := range p.markers {
		if (m.Kind == KindSpawn || m.Kind == KindRespawn) && m.Team != team && p.los.Clear(p.eye(p.g.pos[v]), p.eye(m.Position)) {
			n++
		}
	}
	return n
}

func countWithin(pts [][3]float64, q [3]float64, r float64) int {
	n := 0
	for _, c := range pts {
		if dist3(c, q) <= r {
			n++
		}
	}
	return n
}

func (p *placer) add(v int, kind Kind, team, index int) {
	m := Marker{Kind: kind, Team: team, Index: index, Position: round3(p.g.pos[v]), Rotation: [4]float64{0, 0, 0, 1}}
	switch kind {
	case KindSpawn, KindRespawn:
		m.Name = fmt.Sprintf("socket_%s_t%d_%02d", kind, team, index)
		m.Yaw = round6(p.facing(v))
		m.Rotation = scenebiome.ArenaYawQuat(m.Yaw)
		m.CoverNearby = countWithin(p.cover, p.g.pos[v], 4)
	default:
		m.Name = fmt.Sprintf("socket_%s_%02d", kind, index)
	}
	p.used[v] = true
	p.markers = append(p.markers, m)
	p.nodes = append(p.nodes, v)
}

// facing is the yaw looking two waypoints along v's path to its nearest objective, or at the centre from the objective itself.
func (p *placer) facing(v int) float64 {
	best := 0
	for i := range p.dRef {
		if p.dRef[i][v] < p.dRef[best][v] {
			best = i
		}
	}
	t := v
	for k := 0; k < 2 && p.nextRef[best][t] >= 0; k++ {
		t = p.nextRef[best][t]
	}
	if t == v {
		t = p.centre
	}
	dx, dz := p.g.pos[t][0]-p.g.pos[v][0], p.g.pos[t][2]-p.g.pos[v][2]
	if math.Hypot(dx, dz) < 1e-9 {
		return 0
	}
	return math.Atan2(dx, dz)
}

// placeObjectives puts the first objective at the centre and spreads the rest over the central half of the level, preferring vantage points and keeping off choke points.
func (p *placer) placeObjectives() {
	if p.o.Objectives == 0 {
		return
	}
	ecc := 0.0
	for _, d := range p.dCentre {
		ecc = math.Max(ecc, d)
	}
	minObj := make([]float64, p.g.n())
	for c := range minObj {
		minObj[c] = math.Inf(1)
	}
	for k := 0; k < p.o.Objectives; k++ {
		radius := 0.5 * ecc
		var v int
		for {
			v = p.best(func(c int) (float64, bool) {
				if p.used[c] || !p.spaced(c) || p.dCentre[c] > radius {
					return 0, false
				}
				// An objective in a doorway or corridor neck would block the way through, so choke points cost 8 m: more than the walk into the next room.
				choke := 8 * float64(min(countWithin(p.chokes, p.g.pos[c], 2.5), 1))
				if k == 0 {
					return -p.dCentre[c] - choke, true
				}
				return minObj[c] + 2*float64(min(countWithin(p.vant, p.g.pos[c], 3), 1)) - choke + 0.05*p.jitter[c], true
			}, p.reachable)
			if v >= 0 || radius > ecc {
				break
			}
			radius = ecc + 1
		}
		if v < 0 {
			p.notes = append(p.notes, fmt.Sprintf("placed %d of %d objectives: no reachable candidate is %.3g m from the other markers", k, p.o.Objectives, p.o.MinSpacing))
			return
		}
		p.add(v, KindObjective, -1, k)
		d, _ := p.g.dijkstra(v)
		for c := range minObj {
			minObj[c] = math.Min(minObj[c], d[c])
		}
	}
}

// chooseAnchors picks one base per team: far out from the objectives, at the same distance from them and as far from each other as the walkable graph allows, the best of a fixed number of seeded trials.
func (p *placer) chooseAnchors() {
	n := p.g.n()
	maxD := 0.0
	for _, d := range p.dObj {
		if !math.IsInf(d, 0) {
			maxD = math.Max(maxD, d)
		}
	}
	var outer []int
	for v, d := range p.dObj {
		if d >= 0.6*maxD && !math.IsInf(d, 0) {
			outer = append(outer, v)
		}
	}
	if len(outer) == 0 {
		outer = make([]int, n)
		for i := range outer {
			outer[i] = i
		}
	}
	T := p.o.Teams
	if T == 1 {
		a := argmin(n, func(v int) float64 { return -p.dObj[v] - 0.05*p.jitter[v] })
		p.setAnchors([]int{a})
		return
	}
	bestScore := math.Inf(-1)
	var best []int
	cache := map[int][]float64{}
	distFrom := func(v int) []float64 {
		if d, ok := cache[v]; ok {
			return d
		}
		d, _ := p.g.dijkstra(v)
		cache[v] = d
		return d
	}
	for trial := 0; trial < 24; trial++ {
		anchors := []int{outer[p.rng.IntN(len(outer))]}
		for len(anchors) < T {
			ref := p.dObj[anchors[0]]
			next, nextScore := -1, math.Inf(-1)
			for _, c := range outer {
				if slices.Contains(anchors, c) {
					continue
				}
				sep := math.Inf(1)
				for _, a := range anchors {
					sep = math.Min(sep, distFrom(a)[c])
				}
				s := sep - 2*math.Abs(p.dObj[c]-ref)
				if s > nextScore {
					next, nextScore = c, s
				}
			}
			if next < 0 {
				break
			}
			anchors = append(anchors, next)
		}
		if len(anchors) < T {
			continue
		}
		sep := math.Inf(1)
		lo, hi := math.Inf(1), math.Inf(-1)
		for i, a := range anchors {
			lo, hi = math.Min(lo, p.dObj[a]), math.Max(hi, p.dObj[a])
			for _, b := range anchors[i+1:] {
				sep = math.Min(sep, distFrom(a)[b])
			}
		}
		if s := sep - 3*(hi-lo); s > bestScore+1e-9 {
			bestScore, best = s, anchors
		}
	}
	if best == nil {
		// Fewer outer candidates than teams: share the farthest one out.
		a := argmin(n, func(v int) float64 { return -p.dObj[v] })
		for range T {
			best = append(best, a)
		}
	}
	p.setAnchors(best)
}

func (p *placer) setAnchors(a []int) {
	p.anchors = a
	p.dAnchor, p.nextAnc = nil, nil
	for _, v := range a {
		d, next := p.g.dijkstra(v)
		p.dAnchor = append(p.dAnchor, d)
		p.nextAnc = append(p.nextAnc, next)
	}
	p.owner = make([]int, p.g.n())
	for v := range p.owner {
		p.owner[v] = 0
		for t := range a {
			if p.dAnchor[t][v] < p.dAnchor[p.owner[v]][v]-1e-9 {
				p.owner[v] = t
			}
		}
	}
}

// placeTeam places perTeam markers of kind for every team in turns, the team going first rotating each round, each near target walking distance from the objectives, in cover, off choke points and out of sight of the other teams' spawns.
func (p *placer) placeTeam(kind Kind, perTeam int, target float64) {
	T := p.o.Teams
	placed := make([]int, T)
	for r := 0; r < perTeam; r++ {
		for k := 0; k < T; k++ {
			t := (r + k) % T
			if p.pickTeam(kind, t, placed[t], target) {
				placed[t]++
			}
		}
	}
	for t, n := range placed {
		if n < perTeam {
			p.notes = append(p.notes, fmt.Sprintf("team %d: placed %d of %d %ss: no reachable candidate in its part of the level is %.3g m from the other markers", t, n, perTeam, kind, p.o.MinSpacing))
		}
	}
}

func (p *placer) pickTeam(kind Kind, t, index int, target float64) bool {
	type cand struct {
		v int
		s float64
	}
	var cands []cand
	for v := range p.g.n() {
		if p.used[v] || p.owner[v] != t || math.IsInf(p.dObj[v], 0) || !p.spaced(v) {
			continue
		}
		s := -math.Abs(p.dObj[v]-target) - 0.25*p.dAnchor[t][v]
		s += 0.75 * float64(min(countWithin(p.cover, p.g.pos[v], 4), 3))
		if countWithin(p.chokes, p.g.pos[v], 2.5) > 0 {
			s -= 2
		}
		s += 0.05 * p.jitter[v]
		cands = append(cands, cand{v, s})
	}
	slices.SortStableFunc(cands, func(a, b cand) int {
		if c := cmp.Compare(b.s, a.s); c != 0 {
			return c
		}
		return cmp.Compare(a.v, b.v)
	})
	// Where every candidate is in view, as across an open arena, each sightline costs as much as 2 m off the target distance, so the teams stay balanced. A candidate out of sight wins outright only within half the balance tolerance of the target distance, so hiding never costs the balance.
	band := 0.5 * p.o.Tolerance * target
	fallback, fallbackSeen, fallbackScore := -1, 0, math.Inf(-1)
	for _, c := range cands {
		if !p.reachable(c.v) {
			continue
		}
		seen := p.sightlines(c.v, t)
		if seen == 0 && math.Abs(p.dObj[c.v]-target) <= band+1e-9 {
			p.add(c.v, kind, t, index)
			return true
		}
		if s := c.s - 2*float64(seen); s > fallbackScore {
			fallback, fallbackSeen, fallbackScore = c.v, seen, s
		}
	}
	if fallback < 0 {
		return false
	}
	p.add(fallback, kind, t, index)
	if fallbackSeen > 0 {
		p.notes = append(p.notes, fmt.Sprintf("%s: every candidate left for team %d sees another team's spawn; this one sees %d", p.markers[len(p.markers)-1].Name, t, fallbackSeen))
	}
	return true
}

// placePickups spreads pickups along the main routes (each spawn to each objective and base to base), first away from the spawns, then away from each other.
func (p *placer) placePickups() {
	if p.o.Pickups == 0 {
		return
	}
	traffic := make([]int, p.g.n())
	walk := func(from int, next []int) {
		for v, k := from, 0; v >= 0 && k <= p.g.n(); v, k = next[v], k+1 {
			traffic[v]++
		}
	}
	var spawnNodes []int
	for i, m := range p.markers {
		if m.Kind == KindSpawn {
			spawnNodes = append(spawnNodes, p.nodes[i])
			for _, next := range p.nextRef {
				walk(p.nodes[i], next)
			}
		}
	}
	for i := range p.anchors {
		for j := i + 1; j < len(p.anchors); j++ {
			if p.anchors[i] != p.anchors[j] {
				walk(p.anchors[j], p.nextAnc[i])
			}
		}
	}
	maxT := 1
	onRoute := 0
	for _, n := range traffic {
		maxT = max(maxT, n)
		if n > 0 {
			onRoute++
		}
	}
	spread := make([]float64, p.g.n())
	if len(spawnNodes) > 0 {
		spread, _ = p.g.dijkstra(spawnNodes...)
	} else {
		copy(spread, p.dCentre)
	}
	scale := math.Max(p.o.MinSpacing, 1)
	for k := 0; k < p.o.Pickups; k++ {
		pick := func(routeOnly bool) int {
			return p.best(func(c int) (float64, bool) {
				if p.used[c] || (routeOnly && traffic[c] == 0) || math.IsInf(spread[c], 0) || !p.spaced(c) {
					return 0, false
				}
				return spread[c] + scale*float64(traffic[c])/float64(maxT) + 0.05*p.jitter[c], true
			}, p.reachable)
		}
		v := pick(onRoute > 0)
		if v < 0 {
			v = pick(false)
		}
		if v < 0 {
			p.notes = append(p.notes, fmt.Sprintf("placed %d of %d pickups: no reachable candidate is %.3g m from the other markers", k, p.o.Pickups, p.o.MinSpacing))
			return
		}
		p.add(v, KindPickup, -1, k)
		m := &p.markers[len(p.markers)-1]
		m.PickupKind = scenebiome.ArenaPickupKinds[k%len(scenebiome.ArenaPickupKinds)]
		m.RouteTraffic = traffic[v]
		d, _ := p.g.dijkstra(v)
		for c := range spread {
			spread[c] = math.Min(spread[c], d[c])
		}
	}
}

// best returns the eligible node of highest score that passes ok, ties to the lower node, or -1.
func (p *placer) best(score func(int) (float64, bool), ok func(int) bool) int {
	type cand struct {
		v int
		s float64
	}
	var cands []cand
	for v := range p.g.n() {
		if s, e := score(v); e {
			cands = append(cands, cand{v, s})
		}
	}
	slices.SortStableFunc(cands, func(a, b cand) int {
		if c := cmp.Compare(b.s, a.s); c != 0 {
			return c
		}
		return cmp.Compare(a.v, b.v)
	})
	for _, c := range cands {
		if ok(c.v) {
			return c.v
		}
	}
	return -1
}

func (p *placer) result() *Result {
	res := &Result{
		Version:    Version,
		Coordinate: "gltf-yup-rh",
		Seed:       p.o.Seed,
		Teams:      p.o.Teams,
		MinSpacing: p.o.MinSpacing,
		EyeHeight:  p.o.EyeHeight,
		Tolerance:  p.o.Tolerance,
		Centre:     round3(p.g.pos[p.centre]),
		Candidates: p.g.n(),
		Notes:      p.notes,
	}
	order := make([]int, len(p.markers))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		ma, mb := p.markers[a], p.markers[b]
		if c := cmp.Compare(kindOrder[ma.Kind], kindOrder[mb.Kind]); c != 0 {
			return c
		}
		if c := cmp.Compare(ma.Team, mb.Team); c != 0 {
			return c
		}
		return cmp.Compare(ma.Index, mb.Index)
	})
	for _, i := range order {
		m := p.markers[i]
		v := p.nodes[i]
		if m.Kind == KindObjective {
			m.PathToObjective = round6(p.dCentre[v])
		} else {
			m.PathToObjective = round6(p.dObj[v])
		}
		res.Markers = append(res.Markers, m)
	}
	res.Checks = p.checks(res)
	return res
}

func (p *placer) checks(res *Result) Checks {
	c := Checks{MinSpawnSpacing: -1, MinMarkerSpacing: -1}
	isSpawn := func(m Marker) bool { return m.Kind == KindSpawn || m.Kind == KindRespawn }
	for i, a := range p.markers {
		if !p.reachable(p.nodes[i]) {
			c.Unreachable++
		}
		for _, b := range p.markers[i+1:] {
			d := dist3(a.Position, b.Position)
			if c.MinMarkerSpacing < 0 || d < c.MinMarkerSpacing {
				c.MinMarkerSpacing = d
			}
			if isSpawn(a) && isSpawn(b) {
				if c.MinSpawnSpacing < 0 || d < c.MinSpawnSpacing {
					c.MinSpawnSpacing = d
				}
				if a.Team != b.Team && p.los.Clear(p.eye(a.Position), p.eye(b.Position)) {
					c.EnemySightlines++
				}
			}
		}
	}
	c.MinSpawnSpacing = round6(max(c.MinSpawnSpacing, 0))
	c.MinMarkerSpacing = round6(max(c.MinMarkerSpacing, 0))
	hi, lo := math.Inf(-1), math.Inf(1)
	for t := range p.o.Teams {
		b := TeamBalance{Team: t, MinPathToObjective: math.Inf(1)}
		sum := 0.0
		for _, m := range res.Markers {
			if m.Team != t || !isSpawn(m) {
				continue
			}
			if m.Kind == KindRespawn {
				b.Respawns++
				continue
			}
			b.Spawns++
			sum += m.PathToObjective
			b.MinPathToObjective = math.Min(b.MinPathToObjective, m.PathToObjective)
			b.MaxPathToObjective = math.Max(b.MaxPathToObjective, m.PathToObjective)
		}
		if b.Spawns > 0 {
			b.MeanPathToObjective = round6(sum / float64(b.Spawns))
			hi, lo = math.Max(hi, b.MeanPathToObjective), math.Min(lo, b.MeanPathToObjective)
		} else {
			b.MinPathToObjective = 0
			lo = 0
		}
		res.Balance = append(res.Balance, b)
	}
	if hi > 0 {
		c.BalanceSpread = round6((hi - lo) / hi)
	}
	c.Balanced = c.BalanceSpread <= p.o.Tolerance+1e-9
	if !c.Balanced {
		p.notes = append(p.notes, fmt.Sprintf("the teams' mean spawn distances to the objectives differ by %.1f%%, over the %.1f%% tolerance", 100*c.BalanceSpread, 100*p.o.Tolerance))
		res.Notes = p.notes
	}
	return c
}

// ---- helpers ----

func argmin(n int, f func(int) float64) int {
	best, bestV := 0, math.Inf(1)
	for i := range n {
		if v := f(i); v < bestV {
			best, bestV = i, v
		}
	}
	return best
}

func dist3(a, b [3]float64) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

func round6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func round3(v [3]float64) [3]float64 { return [3]float64{round6(v[0]), round6(v[1]), round6(v[2])} }
