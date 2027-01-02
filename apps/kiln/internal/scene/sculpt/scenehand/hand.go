// Package scenehand turns a sculpt's hands, written as one primitive each with shape: hand, into the tubes scenelay lays out for a wrist, a palm, fingers and a thumb, and gives them the group they need, sampled finely enough to keep the fingers apart.
package scenehand

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// Shape is the shape of a hand.
const Shape = "hand"

// resolution is what a hand is sampled at along its longest side: a hundredth of its length a cell, a third of the gap between two fingers.
const resolution = 160

func lower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// Is reports whether p is a hand.
func Is(p *scenesculpt.SculptPrimitive) bool { return lower(p.Shape) == Shape }

func styleOf(p *scenesculpt.SculptPrimitive) string {
	if s := lower(p.Style); s != "" {
		return s
	}
	return scenelay.HandStyles[0]
}

// Complete is doc with what its hands leave out filled in: one without a name is called hand, and one without a group gets a group of its own surface, which for a bare hand on a bare arm runs over into it. A document without hands comes back as it is, and so does one that is complete.
func Complete(doc *scenesculpt.SculptDoc) *scenesculpt.SculptDoc {
	if doc == nil || !slices.ContainsFunc(doc.Primitives, func(p scenesculpt.SculptPrimitive) bool {
		return Is(&p) && (p.Name == "" || strings.TrimSpace(p.Group) == "")
	}) {
		return doc
	}
	d := *doc
	d.Primitives = slices.Clone(doc.Primitives)
	for i := range d.Primitives {
		p := &d.Primitives[i]
		if !Is(p) {
			continue
		}
		if p.Name == "" {
			p.Name = free(Shape, func(n string) bool {
				return slices.ContainsFunc(d.Primitives, func(q scenesculpt.SculptPrimitive) bool { return q.Name == n })
			})
		}
		if strings.TrimSpace(p.Group) != "" {
			continue
		}
		// Each hand has a surface of its own, so the grid follows its size: two in one group would share a grid that spans them both.
		name, res := free(p.Name, func(n string) bool {
			return slices.ContainsFunc(d.Groups, func(g scenesculpt.SculptGroup) bool { return strings.TrimSpace(g.Name) == n })
		}), resolution
		fillet := 0.0
		if pose, ok := poseOf(p, false); ok && styleOf(p) == scenelay.HandStyles[0] {
			if fillet = .07 * pose.Length; p.K != nil {
				fillet = *p.K
			}
		}
		d.Groups = append(slices.Clip(d.Groups), scenesculpt.SculptGroup{Name: name, Surface: "separate", Resolution: &res, Hand: &fillet})
		p.Group = name
	}
	return &d
}

// free is base, or the first of base2, base3 and so on that is not taken.
func free(base string, taken func(string) bool) string {
	name := base
	for n := 2; taken(name); n++ {
		name = base + strconv.Itoa(n)
	}
	return name
}

func poseOf(p *scenesculpt.SculptPrimitive, right bool) (scenelay.HandPose, bool) {
	return scenelay.PoseHand(p.A, p.B, p.Up, right)
}

// Expand replaces each hand of doc's expanded list by the solids it is made of.
func Expand(doc *scenesculpt.SculptDoc, list []scenesculpt.ExpandedPrim) ([]scenesculpt.ExpandedPrim, error) {
	if !slices.ContainsFunc(list, func(e scenesculpt.ExpandedPrim) bool { return Is(&e.P) }) {
		for i := range list {
			if err := refuseElsewhere(&list[i]); err != nil {
				return nil, err
			}
		}
		return list, nil
	}
	out := make([]scenesculpt.ExpandedPrim, 0, len(list)+16)
	for i := range list {
		e := &list[i]
		if !Is(&e.P) {
			if err := refuseElsewhere(e); err != nil {
				return nil, err
			}
			out = append(out, *e)
			continue
		}
		parts, err := lay(doc, list, i)
		if err != nil {
			return nil, err
		}
		if len(out)+len(parts)+len(list)-i-1 > scenesculpt.SculptMaxExpandedPrimitives {
			return nil, scenesculpt.SculptFieldErrFix(e.Sub("shape"), "use fewer copies, or fewer primitives", "the sculpt expands to more than the %d primitives kiln compiles", scenesculpt.SculptMaxExpandedPrimitives)
		}
		out = append(out, parts...)
	}
	return out, nil
}

