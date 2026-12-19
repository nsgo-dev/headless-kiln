package soundscape

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/acoustics"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

const (
	// KindRoom is a room's bed, KindOutdoor the bed of a level without enclosed rooms and KindSource a rule's point emitter.
	KindRoom    = "room"
	KindOutdoor = "outdoor"
	KindSource  = "source"
	// BedCategory is the category of every bed.
	BedCategory = "ambience"
	// PointWeight is the weight, in square metres of source surface, of an object a rule matches that has no triangles, such as a light or an empty.
	PointWeight = 1.0
	// cellsPerSpacing splits a rule's spacing into the edges of the cubes its sources are gathered in.
	cellsPerSpacing = 2
	// piecesPerSpacing splits a triangle into pieces no wider than a quarter of its rule's spacing, so a long surface spreads over the cells it crosses.
	piecesPerSpacing = 4
	// closeTol keeps emitters exactly spacing apart from folding together over rounding.
	closeTol = 1 - 1e-9
	// maxSubdiv caps the subdivisions of one triangle's edge.
	maxSubdiv = 32
)

// Object is one object of the scene a rule may match by id or name, at its world position.
type Object struct {
	ID       string
	Name     string
	Position [3]float64
}

// Input is what Place reads: the scene's triangles with their objects and materials, its objects, and its acoustic rooms.
type Input struct {
	Mesh    scenescatter.NavMeshInput
	Objects []Object
	// Skip holds the objects an earlier soundscape wrote, whose triangles and positions are left out.
	Skip  map[string]bool
	Level *acoustics.Level
}

// Emitter is one placed sound emitter. Positions are metres in glTF's axes.
type Emitter struct {
	ID       string     `json:"id"`
	Kind     string     `json:"kind"`
	Rule     string     `json:"rule,omitempty"`
	Category string     `json:"category"`
	Sound    string     `json:"sound"`
	Position [3]float64 `json:"position"`
	Near     float64    `json:"near"`
	Far      float64    `json:"far"`
	Volume   float64    `json:"volume"`
	Bus      string     `json:"bus,omitempty"`
	// Room is the acoustic room of a room bed, Size its bed size and RoomVolume its volume in cubic metres.
	Room       *int    `json:"room,omitempty"`
	Size       string  `json:"size,omitempty"`
	RoomVolume float64 `json:"roomVolume,omitempty"`
	// Weight is the area in square metres of the source surfaces a source emitter stands for, each matched object without triangles counting PointWeight.
	Weight float64 `json:"weight,omitempty"`
	// Sources are the objects whose surfaces or positions the emitter stands for.
	Sources []string `json:"sources,omitempty"`
}

// RuleReport is what one rule found.
type RuleReport struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	// Objects are the objects it matched by name or whose triangles it matched by material or surface, Materials the materials it matched by name or surface.
	Objects   []string `json:"objects"`
	Materials []string `json:"materials"`
	Area      float64  `json:"area"`
	Points    int      `json:"points"`
	Emitters  int      `json:"emitters"`
	// Dropped counts the emitters over the rule's max that were left out.
	Dropped int `json:"dropped"`
}

// Result is a level's soundscape.
type Result struct {
	// Enclosed is false when the level has no enclosed rooms, as outdoors.
	Enclosed bool         `json:"enclosed"`
	Rooms    int          `json:"rooms"`
	Emitters []Emitter    `json:"emitters"`
	Rules    []RuleReport `json:"rules"`
}

// ObjectsOf lists the objects of a loaded scene in document order with their world positions, and the objects an earlier soundscape wrote: those tagged Group and their descendants.
func ObjectsOf(sc *sceneclothedit1.Scene) ([]Object, map[string]bool) {
	skip := map[string]bool{}
	names := map[string]string{}
	if sc.Doc != nil {
		for li := range sc.Doc.Layers {
			sceneformat.WalkObjects(sc.Doc.Layers[li].Objects, func(o, parent *sceneformat.ObjectDoc) bool {
				names[o.ID] = o.Name
				if slices.Contains(o.Groups, Group) || (parent != nil && skip[parent.ID]) {
					skip[o.ID] = true
				}
				return true
			})
		}
	}
	if sc.Built == nil {
		return nil, skip
	}
	order := sc.Order
	if len(order) == 0 {
		for id := range sc.Built.Objects {
			order = append(order, id)
		}
		slices.Sort(order)
	}
	var out []Object
	for _, id := range order {
		n := sc.Built.Objects[id]
		if n == nil || skip[id] {
			continue
		}
		p := n.WorldTransform().Pos
		out = append(out, Object{ID: id, Name: names[id], Position: [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}})
	}
	return out, skip
}

