// Package cadjoin holds the parts of a CAD model together: it finds where they bear on each other or go into one another and lays the heads of screws, nails, bolts, pegs and rivets, collars and weld beads there.
package cadjoin

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadlay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/expr"
)

// Kind is what holds two parts together.
type Kind string

const (
	Screw  Kind = "screw"
	Nail   Kind = "nail"
	Bolt   Kind = "bolt"
	Peg    Kind = "peg"
	Rivet  Kind = "rivet"
	Collar Kind = "collar"
	Weld   Kind = "weld"
)

// round reports whether k goes round a rod rather than through a plate.
func (k Kind) round() bool { return k == Collar || k == Weld }

// Stuff is what a part is made of, as far as it decides what holds it.
type Stuff int

const (
	// Loose is stuff nothing is driven into or welded to unasked, such as glass, food and leaves.
	Loose Stuff = iota
	// Steel is a metal that is welded, and Brass one that is polished and soldered into a collar.
	Steel
	Brass
	Wood
	Stone
	// Soft is leather and cloth, which tacks hold.
	Soft
	// Hard is plastic and what is painted, which is moulded or glued: things are screwed to it, and it is not screwed to others.
	Hard
	// Living is a trunk or a branch, which things are nailed to and which is itself nailed to nothing.
	Living
)

func (s Stuff) metal() bool { return s == Steel || s == Brass }

// Want is what the file asks for on a part.
type Want struct {
	// Off leaves the part without any.
	Off  bool
	Kind Kind
	// To says which parts it is joined to, nil for all it bears on.
	To []bool
	// Size is the width of a head, the height of a weld or the width of a collar's wall, and Count how many heads are on each face, 0 for what fits.
	Size  float64
	Count int
	// Along lays a row of heads along the Edges of the part instead, Gap apart, 0 for what suits their size.
	Along bool
	Gap   float64
	// Round asks for nails with round heads, as those of brass have.
	Round bool
}

// Part is a finished part of the model.
type Part struct {
	Mesh  *cadcore.PolyMesh
	Stuff Stuff
	Want  *Want
	// Moves tells the parts apart that move against each other: only parts with the same number are joined.
	Moves int
	// Lapped is whether the part is one of a course of shingles or scales, whose nails the next course hides.
	Lapped bool
	// Edges are the faces a Want with Along lays its row along.
	Edges []cadlay.Outline
	// Planks are the boards that a broad piece of wood is drawn as, nil where it is one.
	Planks *Planks
}

// Planks are boards side by side: there is a seam wherever Across·p is At and a whole number of Widths.
type Planks struct {
	Across    cadcore.Vec3
	At, Width float64
}

// Joint is what holds part A on part B.
type Joint struct {
	A, B int
	Kind Kind
	// Heads is how many heads, collars or beads Mesh has.
	Heads int
	Mesh  *cadcore.PolyMesh
	// Feet are where the heads stand and the way each faces; a collar or a bead has none.
	Feet [][2]cadcore.Vec3
	// Like is the part whose material the joint has, or -1 for a metal of the file.
	Like int
}

// Options says which parts to join.
type Options struct {
	// All joins every pair that bears on each other and not only what a part wants.
	All bool
	// Metal is whether the file has a metal for nails, and Round whether that is brass.
	Metal, Round bool
	// Metre is how many of the parts' units make a metre, 0 for 1.
	Metre float64
}

// The least and the largest head, as shares of the model's scale (joiner.scale): a face with no room for the least gets none, and a larger one is a knob.
const (
	leastHead = .002
	// seenHead is how wide a head is at least where its face has the room.
	seenHead = .0035
	mostHead = .022
	// bearGap is how far apart two faces may be and still bear on each other.
	bearGap = .0008
)

type joiner struct {
	parts []Part
	opts  Options
	// diag is the model's diagonal.
	diag  float64
	trees []*cadcore.TriBVH
	boxes []cadcore.BBox
	faces map[int][]region
	// heads are the places taken, with their radius.
	heads []taken
	rings []*cadcore.PolyMesh
}

type taken struct {
	at cadcore.Vec3
	r  float64
	// on is the face the head is one of.
	on *face
}

