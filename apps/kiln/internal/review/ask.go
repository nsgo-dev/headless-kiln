package review

import (
	"cmp"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Question is what no measure settles about a model, asked of whoever made it. Tile is the picture that answers it, or "" for all of them, Text the question and Weight how much hangs on it.
type Question struct {
	Tile string `json:"tile"`
	Text string `json:"text"`
	// Pictured says that the sheet has the tile; Spot is where to look when it has not.
	Pictured bool    `json:"pictured"`
	Weight   float64 `json:"-"`
	Spot     *Spot   `json:"-"`
}

// Named is a box around something that the file has a name for but the model does not: a primitive of a sculpt or a bone.
type Named struct {
	Names []string
	Box   math3d.AABB
}

// Shown is a point of the model that the large picture shows, on one of its parts, with the colour it is painted, without light.
type Shown struct {
	At    math3d.Vec3
	Part  int32
	Paint [3]uint8
}

const (
	// askGrown, askMetal, askGlow and askGlass are the shares of what is seen from which a kind of surface is worth a question.
	askGrown = 0.04
	askMetal = 0.15
	askGlow  = 0.03
	askGlass = 0.002
	// askTiles is how many of the questions get a picture of their own.
	askTiles = 4
	// askBare is the share of a side that one stretch without a mark takes to be asked about.
	askBare = 0.12
)

// words are the words of a name in lower case: LeftEye.001 has left and eye.
func words(name string) []string {
	var out []string
	start, prev := -1, ' '
	for i, r := range name {
		letter := unicode.IsLetter(r)
		if start >= 0 && (!letter || unicode.IsUpper(r) && unicode.IsLower(prev)) {
			out, start = append(out, strings.ToLower(name[start:i])), -1
		}
		if letter && start < 0 {
			start = i
		}
		prev = r
	}
	if start >= 0 {
		out = append(out, strings.ToLower(name[start:]))
	}
	return out
}

// called reports whether one of names has one of the words of list, in the singular or the plural.
func called(list string, names ...string) bool {
	want := strings.Fields(list)
	for _, n := range names {
		for _, w := range words(n) {
			if slices.Contains(want, w) || slices.Contains(want, strings.TrimSuffix(w, "s")) {
				return true
			}
		}
	}
	return false
}

// The words by which models name what is asked about.
const (
	eyeWords  = "eye eyeball iris pupil cornea glint eyelid"
	headWords = "head face skull muzzle"
	footWords = "foot feet boot shoe paw hoof hooves claw talon"
	legWords  = "leg shin calf lowerleg"
)

// living are words that only what lives or is made like it has, in groups of which one alone may still be a thing: a camera has an iris, a pitcher a beak.
var living = []string{
	"eyeball iris pupil cornea eyelid", "skull torso pelvis hips", "paw hoof hooves", "snout beak nostril whisker", "thigh shin calf forearm", "ankle wrist eyebrow eyelash",
	"finger thumb toe palm", "pauldron sabaton greave gauntlet gorget",
}

// grown are the kinds of things that grow, each with the tile that shows it and what sets it apart from a bad copy of it. Least is how many pieces have to be called so: one leaf is part of a table.
var grown = []struct {
	words, tile, ask string
	least            int
}{
	{"fur hair mane beard tuft shag", "FUR", "strands that part and lie along the body, or slabs and leaves", 1},
	{"feather plumage", "FEATHERS", "rows that overlap and change in size, or plates stuck on", 1},
	{"moss grass ivy vine fern foliage", "GROWTH", "creeps over and hangs from edges, or sits in lumps", 1},
	{"leaf leave petal flower mushroom branch twig", "GROWTH", "does every stem stand in something, or do some hang in the air", 4},
}

// ask finds the questions worth asking about s, the weightiest first.
func ask(s *surface, sides []side, tones [][]tone, o Options) []Question {
	var out []Question
	for _, q := range []*Question{askFace(s, sides, o), askGrowth(s, sides, o), askSurface(s, sides, tones), askThrough(s, sides), askFeet(s, sides, o), askStretch(s, sides, tones)} {
		if q != nil && q.Spot != nil {
			out = append(out, *q)
		}
	}
	slices.SortStableFunc(out, func(a, b Question) int {
		switch {
		case a.Weight > b.Weight:
			return -1
		case a.Weight < b.Weight:
			return 1
		}
		return 0
	})
	return out
}

// boxesOf are the boxes around the parts of s that match list, or else the named boxes of o that do. A box that holds most of the model says nothing of where the thing is.
func (s *surface) boxesOf(list string, o Options) []math3d.AABB {
	var out []math3d.AABB
	add := func(b math3d.AABB) {
		if float64(b.Size().Len()) < s.diag*0.6 {
			out = append(out, b)
		}
	}
	for i := range s.shells {
		if p := &s.parts[s.shells[i].part]; called(list, cmp.Or(p.label(), p.object)) {
			add(s.shells[i].bounds)
		}
	}
	if len(out) == 0 {
		for _, n := range o.Named {
			if called(list, n.Names...) {
				add(n.Box)
			}
		}
	}
	return out
}

// boxOf is the box around all that match list, and whether there are any.
func (s *surface) boxOf(list string, o Options) (math3d.AABB, bool) {
	box := math3d.AABBEmpty()
	for _, b := range s.boxesOf(list, o) {
		box = box.Union(b)
	}
	return box, !box.Empty()
}

// groupOf is the box around those of what match list that stand together, a few times their own size apart, and are largest together: a small animal at the feet of a large one has eyes as well.
func (s *surface) groupOf(list string, o Options) (math3d.AABB, bool) {
	boxes := s.boxesOf(list, o)
	best, most := math3d.AABBEmpty(), float32(0)
	taken := make([]bool, len(boxes))
	for i := range boxes {
		if taken[i] {
			continue
		}
		taken[i] = true
		box, sum := boxes[i], boxes[i].Size().Len()
		near := min(4*sum, float32(s.diag*0.2))
		for again := true; again; {
			again = false
			wide := math3d.AABB{Min: box.Min.Sub(math3d.Vec3{X: near, Y: near, Z: near}), Max: box.Max.Add(math3d.Vec3{X: near, Y: near, Z: near})}
			for k, b := range boxes {
				if !taken[k] && wide.Intersects(b) {
					taken[k], again = true, true
					box, sum = box.Union(b), sum+b.Size().Len()
				}
			}
		}
		if sum > most {
			best, most = box, sum
		}
	}
	return best, !best.Empty()
}

// creature reports whether the model is or has a creature, by the names in it. Much of a body is also part of things: tables have legs and feet, lamps heads, necks and arms, clocks faces and hands, aircraft noses, tails and wings.
func (s *surface) creature(o Options) bool {
	var names []string
	for i := range s.parts {
		names = append(names, cmp.Or(s.parts[i].label(), s.parts[i].object))
	}
	for _, n := range o.Named {
		names = append(names, n.Names...)
	}
	has := func(list string) bool { return called(list, names...) }
	groups := 0
	for _, g := range living {
		if has(g) {
			groups++
		}
	}
	switch {
	case groups >= 2 || len(s.boxesOf(living[0], o)) >= 2:
		return true
	case len(s.boxesOf(eyeWords, o)) >= 2 && has("head face nose mouth cheek ear"):
		return true
	case has("head") && has("torso pelvis hips spine") && has("leg foot feet arm hand"):
		return true
	}
	// A figure made of parts, such as a robot, has them all.
	return has("head") && has("arm") && has("hand") && has("leg foot feet") && has("body chest")
}

// askFace asks about the face of a creature.
func askFace(s *surface, sides []side, o Options) *Question {
	if !s.creature(o) {
		return nil
	}
	eyes, ok := s.groupOf(eyeWords, o)
	head, has := s.groupOf(headWords, o)
	if !ok && !has {
		return nil
	}
	text := "eyes that look somewhere, or sleepy, bulging or staring; a face with cheeks, brows and folds, or a smooth ball; does any patch or part of it look stuck on"
	r := float64(eyes.Size().Len()) * 0.95
	if !ok {
		eyes, r = head, float64(head.Size().Len())*0.5
		text = "someone who looks somewhere, or a smooth ball; does any patch or part of it look stuck on"
	} else if has {
		r = max(r, float64(head.Size().Len())*0.35)
	}
	return &Question{Tile: "FACE", Weight: 1, Spot: s.fromFront(sides, eyes, min(max(r, s.diag*0.05), s.diag*0.25)), Text: text}
}

// named is the name of part p before what is asked about it.
func named(s *surface, p int32) string {
	if l := s.parts[p].label(); l != "" {
		return "(" + l + ") "
	}
	return ""
}

// fromFront is a close-up of box, r around its middle, from the side nearest the front that shows most of it.
func (s *surface) fromFront(sides []side, box math3d.AABB, r float64) *Spot {
	grow := float32(s.diag * 0.005)
	wide := math3d.AABB{Min: box.Min.Sub(math3d.Vec3{X: grow, Y: grow, Z: grow}), Max: box.Max.Add(math3d.Vec3{X: grow, Y: grow, Z: grow})}
	spot := &Spot{At: box.Center(), From: math3d.Vec3{X: 0.5, Y: 0.2, Z: 0.8}.Norm(), Radius: float32(r)}
	best := 0.0
	for vi := range straightDown {
		v := &sides[vi]
		if v.dir.Z < 0.3 {
			continue
		}
		n := 0
		for i, f := range v.face {
			if f >= 0 && wide.Contains(v.at(i%v.size, i/v.size)) {
				n++
			}
		}
		// What is seen from above is the top of a head.
		if score := float64(n) * (1 - 0.5*float64(v.dir.Y)) * (1 + 0.3*float64(v.dir.Z)); score > best {
			best, spot.From = score, v.dir
		}
	}
	return spot
}

// share is how much of what the level sides show is, and the label of the part that most of that is on.
func (s *surface) share(sides []side, is func(qi, pixel int, f int32) bool) (share float64, part int32) {
	n, total := map[int32]int{}, 0
	for qi, q := range quarters {
		for i, f := range sides[q.side].face {
			if f < 0 {
				continue
			}
			total++
			if is(qi, i, f) {
				n[s.faces[f].part]++
			}
		}
	}
	part = -1
	sum := 0
	for p, c := range n {
		if sum += c; part < 0 || c > n[part] || c == n[part] && p < part {
			part = p
		}
	}
	return float64(sum) / float64(max(total, 1)), part
}

// near is a close-up of part p where the large picture shows it, or nil.
func (s *surface) near(sides []side, p int32, radius float64) *Spot {
	at := s.bounds.Center().Add(math3d.Vec3{X: 0.5, Y: 0.4, Z: 0.8}.Scale(float32(s.diag * 0.4)))
	return s.spotOf(sides, p, at, radius)
}

// askGrowth asks about hair, feathers and plants, the kind that shows most.
func askGrowth(s *surface, sides []side, o Options) *Question {
	var best *Question
	for _, k := range grown {
		if k.least > 1 && len(s.boxesOf(k.words, o)) < k.least {
			continue
		}
		share, part := s.share(sides, func(_, _ int, f int32) bool { return called(k.words, s.parts[s.faces[f].part].label()) })
		q := &Question{Tile: k.tile, Weight: 0.6 + share}
		if share >= askGrown {
			q.Spot, q.Text = s.near(sides, part, s.diag*0.1), named(s, part)+k.ask
		} else if box, ok := s.boxOf(k.words, o); ok {
			spot := s.placeSpot(sides, Place{Box: box})
			spot.Radius = min(spot.Radius, float32(s.diag*0.12))
			q.Spot, q.Weight, q.Text = &spot, 0.75, k.ask
		} else {
			continue
		}
		if best == nil || q.Weight > best.Weight {
			best = q
		}
	}
	return best
}

// askSurface asks about metal or what glows, whichever shows more.
func askSurface(s *surface, sides []side, tones [][]tone) *Question {
	metal := newMetals(s)
	shine, mp := s.share(sides, func(qi, i int, f int32) bool {
		return metal.at(s, &sides[quarters[qi].side], i) > 0.5
	})
	glow, gp := s.share(sides, func(qi, i int, f int32) bool {
		g := tones[qi][i].glow
		return s.parts[s.faces[f].part].material.AlphaMode == render3d.AlphaOpaque && max(g[0], g[1], g[2]) > glowTone/2
	})
	switch {
	case shine >= askMetal && shine >= glow:
		return &Question{Tile: "METAL", Weight: 0.5 + shine, Spot: s.near(sides, mp, s.diag*0.12), Text: named(s, mp) + "dull in hollows and bright on worn edges, or hard-edged spots anywhere, or as clean as plastic"}
	case glow >= askGlow:
		return &Question{Tile: "GLOW", Weight: 0.8, Spot: s.near(sides, gp, s.diag*0.1), Text: named(s, gp) + "lit from within, with depth, or bright plastic"}
	}
	return nil
}

// askThrough asks what can be made out behind glass.
func askThrough(s *surface, sides []side) *Question {
	share, part := s.share(sides, func(_, _ int, f int32) bool {
		p := &s.parts[s.faces[f].part]
		return p.material.Transmission > 0 || p.material.AlphaMode == render3d.AlphaBlend && called("glass window visor lens screen pane bottle jar dome ice water", p.label())
	})
	if share < askGlass {
		return nil
	}
	size := 0.0
	for i := range s.shells {
		if s.shells[i].part == part {
			size = max(size, s.shells[i].size())
		}
	}
	spot := s.near(sides, part, min(max(size*0.6, s.diag*0.04), s.diag*0.2))
	if spot == nil {
		return nil
	}
	return &Question{Tile: "GLASS", Weight: 0.9, Spot: spot, Text: "can you name what is behind " + cmp.Or(s.parts[part].label(), "it") + ", also in REVIEW"}
}

// askFeet asks about what a creature stands on.
func askFeet(s *surface, sides []side, o Options) *Question {
	if !s.creature(o) {
		return nil
	}
	box, ok := s.boxOf(footWords, o)
	if !ok {
		if box, ok = s.boxOf(legWords, o); !ok {
			return nil
		}
	}
	r := min(max(float64(box.Size().Len())*0.6, s.diag*0.06), s.diag*0.25)
	return &Question{Tile: "FEET", Weight: 0.88, Spot: s.fromFront(sides, box, r), Text: "legs, ankles, toes or soles with a shape of their own, or bare pipes, rings and lumps; dirt at the ground, or blotches all over"}
}

// askStretch asks about the largest stretch of a side without a line, a fold or a second colour.
func askStretch(s *surface, sides []side, tones [][]tone) *Question {
	var cells []int
	best, where := 0.0, -1
	var at image.Point
	for qi, q := range quarters {
		v := &sides[q.side]
		n := v.size / plainCell
		bare, hits := make([]bool, n*n), 0
		for c := range bare {
			hit, busy := 0, 0
			for k := range plainCell * plainCell {
				x, y := c%n*plainCell+k%plainCell, c/n*plainCell+k/plainCell
				if v.face[y*v.size+x] < 0 {
					continue
				}
				if hit++; s.changes(v, tones[qi], x, y) {
					busy++
				}
			}
			// Glass is bare by nature, and what is behind it shows.
			if hit >= plainCell*plainCell*2/3 && !s.clear(v.face[(c/n*plainCell+plainCell/2)*v.size+c%n*plainCell+plainCell/2]) {
				hits++
				bare[c] = busy*plainBusy < hit
			}
		}
		if hits < 20 {
			continue
		}
		for c := range bare {
			if !bare[c] {
				continue
			}
			bare[c], cells = false, append(cells[:0], c)
			sum := image.Point{}
			for i := 0; i < len(cells); i++ {
				x, y := cells[i]%n, cells[i]/n
				sum = sum.Add(image.Pt(x, y))
				for _, d := range [4]image.Point{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
					if p := d.Add(image.Pt(x, y)); p.In(image.Rect(0, 0, n, n)) && bare[p.Y*n+p.X] {
						bare[p.Y*n+p.X] = false
						cells = append(cells, p.Y*n+p.X)
					}
				}
			}
			if share := float64(len(cells)) / float64(hits); share > best {
				best, where = share, qi
				// The cell of the stretch nearest to its middle: the middle itself may lie beside it.
				mid := sum.Div(len(cells))
				far := math.MaxInt
				for _, c := range cells {
					if d := image.Pt(c%n, c/n).Sub(mid); d.X*d.X+d.Y*d.Y < far {
						far, at = d.X*d.X+d.Y*d.Y, image.Pt(c%n, c/n)
					}
				}
			}
		}
	}
	if best < askBare {
		return nil
	}
	v := &sides[quarters[where].side]
	p := at.Mul(plainCell).Add(image.Pt(plainCell/2, plainCell/2))
	f := v.face[p.Y*v.size+p.X]
	if f < 0 {
		return nil
	}
	return &Question{Tile: "BARE", Weight: 0.5 + 2*best, Spot: &Spot{At: v.at(p.X, p.Y), From: v.dir, Radius: float32(s.diag * 0.14)},
		Text: fmt.Sprintf("%s%s of the %s in one stretch has no line, fold or second colour: would the real thing", named(s, s.faces[f].part), percent(best), quarters[where].name)}
}

// metals reads how metallic the surface is at a pixel of a side.
type metals struct {
	p    *painter
	maps map[*scenemodel.Texture]*shrunk
}

func newMetals(s *surface) *metals {
	m := &metals{p: newPainterOf(s, func(m *scenemodel.Material) []*scenemodel.Texture {
		if m.Metallic > 0.5 {
			return []*scenemodel.Texture{m.MetallicRoughnessTexture}
		}
		return nil
	})}
	m.maps = m.p.maps
	return m
}

func (m *metals) at(s *surface, v *side, i int) float32 {
	f := &s.faces[v.face[i]]
	pt := &s.parts[f.part]
	d := m.maps[pt.material.MetallicRoughnessTexture]
	if d == nil || pt.material.Metallic <= 0.5 || len(pt.mesh.UVs) != len(pt.mesh.Positions) {
		return pt.material.Metallic
	}
	w := s.weights(f, v.at(i%v.size, i/v.size))
	uv := pt.mesh.UVs
	a, b, c := uv[f.corner[0]], uv[f.corner[1]], uv[f.corner[2]]
	return pt.material.Metallic * d.at(float64(a.X*w[0]+b.X*w[1]+c.X*w[2]), float64(a.Y*w[0]+b.Y*w[1]+c.Y*w[2]), m.p.density[f.part]*v.perPixel)[2] / 255
}

// weights are how near q on f is to each of its corners, 1 together.
func (s *surface) weights(f *face, q math3d.Vec3) [3]float32 {
	a, b, c := s.pos[f.v[0]], s.pos[f.v[1]], s.pos[f.v[2]]
	w0 := b.Sub(q).Cross(c.Sub(q)).Dot(f.normal) / float32(2*f.area)
	w1 := c.Sub(q).Cross(a.Sub(q)).Dot(f.normal) / float32(2*f.area)
	w0, w1 = min(1, max(0, w0)), min(1, max(0, w1))
	return [3]float32{w0, w1, max(0, 1-w0-w1)}
}

// clear reports whether face f, or none at -1, lets through what is behind it.
func (s *surface) clear(f int32) bool {
	if f < 0 {
		return false
	}
	m := s.parts[s.faces[f].part].material
	return m.Transmission > 0 || m.AlphaMode == render3d.AlphaBlend
}

// shown are the points that a picture from dir shows, one of four of them, without what can be looked through.
func (s *surface) shown(p *painter, dir math3d.Vec3) []Shown {
	v := s.lookFrom(dir, s.bounds, sideSize)
	var out []Shown
	for i, t := range p.paint(s, &v) {
		if x, y := i%v.size, i/v.size; v.face[i] >= 0 && x%2 == 0 && y%2 == 0 && !s.clear(v.face[i]) {
			c := [3]uint8{}
			for k := range c {
				c[k] = uint8(max(t.c[k], t.glow[k]))
			}
			out = append(out, Shown{v.at(x, y), s.faces[v.face[i]].part, c})
		}
	}
	return out
}