func refuseElsewhere(e *scenesculpt.ExpandedPrim) error {
	if e.P.Hand == nil {
		return nil
	}
	return scenesculpt.SculptFieldErrFix(e.Sub("hand"), "write shape: hand, or drop hand", "only a hand has hand, not a %s", e.P.Shape)
}

// armAt is the radius of the arm that reaches the wrist at in sculpt space, of the capsules and tubes in list but i, 0 when none does.
func armAt(list []scenesculpt.ExpandedPrim, i int, at [3]float64) float64 {
	best, near := 0.0, math.Inf(1)
	for k := range list {
		e := &list[k]
		if k == i || e.Worn != nil || lower(e.P.Op) != "" && lower(e.P.Op) != "union" {
			continue
		}
		var line [][4]float64
		put := func(p [3]float64, r float64) {
			if e.Xf != nil {
				p = e.Xf.Point(p)
			}
			line = append(line, [4]float64{p[0], p[1], p[2], r})
		}
		switch lower(e.P.Shape) {
		case "capsule":
			end := e.P.RadiusB
			if end <= 0 {
				end = e.P.Radius
			}
			put(e.P.A, e.Scale()*e.P.Radius)
			put(e.P.B, e.Scale()*end)
		case "tube":
			for _, q := range e.P.Points {
				put(q.Pos, q.Radius+q.Width)
			}
		}
		for n := 1; n < len(line); n++ {
			a, b := line[n-1], line[n]
			var along, size float64
			for c := range 3 {
				along += (at[c] - a[c]) * (b[c] - a[c])
				size += (b[c] - a[c]) * (b[c] - a[c])
			}
			t := min(max(along/max(size, 1e-18), 0), 1)
			away := 0.0
			for c := range 3 {
				d := a[c] + t*(b[c]-a[c]) - at[c]
				away += d * d
			}
			if r := a[3] + t*(b[3]-a[3]); away < 2*r*r && away < near*near {
				best, near = r, math.Sqrt(away)
			}
		}
	}
	return best
}

// lay is the solids of the hand at i in list, each a primitive that takes its colour, material and bone.
func lay(doc *scenesculpt.SculptDoc, list []scenesculpt.ExpandedPrim, i int) ([]scenesculpt.ExpandedPrim, error) {
	e := &list[i]
	p := &e.P
	if err := refuse(p, e.Sub); err != nil {
		return nil, err
	}
	style := styleOf(p)
	if !slices.Contains(scenelay.HandStyles, style) {
		return nil, scenesculpt.SculptFieldErrFix(e.Sub("style"), formspec.ValueFix("style", p.Style, scenelay.HandStyles, ""), "unknown style %q of a hand (want bare, glove, toon or mitten)", p.Style)
	}
	wrist := p.A
	if e.Xf != nil {
		wrist = e.Xf.Point(wrist)
	}
	right := wrist[0] < 0
	if o := p.Hand; o != nil {
		switch side := lower(o.Side); {
		case side == "":
		case slices.Contains(scenelay.HandSides, side):
			right = side == scenelay.HandSides[1]
		default:
			return nil, scenesculpt.SculptFieldErrFix(e.Sub("hand", "side"), formspec.ValueFix("side", o.Side, scenelay.HandSides, ""), "unknown side %q of a hand (want left or right)", o.Side)
		}
		for _, v := range []struct {
			key         string
			v           *float64
			least, most float64
		}{{"curl", o.Curl, 0, 1}, {"spread", o.Spread, 0, 2}, {"broad", o.Broad, .5, 2}} {
			if v.v != nil && !(*v.v >= v.least && *v.v <= v.most) {
				return nil, scenesculpt.SculptFieldErr(e.Sub("hand", v.key), "must be between %g and %g, got %g", v.least, v.most, *v.v)
			}
		}
	}
	pose, ok := poseOf(p, right)
	if !ok {
		if p.Up != nil {
			return nil, scenesculpt.SculptFieldErrFix(e.Sub("up"), "point up out of the back of the hand, or drop it", "up runs along the hand, or the hand has no length")
		}
		return nil, scenesculpt.SculptFieldErrFix(e.Sub("b"), "set a to the wrist and b to the tip of the middle finger", "a hand runs from its wrist a to its fingertips b, which are one place here")
	}
	if p.Radius < 0 {
		return nil, scenesculpt.SculptFieldErr(e.Sub("radius"), "the wrist's radius must be positive")
	}
	nail, edge := nailColors(skinOf(doc, p))
	var out []scenesculpt.ExpandedPrim
	for k, part := range scenelay.Hand(style, p.Hand, pose, p.Radius, armAt(list, i, wrist)/e.Scale()) {
		blend := e.Scale() * part.K
		q := *p
		q.Shape, q.Style, q.Hand = "tube", "", nil
		q.A, q.B, q.Up, q.Radius, q.RadiusIn = [3]float64{}, [3]float64{}, nil, 0, scenesculpt.SculptCurve{}
		q.Closed, q.K = part.Closed, &blend
		if k == 0 && p.K != nil {
			// The first of them meets the body, where the hand shares its group.
			q.K = p.K
		}
		switch part.Kind {
		case scenelay.HandNail:
			q.Color = nail
		case scenelay.HandNailEdge:
			q.Color, q.Op, q.K, q.ColorBlend = edge, "paint", nil, &blend
		case scenelay.HandNailPaint:
			q.Color, q.Op, q.K, q.ColorBlend = nail, "paint", nil, &blend
		}
		q.Points = make([]scenesculpt.SculptTubePoint, len(part.Points))
		for i, v := range part.Points {
			q.Points[i] = scenesculpt.SculptTubePoint{Pos: [3]float64{v[0], v[1], v[2]}, Radius: v[3], Width: v[4]}
			if v[4] > 0 {
				back := pose.Back
				q.Up = &back
			}
		}
		out = append(out, e.Made(q))
	}
	return out, nil
}

