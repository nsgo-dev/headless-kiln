// Package scenetailor fits the garments of a sculpt, written as one primitive each with shape: garment: it gives them the surface and the cloth they need, tells trunk, limbs and head apart by what the file calls them, and lays what they carry, such as buttons and ornaments. scenelay cuts the cloth itself.
package scenetailor

import (
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// Shape is the shape of a garment.
const Shape = scenesculpt.Garment

// resolution is what a garment is sampled at along its longest side, and long the same for one that reaches over arms or legs.
const resolution, long = 224, 352

// Is reports whether p is a garment.
func Is(p *scenesculpt.SculptPrimitive) bool {
	return strings.ToLower(strings.TrimSpace(p.Shape)) == Shape
}

// Complete is doc with what its garments leave out filled in: one without a group gets a group of surfaces of their own, one without a material a cloth, and one without a name that of its style. A document without garments comes back as it is, and so does one that is complete.
func Complete(doc *scenesculpt.SculptDoc) *scenesculpt.SculptDoc {
	if doc == nil || !slices.ContainsFunc(doc.Primitives, func(p scenesculpt.SculptPrimitive) bool { return Is(&p) }) {
		return doc
	}
	d := *doc
	d.Primitives = slices.Clone(doc.Primitives)
	free := func(name string, taken func(string) bool) string {
		for taken(name) {
			name += "-cloth"
		}
		return name
	}
	groups, material := map[int]string{}, ""
	for i := range d.Primitives {
		p := &d.Primitives[i]
		if !Is(p) {
			continue
		}
		if p.Name == "" {
			name := strings.ToLower(strings.TrimSpace(p.Style))
			if name == "" {
				name = scenelay.GarmentStyles[0]
			}
			p.Name = free(name, func(n string) bool {
				return slices.ContainsFunc(d.Primitives, func(q scenesculpt.SculptPrimitive) bool { return q.Name == n }) || slices.ContainsFunc(d.Groups, func(g scenesculpt.SculptGroup) bool { return strings.TrimSpace(g.Name) == n })
			})
		}
		if strings.TrimSpace(p.Group) == "" {
			style := strings.ToLower(strings.TrimSpace(p.Style))
			res, want := resolution, "garments"
			if style != "" && style != "waistcoat" && style != "apron" || p.Cut != nil && p.Cut.Sleeves != nil && *p.Cut.Sleeves > 0 {
				res, want = long, "clothes"
			}
			group := groups[res]
			if group == "" {
				group = free(want, func(n string) bool {
					return slices.ContainsFunc(d.Groups, func(g scenesculpt.SculptGroup) bool { return strings.TrimSpace(g.Name) == n })
				})
				groups[res] = group
				d.Groups = append(slices.Clip(d.Groups), scenesculpt.SculptGroup{Name: group, Surface: "separate", Shells: "member", Resolution: &res})
			}
			p.Group = group
		}
		if strings.TrimSpace(p.Material) == "" {
			if material == "" {
				material = free("garment", func(n string) bool {
					return slices.ContainsFunc(d.Materials, func(m scenesculpt.SculptMaterial) bool { return strings.TrimSpace(m.Name) == n })
				})
				d.Materials = append(slices.Clip(d.Materials), scenesculpt.SculptMaterial{Name: material, Surface: "cloth"})
			}
			p.Material = material
		}
		d.Materials = colors(p, d.Materials)
	}
	return &d
}

// gilt is the material of ornaments and buttons whose colour nothing says.
const gilt = "gilt"

// colors names the colour of p's buttons and ornaments where it leaves it out: gilt, or on a jacket or a shirt that of horn and shell. It returns the sculpt's materials with the gilt, when they need it and have none.
func colors(p *scenesculpt.SculptPrimitive, materials []scenesculpt.SculptMaterial) []scenesculpt.SculptMaterial {
	cut := scenelay.CutSpec{}
	if p.Cut != nil {
		cut = *p.Cut
	}
	motifs := strings.TrimSpace(cut.Back+cut.Chest+cut.HemBand) != ""
	need := false
	if strings.TrimSpace(cut.ButtonColor) == "" {
		switch strings.ToLower(strings.TrimSpace(p.Style)) {
		case "jacket":
			cut.ButtonColor = "#4b3423"
		case "shirt":
			cut.ButtonColor = "#f3eee2"
		default:
			cut.ButtonColor, need = gilt, cut.Buttons != nil && *cut.Buttons > 0
		}
	}
	if strings.TrimSpace(cut.MotifColor) == "" {
		cut.MotifColor, need = gilt, need || motifs
	}
	p.Cut = &cut
	if need && !slices.ContainsFunc(materials, func(m scenesculpt.SculptMaterial) bool { return strings.TrimSpace(m.Name) == gilt }) {
		metal, rough := 1.0, .32
		materials = append(slices.Clip(materials), scenesculpt.SculptMaterial{Name: gilt, Color: "#e3b04a", Metallic: &metal, Roughness: &rough})
	}
	return materials
}

// Part is what a primitive is of the body.
type Part int

// The parts of a body: what a garment is worn on, what sticks out of it, and what belongs to none of them.
const (
	Other Part = iota
	Trunk
	Arm
	Hand
	Leg
	Foot
	Head
)

var partWords = []struct {
	part  Part
	words string
}{
	{Hand, "hand hands palm paw paws wrist fist finger fingers thumb mitten mittens glove gloves"},
	{Arm, "arm arms upperarm forearm lowerarm armupper armlower elbow bicep biceps sleeve sleeves armsleeve clavicle collarbone"},
	{Foot, "foot feet toe toes boot boots shoe shoes sole ankle hoof heel"},
	{Leg, "leg legs upperleg lowerleg thigh thighs shin shins calf calves knee knees"},
	{Head, "head skull cranium neck jaw chin cheek cheeks muzzle face"},
	{Trunk, "torso body trunk chest bust breast thorax ribcage waist belly tummy stomach abdomen hip hips pelvis rump spine shoulders"},
}

// words are the words of a name: what capitals, digits and signs part, in lower case, and the whole of it.
func words(name string) []string {
	var out []string
	var w []rune
	flush := func() {
		if len(w) > 1 {
			out = append(out, strings.ToLower(string(w)))
		}
		w = w[:0]
	}
	last := ' '
	for _, r := range name {
		if !unicode.IsLetter(r) {
			flush()
		} else {
			if unicode.IsUpper(r) && !unicode.IsUpper(last) {
				flush()
			}
			w = append(w, r)
		}
		last = r
	}
	flush()
	return append(out, strings.ToLower(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return r
		}
		return -1
	}, name)))
}

