// Package sceneleg turns a sculpt's animal legs, written as one primitive each with shape: leg, into the tubes scenelay lays out for a limb, its foot, toes, claws and hooves, and gives each foot a surface of its own, sampled finely enough to keep the toes apart.
package sceneleg

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Shape is the shape of a leg.
const Shape = "leg"

// Claw is the material kiln adds for claws, hooves and pads.
const Claw = "claw"

const (
	// resolution is what a foot is sampled at along its longest side.
	resolution = 160
	// rootBlend is the radius over which a leg runs into the body when its k says none, as a share of its length.
	rootBlend = .11
	// ends says what a and b are.
	ends = "set a to the shoulder or the hip, inside the body, and b to the ground under the foot"
)

// The colours of the horn and of the pads under the toes.
const (
	hornColor = "#2b2421"
	padColor  = "#3b302d"
)

func lower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// Is reports whether p is a leg.
func Is(p *scenesculpt.SculptPrimitive) bool { return lower(p.Shape) == Shape }

func styleOf(p *scenesculpt.SculptPrimitive) string {
	if s := lower(p.Style); s != "" {
		return s
	}
	return scenelay.LegStyles[0]
}

// free is base, or the first of base2, base3 and so on that is not taken.
func free(base string, taken func(string) bool) string {
	name := base
	for n := 2; taken(name); n++ {
		name = base + strconv.Itoa(n)
	}
	return name
}