// cell accumulates the source surface of one rule in one cube.
type cell struct {
	key     [3]int64
	weight  float64
	sum     [3]float64
	sources map[string]bool
}

func (c *cell) add(p [3]float64, w float64, src string) {
	c.weight += w
	for k := range 3 {
		c.sum[k] += p[k] * w
	}
	c.sources[src] = true
}

func (c *cell) center() [3]float64 {
	return [3]float64{c.sum[0] / c.weight, c.sum[1] / c.weight, c.sum[2] / c.weight}
}

// Place lays out the soundscape: a bed per acoustic room, or one for an open level, and each rule's emitters over the sources it matches.
func Place(in Input, rules *Rules) *Result {
	res := &Result{Emitters: []Emitter{}, Rules: []RuleReport{}}
	if in.Level != nil {
		res.Enclosed = in.Level.Enclosed
		res.Rooms = len(in.Level.Rooms)
		res.Emitters = append(res.Emitters, beds(in, rules.Beds)...)
	}

	names := map[string]string{}
	hasTris := map[string]bool{}
	for _, o := range in.Objects {
		names[o.ID] = o.Name
	}
	for _, id := range in.Mesh.TriObject {
		hasTris[id] = true
	}
	surfaces := make([]string, len(in.Mesh.Materials))
	for i, m := range in.Mesh.Materials {
		surfaces[i] = strings.ToLower(m.Surface)
		if surfaces[i] == "" {
			surfaces[i] = authorglb.InferSurface(m.Name)
		}
	}

	type pair struct {
		object   string
		material int
	}
	ruleOf := map[pair]int{}
	match := func(obj string, mat int) int {
		k := pair{obj, mat}
		if r, ok := ruleOf[k]; ok {
			return r
		}
		r := -1
		for i := range rules.Sources {
			s := &rules.Sources[i]
			if globMatch(s.Objects, obj, names[obj]) != "" ||
				(mat >= 0 && (globMatch(s.Materials, in.Mesh.Materials[mat].Name) != "" || slices.Contains(s.Surfaces, surfaces[mat]))) {
				r = i
				break
			}
		}
		ruleOf[k] = r
		return r
	}

	cells := make([]map[[3]int64]*cell, len(rules.Sources))
	objects := make([]map[string]bool, len(rules.Sources))
	materials := make([]map[string]bool, len(rules.Sources))
	reports := make([]RuleReport, len(rules.Sources))
	for i, s := range rules.Sources {
		cells[i], objects[i], materials[i] = map[[3]int64]*cell{}, map[string]bool{}, map[string]bool{}
		reports[i] = RuleReport{Name: s.Name, Category: s.Category, Objects: []string{}, Materials: []string{}}
	}
	addPoint := func(ri int, p [3]float64, w float64, src string) {
		sp := rules.Sources[ri].Spacing / cellsPerSpacing
		key := [3]int64{int64(math.Floor(p[0] / sp)), int64(math.Floor(p[1] / sp)), int64(math.Floor(p[2] / sp))}
		c := cells[ri][key]
		if c == nil {
			c = &cell{key: key, sources: map[string]bool{}}
			cells[ri][key] = c
		}
		c.add(p, w, src)
	}

	for ti, t := range in.Mesh.Tris {
		obj := in.Mesh.TriObject[ti]
		if in.Skip[obj] {
			continue
		}
		mat := in.Mesh.TriMaterial[ti]
		ri := match(obj, mat)
		if ri < 0 {
			continue
		}
		area := triArea(t)
		if !(area > 0) {
			continue
		}
		objects[ri][obj] = true
		materials[ri][in.Mesh.Materials[mat].Name] = true
		reports[ri].Area += area
		piece := rules.Sources[ri].Spacing / piecesPerSpacing
		edge := math.Max(dist(t[0], t[1]), math.Max(dist(t[1], t[2]), dist(t[2], t[0])))
		m := min(max(int(math.Ceil(edge/piece)), 1), maxSubdiv)
		sub := area / float64(m*m)
		at := func(i, j int) [3]float64 {
			u, v := float64(i)/float64(m), float64(j)/float64(m)
			var p [3]float64
			for k := range 3 {
				p[k] = t[0][k] + u*(t[1][k]-t[0][k]) + v*(t[2][k]-t[0][k])
			}
			return p
		}
		centroid := func(a, b, c [3]float64) [3]float64 {
			return [3]float64{(a[0] + b[0] + c[0]) / 3, (a[1] + b[1] + c[1]) / 3, (a[2] + b[2] + c[2]) / 3}
		}
		for i := range m {
			for j := 0; i+j < m; j++ {
				addPoint(ri, centroid(at(i, j), at(i+1, j), at(i, j+1)), sub, obj)
				if i+j < m-1 {
					addPoint(ri, centroid(at(i+1, j), at(i+1, j+1), at(i, j+1)), sub, obj)
				}
			}
		}
	}
	for _, o := range in.Objects {
		if hasTris[o.ID] || in.Skip[o.ID] {
			continue
		}
		ri := match(o.ID, -1)
		if ri < 0 {
			continue
		}
		objects[ri][o.ID] = true
		reports[ri].Points++
		addPoint(ri, o.Position, PointWeight, o.ID)
	}

	for ri := range rules.Sources {
		s := &rules.Sources[ri]
		seeds := cluster(cells[ri], s.Spacing)
		rep := &reports[ri]
		if s.Max > 0 && len(seeds) > s.Max {
			rep.Dropped = len(seeds) - s.Max
			seeds = seeds[:s.Max]
		}
		rep.Emitters = len(seeds)
		rep.Area = round4(rep.Area)
		rep.Objects = sortedKeys(objects[ri])
		rep.Materials = sortedKeys(materials[ri])
		for i, c := range seeds {
			res.Emitters = append(res.Emitters, Emitter{
				ID: "soundscape_" + s.Name + "_" + strconv.Itoa(i+1), Kind: KindSource, Rule: s.Name, Category: s.Category, Sound: s.Sound,
				Position: round4v(c.center()), Near: s.Near, Far: s.Far, Volume: s.Volume, Bus: s.Bus,
				Weight: round4(c.weight), Sources: sortedKeys(c.sources),
			})
		}
		res.Rules = append(res.Rules, *rep)
	}
	return res
}