// partOf is the part name says it is.
func partOf(name string, aside bool) Part {
	ws := words(name)
	if slices.Contains(ws, "shoulder") {
		// A pair of them holds the arms, a single one is the top of the trunk.
		if aside {
			return Arm
		}
		return Trunk
	}
	// bootLeg and sleeveArm are a leg and an arm, so the last word counts most.
	for _, w := range slices.Backward(ws) {
		for _, p := range partWords {
			if slices.Contains(strings.Fields(p.words), w) {
				return p.part
			}
		}
	}
	return Other
}

// of is the part primitive p is, by its name, or without one its bone or its group; aside says that it stands beside the middle of the body.
func of(p *scenesculpt.SculptPrimitive, aside bool) Part {
	if Is(p) || p.Cover != nil {
		return Other
	}
	for _, w := range words(p.Group) {
		if slices.Contains(strings.Fields("hair beard hat cap helmet bag straps jewelry"), w) {
			return Other
		}
	}
	for _, n := range []string{p.Name, p.Bone, p.Group} {
		if n = strings.TrimSpace(n); n != "" {
			return partOf(n, aside)
		}
	}
	return Other
}

func union(p *scenesculpt.SculptPrimitive) bool {
	op := strings.ToLower(strings.TrimSpace(p.Op))
	return op == "" || op == "union"
}