// skinOf is the colour of p, its own, its material's or the document's, or "" when none is written.
func skinOf(doc *scenesculpt.SculptDoc, p *scenesculpt.SculptPrimitive) string {
	if c := strings.TrimSpace(p.Color); c != "" {
		return c
	}
	if name := strings.TrimSpace(p.Material); name != "" {
		for i := range doc.Materials {
			if m := &doc.Materials[i]; strings.TrimSpace(m.Name) == name {
				return strings.TrimSpace(m.Color)
			}
		}
	}
	return strings.TrimSpace(doc.Color)
}

// nailColors are the colours of a nail on skin of a colour, paler, and of the line about it, darker and a little redder.
func nailColors(skin string) (nail, edge string) {
	c, err := strconv.ParseUint(strings.TrimPrefix(skin, "#"), 16, 32)
	if err != nil || len(skin) != 7 {
		c = 0xf0c6a4
	}
	for k, pale := range [3]float64{0xff, 0xea, 0xe2} {
		v := float64(c >> (16 - 8*k) & 0xff)
		nail += hex(v + .42*(pale-v))
		edge += hex(v * [3]float64{.93, .82, .79}[k])
	}
	return "#" + nail, "#" + edge
}

func hex(v float64) string { return fmt.Sprintf("%02x", int(math.Round(v))) }

// refuse is the error of a key a hand does not take.
func refuse(p *scenesculpt.SculptPrimitive, field func(parts ...any) string) error {
	const ends = "set a to the wrist and b to the tip of the middle finger"
	for _, k := range []struct {
		key, fix string
		set      bool
	}{
		{"pos", ends, p.Pos != [3]float64{}},
		{"radii", ends, p.Radii != [3]float64{}},
		{"size", ends, p.Size != [3]float64{}},
		{"points", ends, len(p.Points) > 0},
		{"from", ends, p.From != nil},
		{"radiusB", "give radius, the wrist's", p.RadiusB != 0},
		{"rot", "turn it with up, the way the back of the hand looks", p.Rot != [3]float64{}},
		{"snap", "drop snap", p.Snap != nil},
		{"sharp", "drop sharp", p.Sharp},
		{"sharpWith", "drop sharpWith", len(p.SharpWith) > 0},
		{"trim", "drop trim, or put a band round the wrist", p.Trim != nil},
		{"ornament", "put the ornament on a band round the wrist", p.Ornament != nil},
		{"lobes", "drop lobes", p.Lobes != nil},
		{"joints", "drop joints", p.Joints != nil},
		{"cover", "drop cover", p.Cover != nil},
		{"eye", "drop eye", p.Eye != nil},
		{"cut", "drop cut", p.Cut != nil},
	} {
		if p.Sets(k.key, k.set) {
			return scenesculpt.SculptFieldErrFix(field(k.key), k.fix, "a hand takes no %s", k.key)
		}
	}
	if op := lower(p.Op); op != "" && op != "union" {
		return scenesculpt.SculptFieldErrFix(field("op"), "drop op", "a hand is a part of the body, so it is not a %s", op)
	}
	return nil
}