// newJoiner is ready to join parts, or nil when they have no extent.
func newJoiner(parts []Part, opts Options) *joiner {
	j := &joiner{parts: parts, opts: opts, faces: map[int][]region{}, trees: make([]*cadcore.TriBVH, len(parts)), boxes: make([]cadcore.BBox, len(parts))}
	all := cadcore.EmptyBBox()
	for i := range parts {
		j.boxes[i] = parts[i].Mesh.Bounds()
		all.ExpandBox(j.boxes[i])
	}
	if all.IsEmpty() {
		return nil
	}
	j.diag = all.Size().Len()
	return j
}

// roomy is the diagonal in metres up to which a model is looked at as a whole, so that its joints are sized by all of it.
const roomy = 5

// scale is what the joints of the given parts take their sizes from: the model's diagonal, but in a wide model no more than roomy or the smallest part, whichever is more. A street is not looked at from so far that the nails of a door have to be as large as a hand.
func (j *joiner) scale(parts ...int) float64 {
	least := math.Inf(1)
	for _, i := range parts {
		least = min(least, j.boxes[i].Size().Len())
	}
	return min(j.diag, max(roomy*cmp.Or(j.opts.Metre, 1), least))
}

// eps is how far apart parts a and b may be and still bear on each other.
func (j *joiner) eps(a, b int) float64 { return bearGap * j.scale(a, b) }

// First looks for what holds parts together in some pairs of them only, one for each part before the second of any, and says how many it worked out: tries at most, and none after the one whose joint enough says is the last it needs. It passes over the pairs skip reports.
func First(parts []Part, opts Options, tries int, skip func(a, b int) bool, enough func(Joint) bool) int {
	j := newJoiner(parts, opts)
	if j == nil {
		return 0
	}
	pairs := j.pairs()
	// turn is how many pairs of the same first part come before each.
	turn := map[[2]int]int{}
	for i := 1; i < len(pairs); i++ {
		if pairs[i][0] == pairs[i-1][0] {
			turn[pairs[i]] = turn[pairs[i-1]] + 1
		}
	}
	slices.SortStableFunc(pairs, func(x, y [2]int) int { return cmp.Compare(turn[x], turn[y]) })
	done := 0
	for _, p := range pairs {
		if skip(p[0], p[1]) {
			continue
		}
		if done == tries {
			break
		}
		done++
		g := j.pair(p[0], p[1])
		if g.h.kind != "" {
			g.done = g.f.lay(g.h, nil)
		}
		if slices.ContainsFunc(g.done, enough) {
			break
		}
	}
	return done
}

// Join finds what holds parts together.
func Join(parts []Part, opts Options) []Joint {
	j := newJoiner(parts, opts)
	if j == nil {
		return nil
	}
	// What the file asks for along an edge comes first and the rest keeps clear of it.
	var jobs []job
	for i := range parts {
		if w := parts[i].Want; w != nil && !w.Off && w.Along {
			jobs = append(jobs, job{done: j.row(i)})
		}
	}
	for _, p := range j.pairs() {
		jobs = append(jobs, j.pair(p[0], p[1]))
	}
	j.align(jobs)
	var out []Joint
	for _, g := range jobs {
		if g.h.kind != "" {
			g.done = g.f.lay(g.h, g.at)
		}
		out = append(out, g.done...)
	}
	return out
}

// pairs are the pairs of parts, by their places in the file, whose boxes meet and that may be joined.
func (j *joiner) pairs() [][2]int {
	order := make([]int, len(j.parts))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(j.boxes[a].Min.X, j.boxes[b].Min.X) })
	var out [][2]int
	for k, a := range order {
		for _, b := range order[k+1:] {
			if j.boxes[b].Min.X > j.boxes[a].Max.X+bearGap*j.diag {
				break
			}
			if cadcore.BoxesOverlap(j.boxes[a], j.boxes[b], j.eps(a, b)) && j.may(a, b) {
				out = append(out, [2]int{min(a, b), max(a, b)})
			}
		}
	}
	slices.SortFunc(out, func(x, y [2]int) int { return cmp.Or(cmp.Compare(x[0], y[0]), cmp.Compare(x[1], y[1])) })
	return out
}

// wish is what part a asks of its joint to b, nil for nothing.
func (j *joiner) wish(a, b int) *Want {
	w := j.parts[a].Want
	if w == nil || w.Off || w.Along || w.To != nil && !w.To[b] {
		return nil
	}
	return w
}