// Order moves each garment that stands before a part of the body in the file to right after the last of them: it is cut to the whole body wherever it is written.
func Order(doc *scenesculpt.SculptDoc, list []scenesculpt.ExpandedPrim) []scenesculpt.ExpandedPrim {
	last := -1
	for k := range list {
		p := &doc.Primitives[list[k].Src]
		named := slices.ContainsFunc(doc.Primitives, func(g scenesculpt.SculptPrimitive) bool {
			if !Is(&g) {
				return false
			}
			on := g.On
			if g.Cut != nil {
				on += " " + g.Cut.Arms + " " + g.Cut.Legs + " " + g.Cut.Head
			}
			return p.Name != "" && slices.Contains(split(on), p.Name) || p.Group != "" && slices.Contains(split(on), strings.TrimSpace(p.Group))
		})
		if union(p) && !Is(p) && (named || of(p, false) != Other) {
			last = k
		}
	}
	first := slices.IndexFunc(list, func(e scenesculpt.ExpandedPrim) bool { return Is(&doc.Primitives[e.Src]) })
	if first < 0 || first > last {
		return list
	}
	var out, early []scenesculpt.ExpandedPrim
	for k := range list {
		if k < last && Is(&doc.Primitives[list[k].Src]) {
			early = append(early, list[k])
			continue
		}
		out = append(out, list[k])
		if k == last {
			out = append(out, early...)
		}
	}
	return out
}

// split is the names a key lists, parted by commas or spaces.
func split(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
}

// Body is what Fit reads of a sculpt: the primitives compiled before the garment and where each came from, how to make a solid of some of them, and how to look up a name.
type Body struct {
	Doc    *scenesculpt.SculptDoc
	Prims  []scenesculpt.CompiledPrim
	Groups []scenesculpt.CompiledGroup
	Srcs   []int
	Src    int
	// Solid is the solid of members, and Find the primitives name stands for at key.
	Solid func(members []int32) scenelay.Solid
	// Resolution is that of the garment's own surface, 0 when it shares one.
	Resolution int
	Find       func(key, name string) ([]int32, error)
	Field      func(parts ...any) string
}

