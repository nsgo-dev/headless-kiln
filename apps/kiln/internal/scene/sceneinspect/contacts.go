package sceneinspect

import (
	"fmt"
	"math"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// PlacedOnPurpose is the group that says an object floats, sinks, stands in a wall or cuts into another on purpose, so that kiln check leaves its contacts alone.
const PlacedOnPurpose = "placed-on-purpose"

const (
	// attachedGap is how close, in metres, an object's surface must be to another's beside or above it to hang from it, as a picture from a wall.
	attachedGap = 0.02
	// hoverReach is how far under an object that stands at y=0 a floor may lie before y=0 itself counts as what it stands on.
	hoverReach = 0.5
	// throughShare is the least share of an object's outline in the plane of a floor or wall that must lie on it for the object to pass through it. A window in its opening is mostly over the hole.
	throughShare = 0.5
	// wallHeight and wallArea are the least height and area of an upright face that counts as a wall, and wallDepth is the most its two sides may be apart.
	wallHeight, wallArea, wallDepth = 1.2, 1.0, 0.6
	// landscapeSize is how large, in metres from corner to corner, a thing is a piece of the landscape, such as a tile of a planet, that others may cut into.
	landscapeSize = 100
)

// Words in an object's id or its model's file name that say why it may lack contact, or overlap what it stands on or in.
var (
	airborneWords = wordSet("air balloon bat bee bird blimp bubble bullet butterfly cloud coin comet crow dove dragon drone dust eagle effect ember explosion fire firefly fish flame float floating fly flying fog fx gem ghost glow god gull halo hawk hologram hover hovering icon insect kite label leaf leaves light lightning logo meteor mist moon moth orb owl parrot particle petal pickup planet plane plasma portal projectile rain raven ray satellite seagull ship shuttle sky smoke snow snowflake spaceship spark sparkle spirit splash star steam sun text title ufo vfx wasp water waypoint")
	plantedWords  = wordSet("anchor arch archway bamboo barrier beam boat boulder bridge buoy bush cable cactus castle cave ceiling cliff crater column coral crop crystal debris dock door drain fence fern flag floor flower forest foundation gate gazebo grass grave gravestone ground hedge hill house hut iceberg island ivy jetty kelp lake lamppost ledge lighthouse log mound mountain mushroom palm path peg picket pier pile pillar pine pipe plant pit pole pond pool post rail railing reed rib river road rock root rubble ruin sail sand sapling ship shrub sign signpost snow spike stair stake stalagmite stalk stone street streetlight stump surface sword terrain thorn tombstone tower tree trench trunk tunnel twig vine wall water weed well wreck")
	builtInWords  = wordSet("alcove arch archway awning balcony banner baseboard beam bracket cable ceiling chimney column conduit cornice curtain door doorframe doorway drain duct fence fireplace flag floor frame gate girder grate grille ground hatch hearth house joist lintel moulding niche opening outlet pillar pipe plug pole porthole post rafter rail railing road roof room scaffold sconce shell shutter sign skylight socket spout stair support switch tap terrain torch tree truss vent vine wall window wire")
	liquidWords   = wordSet("acid cloud fog foliage grass lake lava liquid magma mist mud ocean pond pool puddle quicksand river sand sea slime smoke snow swamp water")
)

func wordSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// placed is what a scene places as one thing: an object with a model, everything under it included, or a group of built-in shapes.
type placed struct {
	oi    *scenescatter.ObjInfo
	draws []int
	*solid
	words []string
	model bool
	// onPurpose is whether the scene says its contacts are meant, or moves it: by a cutscene, or as a body that falls or is driven.
	onPurpose bool
}

func (p *placed) is(words map[string]bool) bool {
	return slices.ContainsFunc(p.words, func(w string) bool { return words[w] })
}

// tolerance is how far over a surface an object may stand before anyone sees a gap: a fiftieth of its size, from 5 mm to 2 cm.
func (p *placed) tolerance() float32 {
	return min(max(p.box.Size().Len()/50, .005), attachedGap)
}

func (p *placed) height() float32 { return p.box.Max.Y - p.box.Min.Y }

func (p *placed) footprint() float32 { s := p.box.Size(); return s.X * s.Z }

// nameWords splits the names of oi and its model into lower-case words without a plural's s.
func nameWords(oi *scenescatter.ObjInfo) (words []string) {
	stem := path.Base(strings.ReplaceAll(oi.Doc.Model, "\\", "/"))
	stem, _, _ = strings.Cut(stem, ".")
	for _, name := range []string{oi.Id, stem, oi.Doc.ModelNode} {
		var word []rune
		flush := func() {
			if w := string(word); w != "" {
				words = append(words, w)
				if s := strings.TrimSuffix(w, "s"); s != w {
					words = append(words, s, strings.TrimSuffix(s, "e"))
				}
			}
			word = word[:0]
		}
		lower := false
		for _, r := range name {
			if !unicode.IsLetter(r) {
				flush()
				lower = false
				continue
			}
			if lower && unicode.IsUpper(r) {
				flush()
			}
			lower = unicode.IsLower(r)
			word = append(word, unicode.ToLower(r))
		}
		flush()
	}
	return words
}

// placedThings lists what the scene places, in document order. A model inside a room, a model with a floor and air above it, is a thing of its own; one under any other model, such as a sword under a knight, belongs to that.
func (in *Inspector) placedThings() []*placed {
	children := map[*scenescatter.ObjInfo][]*scenescatter.ObjInfo{}
	models := map[*scenescatter.ObjInfo]bool{} // draws a model, itself or below
	for i := len(in.objs) - 1; i >= 0; i-- {
		oi := in.objs[i]
		if len(oi.Draws) > 0 && (oi.Doc.Model != "" || oi.Doc.GridMap != "" || oi.Doc.Terrain != "") {
			models[oi] = true
		}
		if oi.Parent != nil {
			children[oi.Parent] = append(children[oi.Parent], oi)
			models[oi.Parent] = models[oi.Parent] || models[oi]
		}
	}
	var out []*placed
	add := func(oi *scenescatter.ObjInfo, draws []int, model bool) *placed {
		ds := make([]*scenemodel.Drawable, len(draws))
		for i, d := range draws {
			ds[i] = in.draws[d].D
		}
		p := &placed{oi: oi, draws: draws, solid: newSolid(ds), words: nameWords(oi), model: model}
		for o := oi; o != nil; o = o.Parent {
			p.onPurpose = p.onPurpose || slices.Contains(o.Doc.Groups, PlacedOnPurpose) || movingBody(o.Doc) || in.o.AnimatedBy != nil && len(in.o.AnimatedBy(o.Id)) > 0
		}
		return p
	}
	var visit func(oi *scenescatter.ObjInfo)
	visit = func(oi *scenescatter.ObjInfo) {
		if len(oi.SubDraws) == 0 {
			return
		}
		below := slices.ContainsFunc(children[oi], func(c *scenescatter.ObjInfo) bool { return models[c] })
		own := oi.Doc.Model != "" && len(oi.Draws) > 0
		draws := oi.SubDraws
		if below {
			p := (*placed)(nil)
			if len(oi.Draws) > 0 {
				p = add(oi, oi.Draws, own)
			}
			if !own || p.room() {
				if p != nil && len(p.tris) > 0 {
					out = append(out, p)
				}
				for _, c := range slices.Backward(children[oi]) {
					visit(c)
				}
				return
			}
		}
		if p := add(oi, draws, own || below); len(p.tris) > 0 {
			out = append(out, p)
		}
	}
	for _, oi := range in.objs {
		if oi.Parent == nil {
			visit(oi)
		}
	}
	return out
}

// movingBody reports whether doc is a 3D physics body that does not stay where the scene puts it.
func movingBody(doc *sceneformat.ObjectDoc) bool {
	raw, ok := doc.Components["body3d"]
	if !ok {
		return false
	}
	body, _ := raw.(map[string]any)
	kind, _ := body["kind"].(string)
	return kind != "static" && kind != "trigger"
}

// room reports whether p is a place to put things in: at least 3 m² of ground, most of it a level floor at its bottom.
func (p *placed) room() bool {
	if p.footprint() < 3 {
		return false
	}
	level, _ := p.faces()
	return slices.ContainsFunc(level, func(f *flatFace) bool {
		return f.d <= p.box.Min.Y+max(.2*p.height(), .05) && (f.max.X-f.min.X)*(f.max.Z-f.min.Z) >= .6*p.footprint() && f.area >= .4*p.footprint()
	})
}

// contacts finds the things that float, that are sunk into the floor, that stand in a wall and that cut into one another, by the distance between their surfaces, so that the walls of a room around them hide nothing. Islands of whole things, and of parts of models, it judges itself; floating looks at the rest: the parts of a group of shapes.
func (in *Inspector) contacts() {
	things := in.placedThings()
	of := make([]*placed, len(in.draws))
	for _, p := range things {
		for _, d := range p.draws {
			of[d] = p
		}
	}
	reported := in.floating(func(island []int) bool {
		for _, i := range island {
			if p := of[i]; p == nil || !p.model && slices.ContainsFunc(p.draws, func(d int) bool { return !slices.Contains(island, d) }) {
				return false
			}
		}
		return true
	})
	raised := map[*placed]float32{} // the way up for those sunk into a floor
	for i, p := range things {
		if p.onPurpose || !p.model && len(p.draws) < 3 {
			continue
		}
		if move, on, ok := in.sunk(things, i); ok && !assembled(things, i, on) {
			raised[p] = move.Y
			in.addMove(p, move, diag.CodeSunkPart,
				fmt.Sprintf("%q is sunk %s m into %q", p.oi.Id, metres(move.Y), on.oi.Id), "raise")
		}
	}
	for _, group := range in.adrift(things) {
		// What stood on a table before it sank is right again once the table is.
		if up := raised[group.toward]; group.below && up > 0 {
			if group.move.Y += up; group.move.Y > -attachedGap {
				continue
			}
		}
		if !slices.ContainsFunc(group.things, func(p *placed) bool {
			return slices.ContainsFunc(p.draws, func(d int) bool { return reported[d] })
		}) {
			in.reportAdrift(group)
		}
	}
	for i, p := range things {
		if p.onPurpose || !p.model && len(p.draws) < 3 {
			continue
		}
		if move, wall, ok := in.inWall(things, i); ok && !assembled(things, i, wall) {
			in.addMove(p, move, diag.CodeInWall,
				fmt.Sprintf("%q stands %s m in a wall of %q", p.oi.Id, metres(move.Len()), wall.oi.Id), "move")
		}
	}
	in.overlaps(things)
}

// assembled reports whether things[i] is a part of a body put together of several models, such as a shin on a knee: whether it passes into another thing of its group, other than what it is found in, without either standing on the other.
func assembled(things []*placed, i int, in *placed) bool {
	p := things[i]
	above := map[*scenescatter.ObjInfo]bool{}
	for o := p.oi.Parent; o != nil; o = o.Parent {
		above[o] = true
	}
	for j, o := range things {
		if j == i || o == in || o.height() < .05 || boxGap(p.box, o.box) > 0 {
			continue
		}
		kin := false
		for a := o.oi.Parent; a != nil && !kin; a = a.Parent {
			kin = above[a]
		}
		if !kin {
			continue
		}
		if d, _ := p.distance(o.solid); d > 0 {
			continue
		}
		_, on := p.drop(o.solid, math3d.Vec3{}, p.tolerance())
		_, under := o.drop(p.solid, math3d.Vec3{}, o.tolerance())
		if !on && !under {
			return true
		}
	}
	return false
}

func metres(v float32) string { return scenescatter.Num(math.Round(float64(v)*1000) / 1000) }

// addMove reports p with the world-space move that repairs it, as the position to write in the scene file, to the millimetre.
func (in *Inspector) addMove(p *placed, move math3d.Vec3, code, msg, verb string) {
	if parent := p.oi.Node.Parent(); parent != nil {
		move = scenescatter.ToParentSpace(parent.WorldTransform(), move)
	}
	var set []string
	for _, a := range []struct {
		key  string
		at   float32
		move *float32
	}{{"x", p.oi.Doc.X, &move.X}, {"y", p.oi.Doc.Y, &move.Y}, {"posZ", p.oi.Doc.PosZ, &move.Z}} {
		if max(*a.move, -*a.move) < 5e-4 {
			*a.move = 0
			continue
		}
		to := math.Round(float64(a.at+*a.move)*1000) / 1000
		*a.move = float32(scenecore2.R4(float32(to) - a.at))
		set = append(set, fmt.Sprintf("%s: %s", a.key, scenescatter.Num(to)))
	}
	d := in.Add(p.oi.Id, "", diag.Warning, code, msg,
		fmt.Sprintf("%s %q by %s in its parent's space, to %s, or add groups: [%s] if it is meant", verb, p.oi.Id, scenescatter.FmtVec(scenescatter.InternalVec(move)), strings.Join(set, ", "), PlacedOnPurpose))
	d.Suggest = &diag.Suggest{Object: p.oi.Id, PosDelta: [3]float32{move.X, move.Y, move.Z}}
}

// adriftGroup is things that touch one another and nothing that stands on the ground.
type adriftGroup struct {
	things []*placed
	move   math3d.Vec3 // the shift that brings the group into contact, in world space
	toward *placed     // what it then touches
	below  bool        // whether that lies under it
	under  bool        // whether the group is one thing out of sight under the surface of toward, and move the way up onto it
}

// adrift returns the groups of things that nothing holds up. It returns none when nothing of the scene stands on the ground or on something else, as when a scene shows a few objects in the void.
func (in *Inspector) adrift(things []*placed) (out []*adriftGroup) {
	n := len(things)
	if n < 2 {
		return nil
	}
	root := make([]int, n)
	for i := range root {
		root[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		if root[i] != i {
			root[i] = find(root[i])
		}
		return root[i]
	}
	join := func(i, j int) { i, j = find(i), find(j); root[max(i, j)] = min(i, j) }
	drops := make([]float32, n*n)
	held := make([]bool, n)
	inf := float32(math.Inf(1))
	largest, anyGround := 0, false
	for i, p := range things {
		nearest := inf
		for j, o := range things {
			drops[i*n+j] = inf
			if i == j {
				continue
			}
			d, _ := p.drop(o.solid, math3d.Vec3{}, p.tolerance())
			drops[i*n+j] = d
			nearest = min(nearest, d)
			if d <= p.tolerance() {
				join(i, j)
			}
		}
		if y := p.box.Min.Y; y <= scenescatter.GroundY && (y < -scenescatter.GroundY || nearest <= p.tolerance() || nearest > hoverReach) {
			held[i], anyGround = true, true
		}
		if p.footprint() > things[largest].footprint() {
			largest = i
		}
	}
	// What carries the rest is the ground, at whatever height it lies.
	for i := range things {
		if i != largest && find(i) == find(largest) {
			held[largest], anyGround = true, true
		}
	}
	if !anyGround {
		return nil
	}
	loose := func(i int) bool {
		for j := range things {
			if held[j] && find(j) == find(i) {
				return false
			}
		}
		return true
	}
	// Things also hang from what is beside or above them.
	for i, p := range things {
		if !loose(i) {
			continue
		}
		for j, o := range things {
			if find(i) == find(j) || boxGap(p.box, o.box) > attachedGap {
				continue
			}
			if d, _ := p.distance(o.solid); d <= attachedGap {
				join(i, j)
			}
		}
	}
	done := map[int]bool{}
	for i := range things {
		r := find(i)
		if done[r] || !loose(i) {
			continue
		}
		done[r] = true
		g := &adriftGroup{}
		var members []int
		meant := false
		for j, p := range things {
			if find(j) == r {
				members = append(members, j)
				g.things = append(g.things, p)
				meant = meant || p.onPurpose || p.model && p.is(airborneWords)
			}
		}
		if meant {
			continue
		}
		if len(g.things) == 1 {
			if g.move.Y, g.toward, g.under = buried(things, members[0]); g.under {
				out = append(out, g)
				continue
			}
		}
		drop := inf
		for _, m := range members {
			for j := range things {
				if find(j) != r && drops[m*n+j] < drop {
					drop, g.toward, g.below = drops[m*n+j], things[j], true
				}
			}
		}
		g.move.Y = -drop
		// A picture beside a wall belongs on the wall, a lamp under a ceiling on the ceiling, and what has nothing under it at whatever is nearest.
		for _, m := range members {
			p := things[m]
			for j, o := range things {
				if find(j) == r || boxGap(p.box, o.box) >= min(drop, 1) && g.below {
					continue
				}
				d, way := p.distance(o.solid)
				size, side := p.box.Size(), max(way.X, -way.X, way.Z, -way.Z)
				depth := size.X
				if max(way.Z, -way.Z) == side {
					depth = size.Z
				}
				switch {
				case !g.below && d < g.move.Len():
				case side > .9*d && d < .3 && d < drop/2 && depth < .35*min(size.Y, max(size.X, size.Z)):
				case way.Y > .9*d && d < .5 && d < drop/3:
				default:
					continue
				}
				g.move, g.toward, g.below, drop = way, o, false, min(drop, d)
			}
		}
		if g.toward != nil {
			out = append(out, g)
		}
	}
	return out
}

// buried returns how far things[i] has to rise to stand on the surface it is wholly under, such as a hillside: the first thing over its middle is then the back of a face that looks up, and not the underside of a table.
func buried(things []*placed, i int) (up float32, in *placed, ok bool) {
	p := things[i]
	c := p.box.Center()
	least := float32(math.Inf(1))
	for j, o := range things {
		if i == j || o.is(liquidWords) || o.box.Min.X > c.X || o.box.Max.X < c.X || o.box.Min.Z > c.Z || o.box.Max.Z < c.Z || o.box.Max.Y < p.box.Max.Y {
			continue
		}
		for k := range o.tris {
			t := &o.tris[k]
			if y, over := t.heightAt(c.X, c.Z); over && y >= p.box.Max.Y && y < least {
				least, in, ok = y, o, t.n.Y > .1
			}
		}
	}
	return least - p.box.Min.Y, in, ok
}

// reportAdrift reports each thing of g with the move that brings g into contact.
func (in *Inspector) reportAdrift(g *adriftGroup) {
	for _, p := range g.things {
		where := "from"
		if g.below {
			where = "above"
		}
		if g.under {
			in.addMove(p, g.move, diag.CodeSunkPart, fmt.Sprintf("%q is out of sight under the surface of %q, sunk %s m", p.oi.Id, g.toward.oi.Id, metres(g.move.Y)), "raise")
			continue
		}
		msg := fmt.Sprintf("%q floats %s m %s %q: nothing holds it", p.oi.Id, metres(g.move.Len()), where, g.toward.oi.Id)
		if len(g.things) > 1 {
			var others []string
			for _, o := range g.things {
				if o != p {
					others = append(others, fmt.Sprintf("%q", o.oi.Id))
				}
			}
			msg = fmt.Sprintf("%q floats %s m %s %q together with %s: nothing holds them", p.oi.Id, metres(g.move.Len()), where, g.toward.oi.Id, strings.Join(others, ", "))
		}
		in.addMove(p, g.move, diag.CodeFloatingPart, msg, "move")
	}
}

// sunk returns the way up out of the floor for a thing that stands in it, and the thing whose floor it is. A thing whose feet stand on something is not sunk into what else it passes through.
func (in *Inspector) sunk(things []*placed, i int) (move math3d.Vec3, on *placed, ok bool) {
	p := things[i]
	if p.height() < .05 || p.box.Size().Len() > landscapeSize || p.is(plantedWords) || p.is(airborneWords) {
		return move, nil, false
	}
	least := min(max(.04*p.height(), .012), .3)
	for j, o := range things {
		if i == j || o.is(liquidWords) || boxGap(p.box, o.box) > 0 {
			continue
		}
		level, _ := o.faces()
		for _, f := range level {
			depth := f.d - p.box.Min.Y
			if depth <= max(least, move.Y) || depth > .6*p.height() || f.min.X > p.box.Max.X || f.max.X < p.box.Min.X || f.min.Z > p.box.Max.Z || f.max.Z < p.box.Min.Z {
				continue
			}
			if !o.reaches(f, p.box) {
				continue
			}
			if share, _, _ := p.crossing(o.solid, f, math3d.Vec3{}); share >= throughShare && !p.besideStep(o, f) {
				move.Y, on = depth, o
			}
		}
	}
	if on == nil {
		return move, nil, false
	}
	for j, o := range things {
		if i != j {
			if _, foot := p.drop(o.solid, math3d.Vec3{}, .005); foot {
				return move, nil, false
			}
		}
	}
	return move, on, true
}

// besideStep reports whether the floor f is only beside where p stands: o's surface under its middle lies lower than f, as at the foot of a tree on a hillside with higher ground around it.
func (p *placed) besideStep(o *placed, f *flatFace) bool {
	c, lower := p.box.Center(), false
	for i := range o.tris {
		t := &o.tris[i]
		if t.n.Y <= .1 || t.max.Y < p.box.Min.Y-attachedGap || t.min.Y > f.d+attachedGap {
			continue
		}
		if y, over := t.heightAt(c.X, c.Z); over && y >= p.box.Min.Y-attachedGap && y <= f.d+attachedGap {
			if y >= f.d-attachedGap {
				return false
			}
			lower = true
		}
	}
	return lower
}

// inWall returns the way out of the wall for a thing that stands in or through one, and the thing whose wall it is. Of the two sides of a wall it takes the one with a floor to stand on, and then the nearer. A thing that has a floor under it where it is does not leave it for a side without one: a tree at the edge of a terrain stands on it, though its crown reaches out through the terrain's side.
func (in *Inspector) inWall(things []*placed, i int) (move math3d.Vec3, wall *placed, ok bool) {
	p := things[i]
	if p.height() < .05 || p.box.Size().Len() > landscapeSize || p.is(builtInWords) || p.is(airborneWords) {
		return move, nil, false
	}
	floored := standsOver(things, i, math3d.Vec3{}, .6*p.height())
	for j, o := range things {
		if i == j || boxGap(p.box, o.box) > 0 || o.footprint()*o.height() < p.footprint()*p.height() {
			continue
		}
		var walls []*flatFace
		_, upright := o.faces()
		for _, f := range upright {
			if f.max.Y-f.min.Y >= wallHeight && f.area >= wallArea && boxGap(p.box, math3d.AABB{Min: f.min, Max: f.max}) <= wallDepth {
				walls = append(walls, f)
			}
		}
		// A thing in a corner stands in two walls, one after the other.
		var out math3d.Vec3
		for range 2 {
			var best math3d.Vec3
			bestFloor, bestLen := false, float32(math.Inf(1))
			take := func(f *flatFace, behind float32) {
				m := f.n.Scale(behind)
				floor := standsOver(things, i, out.Add(m), 0)
				if floor && !bestFloor || floor == bestFloor && behind < bestLen {
					best, bestFloor, bestLen = m, floor, behind
				}
			}
			for _, f := range walls {
				share, behind, front := p.crossing(o.solid, f, out)
				if share < throughShare || behind <= .01 || front <= .01 {
					continue
				}
				// Out of sight in the wall a thing may keep a little of its back; through a thin wall it shows on the other side.
				if behind < max(.05, .2*(behind+front)) && !p.comesOut(o, walls, f, out) {
					continue
				}
				take(f, behind)
				// It may be in the wall so deep that it does not reach the other side, where it belongs.
				for _, g := range walls {
					if thick := f.d + g.d; g.n.Dot(f.n) > -levelCos || thick <= 0 || thick > wallDepth {
						continue
					}
					_, behind, front := p.crossing(o.solid, g, out)
					at := out.Add(g.n.Scale(behind))
					if front <= .01 && boxGap(math3d.AABB{Min: p.box.Min.Add(at), Max: p.box.Max.Add(at)}, math3d.AABB{Min: g.min, Max: g.max}) <= attachedGap {
						take(g, behind)
					}
				}
			}
			if math.IsInf(float64(bestLen), 1) || floored && !bestFloor {
				break
			}
			out = out.Add(best)
		}
		if out.Len() > move.Len() {
			move, wall = out, o
		}
	}
	return move, wall, wall != nil
}

// comesOut reports whether p, moved by shift, passes through the far side of the wall whose near side is f.
func (p *placed) comesOut(o *placed, walls []*flatFace, f *flatFace, shift math3d.Vec3) bool {
	return slices.ContainsFunc(walls, func(g *flatFace) bool {
		if g.n.Dot(f.n) > -levelCos {
			return false
		}
		share, _, front := p.crossing(o.solid, g, shift)
		return share >= throughShare && front > .01
	})
}

// standsOver reports whether things[i], moved by shift, has a floor under its middle that is level with its feet, half a metre lower at most, or higher by deep at most. A floor that only its edge is over would let it tip.
func standsOver(things []*placed, i int, shift math3d.Vec3, deep float32) bool {
	deep = max(deep, .05)
	c := things[i].box.Center().Add(shift)
	feet := things[i].box.Min.Y + shift.Y
	return slices.ContainsFunc(things, func(o *placed) bool {
		if o == things[i] || o.box.Min.X > c.X || o.box.Max.X < c.X || o.box.Min.Z > c.Z || o.box.Max.Z < c.Z {
			return false
		}
		return slices.ContainsFunc(o.tris, func(t surfaceTri) bool {
			if t.n.Y <= .1 || t.min.Y > feet+deep || t.max.Y < feet-hoverReach {
				return false
			}
			y, ok := t.heightAt(c.X, c.Z)
			return ok && y <= feet+deep && y >= feet-hoverReach
		})
	})
}
