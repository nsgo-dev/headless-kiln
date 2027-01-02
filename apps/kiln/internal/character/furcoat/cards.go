package furcoat

import (
	"cmp"
	"errors"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// CardsName is the name of the material of the part that holds the locks of a model's long hair.
const CardsName = "fur_cards"

const (
	// CardTriangles is the budget of the locks of all the long hair of a model that names none, and UnderTriangles that of the short fur under them.
	CardTriangles  = 162000
	UnderTriangles = 24000
	// underShare is how long the short fur under the locks is for the length of the hair, and underPart the part of a budget that names one for both, one in so many, it takes.
	underShare = 0.13
	underPart  = 3
	// tiedShare is underShare for hair drawn to a tie, tiedWidth how wide its locks are for their length and tiedLie how far they stand off for the same.
	tiedShare = 0.004
	tiedWidth = 0.055
	tiedLie   = 0.13
	// tiedLeast is the share of tiedLie it stands off everywhere, so that the short fur does not come through it.
	tiedLeast = 0.05
	// tiedLevel is how much of tiedLie it stands off where the head does not face up.
	tiedLevel = 0.55
	// tiedSpan is lockSpan and tiedTurn archTurn for the same, which lies flat.
	tiedSpan = 1.7
	tiedTurn = 9 * math.Pi / 180
	// tiedRoot is rootDark for the same: nothing lies over it but its like.
	tiedRoot = 0.92
	// tiedFrom is how much of a lock drawn to a tie lies before the place it grows from.
	tiedFrom = 0.05
	// tiedFront is the share of the locks that start at the hairline, where there are none from farther back to cover the scalp.
	tiedFront = 0.85
	// tiedStart is where in the texture such a lock starts.
	tiedStart = 0.04
	// cardLayers is how many layers the locks are shared over, each of them a thin coat of its own, so a distant model can wear fewer.
	cardLayers = 16
	// cardRows is how many pieces a lock has lengthways, and hangSteps how many steps it is hung in, which they follow.
	cardRows  = 7
	hangSteps = 13
	// rowTurn is the turn of a step, in radians, that draws the rows as close again.
	rowTurn = 0.25
	// lockAcross is how many places a lock has from edge to edge, over which it turns archTurn to both sides of its middle: a round lock always has a side in the light, where a flat one is all bright or all black.
	lockAcross = 3
	archTurn   = 65 * math.Pi / 180
	// combedBroad is half the width a lock of combed hair has at most for its length.
	combedBroad = 0.042
	// strayShare is the part of the locks of a mane, a tail or a beard that cross the others, and strayLean how far they lean aside as they fall, for a lean of 1 at 45 degrees; the rest lean as far as evenLean on average.
	strayShare = 0.15
	strayLean  = 0.35
	evenLean   = 0.05
	// combedFine is how much narrower than the distance between them asks for the locks of combed hair are, and bodyFine those of a whole coat.
	bodyFine   = 0.85
	combedFine = 0.68
	// topFrom is from which of its layers on, from 0 to 1, the locks are narrower, and topFine how much.
	topFrom = 0.55
	topFine = 0.4
	// combedTurn is archTurn for a mane, a tail or a beard, whose locks lie side by side as one sheet.
	combedTurn = 42 * math.Pi / 180
	// roundShare is how much of the light on a lock follows its own round rather than that of the coat.
	roundShare = 0.25
	// brightest is the most a lock is coloured: the strands drawn on it are darker, and pale hair is bright because next to nothing of the light is lost in it.
	brightest = 0.98
	// mostDense is how many times as many locks as it asks for a coat gets while the budget lasts.
	mostDense = 4.3
	// evener is the power of the locks a part such as a mane asks for that it gets.
	evener = 0.38
	// fewestLocks is the fewest locks a coat has.
	fewestLocks = 4 * cardLayers
	// deepest is how many times as many locks a part has whose hair hangs far past it, such as a tail, as a body has on the same surface, and hangPast how many of its widths the hair is long where it has as many: fewer for a mane or a beard, which all of its hair falls past.
	deepest      = 12
	hangPast     = 0.4
	maneHangPast = 0.15
	// maneComb is how much of the way back that hair is combed by default a mane, a tail or a beard keeps: it hangs.
	maneComb = 0.1
	// fringe is how far from the front end of a mane, for its length, its hair falls forward.
	fringe = 0.3
	// maneSpan is how much wider the locks of a mane are for the distance between them: they lie side by side, with nothing but each other under them.
	maneSpan = 1.3
	// maneRise is how much steeper the hair of a crest starts off than other hair: it rises before it falls.
	maneRise = 0.3
	// maneUp is how far up, from 0 to 1, a place faces at least whose hair falls to the side like that of a crest.
	maneUp = 0.3
	// glow is how much of the light that falls on a lock comes out on its other side.
	glow = 0.3
	// lockWidth is how wide a lock is for its length where the budget allows, lockSpan how many of the distances between the locks that is, and lockPack how closely they are packed: how many there are in the square of that distance.
	lockWidth = 0.15
	// broadest is how wide a lock is for the longest side of the model at most: a tail has more of them than a whole coat of its length, not wider ones.
	broadest = 0.018
	lockSpan = 2.2
	lockPack = 0.64
	// lockShare is the shortest a lock gets for thin parts and bare skin, as a share of the length, and lockFine the smallest it is made on such a place as a share of the others' width.
	lockShare = 0.25
	lockFine  = 0.25
	// closer is how the distance between locks falls with their width where the hair is short, as a power of it: locks as much shorter as they are narrower would leave the more skin bare the shorter they are.
	closer = 1.65
	// shortest is the length, as a share of the longest, below which the short fur does without locks, and half of it more they grow as close as elsewhere.
	shortest = 0.02
	// coatLeast is the least length of a whole coat anywhere, as a share of the longest.
	coatLeast = 0.08
	// patchShare is the part of the locks, one in so many, that go where the others leave the skin bare.
	patchShare = 8
	// hairShine is how much less colour a lock has than the hair it is made of.
	hairShine = 0.05
	// hairWarm is the share of its pigment a lock shows, as the light that has gone through a hair once or twice has less colour than what is left of it deep inside.
	hairWarm = 0.88
	hairDeep = 0.1
	// rootDark is how light the root of a lock is for its colour, in the shade of the locks over it.
	rootDark = 0.7
	// lockBroad is half the width a lock has at most for its length.
	lockBroad = 0.25
	// wispShare is the part of the locks that are loose ones of few strands, and maneWisps that of a mane, a tail or a beard, where they mix the locks.
	wispShare = 0.05
	maneWisps = 0.1
	// cardCutoff is the alpha a texel of a strand has at least.
	cardCutoff = 0.4
	// cardFade is how much less of its alpha each layer has than the one before: too little to see, and enough to tell the layers apart in a file.
	cardFade = 1.0 / 255
	// widest is how much wider than they were made the locks of a distant coat may be.
	widest = 2.5
)

// CardCoat is one coat of long hair: where it grows and what it is like.
type CardCoat struct {
	Cover   func(pi, v int) Cover
	Options Options
	// Body is whether it is the coat of a whole animal, short on its back and long down its flanks, rather than a mane, a tail or a beard.
	Body bool
}

// lock is one lock of hair: its rows of lockAcross places from edge to edge, from the root to the tip, with their normals and colours, its skin and its morph deltas, and how far through its coat it was sown.
type lock struct {
	at      float64
	pos     [][3]float64
	nrm     [][3]float64
	col     [][3]float64
	variant int
	// hue is the colour of the hair, linear, before any shading.
	hue  [3]float64
	flip bool
	// start is where in the texture the lock starts, 0 for where its first strands do.
	start float64
	// side is the way across at each place, in the model's own space.
	side    [][3]float64
	joints  [][4]uint16
	weights []math3d.Vec4
	morph   []math3d.Vec3
	// spine is the middle of the rows in the model's own space, and half half the width there.
	spine [][3]float64
	half  float64
	// rows is how far along the lock each row lies.
	rows []float64
}

// GrowCards adds the hair of coats to drawable d of b: first the short fur that hides the skin, as Grow does, and as its last part the locks over it, curved cards in overlapping rows that hang from the surface, part on its ridges and end in strands. It returns what each coat got, with no locks for one that nothing wears.
//
// Hair is shorter on parts much thinner than the rest it grows on and beside bare skin, and ends above the lowest point of the model. The coats share one texture, whose strands are those of the longest.
func GrowCards(b *scenemodel.Built, d *scenemodel.Drawable, coats []CardCoat) ([]Stats, error) {
	stats := make([]Stats, len(coats))
	fields := make([]*hide, len(coats))
	coats = slices.Clone(coats)
	longest, asked := -1, 0
	area, most := 0.0, 0.0
	for i := range coats {
		most = max(most, coats[i].Options.Length)
	}
	for i, c := range coats {
		if err := c.Options.Validate(); err != nil {
			return nil, err
		}
		s, err := gather(b, d, c.Cover)
		if errors.Is(err, ErrBare) {
			continue
		}
		if err != nil {
			return nil, err
		}
		s.gain = 1
		s.plant()
		longer := most
		if len(c.Options.Ties) > 0 {
			c.Options.Length = s.reach(&c.Options)
			coats[i].Options.Length, longer = c.Options.Length, c.Options.Length
		}
		h := s.hide(c.Options, longer, c.Body)
		if h.packed == 0 {
			continue
		}
		fields[i] = h
		if c.Options.Triangles == 0 {
			asked += h.want
			area += h.area
		}
		if longest < 0 || c.Options.Length > coats[longest].Options.Length {
			longest = i
		}
	}
	if longest < 0 {
		return stats, nil
	}
	// Coats of their own, such as a mane and a tail, differ less in their number of locks than in size: the small one is looked at as closely.
	whole, parts := 0.0, 0.0
	for _, h := range fields {
		if h != nil && !h.body {
			whole, parts = whole+float64(h.want), parts+math.Pow(float64(h.want), evener)
		}
	}
	const each = 2 * cardRows * (lockAcross - 1)
	var locks []lock
	for i, h := range fields {
		if h == nil {
			continue
		}
		o := coats[i].Options
		n, under := h.want, 0
		if !h.body {
			n = int(math.Pow(float64(n), evener) * whole / parts)
		}
		if t := o.Triangles; t > 0 {
			under = t / underPart
			n = (t - under) / each
		} else {
			under = int(UnderTriangles * h.area / area)
			// What a small coat leaves of the budget makes it the denser.
			n = int(float64(n) * min(float64(CardTriangles/each)/float64(asked), mostDense))
		}
		n = max(n/cardLayers*cardLayers, fewestLocks)
		locks = append(locks, h.grow(n, int64(i))...)
		stats[i] = Stats{Shells: cardLayers, Locks: n, Triangles: n * each, Vertices: n * lockAcross * (cardRows + 1), SkinTriangles: n * each / cardLayers, SourceTriangles: len(h.s.tris), Area: h.area, MeanLength: h.mean, Density: 1e-4 / (h.strand() * h.strand())}
		short, bright, grey := underShare, underBright, underGrey
		if !h.body {
			bright, grey = combedUnder, combedGrey
		}
		if len(o.Ties) > 0 {
			short, bright = tiedShare, tiedBright
		}
		o.Length, o.Density, o.Triangles, o.Shells, o.bright, o.grey = short*o.Length, 0, under, 0, bright, grey
		st, err := Grow(b, d, coats[i].Cover, o)
		if err != nil && !errors.Is(err, ErrBare) {
			return nil, err
		}
		stats[i].Undercoat = st.Triangles
		stats[i].Triangles, stats[i].Vertices = stats[i].Triangles+st.Triangles, stats[i].Vertices+st.Vertices
	}
	// Each layer takes every sixteenth lock in the order they were sown, which spreads it over all of them.
	slices.SortStableFunc(locks, func(a, b lock) int { return cmp.Compare(a.at, b.at) })
	light := 0.0
	var hue [3]float64
	for i := range locks {
		light += pale(locks[i].hue) / float64(len(locks))
		hue = add(hue, scale(locks[i].hue, 1/float64(len(locks))))
	}
	// Combed hair is smooth and shines along its strands, wool is not.
	rough := float32(0.45)
	if fields[longest].body {
		rough = 0.65
	}
	part, targets := cardPart(b, d, locks, drawLocks(fields[longest], light), rough)
	// Seen against the light hair glows, and the inside of a lock is not black.
	part.Material.Subsurface = render3d.SubsurfaceFeature{Amount: glow, Color: [3]float32{float32(hue[0]), float32(hue[1]), float32(hue[2])}}
	weights := d.MorphWeights()
	d.Parts = append(d.Parts, part)
	if len(targets) > 0 {
		if err := d.SetMorphTargets(len(d.Parts)-1, targets); err != nil {
			return nil, err
		}
		if err := d.SetMorphWeights(weights); err != nil {
			return nil, err
		}
	}
	return stats, nil
}

// cardPart is the part that holds locks as rough as rough.
func cardPart(b *scenemodel.Built, d *scenemodel.Drawable, locks []lock, maps lockMaps, rough float32) (scenemodel.Part, []scenemodel.MorphTarget) {
	m := render3d.Mesh{}
	var colors []math3d.Vec4
	skin := &scenemodel.PartSkin{}
	names := d.MorphTargetNames()
	targets := make([]scenemodel.MorphTarget, len(names))
	for t, name := range names {
		targets[t].Name = name
	}
	each := len(locks) / cardLayers
	for layer := range cardLayers {
		alpha := float32(1 - cardFade*float64(layer))
		for k := range each {
			l := &locks[k*cardLayers+layer]
			base := uint32(len(m.Positions))
			for i, p := range l.pos {
				row, col := i/lockAcross, i%lockAcross
				u, turn := float64(col)/(lockAcross-1), float32(-1)
				if l.flip {
					u, turn = 1-u, 1
				}
				// The highlight of hair runs across its strands, the way the texture's u does.
				side := vec3(scale(l.side[i], float64(-turn)))
				m.Tangents = append(m.Tangents, math3d.Vec4{X: side.X, Y: side.Y, Z: side.Z, W: turn})
				m.Positions = append(m.Positions, vec3(p))
				m.Normals = append(m.Normals, vec3(l.nrm[i]))
				m.UVs = append(m.UVs, math3d.Vec2{X: float32((float64(l.variant) + 0.01 + 0.98*u) / lockVariants), Y: float32(0.002 + 0.996*(l.start+(1-l.start)*l.rows[row]))})
				c := l.col[i]
				colors = append(colors, math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: alpha})
				skin.Joints, skin.Weights = append(skin.Joints, l.joints[row]), append(skin.Weights, l.weights[row])
				for t := range targets {
					targets[t].Positions = append(targets[t].Positions, l.morph[t])
				}
				if row < cardRows && col < lockAcross-1 {
					a := base + uint32(i)
					m.Indices = append(m.Indices, a, a+1, a+lockAcross, a+1, a+lockAcross+1, a+lockAcross)
				}
			}
		}
	}
	id := uint32(0)
	for _, d := range b.Drawables {
		for pi := range d.Parts {
			id = max(id, d.Parts[pi].MeshID+1, d.Parts[pi].MaterialID+1)
		}
	}
	part := scenemodel.Part{Mesh: m, MeshID: id, VertexColors: colors, MaterialID: id, Material: scenemodel.Material{
		Name:             CardsName,
		BaseColor:        math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness:        rough,
		Anisotropy:       render3d.AnisotropyFeature{Strength: 0.7},
		Specular:         scenemodel.MaterialSpecular{Enabled: true, Factor: 0.5, Color: math3d.Vec3{X: 1, Y: 1, Z: 1}},
		AlphaMode:        render3d.AlphaMask,
		AlphaCutoff:      cardCutoff,
		DoubleSided:      true,
		NormalScale:      1,
		BaseColorTexture: &scenemodel.Texture{Name: CardsName, Image: maps.colour, Sampler: render3d.SamplerLinearClamp(), Mipmaps: true},
		NormalTexture:    &scenemodel.Texture{Name: CardsName + "_normal", Image: maps.normal, Sampler: render3d.SamplerLinearClamp(), Mipmaps: true},
	}}
	if locks[0].weights[0] != (math3d.Vec4{}) {
		part.Skin = skin
	}
	return part, targets
}