// Fit cuts the garment p to the body b, and lists the primitives whose bones it follows.
func Fit(b *Body, p *scenesculpt.SculptPrimitive) (*scenelay.Garment, []int32, []scenesculpt.SculptNote, error) {
	var parts [Head + 1][]int32
	lo, hi := math.Inf(1), math.Inf(-1)
	for i := range b.Prims {
		if cp := &b.Prims[i]; cp.Op == "union" {
			l, h := scenesculpt.PrimBounds(cp)
			lo, hi = min(lo, l[0], -h[0]), max(hi, h[0], -l[0])
		}
	}
	middle := 0.0
	if b.Doc.Mirror == "" {
		middle = (lo + hi) / 2
	}
	given := map[Part]string{}
	if p.Cut != nil {
		given[Arm], given[Leg], given[Head] = p.Cut.Arms, p.Cut.Legs, p.Cut.Head
	}
	given[Trunk] = p.On
	keys := map[Part][]any{Trunk: {"on"}, Arm: {"cut", "arms"}, Leg: {"cut", "legs"}, Head: {"cut", "head"}}
	taken := make([]bool, len(b.Prims))
	for _, part := range []Part{Trunk, Arm, Leg, Head} {
		for _, name := range names(b.Doc, given[part]) {
			ms, err := b.Find(b.Field(keys[part]...), name)
			if err != nil {
				return nil, nil, nil, err
			}
			for _, m := range ms {
				if b.Prims[m].Op == "union" && !taken[m] && b.Prims[m].Shape != "eye" {
					taken[m] = true
					parts[part] = append(parts[part], m)
				}
			}
		}
	}
	var worn []*scenelay.Garment
	floor := math.Inf(1)
	for i := range b.Prims {
		cp := &b.Prims[i]
		if cp.Op != "union" || cp.Group >= 0 && b.Groups[cp.Group].Op != "union" {
			continue
		}
		if g, ok := cp.Lay.(*scenelay.Garment); ok {
			worn = append(worn, g)
			continue
		}
		l, h := scenesculpt.PrimBounds(cp)
		aside := min(math.Abs(l[0]-middle), math.Abs(h[0]-middle)) > .3*(h[0]-l[0]) || (l[0]-middle)*(h[0]-middle) > 0 || math.Abs((l[0]+h[0])/2-middle) > .15*(h[0]-l[0])
		part := of(&b.Doc.Primitives[b.Srcs[i]], aside)
		if part == Foot || part == Leg || part == Trunk {
			floor = min(floor, l[1])
		}
		if part == Other || taken[i] || strings.TrimSpace(given[part]) != "" {
			continue
		}
		parts[part] = append(parts[part], int32(i))
	}
	if len(parts[Trunk]) == 0 {
		return nil, nil, nil, scenesculpt.SculptFieldErrFix(b.Field("on"), "set on to the names of the parts of the trunk, such as on: chest waist hips, or name them torso, chest, waist, hips or belly", "a garment needs the body it is worn on, and no part before it is called one")
	}
	slices.Sort(parts[Trunk])
	f := &scenelay.Figure{Trunk: b.Solid(parts[Trunk]), Worn: worn, Floor: floor, Resolution: b.Resolution, Parts: len(parts[Trunk])}
	f.Lo, f.Hi = bounds(b.Prims, parts[Trunk])
	if len(parts[Head]) > 0 {
		f.Head = b.Solid(parts[Head])
	}
	f.Arms = limbs(b, f, parts[Arm], middle)
	f.Legs = limbs(b, f, parts[Leg], middle)
	for _, l := range f.Legs {
		f.Floor = min(f.Floor, l.Lo[1])
	}
	cloth := p.Cloth()
	cloth.Belt = belt(b.Doc, p)
	g, err := scenelay.NewGarment(f, p.Style, p.Cut, cloth)
	if err != nil {
		return nil, nil, nil, err
	}
	var notes []scenesculpt.SculptNote
	if len(f.Arms) == 0 && !slices.Contains([]string{"skirt", "trousers", "apron", "cape"}, strings.ToLower(strings.TrimSpace(p.Style))) {
		notes = append(notes, scenesculpt.SculptNote{Src: b.Src, Code: diag.CodeSculptKeyIgnored, Field: b.Field("style"), Key: "style", Why: "the body has no part called an arm, so the cloth has no holes or sleeves for them", Fix: "name the arms, such as armL or upperArm, or set cut: {arms: <their name>}"})
	}
	under := slices.Concat(parts[Trunk], parts[Arm], parts[Leg])
	slices.Sort(under)
	return g, under, notes, nil
}

// belt is the first level band round the garment p of doc, nil for none: what gathers its folds.
func belt(doc *scenesculpt.SculptDoc, p *scenesculpt.SculptPrimitive) *scenelay.Belt {
	if p.Name == "" {
		return nil
	}
	for i := range doc.Primitives {
		b := &doc.Primitives[i]
		if strings.ToLower(strings.TrimSpace(b.Shape)) != "band" || strings.TrimSpace(b.On) != p.Name || b.Around != nil || b.Frame != "" || b.Width.Keys != nil || max(math.Abs(b.Rot[0]), math.Abs(b.Rot[2])) > .3 {
			continue
		}
		return &scenelay.Belt{At: b.Pos[1], Half: b.Width.Num / 2}
	}
	return nil
}