func (j *joiner) may(a, b int) bool {
	p, q := &j.parts[a], &j.parts[b]
	if p.Moves != q.Moves || p.Want != nil && p.Want.Off || q.Want != nil && q.Want.Off {
		return false
	}
	if j.wish(a, b) != nil || j.wish(b, a) != nil {
		return true
	}
	if p.Want != nil && p.Want.Along && q.Stuff == Soft || q.Want != nil && q.Want.Along && p.Stuff == Soft {
		// The row along the edge is what holds the leather.
		return false
	}
	return j.opts.All && p.Stuff != Loose && q.Stuff != Loose && !p.Lapped && !q.Lapped && (p.Stuff != Stone || q.Stuff != Stone) && (p.Stuff != Living || q.Stuff != Living)
}

func (j *joiner) tree(i int) *cadcore.TriBVH {
	if j.trees[i] == nil {
		j.trees[i] = cadcore.BuildMeshBVH(j.parts[i].Mesh)
	}
	return j.trees[i]
}

// pair joins a and b, by what goes round a rod where one of them goes into the other and else by heads on a face, which are laid later.
func (j *joiner) pair(a, b int) job {
	want := j.wish(a, b)
	if want == nil {
		want = j.wish(b, a)
	}
	if want == nil || want.Kind == "" || want.Kind.round() {
		ab, ba := j.rodsInto(a, b), j.rodsInto(b, a)
		rod, body, rings := a, b, ab
		if len(ab) == 0 || len(ba) > 0 && ba[0].radius < ab[0].radius {
			rod, body, rings = b, a, ba
		}
		if len(rings) > 0 {
			kind, like := Kind(""), rod
			if want != nil {
				kind = want.Kind
			}
			if kind == "" {
				kind, like = roundKind(j.parts[rod].Stuff, j.parts[body].Stuff, rod, body)
			}
			if kind != "" {
				return job{done: j.goRound(rings, rod, body, kind, like, want)}
			}
			if s := j.parts[body].Stuff; j.parts[rod].Stuff != Wood || s != Wood && s != Living {
				return job{}
			}
		}
		if want != nil && want.Kind.round() {
			return job{}
		}
	}
	f := j.plate(a, b, want)
	if f == nil {
		return job{}
	}
	return job{f: f, h: f.heading(want)}
}

// roundKind is what holds a rod in a body, and whose material it has.
func roundKind(rod, body Stuff, r, b int) (Kind, int) {
	switch {
	case rod == Steel && body == Steel:
		return Weld, r
	case rod.metal() && body != Soft && body != Loose:
		return Collar, r
	case (rod == Wood || rod == Living) && body.metal():
		return Collar, b
	}
	return "", r
}

// headKind is what goes through a plate into what lies behind it, and whose material it has, -1 for the metal of the file. Thick is how thick the plate is for its width.
func headKind(plate, base Stuff, thick float64, metal bool, p, b int) (Kind, int) {
	if base == Living {
		base = Wood
	}
	switch {
	case plate == Loose || base == Loose || plate == Stone || plate == Living || plate == Hard || plate == Soft && base == Soft || plate.metal() && base.metal() && thick > .33:
		// Nothing unasked (lay): a thick piece of metal on another is one casting with it.
		return "", -1
	case plate.metal() && base == Wood, plate.metal() && base == Hard:
		return Screw, p
	case plate.metal() && base == Stone:
		return Bolt, p
	case plate.metal():
		if thick > .12 {
			return Bolt, p
		}
		return Rivet, p
	case plate == Wood && base == Wood:
		if thick > .3 || !metal {
			return Peg, p
		}
		return Nail, -1
	case plate == Wood && base.metal():
		return Bolt, b
	case base.metal():
		return Screw, b
	case !metal:
		return "", -1
	case plate == Soft || base == Soft:
		return Nail, -1
	case base == Stone:
		return Bolt, -1
	}
	return Screw, -1
}

// unit is a number from 0 to 1 that is the same for the same part and place.
func unit(what string, part, i int) float64 { return expr.Unit("joint/"+what, int64(part), uint64(i)) }

// snap rounds a size down to one of a series, so that the heads of a model are of a few sizes.
func snap(d float64) float64 {
	const step = 1.25
	return math.Pow(step, math.Floor(math.Log(d)/math.Log(step)+1e-9))
}