// Complete is doc with what its legs leave out filled in: a name, which of them are hind legs, a group of its own surface for each foot that is in no group, and a material for the horn. A document without legs comes back as it is.
func Complete(doc *scenesculpt.SculptDoc) *scenesculpt.SculptDoc {
	if doc == nil || !slices.ContainsFunc(doc.Primitives, func(p scenesculpt.SculptPrimitive) bool {
		return Is(&p) && (p.Name == "" || p.Leg == nil || p.Leg.Hind == nil || p.Leg.Claw == "" || p.FootGroup == "")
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
		var o scenelay.LegSpec
		if p.Leg != nil {
			o = *p.Leg
		}
		pose, _ := scenelay.PoseLeg(p.A, p.B)
		if o.Hind == nil {
			// Of two legs of one body the one further back is the hind leg.
			hind := slices.ContainsFunc(doc.Primitives, func(q scenesculpt.SculptPrimitive) bool {
				return Is(&q) && strings.TrimSpace(q.Frame) == strings.TrimSpace(p.Frame) && q.A[2] > p.A[2]+.4*pose.Length
			})
			o.Hind = &hind
		}
		if strings.TrimSpace(o.Claw) == "" {
			o.Claw = Claw
			if !slices.ContainsFunc(d.Materials, func(m scenesculpt.SculptMaterial) bool { return strings.TrimSpace(m.Name) == Claw }) {
				rough := .38
				d.Materials = append(slices.Clip(d.Materials), scenesculpt.SculptMaterial{Name: Claw, Color: hornColor, Roughness: &rough, Fur: &scenesculpt.SculptFur{Bare: true}})
			}
		}
		p.Leg = &o
		if p.FootGroup != "" {
			continue
		}
		if p.FootGroup = strings.TrimSpace(p.Group); p.FootGroup != "" {
			continue
		}
		// Leg and foot follow the same sections where they meet, so no fillet joins them.
		name, res, none := free(p.Name+"Foot", func(n string) bool {
			return slices.ContainsFunc(d.Groups, func(g scenesculpt.SculptGroup) bool { return strings.TrimSpace(g.Name) == n })
		}), resolution, 0.0
		d.Groups = append(slices.Clip(d.Groups), scenesculpt.SculptGroup{Name: name, Surface: "separate", Resolution: &res, Hand: &none, Foot: true})
		p.FootGroup = name
	}
	return &d
}

// Expand replaces each leg of doc's expanded list by the solids it is made of.
func Expand(doc *scenesculpt.SculptDoc, list []scenesculpt.ExpandedPrim) ([]scenesculpt.ExpandedPrim, error) {
	legs := false
	for i := range list {
		e := &list[i]
		if Is(&e.P) {
			legs = true
		} else if e.P.Leg != nil {
			return nil, scenesculpt.SculptFieldErrFix(e.Sub("leg"), "write shape: leg, or drop leg", "only a leg has leg, not a %s", e.P.Shape)
		}
	}
	if !legs {
		return list, nil
	}
	out := make([]scenesculpt.ExpandedPrim, 0, len(list)+48)
	for i := range list {
		e := &list[i]
		if !Is(&e.P) {
			out = append(out, *e)
			continue
		}
		parts, err := lay(doc, e)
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

// lay is the solids of the leg e, each a primitive that takes its colour, material and bone, but for the horn, and the ground that cuts its sole flat.
func lay(doc *scenesculpt.SculptDoc, e *scenesculpt.ExpandedPrim) ([]scenesculpt.ExpandedPrim, error) {
	p := &e.P
	if err := refuse(p, e.Sub); err != nil {
		return nil, err
	}
	style := styleOf(p)
	if !slices.Contains(scenelay.LegStyles, style) {
		return nil, scenesculpt.SculptFieldErrFix(e.Sub("style"), formspec.ValueFix("style", p.Style, scenelay.LegStyles, ""), "unknown style %q of a leg (want %s or %s)", p.Style, strings.Join(scenelay.LegStyles[:len(scenelay.LegStyles)-1], ", "), scenelay.LegStyles[len(scenelay.LegStyles)-1])
	}
	pose, ok := scenelay.PoseLeg(p.A, p.B)
	if !ok {
		return nil, scenesculpt.SculptFieldErrFix(e.Sub("b"), ends, "a leg stands on the ground at b, which must lie below its shoulder or hip a")
	}
	var o scenelay.LegSpec
	if p.Leg != nil {
		o = *p.Leg
	}
	for _, v := range []struct {
		key string
		v   *float64
	}{{"broad", o.Broad}, {"foot", o.Foot}} {
		if v.v != nil && !(*v.v >= .5 && *v.v <= 2) {
			return nil, scenesculpt.SculptFieldErr(e.Sub("leg", v.key), "must be between 0.5 and 2, got %g", *v.v)
		}
	}
	claw := strings.TrimSpace(o.Claw)
	if claw == "" {
		claw = Claw
	}
	m := slices.IndexFunc(doc.Materials, func(m scenesculpt.SculptMaterial) bool { return strings.TrimSpace(m.Name) == claw })
	if m < 0 {
		return nil, scenesculpt.SculptFieldErrFix(e.Sub("leg", "claw"), "name one of the materials, or drop claw for a dark horn", "no material is called %q", claw)
	}
	pad := ""
	if doc.Materials[m].Color == hornColor {
		pad = padColor
	}
	sock, err := sockOf(doc, p, strings.TrimSpace(o.Sock), e.Sub)
	if err != nil {
		return nil, err
	}
	var out []scenesculpt.ExpandedPrim
	for k, part := range scenelay.Leg(style, o.Hind != nil && *o.Hind, &o, pose) {
		blend, up := e.Scale()*part.K, part.Up
		q := *p
		q.Shape, q.Style, q.Leg, q.FootGroup = "tube", "", nil, ""
		q.A, q.B, q.Up, q.K = [3]float64{}, [3]float64{}, &up, &blend
		if k == 0 {
			// The first of them meets the body.
			if q.K = p.K; q.K == nil {
				wide := rootBlend * e.Scale() * pose.Length
				q.K = &wide
			}
		}
		if part.Oval {
			q.Section = "ellipse"
			if part.Kind == scenelay.LegSkin || part.Kind == scenelay.LegFoot {
				// A rounded rim would stand out at each of a limb's sections, where its thickness changes, as a ring (#3836).
				q.Edge = new(float64)
			}
		}
		if part.Kind != scenelay.LegSkin {
			q.Group = p.FootGroup
		}
		// A crease where horn comes out of the skin gives the two colours a clean edge.
		q.Sharp = part.Kind != scenelay.LegSkin && part.Kind != scenelay.LegFoot
		switch part.Kind {
		case scenelay.LegClaw, scenelay.LegHoof:
			q.Material, q.Color, q.Detail = claw, "", nil
		case scenelay.LegPad:
			q.Material, q.Color, q.Detail = claw, pad, nil
		}
		q.Points = make([]scenesculpt.SculptTubePoint, len(part.Points))
		for i, v := range part.Points {
			q.Points[i] = scenesculpt.SculptTubePoint{Pos: [3]float64{v[0], v[1], v[2]}, Radius: v[3], Width: v[4]}
			if sock != nil && (part.Kind == scenelay.LegSkin || part.Kind == scenelay.LegFoot) {
				q.Points[i].Color = sock(scenelay.SockAt(pose, q.Points[i].Pos))
			}
		}
		out = append(out, e.Made(q))
	}
	out[0].Joints, out[0].Limb = joints(style, &o, pose, e), limb(style, &o, pose, e)
	if p.FootGroup != "" && p.FootGroup != strings.TrimSpace(p.Group) {
		none, size := 0.0, pose.Length
		q := *p
		q.Shape, q.Style, q.Leg, q.FootGroup, q.Group = "box", "", nil, "", p.FootGroup
		q.A, q.B, q.K, q.Op, q.Sharp, q.Detail = [3]float64{}, [3]float64{}, &none, "subtract", true, nil
		q.Pos, q.Size = [3]float64{p.B[0], p.B[1] - size/4, p.B[2]}, [3]float64{2 * size, size / 2, 2 * size}
		q.Material, q.Color = claw, pad
		out = append(out, e.Made(q))
	}
	return out, nil
}

// joints are where the bones of the leg e meet in the sculpt, for kiln rig to put its own there. The animal looks along +z, so its left is at +x.
func joints(style string, o *scenelay.LegSpec, pose scenelay.LegPose, e *scenesculpt.ExpandedPrim) map[string][3]float64 {
	out := map[string][3]float64{}
	side := ".L"
	if e.At(pose.Foot)[0] < 0 {
		side = ".R"
	}
	for _, j := range scenelay.LegJoints(style, o.Hind != nil && *o.Hind, o, pose) {
		out[j.Name+side] = e.At(j.Pos)
	}
	return out
}

// limb is how the leg e runs in the sculpt.
func limb(style string, o *scenelay.LegSpec, pose scenelay.LegPose, e *scenesculpt.ExpandedPrim) *scenesculpt.Limb {
	line, size, seam := scenelay.LegRun(style, o.Hind != nil && *o.Hind, o, pose)
	l := &scenesculpt.Limb{Size: size * e.Scale(), Seam: e.At(seam)}
	for i, p := range line {
		l.Line[i] = e.At(p)
	}
	if e.P.FootGroup != "" && e.P.FootGroup != strings.TrimSpace(e.P.Group) {
		under := e.At([3]float64{seam[0], seam[1] - size, seam[2]})
		for i := range under {
			l.Down[i] = (under[i] - l.Seam[i]) / l.Size
		}
	}
	return l
}

// sockOf gives the colour of the leg p by how much of its sock's it has, nil for a leg without a sock.
func sockOf(doc *scenesculpt.SculptDoc, p *scenesculpt.SculptPrimitive, sock string, field func(parts ...any) string) (func(t float64) string, error) {
	if sock == "" {
		return nil, nil
	}
	to, err := scenesculpt.ParseSculptColor(field("leg", "sock"), sock)
	if err != nil {
		return nil, err
	}
	own, from := p.Color, math3d.Vec4{X: 1, Y: 1, Z: 1}
	if i := slices.IndexFunc(doc.Materials, func(m scenesculpt.SculptMaterial) bool {
		return strings.TrimSpace(m.Name) == strings.TrimSpace(p.Material)
	}); own == "" && i >= 0 {
		own = doc.Materials[i].Color
	}
	if own == "" {
		own = doc.Color
	}
	if own != "" {
		if from, err = scenesculpt.ParseSculptColor(field("color"), own); err != nil {
			return nil, err
		}
	}
	return func(t float64) string {
		mix := func(a, b float32) uint8 {
			return scenecore1.Unit8(scenecore1.InternalLinearToSRGB(float64(a) + t*float64(b-a)))
		}
		return fmt.Sprintf("#%02x%02x%02x", mix(from.X, to.X), mix(from.Y, to.Y), mix(from.Z, to.Z))
	}, nil
}

// refuse is the error of a key a leg does not take.
func refuse(p *scenesculpt.SculptPrimitive, field func(parts ...any) string) error {
	const thick = "drop it, or make the leg thicker with leg: {broad: 1.3}"
	for _, k := range []struct {
		key, fix string
		set      bool
	}{
		{"pos", ends, p.Pos != [3]float64{}},
		{"radii", thick, p.Radii != [3]float64{}},
		{"radius", thick, p.Radius != 0},
		{"radiusB", thick, p.RadiusB != 0},
		{"size", ends, p.Size != [3]float64{}},
		{"points", ends, len(p.Points) > 0},
		{"from", ends, p.From != nil},
		{"up", "drop it: toes point to +z, and a frame turns the leg", p.Up != nil},
		{"rot", "turn it with a frame", p.Rot != [3]float64{}},
		{"snap", "drop snap", p.Snap != nil},
		{"sharp", "drop sharp", p.Sharp},
		{"sharpWith", "drop sharpWith", len(p.SharpWith) > 0},
		{"trim", "drop trim, or put a band round the leg", p.Trim != nil},
		{"ornament", "put the ornament on a band round the leg", p.Ornament != nil},
		{"lobes", "drop lobes", p.Lobes != nil},
		{"joints", "drop joints", p.Joints != nil},
		{"cover", "drop cover, and cover the leg by its name", p.Cover != nil},
		{"eye", "drop eye", p.Eye != nil},
		{"cut", "drop cut", p.Cut != nil},
		{"hand", "drop hand", p.Hand != nil},
	} {
		if p.Sets(k.key, k.set) {
			return scenesculpt.SculptFieldErrFix(field(k.key), k.fix, "a leg takes no %s", k.key)
		}
	}
	if op := lower(p.Op); op != "" && op != "union" {
		return scenesculpt.SculptFieldErrFix(field("op"), "drop op", "a leg is a part of the body, so it is not a %s", op)
	}
	return nil
}