// cluster turns a rule's cells into emitters at least spacing apart: a sweep over the cells in key order keeps each one at least spacing from those kept before it, every cell joins its nearest kept one, and each emitter moves to the weighted centre of its cells unless that brings it closer than spacing to another.
func cluster(cells map[[3]int64]*cell, spacing float64) []*cell {
	list := make([]*cell, 0, len(cells))
	for _, c := range cells {
		list = append(list, c)
	}
	if len(list) == 0 {
		return nil
	}
	slices.SortFunc(list, byWeight)
	pos := make([][3]float64, len(list))
	for i, c := range list {
		pos[i] = c.center()
	}
	limit := spacing * closeTol
	// Sweep the cells in key order, so a long source gets emitters every spacing from one end.
	sweep := make([]int, len(list))
	for i := range sweep {
		sweep[i] = i
	}
	slices.SortFunc(sweep, func(a, b int) int {
		for k := range 3 {
			if c := cmp.Compare(list[a].key[k], list[b].key[k]); c != 0 {
				return c
			}
		}
		return 0
	})
	var picked []int
	for _, i := range sweep {
		if !slices.ContainsFunc(picked, func(p int) bool { return dist(pos[i], pos[p]) < limit }) {
			picked = append(picked, i)
		}
	}

	anchors := make([][3]float64, len(picked))
	groups := make([]*cell, len(picked))
	for j, p := range picked {
		anchors[j] = pos[p]
		groups[j] = &cell{key: list[p].key, sources: map[string]bool{}}
	}
	for i, c := range list {
		nj, nd := 0, math.Inf(1)
		for j, a := range anchors {
			if d := dist(pos[i], a); d < nd {
				nj, nd = j, d
			}
		}
		g := groups[nj]
		g.weight += c.weight
		for k := range 3 {
			g.sum[k] += c.sum[k]
		}
		for s := range c.sources {
			g.sources[s] = true
		}
	}
	for j, g := range groups {
		ctr := g.center()
		ok := true
		for k, a := range anchors {
			if k != j && dist(ctr, a) < limit {
				ok = false
				break
			}
		}
		if ok {
			anchors[j] = ctr
		}
		for k := range 3 {
			g.sum[k] = anchors[j][k] * g.weight
		}
	}
	slices.SortFunc(groups, byWeight)
	return groups
}