// hide is the surface one coat of cards grows on, per weld of its source: the smooth normal of the large shape, how long the hair is in metres and how close its locks are for those of full length.
type hide struct {
	s    *source
	o    Options
	body bool
	nrm  [][3]float64
	long []float64
	fine []float64
	// bears is whether a place carries the coat at all.
	bears []bool
	// area is the area it covers, packed the area its locks fill with the small ones counted for what they need, and mean the mean length over it.
	area, packed, mean float64
	// wide is how wide a lock of full length is in the distances between them, which hair that hangs off a thin part makes small.
	wide float64
	// front is how far forward, along Z, the coat reaches where it faces up.
	front float64
	// falls is how much a lock of it bends down on its way, more the less there is for it to lie on.
	falls float64
	// want is how many locks suit the length.
	want int
	// own is the colour of the hair at each place, which beside bare skin is that of the hair farther in.
	own [][3]float64
	// gap is the distance between the locks of full length once they are sown.
	gap float64
	// solid is everything the hair hangs over, and facing the normal at each corner of it, nil past the drawable's own triangles.
	solid *scenecore7.SurfaceBVH
}

// rowsAt is how far along path, a lock, each of its rows lies: closer together towards the tip, and where it turns, so that an arch over the root has no corners.
func rowsAt(path [][3]float64) []float64 {
	n := len(path) - 1
	sums := make([]float64, n+1)
	for i := range n {
		turn := 0.0
		for _, k := range [2]int{i, i + 1} {
			if k > 0 && k < n {
				a, b := unit(sub(path[k], path[k-1])), unit(sub(path[k+1], path[k]))
				turn += 0.5 * math.Acos(min(max(dot(a, b), -1), 1))
			}
		}
		sums[i+1] = sums[i] + 0.8 + 0.4*float64(i)/float64(n) + turn/rowTurn
	}
	out := make([]float64, cardRows+1)
	for k, i := 1, 0; k < cardRows; k++ {
		at := sums[n] * float64(k) / cardRows
		for sums[i+1] < at {
			i++
		}
		out[k] = (float64(i) + (at-sums[i])/(sums[i+1]-sums[i])) / float64(n)
	}
	out[cardRows] = 1
	return out
}

