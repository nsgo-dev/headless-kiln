package scenebody

import (
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// Shape is the shape of a body.
const Shape = "body"

// Head is the frame a body sets for its head: its origin between the ears at the height of the jaw's corners, +y up and +z ahead, one unit from the chin to the crown.
const Head = "head"

// What a body is sampled at along its height when the file does not say, and its clothes and its shoes for one of that.
const (
	resolution = 256
	clothShare = 1.25
	shoeShare  = .75
)

// How the hand of a body hangs: its fingers a little curled and side by side.
const easyCurl, easySpread = .16, .15

var hex = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func lower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// Is reports whether p is a body.
func Is(p *scenesculpt.SculptPrimitive) bool { return lower(p.Shape) == Shape }

// choice is the value written for a key, or the first of those it may have.
func choice(v string, all []string) string {
	if v = lower(v); v == "" {
		return all[0]
	}
	return v
}

// specOf is what p changes, nothing without a body.
func specOf(p *scenesculpt.SculptPrimitive) scenelay.BodySpec {
	if p.Body == nil {
		return scenelay.BodySpec{}
	}
	return *p.Body
}

// Complete is doc with its body laid out: its parts after the primitives of the file, the groups and materials of its clothes, the frame of its head, and its bones when the file has none. A document without a body comes back as it is, and so does one that is complete or whose body Expand refuses.
func Complete(doc *scenesculpt.SculptDoc) *scenesculpt.SculptDoc {
	if doc == nil {
		return doc
	}
	i := slices.IndexFunc(doc.Primitives, func(p scenesculpt.SculptPrimitive) bool { return Is(&p) })
	if i < 0 || slices.ContainsFunc(doc.Primitives, func(p scenesculpt.SculptPrimitive) bool { return p.Laid }) || check(doc, i) != nil {
		return doc
	}
	d := *doc
	d.Primitives, d.Materials = slices.Clone(doc.Primitives), slices.Clip(doc.Materials)
	p := &d.Primitives[i]
	if p.Name == "" {
		p.Name = Shape
	}
	s := specOf(p)
	if d.Resolution == 0 {
		d.Resolution = resolution
	}
	if strings.TrimSpace(d.Mirror) == "" {
		// The body has two sides, and what the file says of the rest still holds.
		d.Mirror = "x"
		for k := range d.Primitives {
			if q := &d.Primitives[k]; q.Mirror == nil {
				no := false
				q.Mirror = &no
			}
		}
	}
	style := choice(p.Style, scenelay.BodyStyles)
	f := figures[style].built(builds[choice(s.Build, scenelay.BodyBuilds)][style == "woman"])
	f.trunk = closer(f.trunk)
	tall := f.tall
	if s.Height != nil {
		tall = *s.Height
	}
	head := f.head * tall / f.tall
	if choice(s.Build, scenelay.BodyBuilds) == "heroic" {
		head *= heroicHead
	}
	if s.Heads != nil {
		head = tall / *s.Heads
	}
	// Below the chin all of it grows alike, and the head takes the rest.
	size := (tall - head) / f.chin
	f.head = head / size
	b := &body{figure: &f, name: p.Name, u: f.tall / 1.7}

	paint := func(key, v string, rough float64) string {
		if v = strings.TrimSpace(v); !hex.MatchString(v) {
			return v
		}
		name := p.Name + "." + key
		d.Materials = append(d.Materials, scenesculpt.SculptMaterial{Name: name, Color: v, Roughness: &rough})
		return name
	}
	shirt, trousers, shoes := paint("shirt", s.Shirt, .92), paint("trousers", s.Trousers, .92), paint("shoes", s.Shoes, .5)
	sole := shoes
	if s.Sole != "" {
		sole = paint("sole", s.Sole, .8)
	}
	sleeve, cuff := -1.0, b.hip[1]
	bareArm, bareLeg := sleeve, cuff
	if shirt != "" {
		sleeve = b.sleeve
		if s.Sleeves != nil {
			sleeve = *s.Sleeves
		}
		reach := b.upper + b.fore
		sleeve = min(max(sleeve*reach, .09*b.u), reach-.004)
		bareArm = sleeve - .035*b.u
	}
	if trousers != "" {
		long := 1.0
		if s.Legs != nil {
			long = *s.Legs
		}
		high, low := b.hip[1]-.14*b.u, b.ankle[1]+.038*b.u
		cuff = high - long*(high-low)
		bareLeg = cuff + .04*b.u
	}
	b.measure()
	b.on = layer{name: p.Name + "."}
	b.skin(shirt == "" || trousers == "", bareArm, bareLeg)
	if shoes == "" {
		b.barefoot()
	}
	group := func(share float64) {
		res := max(16, int(math.Round(share*float64(d.Resolution))))
		d.Groups = append(slices.Clip(d.Groups), scenesculpt.SculptGroup{Name: b.on.group, Surface: "separate", Resolution: &res})
	}
	if trousers != "" {
		top := b.hem + .035*b.u
		if shirt == "" {
			top = b.hip[1] + .09*b.u
		}
		b.trousers(trousers, top, cuff)
		group(clothShare)
	}
	if shirt != "" {
		b.shirt(shirt, sleeve)
		group(clothShare)
	}
	if shoes != "" {
		b.shoes(shoes, sole)
		group(shoeShare)
	}
	skeleton := len(d.Bones) == 0
	if skeleton {
		d.Bones = b.bones(size)
		if d.SkinBlend == nil {
			blend := .05 * size * b.u
			d.SkinBlend = &blend
		}
		onHead(&d)
	}
	for k := range b.parts {
		q := &b.parts[k]
		if !skeleton {
			q.bone, q.bones = "", nil
		}
		d.Primitives = append(d.Primitives, q.primitive(size, p))
	}
	wrist, tip := b.wristAt()
	both := true
	hand := scenesculpt.SculptPrimitive{Name: p.Name + ".hand", Shape: "hand", Mirror: &both, Material: p.Material, Color: p.Color, A: scaled(wrist, size), B: scaled(tip, size), Up: b.outward(), Hand: &scenelay.HandSpec{Curl: new(easyCurl), Spread: new(easySpread), Broad: new(b.palm)}, Laid: true}
	if skeleton {
		hand.Bone = handBone
	}
	d.Primitives = append(d.Primitives, hand)
	if !slices.ContainsFunc(d.Frames, func(f scenesculpt.SculptFrame) bool { return strings.TrimSpace(f.Name) == Head }) {
		d.Frames = append(slices.Clip(d.Frames), scenesculpt.SculptFrame{Name: Head, Pos: scaled(b.headAt(), size), Scale: &head})
	}
	return &d
}

func scaled(v vec, s float64) vec { return vec{s * v[0], s * v[1], s * v[2]} }

// onHead binds what stands in the head's frame to the head.
func onHead(d *scenesculpt.SculptDoc) {
	in := map[string]bool{}
	for _, g := range d.Groups {
		in[strings.TrimSpace(g.Name)] = strings.TrimSpace(g.Frame) == Head
	}
	for i := range d.Primitives {
		p := &d.Primitives[i]
		frame := strings.TrimSpace(p.Frame)
		if p.Bone == "" && len(p.Bones) == 0 && (frame == Head || frame == "" && in[strings.TrimSpace(p.Group)]) && !slices.ContainsFunc(p.Points, func(q scenesculpt.SculptTubePoint) bool { return q.Bone != "" }) {
			p.Bone = headBone
		}
	}
}

// bones is the skeleton of the body, s times as large, its right side the reflection of the left.
func (b *body) bones(s float64) []scenesculpt.SculptBone {
	u, hy, by := b.u, b.hip[1], b.shoulder[1]
	z := -.012 * u
	spineY, chestY := hy+.24*(by-hy), hy+.56*(by-hy)
	nape, skull := vec{0, by + .030*u, -.040 * u}, b.headAt()
	skull[1] -= .05 * b.head
	crown := vec{0, b.chin + b.head, skull[2]}
	wrist, tip := b.wristAt()
	elbow := b.inArm(b.upper, 0, 0)
	ball := vec{b.ankle[0] + .020*u, .020 * u, b.ankle[2] + .55*b.foot}
	end := vec{b.ankle[0] + .026*u, .015 * u, b.ankle[2] + .72*b.foot}
	out := make([]scenesculpt.SculptBone, 0, 13)
	for _, j := range []struct {
		name, parent string
		head, tail   vec
	}{
		{hips, "", vec{0, hy + .02*u, z}, vec{0, spineY, z}},
		{spine, hips, vec{0, spineY, z}, vec{0, chestY, z}},
		{chest, spine, vec{0, chestY, z}, nape},
		{neckBone, chest, nape, skull},
		{headBone, neckBone, skull, crown},
		{shoulder, chest, vec{.030 * u, by + .012*u, -.022 * u}, b.shoulder},
		{upperArm, shoulder, b.shoulder, elbow},
		{lowerArm, upperArm, elbow, wrist},
		{handBone, lowerArm, wrist, tip},
		{upperLeg, hips, b.hip, b.knee},
		{lowerLeg, upperLeg, b.knee, b.ankle},
		{footBone, lowerLeg, b.ankle, ball},
		{toes, footBone, ball, end},
	} {
		out = append(out, scenesculpt.SculptBone{Name: j.name, Parent: j.parent, Head: scaled(j.head, s), Tail: scaled(j.tail, s), Mirror: strings.HasPrefix(j.name, "Left")})
	}
	return out
}

// Expand puts the parts of the body where it stands in the expanded list, or reports what is wrong with it.
func Expand(doc *scenesculpt.SculptDoc, list []scenesculpt.ExpandedPrim) ([]scenesculpt.ExpandedPrim, error) {
	at := -1
	for i := range list {
		e := &list[i]
		if !Is(&e.P) {
			if e.P.Body != nil {
				return nil, scenesculpt.SculptFieldErrFix(e.Sub("body"), "write shape: body, or drop body", "only a body has body, not a %s", e.P.Shape)
			}
			continue
		}
		if err := check(doc, e.Src); err != nil {
			return nil, err
		}
		at = i
	}
	if at < 0 {
		return list, nil
	}
	out := make([]scenesculpt.ExpandedPrim, 0, len(list))
	for i := range list {
		switch {
		case i == at:
			for k := range list {
				if list[k].P.Laid {
					out = append(out, list[k])
				}
			}
		case !list[i].P.Laid:
			out = append(out, list[i])
		}
	}
	return out, nil
}

// check is what is wrong with the body at i of doc.
func check(doc *scenesculpt.SculptDoc, i int) error {
	p := &doc.Primitives[i]
	field := func(parts ...any) string { return loaderr.Path(append([]any{"primitives", i}, parts...)...) }
	for k := range doc.Primitives {
		if k != i && Is(&doc.Primitives[k]) {
			return scenesculpt.SculptFieldErrFix(field("shape"), "put each person in a file of its own", "a sculpt has one body, and primitives[%d] is another", min(k, i))
		}
	}
	if m := lower(doc.Mirror); m != "" && m != "x" {
		return scenesculpt.SculptFieldErrFix("mirror", "set mirror: x, or drop it", "a body's left and right are along x, so mirror must be x, not %s", doc.Mirror)
	}
	const how = "set the body's height, heads and build under body, and place what it carries in the frame head or on its bones"
	for _, k := range []struct {
		key string
		set bool
	}{
		{"pos", p.Pos != vec{}}, {"a", p.A != vec{}}, {"b", p.B != vec{}}, {"radius", p.RadiusIn.Set || p.Radius != 0}, {"radii", p.Radii != vec{}}, {"size", p.Size != vec{}}, {"rot", p.Rot != vec{}},
		{"points", len(p.Points) > 0}, {"from", p.From != nil}, {"frame", p.Frame != ""}, {"group", p.Group != ""}, {"k", p.K != nil}, {"bone", p.Bone != ""}, {"snap", p.Snap != nil}, {"repeat", p.Repeat != nil}, {"cut", p.Cut != nil}, {"hand", p.Hand != nil}, {"detail", len(p.Detail) > 0},
	} {
		if p.Sets(k.key, k.set) {
			return scenesculpt.SculptFieldErrFix(field(k.key), how, "a body takes no %s", k.key)
		}
	}
	if op := lower(p.Op); op != "" && op != "union" {
		return scenesculpt.SculptFieldErrFix(field("op"), "drop op", "a body is not a %s", op)
	}
	if style := choice(p.Style, scenelay.BodyStyles); !slices.Contains(scenelay.BodyStyles, style) {
		return scenesculpt.SculptFieldErrFix(field("style"), formspec.ValueFix("style", p.Style, scenelay.BodyStyles, ""), "unknown style %q of a body (want %s)", p.Style, strings.Join(scenelay.BodyStyles, ", "))
	}
	s := specOf(p)
	if b := choice(s.Build, scenelay.BodyBuilds); !slices.Contains(scenelay.BodyBuilds, b) {
		return scenesculpt.SculptFieldErrFix(field("body", "build"), formspec.ValueFix("build", s.Build, scenelay.BodyBuilds, ""), "unknown build %q of a body (want %s)", s.Build, strings.Join(scenelay.BodyBuilds, ", "))
	}
	for _, v := range []struct {
		key         string
		v           *float64
		least, most float64
	}{{"height", s.Height, .1, 100}, {"heads", s.Heads, 3, 10}, {"sleeves", s.Sleeves, 0, 1}, {"legs", s.Legs, 0, 1}} {
		if v.v != nil && !(*v.v >= v.least && *v.v <= v.most) {
			return scenesculpt.SculptFieldErr(field("body", v.key), "must be between %g and %g, got %g", v.least, v.most, *v.v)
		}
	}
	for _, v := range []struct{ key, v string }{{"shirt", s.Shirt}, {"trousers", s.Trousers}, {"shoes", s.Shoes}, {"sole", s.Sole}} {
		name := strings.TrimSpace(v.v)
		if name != "" && !hex.MatchString(name) && !slices.ContainsFunc(doc.Materials, func(m scenesculpt.SculptMaterial) bool { return strings.TrimSpace(m.Name) == name }) {
			return scenesculpt.SculptFieldErrFix(field("body", v.key), "give a colour such as '#39404f', or the name of one of the file's materials", "no material is named %q", v.v)
		}
	}
	return nil
}