// byWeight orders cells heaviest first, then by their keys.
func byWeight(a, b *cell) int {
	if c := cmp.Compare(b.weight, a.weight); c != 0 {
		return c
	}
	for k := range 3 {
		if c := cmp.Compare(a.key[k], b.key[k]); c != 0 {
			return c
		}
	}
	return 0
}

// beds places a bed at the centre of each acoustic room, sized by its volume, reaching full volume within half the room's narrower horizontal extent and falling silent Margin beyond its corners; an open level gets one Outdoor bed over all its triangles.
func beds(in Input, b Beds) []Emitter {
	var out []Emitter
	for _, r := range in.Level.Rooms {
		size := b.SizeFor(r.Volume)
		if size == nil {
			continue
		}
		ext := [3]float64{r.Bounds.Max[0] - r.Bounds.Min[0], r.Bounds.Max[1] - r.Bounds.Min[1], r.Bounds.Max[2] - r.Bounds.Min[2]}
		far := 0.5*math.Sqrt(ext[0]*ext[0]+ext[1]*ext[1]+ext[2]*ext[2]) + b.Margin
		near := math.Min(math.Min(ext[0], ext[2])/2, far)
		id := r.ID
		out = append(out, Emitter{
			ID: "soundscape_room_" + strconv.Itoa(r.ID), Kind: KindRoom, Category: BedCategory, Sound: size.Sound,
			Position: round4v(r.Center), Near: round4(near), Far: round4(far), Volume: b.Volume, Bus: b.Bus,
			Room: &id, Size: size.Size, RoomVolume: r.Volume,
		})
	}
	if len(in.Level.Rooms) > 0 || b.Outdoor == "" {
		return out
	}
	var lo, hi [3]float64
	has := false
	for ti, t := range in.Mesh.Tris {
		if in.Skip[in.Mesh.TriObject[ti]] {
			continue
		}
		for _, p := range t {
			if !has {
				lo, hi, has = p, p, true
			}
			for k := range 3 {
				lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
			}
		}
	}
	if !has {
		return out
	}
	half := 0.5 * dist(lo, hi)
	out = append(out, Emitter{
		ID: "soundscape_outdoor", Kind: KindOutdoor, Category: BedCategory, Sound: b.Outdoor,
		Position: round4v([3]float64{(lo[0] + hi[0]) / 2, (lo[1] + hi[1]) / 2, (lo[2] + hi[2]) / 2}),
		Near:     round4(half), Far: round4(half + b.Margin), Volume: b.Volume, Bus: b.Bus,
	})
	return out
}

func triArea(t [3][3]float64) float64 {
	e1 := [3]float64{t[1][0] - t[0][0], t[1][1] - t[0][1], t[1][2] - t[0][2]}
	e2 := [3]float64{t[2][0] - t[0][0], t[2][1] - t[0][1], t[2][2] - t[0][2]}
	c := [3]float64{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
	return math.Sqrt(c[0]*c[0]+c[1]*c[1]+c[2]*c[2]) / 2
}

func dist(a, b [3]float64) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

func round4(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}

func round4v(v [3]float64) [3]float64 { return [3]float64{round4(v[0]), round4(v[1]), round4(v[2])} }

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