// drape is how long the coat of an animal is for the length it is asked for where the surface faces up by y, from -1 to 1: half of it along the back, a third more down the flanks.
func drape(y float64) float64 {
	at := [5][2]float64{{-1, 1.05}, {-0.3, 1.32}, {0.25, 1.08}, {0.8, 0.56}, {1, 0.48}}
	for k := range len(at) - 1 {
		if a, b := at[k], at[k+1]; y <= b[0] {
			return a[1] + (b[1]-a[1])*max(y-a[0], 0)/(b[0]-a[0])
		}
	}
	return at[4][1]
}

// hide measures s for a coat like o, of a whole animal if body, on a model whose longest hair is most.
func (s *source) hide(o Options, most float64, body bool) *hide {
	n := len(s.places)
	h := &hide{s: s, o: o, body: body, wide: lockSpan, long: make([]float64, n), fine: make([]float64, n), bears: make([]bool, n)}
	near := make([][]uint32, n)
	reach, edges := 0.0, 0.0
	for _, t := range s.allAt {
		w := s.weld[t.part]
		for k := range 3 {
			a, b := w[t.v[k]], w[t.v[(k+1)%3]]
			if a == b {
				continue
			}
			if !slices.Contains(near[a], b) {
				near[a] = append(near[a], b)
			}
			if !slices.Contains(near[b], a) {
				near[b] = append(near[b], a)
			}
			reach, edges = reach+norm(sub(s.places[a], s.places[b])), edges+1
		}
	}
	edge := reach / max(edges, 1)
	h.nrm = make([][3]float64, n)
	share, line := make([]float64, n), make([]float64, n)
	bare := 0.5
	if !body {
		// Hair blends into the skin at the edge of a beard, where single locks would stand alone.
		bare = 0.25
	}
	for pi := range s.weld {
		for v, id := range s.weld[pi] {
			h.nrm[id] = s.normals[pi][v]
			if c := &s.covers[pi][v]; c.Share > 0.05 && c.Bare < bare {
				h.bears[id], share[id] = true, max(share[id], min(c.Share, 1))
			}
			line[id] = max(line[id], s.covers[pi][v].Line)
		}
	}
	// The cards follow the large shape, not every dent of it; an average over neighbours reaches as far as the root of its rounds.
	rounds := min(max(int(math.Pow(0.15*o.Length/max(edge, 1e-9), 2)), 1), 40)
	for range rounds {
		next := make([][3]float64, n)
		for i, v := range h.nrm {
			for _, j := range near[i] {
				v = add(v, h.nrm[j])
			}
			next[i] = unit(v)
		}
		h.nrm = next
	}
	thick, clear := make([]float64, n), make([]float64, n)
	far, wide := 1.1*o.Length, 1.3*o.Length
	var ts, cs, widths []float64
	for i, p := range s.places {
		if !h.bears[i] {
			continue
		}
		thick[i], clear[i] = s.thickness(p, h.nrm[i], far), wide
		if ti, d := s.bare.ClosestWithin(p, nil, wide); ti >= 0 {
			clear[i] = d
		}
		ts, cs, widths = append(ts, thick[i]), append(cs, clear[i]), append(widths, min(s.thickness(p, h.nrm[i], 3*o.Length), 4*clear[i]))
	}
	if len(ts) == 0 {
		return h
	}
	// A mane, a tail or a beard is thin and narrow all over, and as long as it is asked to be; only what is thinner than the rest gets less.
	slices.Sort(ts)
	slices.Sort(cs)
	slices.Sort(widths)
	far, wide = max(ts[len(ts)/2], 1e-9), max(cs[len(cs)/2], 1e-9)
	scaled := make([]float64, n)
	for i := range scaled {
		if h.bears[i] {
			// Beside bare skin a coat tapers off; a mane is hardly shorter at its edge.
			edge := 0.3
			if !body {
				edge = 0.7
			}
			scaled[i] = share[i] * min(max(thick[i]/far, lockShare), 1) * min(edge+(1-edge)*clear[i]/wide, 1)
			if !body && len(o.Strokes) > 0 {
				// The hair at the start of a stroke, such as that of a tail at its band, runs on along it however thin it is there.
				scaled[i] = max(scaled[i], share[i]*min(1.6-2.4*o.onStroke(s.places[i]), 1))
			}
			// A line painted on a face, such as a mouth, shows between short hair.
			scaled[i] *= min(0.3+1.4*max(1-line[i], 0), 1)
			if s.face != nil {
				// An eye looks out of the hair.
				if ti, d := s.face.ClosestWithin(s.places[i], nil, 0.3*o.Length); ti >= 0 {
					scaled[i] *= min(0.3+2.4*d/o.Length, 1)
				}
			}
		}
	}
	if len(o.Ties) > 0 {
		// It is as long as the way to the tie, whatever it grows beside.
		for i, p := range s.places {
			_, d := o.tie(p)
			scaled[i] = d / o.Length
		}
	} else if body {
		for i := range scaled {
			// On a muzzle or an ear all of this comes together, and it is short rather than bare there.
			scaled[i] = max(scaled[i]*drape(h.nrm[i][1]), coatLeast*share[i])
		}
	}
	for range 6 {
		next := slices.Clone(scaled)
		for i := range scaled {
			if !h.bears[i] {
				continue
			}
			sum, k := scaled[i], 1.0
			for _, j := range near[i] {
				if h.bears[j] {
					sum, k = sum+scaled[j], k+1
				}
			}
			next[i] = sum / k
		}
		scaled = next
	}
	if !body && len(o.Strokes) > 0 {
		// Nothing grows on the blunt start of a tail, a stub thin for its hair that faces back to where it is tied.
		for i, p := range s.places {
			if h.bears[i] && thick[i] < 0.45*o.Length && o.onStroke(p) < 0.1 && dot(unit(o.CombAt(p, [3]float64{0, -1, 0})), h.nrm[i]) < -0.3 {
				scaled[i] = 0
			}
		}
	}
	for i, p := range s.places {
		if h.bears[i] {
			h.long[i] = min(o.Length*scaled[i], max(p[1]-s.floor, 0.1*o.Length*scaled[i]))
			h.fine[i] = math.Sqrt(min(max(h.long[i]/o.Length, lockFine*lockFine), 1.4))
			if len(o.Ties) > 0 {
				h.fine[i] = 1
			}
		}
	}
	for ti := range s.tris {
		a, ids, ok := h.triangle(ti)
		if !ok {
			continue
		}
		h.area += a
		for _, id := range ids {
			h.packed += a / 3 * h.room(id)
			h.mean += a / 3 * h.long[id]
		}
	}
	h.mean /= max(h.area, 1e-12)
	past := maneHangPast
	if body || len(o.Ties) > 0 {
		past = hangPast
	}
	deep := min(max(o.Length/(past*max(widths[len(widths)/2], 1e-9)), 1), deepest)
	h.wide *= math.Sqrt(deep)
	if !body && len(o.Ties) == 0 {
		h.wide *= maneSpan
	}
	h.falls = 2.2
	if body {
		h.falls *= min(math.Sqrt(deep), 1.6)
	}
	if len(o.Strokes) > 0 {
		// Hair that is combed along strokes, such as a moustache, is to lie that way.
		h.falls = 1.2
	}
	h.front = math.Inf(-1)
	for i, p := range s.places {
		if h.bears[i] && h.nrm[i][1] > 0.3 {
			h.front = max(h.front, p[2])
		}
	}
	// Short locks are wider for their length than long ones, as the tufts of brows are beside a beard.
	gap := min(lockWidth*math.Pow(o.Length, 0.75)*math.Pow(most, 0.25), broadest*s.size(), 1.2*far) / h.wide
	if len(o.Ties) > 0 {
		h.wide = tiedSpan
		gap = tiedWidth * o.Length / h.wide
	}
	h.want = max(int(lockPack*h.packed/(gap*gap)), fewestLocks)
	h.own = s.clean(near)
	h.solid = scenecore8.NewSurfaceBVH(append(slices.Clone(s.all.Tris), s.bare.Tris...))
	return h
}