// names are those s lists: s itself when something is called that, else its words.
func names(doc *scenesculpt.SculptDoc, s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	for i := range doc.Primitives {
		if doc.Primitives[i].Name == s {
			return []string{s}
		}
	}
	for i := range doc.Groups {
		if strings.TrimSpace(doc.Groups[i].Name) == s {
			return []string{s}
		}
	}
	return split(s)
}

// bounds is the box of members with their reflections.
func bounds(prims []scenesculpt.CompiledPrim, members []int32) (lo, hi [3]float64) {
	lo, hi = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, m := range members {
		cp := &prims[m]
		l, h := scenesculpt.PrimBounds(cp)
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], l[k]), max(hi[k], h[k])
			if cp.MirrorAxis != "" && scenesculpt.AxisIdx(cp.MirrorAxis) == k {
				lo[k], hi[k] = min(lo[k], -h[k]), max(hi[k], -l[k])
			}
		}
	}
	return lo, hi
}

// bone is a length of a limb: a part's centre line with its radius at each place, and the part.
type bone struct {
	line   [][3]float64
	radius []float64
	prim   int32
	flip   bool
	sleeve bool
}

// centre is the centre line of cp, nil for a shape without one.
func centre(cp *scenesculpt.CompiledPrim) (line [][3]float64, radius []float64) {
	long := func(half [3]float64, round float64) {
		k := 0
		for j := 1; j < 3; j++ {
			if half[j] > half[k] {
				k = j
			}
		}
		r := (half[0]+half[1]+half[2]-half[k])/2 + round
		ax := [3]float64{}
		ax[k] = 1
		if cp.Rotated {
			ax = [3]float64{cp.Rot[0][k], cp.Rot[1][k], cp.Rot[2][k]}
		}
		l := max(half[k]-r, .02*r)
		for _, s := range []float64{-l, l} {
			line = append(line, [3]float64{cp.Pos[0] + s*ax[0], cp.Pos[1] + s*ax[1], cp.Pos[2] + s*ax[2]})
			radius = append(radius, r)
		}
	}
	switch {
	case cp.Tube != nil:
		for k := range cp.Tube.Segs {
			s := &cp.Tube.Segs[k]
			if k == 0 {
				line, radius = append(line, s.A), append(radius, s.Ra)
			}
			line, radius = append(line, s.B), append(radius, s.Rb)
		}
	case cp.Shape == "capsule":
		return [][3]float64{cp.A, cp.B}, []float64{cp.R1, cp.R2}
	case cp.Shape == "sphere":
		long([3]float64{cp.R1, cp.R1, cp.R1}, 0)
	case cp.Shape == "ellipsoid":
		long(cp.Radii, 0)
	case cp.Shape == "box":
		long(cp.HalfSize, cp.Round)
	}
	return line, radius
}