// size is the longest side of the surface the hair grows on and everything of its mesh.
func (s *source) size() float64 {
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range s.places {
		for k := range p {
			lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
		}
	}
	return max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
}

// clean is the colour of the surface at each place, and where bare skin blends into it that of the nearest hair, near being the places beside each.
func (s *source) clean(near [][]uint32) [][3]float64 {
	out, known := make([][3]float64, len(s.places)), make([]bool, len(s.places))
	for _, t := range s.tris {
		for k, v := range t.v {
			if id := s.weld[t.part][v]; !known[id] && s.covers[t.part][v].Bare < bareEdge {
				var bc [3]float64
				bc[k] = 1
				out[id], known[id] = s.color(t, bc), true
			}
		}
	}
	for range 20 {
		next := slices.Clone(known)
		for i := range out {
			if known[i] {
				continue
			}
			var sum [3]float64
			n := 0.0
			for _, j := range near[i] {
				if known[j] {
					sum, n = add(sum, out[j]), n+1
				}
			}
			if n > 0 {
				out[i], next[i] = scale(sum, 1/n), true
			}
		}
		known = next
	}
	return out
}

// bareEdge is how much bare skin may blend into a place before its colour is no longer the hair's.
const bareEdge = 0.005

// room is how many locks weld id has room for, for one of full length.
func (h *hide) room(id uint32) float64 {
	return min(max((h.long[id]/h.o.Length-shortest)/(0.5*shortest), 0), 1) / math.Pow(h.fine[id], 2*closer)
}

// triangle is the area of furry triangle ti and the welds of its corners, and whether all of them bear hair.
func (h *hide) triangle(ti int) (float64, [3]uint32, bool) {
	t, w := h.s.tris[ti], &h.s.world[ti]
	var ids [3]uint32
	ok := true
	for k, v := range t.v {
		ids[k] = h.s.weld[t.part][v]
		ok = ok && h.bears[ids[k]]
	}
	return norm(cross(sub(w[1], w[0]), sub(w[2], w[0]))) / 2, ids, ok
}

// strand is the distance between the strands in metres.
func (h *hide) strand() float64 {
	if h.o.Density > 0 {
		return h.o.cell()
	}
	return h.width() / lockStrands
}

// width is how wide the locks of full length are on average.
func (h *hide) width() float64 {
	if h.gap == 0 {
		h.gap = math.Sqrt(lockPack * h.packed / float64(max(h.want, 1)))
	}
	return h.gap * h.wide
}

// over is how far p stands out of everything the hair hangs over, below 0 inside, and the normal of the large shape there.
func (h *hide) over(p [3]float64) (float64, [3]float64) {
	ti, _ := h.solid.Closest(p, nil)
	t := &h.solid.Tris[ti]
	q, u, v := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
	away := sub(p, q)
	n := unit(cross(sub(t[1], t[0]), sub(t[2], t[0])))
	if int(ti) < len(h.s.allAt) {
		at := h.s.allAt[ti]
		var s [3]float64
		for k, b := range [3]float64{1 - u - v, u, v} {
			s = add(s, scale(h.nrm[h.s.weld[at.part][at.v[k]]], b))
		}
		// On a fold the large shape can face away from the surface itself.
		if s = unit(s); dot(s, n) > 0 {
			n = s
		}
	}
	return math.Copysign(norm(away), dot(away, n)), n
}

// grow sows n locks and hangs them.
func (h *hide) grow(n int, channel int64) []lock {
	h.gap = math.Sqrt(lockPack * h.packed / float64(n))
	rnd := func(i int, ch uint64) float64 {
		return unitFloat(mix(uint64(h.o.Seed+channel)*0x9e3779b97f4a7c15 ^ mix(uint64(i)+ch<<40)))
	}
	// bell is a spread about 0 of deviation 1.
	bell := func(i int, ch uint64) float64 {
		return 2 * (rnd(i, ch) + rnd(i, ch+1) + rnd(i, ch+2) - 1.5)
	}
	roots := h.sow(n, rnd)
	skinned := h.s.skinned()
	even := make([]lock, 0, n)
	for i := range n - n/patchShare {
		even = append(even, h.hang(i, roots[i], skinned, -1, rnd, bell))
	}
	patches := h.patch(even, n/patchShare, func(i int, r root) lock {
		return h.hang(n+i, r, skinned, 0.35, rnd, bell)
	}, rnd)
	for i := len(even); len(even)+len(patches) < n; i++ {
		even = append(even, h.hang(i, roots[i], skinned, -1, rnd, bell))
	}
	// The patches are among the first, which a distant coat keeps.
	out := make([]lock, 0, n)
	for i, l := range even {
		out = append(out, l)
		if i < len(patches) {
			out = append(out, patches[i])
		}
	}
	for i := range out {
		out[i].at = (float64(i) + 0.5) / float64(n)
	}
	return out
}

// patch returns up to most locks over the places that locks leave bare, the widest first: where the hair parts, on a hump or behind an ear, even roots do not cover the skin.
func (h *hide) patch(locks []lock, most int, hang func(int, root) lock, rnd func(int, uint64) float64) []lock {
	sums := h.sums()
	total := sums[len(sums)-1]
	size := h.width()
	type cell [3]int
	at := func(p [3]float64) cell {
		return cell{int(math.Floor(p[0] / size)), int(math.Floor(p[1] / size)), int(math.Floor(p[2] / size))}
	}
	spots := make([]root, 16*len(locks))
	ups := make([][3]float64, len(spots))
	bare := make([]bool, len(spots))
	cells := map[cell][]int{}
	for i := range spots {
		spots[i] = h.root(sums, total, i, 41, rnd)
		_, ids, _ := h.triangle(spots[i].tri)
		for k, b := range spots[i].bc {
			ups[i] = add(ups[i], scale(h.nrm[ids[k]], b))
		}
		ups[i], bare[i] = unit(ups[i]), true
		c := at(spots[i].pos)
		cells[c] = append(cells[c], i)
	}
	near := func(p [3]float64, d float64, visit func(int)) {
		a, b := at(sub(p, [3]float64{d, d, d})), at(add(p, [3]float64{d, d, d}))
		for x := a[0]; x <= b[0]; x++ {
			for y := a[1]; y <= b[1]; y++ {
				for z := a[2]; z <= b[2]; z++ {
					for _, i := range cells[cell{x, y, z}] {
						visit(i)
					}
				}
			}
		}
	}
	cover := func(l *lock) {
		// The strands of the last piece stand apart and cover little.
		for k := range cardRows - 1 {
			a, b := l.spine[k], l.spine[k+1]
			run := sub(b, a)
			long := norm(run)
			near(scale(add(a, b), 0.5), 0.5*long+l.half, func(i int) {
				if !bare[i] {
					return
				}
				up := ups[i]
				flat := sub(run, scale(up, dot(run, up)))
				if norm(flat) < 0.2*long {
					return
				}
				d := sub(spots[i].pos, a)
				t := dot(d, flat) / dot(flat, flat)
				if t < 0 || t > 1 {
					return
				}
				off := sub(d, scale(run, t))
				height := dot(off, up)
				if side := norm(sub(off, scale(up, height))); side < 0.8*l.half && height < 0.1*long {
					bare[i] = false
				}
			})
		}
	}
	for i := range locks {
		cover(&locks[i])
	}
	type hole struct{ spot, size int }
	var holes []hole
	for i := range spots {
		if !bare[i] {
			continue
		}
		n := 0
		near(spots[i].pos, 0.5*size, func(j int) {
			if bare[j] {
				n++
			}
		})
		holes = append(holes, hole{i, n})
	}
	slices.SortFunc(holes, func(a, b hole) int { return cmp.Or(b.size-a.size, a.spot-b.spot) })
	var out []lock
	for _, o := range holes {
		if len(out) == most {
			break
		}
		if bare[o.spot] {
			l := hang(len(out), spots[o.spot])
			cover(&l)
			out = append(out, l)
		}
	}
	return out
}

// root is where a lock grows: a furry triangle and the place between its corners.
type root struct {
	tri int
	bc  [3]float64
	pos [3]float64
}

// sums are the running sums of the room for locks on the triangles.
func (h *hide) sums() []float64 {
	sums := make([]float64, len(h.s.tris))
	total := 0.0
	for ti := range sums {
		if a, ids, ok := h.triangle(ti); ok {
			for _, id := range ids {
				total += a * h.room(id)
			}
		}
		sums[ti] = total
	}
	return sums
}

// root is the i-th random place on the hide, from channels ch to ch+2.
func (h *hide) root(sums []float64, total float64, i int, ch uint64, rnd func(int, uint64) float64) root {
	ti := min(sortSearch(sums, rnd(i, ch)*total), len(sums)-1)
	r1, r2 := math.Sqrt(rnd(i, ch+1)), rnd(i, ch+2)
	r := root{tri: ti, bc: [3]float64{1 - r1, r1 * (1 - r2), r1 * r2}}
	for k, b := range r.bc {
		r.pos = add(r.pos, scale(h.s.world[ti][k], b))
	}
	return r
}

// sow spreads n roots evenly over the hide, closer where the hair is short. The distance between them shrinks until all have found a place, so the first of them cover it alone too.
func (h *hide) sow(n int, rnd func(int, uint64) float64) []root {
	sums := h.sums()
	total := sums[len(sums)-1]
	out := make([]root, 0, n)
	gap := 2 * h.gap
	cells := map[[3]int][]int{}
	size := gap
	cell := func(p [3]float64) [3]int {
		return [3]int{int(math.Floor(p[0] / size)), int(math.Floor(p[1] / size)), int(math.Floor(p[2] / size))}
	}
	for i := 0; len(out) < n; i++ {
		if i > 0 && i%(4*n) == 0 {
			gap *= 0.85
			if gap < 0.55*size && gap > 0.05*h.gap {
				size = gap
				cells = map[[3]int][]int{}
				for j := range out {
					c := cell(out[j].pos)
					cells[c] = append(cells[c], j)
				}
			}
		}
		r := h.root(sums, total, i, 1, rnd)
		f := 0.0
		_, ids, _ := h.triangle(r.tri)
		for k, b := range r.bc {
			f += b * h.fine[ids[k]]
		}
		c := cell(r.pos)
		if h.crowded(r.pos, gap*math.Pow(f, closer), c, cells, out) {
			continue
		}
		cells[c] = append(cells[c], len(out))
		out = append(out, r)
	}
	return out
}

// crowded reports whether a root lies within d of p, whose cell is c; d is no more than a cell.
func (h *hide) crowded(p [3]float64, d float64, c [3]int, cells map[[3]int][]int, roots []root) bool {
	for x := -1; x <= 1; x++ {
		for y := -1; y <= 1; y++ {
			for z := -1; z <= 1; z++ {
				for _, j := range cells[[3]int{c[0] + x, c[1] + y, c[2] + z}] {
					if e := sub(roots[j].pos, p); dot(e, e) < d*d {
						return true
					}
				}
			}
		}
	}
	return false
}

// sortSearch is the first of the rising sums above v.
func sortSearch(sums []float64, v float64) int {
	i, _ := slices.BinarySearchFunc(sums, v, func(s, v float64) int {
		if s <= v {
			return -1
		}
		return 1
	})
	return i
}