// limbs joins members into limbs, each from where it leaves the trunk outwards.
func limbs(b *Body, f *scenelay.Figure, members []int32, middle float64) []scenelay.Limb {
	slices.Sort(members)
	var bones []bone
	for _, m := range members {
		cp := &b.Prims[m]
		line, radius := centre(cp)
		if len(line) < 2 {
			continue
		}
		sleeve := slices.ContainsFunc(words(b.Doc.Primitives[b.Srcs[m]].Name), func(w string) bool { return strings.HasPrefix(w, "sleeve") })
		bones = append(bones, bone{line: line, radius: radius, prim: m, sleeve: sleeve})
		if cp.MirrorAxis != "" {
			ax := scenesculpt.AxisIdx(cp.MirrorAxis)
			other := slices.Clone(line)
			for k := range other {
				other[k][ax] = -other[k][ax]
			}
			bones = append(bones, bone{line: other, radius: radius, prim: m, flip: true, sleeve: sleeve})
		}
	}
	if slices.ContainsFunc(bones, func(x bone) bool { return !x.sleeve }) {
		// A sleeve over an arm says nothing more about where that runs.
		bones = slices.DeleteFunc(bones, func(x bone) bool { return x.sleeve })
	}
	// Bones of one side whose lines come within reach of each other are one limb.
	limb := make([]int, len(bones))
	for k := range limb {
		limb[k] = k
	}
	side := func(x *bone) bool { return x.line[0][0]+x.line[len(x.line)-1][0] > 2*middle }
	for range bones {
		for i := range bones {
			for j := range bones {
				if limb[i] != limb[j] && side(&bones[i]) == side(&bones[j]) && touch(&bones[i], &bones[j]) {
					limb[i], limb[j] = min(limb[i], limb[j]), min(limb[i], limb[j])
				}
			}
		}
	}
	var out []scenelay.Limb
	for k := range bones {
		if limb[k] != k {
			continue
		}
		var own []bone
		var ms []int32
		for j := range bones {
			if limb[j] == k {
				own, ms = append(own, bones[j]), append(ms, bones[j].prim)
			}
		}
		l := chain(f, own)
		// What has no line of its own, such as a cuff, and a sleeve over the arm, belong to all.
		for _, m := range members {
			if !slices.ContainsFunc(bones, func(x bone) bool { return x.prim == m }) {
				ms = append(ms, m)
			}
		}
		slices.Sort(ms)
		ms = slices.Compact(ms)
		l.Solid = b.Solid(ms)
		l.Lo, l.Hi = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for i, q := range l.Line {
			for c := range 3 {
				l.Lo[c], l.Hi[c] = min(l.Lo[c], q[c]-1.25*l.Radius[i]), max(l.Hi[c], q[c]+1.25*l.Radius[i])
			}
		}
		out = append(out, l)
	}
	return out
}

func touch(a, b *bone) bool {
	for i, p := range a.line {
		for j, q := range b.line {
			if scenesculpt.Dist3(p, q) < 1.3*(a.radius[i]+b.radius[j]) {
				return true
			}
		}
	}
	return false
}

// chain strings bones together from the one nearest the trunk's inside outwards.
func chain(f *scenelay.Figure, bones []bone) scenelay.Limb {
	best, at, turn := math.Inf(1), 0, false
	for k := range bones {
		b := &bones[k]
		n := len(b.line) - 1
		for _, end := range []int{0, n} {
			if d := f.Trunk(b.line[end]); d < best-1e-9 {
				best, at, turn = d, k, end == n
			}
		}
	}
	var l scenelay.Limb
	take := func(k int, turn bool) {
		b := bones[k]
		if turn {
			b.line, b.radius = slices.Clone(b.line), slices.Clone(b.radius)
			slices.Reverse(b.line)
			slices.Reverse(b.radius)
		}
		for i, p := range b.line {
			// What the line has run through already adds nothing.
			if slices.ContainsFunc(l.Line[:max(len(l.Line)-1, 0)], func(q [3]float64) bool { return scenesculpt.Dist3(p, q) < .6*b.radius[i] }) {
				continue
			}
			l.Line, l.Radius = append(l.Line, p), append(l.Radius, b.radius[i])
		}
		bones = slices.Delete(slices.Clone(bones), k, k+1)
	}
	take(at, turn)
	for len(bones) > 0 {
		tail := l.Line[len(l.Line)-1]
		best, at, turn = math.Inf(1), 0, false
		for k := range bones {
			b := &bones[k]
			n := len(b.line) - 1
			for _, end := range []int{0, n} {
				if d := scenesculpt.Dist3(tail, b.line[end]); d < best-1e-9 {
					best, at, turn = d, k, end == n
				}
			}
		}
		take(at, turn)
	}
	if len(l.Line) == 1 {
		q := l.Line[0]
		q[1] -= .1 * l.Radius[0]
		l.Line, l.Radius = append(l.Line, q), append(l.Radius, l.Radius[0])
	}
	return l
}