// hang lets lock i grow from r, or the share from of its length upstream of it if that is not negative: along the comb and the slope of the surface at first, then bending down step by step, never into the body, its tip over the roots of the locks below it.
func (h *hide) hang(i int, r root, skinned bool, from float64, rnd, bell func(int, uint64) float64) lock {
	o := &h.o
	even := from < 0
	_, ids, _ := h.triangle(r.tri)
	long, fine := 0.0, 0.0
	for k, b := range r.bc {
		long, fine = long+b*h.long[ids[k]], fine+b*h.fine[ids[k]]
	}
	long *= 1 + o.Variation*(2*rnd(i, 10)-1)
	lean, tousled := 0.0, 1.0
	if !h.body {
		// No two locks end level or hang side by side all the way.
		long *= 1.08 - 0.25*rnd(i, 43)
		// In pale hair each turned or crossing lock casts a shade that shows.
		tousled = 1 - 0.7*math.Sqrt(pale(h.s.color(h.s.tris[r.tri], r.bc)))
		if lean = evenLean * bell(i, 44); rnd(i, 47) < strayShare {
			lean = math.Copysign(strayLean*(0.5+0.5*rnd(i, 48)), lean)
		}
		lean *= tousled
	}
	half := 0.5 * h.width() * fine * (0.75 + 0.5*rnd(i, 26))
	// near is how near to an eye it may come, whatever its width.
	near := 1.2 * half
	if h.body {
		half *= bodyFine
	} else {
		// Every gap shows as shade in pale hair, and every outline of a wide lock in dark hair.
		half *= combedFine + (1-combedFine)*math.Sqrt(pale(h.s.color(h.s.tris[r.tri], r.bc)))
	}
	along := func(v, n [3]float64) [3]float64 { return sub(v, scale(n, dot(v, n))) }
	_, n := h.over(r.pos)
	if len(o.Ties) > 0 && rnd(i, 42) < tiedFront {
		p := h.upstream(r.pos, long)
		long, r.pos = long+norm(sub(p, r.pos)), p
		_, n = h.over(p)
	}
	comb := o.Comb
	ahead, crest := false, false
	if !h.body && comb == scenesculpt.SculptFurComb {
		comb = scale(comb, maneComb)
		if d, _ := h.over(add(r.pos, [3]float64{0, 0, 0.5 * long})); n[1] > 0.3 && h.front-r.pos[2] < fringe*long && d > 0.2*long {
			// The first of a mane falls over the forehead.
			comb[2], ahead = 0.15, true
			long *= 1.2
		}
	}
	rest := add(scale(comb, 0.8), [3]float64{0, -0.9, 0})
	way := along(o.CombAt(r.pos, rest), n)
	if norm(way) < 1e-6 {
		way = along([3]float64{0, 0, -1}, n)
	}
	way = unit(way)
	// On a ridge, such as a spine or the crest of a neck, the hair parts to both sides.
	back, loose, rise, stray := 0.2, 1.0, 0.35, 0.2
	if len(o.Strokes) > 0 {
		rise *= 0.3
	}
	aside := unit(cross(n, way))
	if aside[1] = 0; norm(aside) > 0.1 && len(o.Strokes) == 0 && len(o.Ties) == 0 {
		aside = unit(aside)
		left, _ := h.over(add(r.pos, scale(aside, 0.3*long)))
		right, _ := h.over(add(r.pos, scale(aside, -0.3*long)))
		if ridge := min(max(min(left, right)/(0.15*long), 0), 1); ridge > 0 {
			// It starts across the ridge, so that no parting shows the short fur.
			back, loose = back*(1+0.5*ridge), 1-0.4*ridge
			if !h.body {
				// A mane is thick: it stands off the neck it falls on.
				loose = 1 + 0.3*ridge
			}
			side := math.Copysign(1, left-right+0.12*long*(2*rnd(i, 11)-1))
			way = unit(along(add(scale(way, 1-0.75*ridge), scale(aside, side*ridge)), n))
		}
	}
	if !h.body && len(o.Strokes) == 0 && len(o.Ties) == 0 && n[1] > maneUp {
		// The slope of a crest would lead its hair along it: it falls to the side nearer to it instead.
		if across, mid, end := h.strip(r.pos, 0.4*long); norm(across) > 0.5 && (end < 0.35 || ahead) {
			top := min((n[1]-maneUp)/0.3, (norm(across)-0.5)/0.2, 1)
			side := math.Copysign(top, dot(sub(r.pos, mid), across)+0.1*long*(rnd(i, 38)-0.5))
			if ahead {
				// Some of it falls straight forward, so that the forehead is not bare between the two sides.
				way, side = add(way, [3]float64{0, 0, 0.8}), 0.8*rnd(i, 39)*side
			}
			way = unit(along(add(scale(way, 1-0.9*top), scale(unit(across), side)), n))
			up := maneRise
			if ahead {
				up /= 4
			}
			rise, crest = rise+up*top, true
			// Combed hair lies side by side, and no lock shows its inside.
			stray -= 0.1 * top
		}
	}
	way = unit(along(add(way, scale([3]float64{bell(i, 12), bell(i, 15), bell(i, 18)}, stray)), n))
	// A lock starts upstream of its place, so that its middle covers it.
	if even {
		from = back * rnd(i, 21)
	}
	if even || !h.body {
		if ti, d := h.s.bare.ClosestWithin(r.pos, nil, 1.5*from*long); ti >= 0 {
			// It does not start on the bare skin beside the hair.
			from = min(from, 0.6*d/long)
		}
	}
	if len(o.Ties) > 0 {
		// Its strands start over the first stretch of it, which ends at the hairline: on the skin before it they would lie apart from the rest.
		from = tiedFrom
		if ti, d := h.s.bare.ClosestWithin(r.pos, nil, 2*from*long); ti >= 0 {
			// Some start a little before it, hair by hair, so that it has no edge.
			from = min(from, (0.6+0.9*rnd(i, 40)*rnd(i, 41))*d/long+0.02*rnd(i, 41)*rnd(i, 41))
		}
	}
	p := sub(r.pos, scale(way, from*long))
	out, m := h.over(p)
	for range 4 {
		if math.Abs(out) < 0.04*long {
			break
		}
		// Upstream of a thin part, such as a dock, there is nothing but the body beside it.
		from /= 2
		p = sub(r.pos, scale(way, from*long))
		out, m = h.over(p)
	}
	p = sub(p, scale(m, out))
	way = unit(along(way, m))
	way = unit(add(way, scale(m, loose*rise*(0.5+rnd(i, 22)))))
	if !h.body && !crest && way[1] > 0.1 {
		// Only a crest throws its hair up: at the root of a tail it would stand in arches.
		way[1] = 0.1
		way = unit(way)
	}
	layer, turn, curl := 0.5+rnd(i, 23), 2*math.Pi*rnd(i, 28), 0.25*bell(i, 36)/hangSteps
	top := even && layer-0.5 > topFrom
	var path, lit [][3]float64
	narrow := func(float64) float64 { return 1 }
	if !h.body {
		// It thins out to single hairs, the more the nearer to the outside it lies.
		thin := 0.2
		if top {
			thin += 0.35 * tousled
		}
		narrow = func(t float64) float64 { return 1 - thin*ease((t-0.5)/0.5) }
	}
	tie, far := o.tie(p)
	if far > 0 {
		path, lit = h.draw(p, m, tie, long, layer, 0.35*curl, turn)
		// The locks close up where they meet.
		narrow = func(t float64) float64 { return 0.3 + 0.7*math.Sqrt(1-t) }
	} else {
		path, lit = h.fall(p, way, m, long, loose*layer, turn, curl, lean)
	}
	if k := h.stop(path, near); k < hangSteps && far == 0 {
		short := max(0.9*float64(k)/hangSteps, 0.15)
		// A stub as wide as a whole lock would be a plate.
		long, half = long*short, half*math.Sqrt(short)
		path, lit = h.fall(p, way, m, long, loose*layer, turn, curl, lean)
	}
	if !h.body && far == 0 {
		top := 0.0
		for _, q := range path {
			top = max(top, (q[1]-path[0][1])/long)
		}
		// What stands up out of a mane is single hairs, not a blade.
		half *= 1 - 0.6*min(max((top-0.12)/0.15, 0), 1)
	}
	clear := 0.5 * h.above(long)
	if far > 0 {
		// Hair drawn flat still lies on the short fur, not in it.
		clear = (tiedShare + tiedLeast*tiedLie) * o.Length
	}
	if far == 0 {
		// A short lock is a small one, not a plate.
		broad := lockBroad * long
		if !h.body {
			broad = max(combedBroad*long*(2-tousled)*(2-tousled), 0.9*h.gap)
		}
		if half = min(half, broad); top {
			// What lies on top is fine, over wide locks that leave nothing bare.
			half *= topFine
		}
	}
	path = h.relax(path, clear)
	rows := rowsAt(path)
	spine, face, lit := rowsOf(path, lit, rows)
	t := h.s.tris[r.tri]
	joints, weights, fromRoot := h.s.rest(t, r.bc, skinned)
	const full = lockVariants - lockWisps
	l := lock{variant: int(rnd(i, 24) * full), flip: rnd(i, 25) < 0.5}
	wisps := wispShare
	if !h.body {
		wisps = maneWisps
	}
	if rnd(i, 37) < wisps && far == 0 {
		l.variant = full + int(rnd(i, 24)*lockWisps)
	}
	for mi := range h.s.morphs {
		var move math3d.Vec3
		if mi < len(h.s.targets[t.part]) {
			move = blend(h.s.targets[t.part][mi].Positions, t.v, r.bc)
		}
		l.morph = append(l.morph, move)
	}
	own := h.s.color(t, r.bc)
	for _, v := range t.v {
		if h.s.covers[t.part][v].Bare >= bareEdge {
			own = [3]float64{}
			for k := range ids {
				own = add(own, scale(h.own[ids[k]], r.bc[k]))
			}
			break
		}
	}
	deep := 1 - pale(own)
	darker, lighter := 0.25, 0.35
	if !h.body {
		// Combed hair shows most of its length, and one colour.
		darker, lighter = 0.12, 0.6
	}
	if far > 0 {
		darker, lighter = 0.03, 0.15
	}
	var first, last [3]float64
	for k, v := range t.v {
		c := &h.s.covers[t.part][v]
		// Hair is darker at its roots and bleached at its tips.
		a, b := pigment(own, 1+darker*deep), pigment(own, 1-lighter*deep)
		if c.Root != nil {
			a = *c.Root
		}
		if c.Tip != nil {
			b = *c.Tip
		}
		first, last = add(first, scale(a, r.bc[k])), add(last, scale(b, r.bc[k]))
	}
	l.spine, l.half, l.rows = spine, half, rows
	// A lock never turns so far that its back shows from the side: that is lit as the inside of the coat, which is black.
	roll := min(max(0.1*loose*bell(i, 27), -0.2), 0.2)
	if !h.body && far == 0 {
		roll = tousled * min(max(0.2*bell(i, 27), -0.4), 0.4)
	}
	l.hue = scale(add(first, last), 0.5)
	// The strands of dark hair are drawn dark against its tips and lie in each other's shade. White hair scatters the light until there is hardly any, and a path tracer would take shade baked into it again at every bounce.
	dark := 1 - pale(l.hue)
	// Neighbours are alike, and every lock is a little of its own; the tips of some are bleached.
	apart := 1.0
	if !h.body {
		apart = 0.3
	}
	if far > 0 {
		// Hair combed flat is one smooth sheet.
		apart = 0.2
		// Most strands are there where the lock starts, so that no short fur shows at the hairline.
		l.start = tiedStart
	}
	tone := math.Exp(apart * dark * (0.3*noise(scale(r.pos, 1/o.Length), o.Seed, 31) + 0.2*bell(i, 30)))
	sun := apart * dark * min(max(0.35+0.5*noise(scale(r.pos, 0.6/o.Length), o.Seed, 34)+0.25*bell(i, 33), 0), 1)
	last = pigment(last, 1-0.18*sun)
	// The shine of hair, which has no colour, is on it from every side.
	root, bright := rootDark, cardBright(dark)
	if !h.body {
		bright = combedBright(dark)
	}
	if far > 0 {
		root = tiedRoot
	}
	first, last = scale(shown(first), root+(1-root)*min(1.4*(1-dark), 1)), shown(last)
	// Bright hair keeps its hue rather than turning yellow or white.
	first = scale(first, min(bright*tone, brightest/max(first[0], first[1], first[2], 1e-6)))
	last = scale(last, min(bright*tone, brightest/max(last[0], last[1], last[2], 1e-6)))
	bend := archTurn
	if !h.body {
		bend = combedTurn
	}
	if far > 0 {
		bend = tiedTurn
	}
	for k, p := range spine {
		t := rows[k]
		js, ws, inv := joints, weights, fromRoot
		if k > 0 && skinned {
			if u, bc, d := h.s.under(p); scenecore5.SkinnedPart(h.s.d, u.part) {
				on, onto := blendSkin(h.s.d.Parts[u.part].Skin, u.v, bc)
				js, ws = mixSkin(joints, weights, on, onto, held(t, d, long))
				inv = h.s.local(js, ws)
			}
		}
		l.joints, l.weights = append(l.joints, js), append(l.weights, ws)
		var toLocal linear
		for k := range 3 {
			toLocal[k] = [3]float64{float64(inv[4*k]), float64(inv[4*k+1]), float64(inv[4*k+2])}
		}
		run := unit(sub(spine[min(k+1, cardRows)], spine[max(k-1, 0)]))
		side := unit(cross(run, face[k]))
		up := cross(side, run)
		side, up = add(scale(side, math.Cos(roll)), scale(up, math.Sin(roll))), sub(scale(up, math.Cos(roll)), scale(side, math.Sin(roll)))
		mix := math.Sqrt(t)
		var c [3]float64
		for e := range c {
			c[e] = min(max(first[e]+(last[e]-first[e])*mix, 0), 1)
		}
		wide := half * narrow(t) / math.Sin(bend)
		// The coat of an animal is lit as the body under it is; a tail or a beard that hangs free as the round of its own hair, whose end faces down no more than its middle.
		coat := lit[k]
		if !h.body {
			d, _ := h.over(p)
			free := min(max(d/(0.3*h.o.Length), 0), 1)
			coat = add(scale(coat, 1-free), scale(face[k], free))
		}
		for x := range lockAcross {
			sin, cos := math.Sincos(bend * (2*float64(x)/(lockAcross-1) - 1))
			q := add(add(p, scale(side, wide*sin)), scale(up, wide*(cos-math.Cos(bend))))
			round := add(scale(side, sin), scale(up, cos))
			l.pos = append(l.pos, array(inv.TransformPoint(vec3(q))))
			l.nrm = append(l.nrm, unit(toLocal.vector(add(scale(coat, 1-roundShare), scale(round, roundShare)))))
			l.side = append(l.side, unit(toLocal.vector(sub(scale(side, cos), scale(up, sin)))))
			l.col = append(l.col, c)
		}
	}
	return l
}

// upstream is the place at the hairline from which hair drawn to a tie runs over p, no farther from it than long.
func (h *hide) upstream(p [3]float64, long float64) [3]float64 {
	step := long / 40
	walk := [][3]float64{p}
	for range 40 {
		if ti, _ := h.s.bare.ClosestWithin(p, nil, 1.5*step); ti >= 0 {
			break
		}
		_, n := h.over(p)
		tie, _ := h.o.tie(p)
		back := sub(p, tie)
		back = sub(back, scale(n, dot(back, n)))
		if norm(back) < 1e-9 {
			break
		}
		q := add(p, scale(unit(back), step))
		d, m := h.over(q)
		p = sub(q, scale(m, d))
		walk = append(walk, p)
	}
	// Where the hairline bends in, as behind an ear, the straight way from there would cross the skin.
	for k := len(walk) - 1; k > 0; k-- {
		crosses := false
		for _, t := range [3]float64{0.25, 0.5, 0.75} {
			q := add(scale(walk[k], 1-t), scale(walk[0], t))
			d, m := h.over(q)
			ti, _ := h.s.bare.ClosestWithin(sub(q, scale(m, d)), nil, 1.5*step)
			crosses = crosses || ti >= 0 && float64(k)*min(t, 1-t) > 2
		}
		if !crosses {
			return walk[k]
		}
	}
	return walk[0]
}

// strip is the level way across the strip of hair around p, as far as d, longer the more level the strip itself runs, the middle of it there and how near p is to an end of it, from 0 to about 0.5.
func (h *hide) strip(p [3]float64, d float64) (across, mid [3]float64, end float64) {
	var near [][3]float64
	for i, q := range h.s.places {
		if e := sub(q, p); h.bears[i] && dot(e, e) < d*d {
			near, mid = append(near, q), add(mid, q)
		}
	}
	if len(near) < 3 {
		return [3]float64{}, p, 1
	}
	mid = scale(mid, 1/float64(len(near)))
	// The strip runs the way its places are spread the most.
	run := [3]float64{0.3, 0.5, 0.8}
	for range 12 {
		var next [3]float64
		for _, q := range near {
			e := sub(q, mid)
			next = add(next, scale(e, dot(e, run)))
		}
		run = unit(next)
	}
	return cross([3]float64{0, 1, 0}, run), mid, math.Abs(dot(sub(mid, p), run)) / d
}

// stop is the step of path at which a lock must end, hangSteps where nothing is in its way: an eye it would hang over, within near of it, or for a mane, a tail or a beard what it falls on and would slide off sideways, such as a shoulder.
func (h *hide) stop(path [][3]float64, near float64) int {
	_, root := h.over(path[0])
	// Hair that grows on top, such as a mane on a crest, may lie along it.
	down, aside := false, root[1] < 0.5
	for k := range path {
		if h.s.face != nil {
			if ti, _ := h.s.face.ClosestWithin(path[k], nil, near); ti >= 0 {
				return k
			}
		}
		if k == 0 || h.body {
			continue
		}
		if d, n := h.over(path[k]); aside && k > hangSteps/4 && n[1] > 0.5 && d < 0.1*h.o.Length {
			return k
		}
		fall := unit(sub(path[k], path[k-1]))[1]
		if down && fall > -0.5 {
			return k
		}
		down = down || fall < -0.75
	}
	return hangSteps
}

// above is how far a lock of length long stays over what it grows on, clear of the short fur there.
func (h *hide) above(long float64) float64 {
	if h.body {
		return 0.01*h.o.Length + 0.04*long
	}
	return 0.01 * h.o.Length
}

// fall is the way a lock of length long hangs from p, whose surface faces m, when it starts off towards way: its middle step by step and the way the coat faces there. It stands off the body by loose, its curl turns on from turn, and it leans aside by lean.
func (h *hide) fall(p, way, m [3]float64, long, loose, turn, curl, lean float64) (path, lit [][3]float64) {
	path, lit = [][3]float64{sub(p, scale(m, 0.01*h.o.Length))}, [][3]float64{m}
	step := long / hangSteps
	// air is how far a lock hangs clear of the body, where nothing holds it up.
	air := 0.0
	for k := 1; k <= hangSteps; k++ {
		t := float64(k) / hangSteps
		weight := h.falls * (1 + 1.5*t) * (1 + air) * (1.15 - min(max(-way[1], 0), 1)) / hangSteps
		way = unit(add(way, [3]float64{0, -weight, 0}))
		if aside := cross([3]float64{0, -1, 0}, m); lean != 0 && norm(aside) > 0.1 {
			way = unit(add(way, scale(unit(aside), lean/hangSteps*2)))
		}
		way = unit(add(way, scale(cross(way, m), curl*math.Sin(turn+5*t))))
		q := add(p, scale(way, step))
		// A lock arches over its root and comes down on the locks below it.
		lift := h.above(long) + 0.1*loose*long*math.Pow(math.Sin(math.Pi*min(1.05*t, 1)), 0.7)*(1-0.55*t)
		for range 2 {
			d, n := h.over(q)
			if d < lift {
				q = add(q, scale(n, lift-d))
			}
			way = unit(sub(q, p))
			q = add(p, scale(way, step))
		}
		q[1] = max(q[1], h.s.floor+0.02*long)
		var d float64
		d, m = h.over(q)
		air = min(max((d-lift)/(0.15*long), 0), 1)
		path, lit = append(path, q), append(lit, m)
		p = q
	}
	return path, lit
}

// reach is how far the hair runs from the place farthest from its tie.
func (s *source) reach(o *Options) float64 {
	far := 0.0
	for pi := range s.weld {
		for v, id := range s.weld[pi] {
			if c := &s.covers[pi][v]; c.Share > 0.05 && c.Bare < 0.5 {
				_, d := o.tie(s.places[id])
				far = max(far, d)
			}
		}
	}
	return max(far, 1e-3)
}

// stands is how far hair drawn to a tie stands off a head that faces up by up, as a share of what it does on its top: at the nape it stays on the head.
func stands(up float64) float64 {
	if up < 0 {
		return max(tiedLevel*(1+2*up), 0)
	}
	return tiedLevel + (1-tiedLevel)*up
}

// draw is the way a lock runs from p, whose surface faces m, flat over what it grows on to where it is tied, step by step, and the way the coat faces there. layer is which of the locks over one another it is, and it strays by sway from the straight way, from turn on.
func (h *hide) draw(p, m, tie [3]float64, long, layer, sway, turn float64) (path, lit [][3]float64) {
	// It starts on the short fur, which would hide its first stretch.
	path, lit = [][3]float64{add(p, scale(m, (tiedShare+tiedLeast*tiedLie)*h.o.Length))}, [][3]float64{m}
	for k := 1; k <= hangSteps; k++ {
		t := float64(k) / hangSteps
		left := sub(tie, p)
		// The way over the surface is longer than the straight one, by less the nearer it is.
		step := min(1.15, 1+0.3*norm(left)/h.o.Length) / float64(hangSteps-k+1)
		q := add(p, scale(left, step))
		q = add(q, scale(unit(cross(left, m)), 6*sway*norm(left)*step*math.Sin(turn+5*t)))
		d, n := h.over(q)
		lift := (tiedShare + tiedLie*max(tiedLeast, (0.88+0.12*(layer-0.5))*math.Sqrt(min(t/0.25, 1))*min((1-t)/0.3, 1)*stands(n[1]))) * h.o.Length
		if t < 0.85 || d < lift {
			q = add(q, scale(n, lift-d))
		}
		path, lit = append(path, q), append(lit, n)
		p, m = q, n
	}
	return path, lit
}

// relax takes the corners out of path, which turns at once where the surface under it does, and keeps it clear of the body by so much.
func (h *hide) relax(path [][3]float64, clear float64) [][3]float64 {
	smooth := func(rounds int) {
		for range rounds {
			was := slices.Clone(path)
			for k := 1; k < len(path)-1; k++ {
				path[k] = add(scale(was[k], 0.4), scale(add(was[k-1], was[k+1]), 0.3))
			}
		}
	}
	// Each time it is kept clear it bends less than the time before.
	for range 3 {
		smooth(3)
		for k := 1; k < len(path); k++ {
			if d, n := h.over(path[k]); d < clear {
				path[k] = add(path[k], scale(n, clear-d))
			}
		}
	}
	smooth(1)
	return path
}

// faceRounds is how often each piece of a lock takes on the way its neighbours face, so that it does not twist back and forth where the surface beneath it does.
const faceRounds = 16

// rowsOf gives the rows of a lock hung along path, whose coat faces lit, at the shares rows of it: their middles, the ways the lock itself faces there, which change smoothly where the surface turns at once, and those of the coat.
func rowsOf(path, lit [][3]float64, rows []float64) (spine, face, coat [][3]float64) {
	n := len(path)
	run := make([][3]float64, n)
	up := make([][3]float64, n)
	for i := range path {
		run[i] = unit(sub(path[min(i+1, n-1)], path[max(i-1, 0)]))
		up[i] = unit(sub(lit[i], scale(run[i], dot(lit[i], run[i]))))
	}
	for range faceRounds {
		was := slices.Clone(up)
		for i := range n {
			v := add(scale(was[i], 2), add(was[max(i-1, 0)], was[min(i+1, n-1)]))
			up[i] = unit(sub(v, scale(run[i], dot(v, run[i]))))
		}
	}
	for _, t := range rows {
		at := t * float64(n-1)
		i := min(int(at), n-2)
		f := at - float64(i)
		between := func(v [][3]float64) [3]float64 { return add(scale(v[i], 1-f), scale(v[i+1], f)) }
		spine, face, coat = append(spine, between(path)), append(face, unit(between(up))), append(coat, unit(between(lit)))
	}
	return spine, face, coat
}

// pigment is the linear colour c with share times its pigment: less of it bleaches brown and red hair towards blond, more darkens it, and white hair, which has none, stays as it is.
func pigment(c [3]float64, share float64) [3]float64 {
	light := min(max(0.21*c[0]+0.72*c[1]+0.07*c[2], 1e-4), 1)
	gain := math.Pow(light, share) / light
	for k := range c {
		// Half of it changes the light alone, which keeps the hue warm.
		c[k] = min(math.Sqrt(math.Pow(min(max(c[k], 1e-4), 1), share)*max(c[k], 1e-4)*gain), 1)
	}
	return c
}

// shown is the colour hair of linear colour c shows, as light as c.
func shown(c [3]float64) [3]float64 {
	bright := func(c [3]float64) float64 { return 0.21*c[0] + 0.72*c[1] + 0.07*c[2] }
	light := bright(c)
	// White hair scatters the light on and on, which brings its colour out.
	warm := hairWarm + hairDeep*pale(c)
	for k := range c {
		c[k] = math.Pow(max(c[k], 0), warm)
	}
	c = scale(c, light/max(bright(c), 1e-9))
	for k := range c {
		c[k] += hairShine * (light - c[k])
	}
	return c
}

// cardBright is how much brighter than the hair is to look the locks are coloured: those of dark hair lie in each other's shade, and the strands drawn on them are darker than they.
func cardBright(dark float64) float64 { return 0.85 + 1.35*dark }

// combedBright is the same for combed hair, whose strands are drawn nearly as light as it and lie side by side in the light.
func combedBright(dark float64) float64 { return 0.95 + 0.9*dark }

// underBright is the same for the short fur under the locks.
const underBright = 4.6

// tiedBright is underBright for hair drawn to a tie, whose short fur shows at the hairline alone, and underGrey how much less colour pale short fur under locks has, dark fur two thirds of that.
const (
	tiedBright = 1.9
	underGrey  = 0.5
	// combedUnder is underBright and combedGrey underGrey for combed hair, at whose edges it shows.
	combedUnder = 2.4
	combedGrey  = 0.35
)

// held is how far the place at share t of a lock moves with the body d below it rather than with the lock's root: the more the nearer the tip and the closer it lies, so that a shoulder that rises takes along the mane that lies on it, while a tail hangs from its root alone.
func held(t, d, long float64) float64 { return 0.85 * t * min(max(1-d/(0.4*long), 0), 1) }

// pale is how near hair of linear colour c comes to white, 0 for brown and darker hair.
func pale(c [3]float64) float64 {
	return ease((0.21*c[0] + 0.72*c[1] + 0.07*c[2] - 0.2) / 0.65)
}

// Cards reports whether p is a coat of cards.
func Cards(p *scenemodel.Part) bool { return masked(p, CardsName) }

// cardLayersOf is how many layers p, a coat of cards of vertex colours vc, has: equal runs of vertices of one alpha each, as its locks repeat within them too. It is 0 when p has lost them.
func cardLayersOf(p *scenemodel.Part, vc []math3d.Vec4) int {
	n, layer := len(vc), 1
	for layer < n && vc[layer].W == vc[0].W {
		layer++
	}
	if n%layer != 0 || len(p.Mesh.Indices)%(3*(n/layer)) != 0 {
		return 0
	}
	for v := range vc {
		if vc[v].W != vc[v/layer*layer].W {
			return 0
		}
	}
	return n / layer
}

// Locked reports whether anything b draws wears a coat of cards.
func Locked(b *scenemodel.Built) bool {
	for _, d := range b.Drawables {
		if d != nil && slices.ContainsFunc(d.Parts, func(p scenemodel.Part) bool { return Cards(&p) }) {
			return true
		}
	}
	return false
}

// lockRow is how many vertices of p, a coat of cards, a row of a lock has: those at one height of the texture.
func lockRow(p *scenemodel.Part) int {
	n := 1
	for n < len(p.Mesh.UVs) && p.Mesh.UVs[n].Y == p.Mesh.UVs[0].Y {
		n++
	}
	return n
}

// lockSize is how many vertices of p, a coat of cards, each lock has.
func lockSize(p *scenemodel.Part) int { return lockRow(p) * (cardRows + 1) }

// rowMiddle is the middle of the row of a lock of p that starts at vertex v.
func rowMiddle(p *scenemodel.Part, v int) [3]float64 {
	return scale(add(array(p.Mesh.Positions[v]), array(p.Mesh.Positions[v+lockRow(p)-1])), 0.5)
}

// widen makes every lock of p wider, by no more than widest, so that fewer of them cover the same surface.
func widen(p *scenemodel.Part, by float64) {
	by = min(by, widest)
	row := lockRow(p)
	m := p.Mesh
	m.Positions = slices.Clone(m.Positions)
	for v := 0; v+row <= len(m.Positions); v += row {
		mid := scale(add(array(m.Positions[v]), array(m.Positions[v+row-1])), 0.5)
		for k := range row {
			m.Positions[v+k] = vec3(add(mid, scale(sub(array(m.Positions[v+k]), mid), by)))
		}
	}
	p.Mesh = m
}
