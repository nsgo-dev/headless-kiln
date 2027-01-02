// Package sceneeyes turns a sculpt's eyes, written as one primitive each with shape: eye, into the lenses and paints scenelay lays on a face: it gives them the group and the material they need, their drawing, their mesh and the morph that closes them.
package sceneeyes

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// BlinkShape is the name of the shape that closes the eyes.
const BlinkShape = "blink"

// looks are the shapes that turn the eyes, under the names VRM gives them: left and right are the figure's own, which faces the viewer.
var looks = []struct {
	name string
	to   [2]float64
}{{"lookLeft", [2]float64{1, 0}}, {"lookRight", [2]float64{-1, 0}}, {"lookUp", [2]float64{0, 1}}, {"lookDown", [2]float64{0, -1}}}

// resolution is what the eyes' group is sampled at where something asks: a lens's mesh is its own.
const resolution = 96

func lower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// Is reports whether p is an eye, and lens whether it stands out of the face rather than being painted on it.
func Is(p *scenesculpt.SculptPrimitive) (eye, lens bool) {
	eye = lower(p.Shape) == "eye"
	return eye, eye && lower(p.Op) != "paint"
}

func styleOf(p *scenesculpt.SculptPrimitive) (scenelay.EyeStyle, bool) {
	name := lower(p.Style)
	if name == "" {
		name = scenelay.EyeStyleNames[0]
	}
	s, ok := scenelay.EyeStyles[name]
	return s, ok
}

// Complete is doc with what its eyes leave out filled in: a lens without a group gets a group of surfaces of their own, one without a material a glossy one, an eye without a colour its style's iris, and every eye, a plain ball named one too (IsBall) unless the file has shapes for its eyes, the shapes that close and turn it. In a draft a painted eye is a flat lens. A document without eyes comes back as it is, and so does one that is complete.
func Complete(doc *scenesculpt.SculptDoc) *scenesculpt.SculptDoc {
	if doc == nil || !slices.ContainsFunc(doc.Primitives, func(p scenesculpt.SculptPrimitive) bool { eye, _ := Is(&p); return eye || IsBall(&p) }) {
		return doc
	}
	d := *doc
	own := slices.ContainsFunc(doc.Shapes, func(s scenesculpt.SculptShape) bool { return ownName.MatchString(lower(s.Name)) })
	d.Primitives = slices.Clone(doc.Primitives)
	group, material, blinks := "", "", false
	for i := range d.Primitives {
		p := &d.Primitives[i]
		if doc.Draft {
			raise(p, d.Groups)
		}
		eye, lens := Is(p)
		if !eye {
			blinks = blinks || IsBall(p) && !own
			continue
		}
		blinks = blinks || p.Eye.Blinks()
		mat := strings.TrimSpace(p.Material)
		if s, ok := styleOf(p); ok && strings.TrimSpace(p.Color) == "" && !slices.ContainsFunc(d.Materials, func(m scenesculpt.SculptMaterial) bool {
			return mat != "" && strings.TrimSpace(m.Name) == mat && m.Color != ""
		}) {
			p.Color = s.Color
		}
		if op := lower(p.Op); !lens || op != "" && op != "union" {
			continue
		}
		if strings.TrimSpace(p.Group) == "" {
			if group == "" {
				group = Free("eyes", func(n string) bool {
					return slices.ContainsFunc(d.Groups, func(g scenesculpt.SculptGroup) bool { return strings.TrimSpace(g.Name) == n })
				})
				res, none := resolution, 0
				d.Groups = append(slices.Clip(d.Groups), scenesculpt.SculptGroup{Name: group, Surface: "separate", Shells: "member", Resolution: &res, Smooth: &none})
			}
			p.Group = group
		}
		if mat == "" {
			if material == "" {
				material = Free("eye", func(n string) bool {
					return slices.ContainsFunc(d.Materials, func(m scenesculpt.SculptMaterial) bool { return strings.TrimSpace(m.Name) == n })
				})
				gloss, zero := .08, 0.0
				d.Materials = append(slices.Clip(d.Materials), scenesculpt.SculptMaterial{Name: material, Roughness: &gloss, Metallic: &zero, AODarken: &zero, CurvatureRoughness: &zero})
			}
			p.Material = material
		}
	}
	if blinks && len(doc.Shapes)+1+len(looks) <= scenesculpt.SculptMaxShapes {
		d.Shapes = slices.Clone(doc.Shapes)
		// A shape of the file's own with the name keeps what it changes, and moves the eyes as well.
		shape := func(name string) *scenesculpt.SculptShape {
			at := slices.IndexFunc(d.Shapes, func(s scenesculpt.SculptShape) bool { return strings.TrimSpace(s.Name) == name })
			if at < 0 {
				at = len(d.Shapes)
				d.Shapes = append(d.Shapes, scenesculpt.SculptShape{Name: name})
			}
			return &d.Shapes[at]
		}
		shape(BlinkShape).Blink = true
		for _, l := range looks {
			shape(l.name).Look = l.to
		}
	}
	return &d
}

// raise makes the painted eye p a lens as flat as they come: a draft's colours are as coarse as its grid, which would blur the drawing, while a lens has a mesh of its own to carry it.
func raise(p *scenesculpt.SculptPrimitive, groups []scenesculpt.SculptGroup) {
	if eye, lens := Is(p); !eye || lens || p.Eye != nil && p.Eye.Bulge != nil {
		return
	}
	o := scenelay.EyeSpec{}
	if p.Eye != nil {
		o = *p.Eye
	}
	flat := .08
	o.Bulge = &flat
	p.Op, p.Eye = "", &o
	// A paint takes no more of its group than the frame, and a lens cannot melt into it.
	for _, g := range groups {
		if name := strings.TrimSpace(p.Group); name != "" && strings.TrimSpace(g.Name) == name && strings.TrimSpace(p.Frame) == "" {
			p.Frame = g.Frame
		}
	}
	p.Group = ""
}

// Free is name, or name with the first number after it that is not taken.
func Free(name string, taken func(string) bool) string {
	n := name
	for i := 2; taken(n); i++ {
		n = fmt.Sprintf("%s-%d", name, i)
	}
	return n
}

// Art is the drawing of the eye p, whose iris is color, and how far its lens stands out, 0 for a painted one.
func Art(p *scenesculpt.SculptPrimitive, color math3d.Vec4, field func(parts ...any) string) (*scenelay.EyeArt, float64, error) {
	s, ok := styleOf(p)
	if !ok {
		return nil, 0, scenesculpt.SculptFieldErrFix(field("style"), formspec.ValueFix("style", p.Style, scenelay.EyeStyleNames, "use one of "+strings.Join(scenelay.EyeStyleNames, ", ")), "unknown style %q (want %s)", p.Style, strings.Join(scenelay.EyeStyleNames, ", "))
	}
	_, lens := Is(p)
	a, bulge := s.Art, 0.0
	if lens {
		a, bulge = s.Lidded(), s.Bulge
	}
	o := p.Eye
	if o == nil {
		o = &scenelay.EyeSpec{}
	}
	rgb := func(c math3d.Vec4) scenelay.RGB { return scenelay.RGB{float64(c.X), float64(c.Y), float64(c.Z)} }
	a.Color = rgb(color)
	for _, c := range []struct {
		key, own, style string
		dst             *scenelay.RGB
	}{{"white", o.White, s.White, &a.White}, {"line", o.Line, s.Line, &a.Line}, {"pupil", o.Pupil, "", &a.Dark}} {
		hex := strings.TrimSpace(c.own)
		if hex == "" {
			hex = c.style
		}
		if hex == "" {
			// A pupil is the darkest shade of its iris.
			for k, v := range a.Color {
				c.dst[k] = v * .045
			}
			continue
		}
		v, err := scenesculpt.ParseSculptColor(field("eye", c.key), hex)
		if err != nil {
			return nil, 0, err
		}
		*c.dst = rgb(v)
	}
	scale := func(key string, v *float64, lo, hi float64, dst ...*float64) error {
		if v == nil {
			return nil
		}
		if !(*v >= lo && *v <= hi) {
			return scenesculpt.SculptFieldErrFix(field("eye", key), fmt.Sprintf("use a number from %g to %g; 1 is the style's own", lo, hi), "%s is how many times the style's own, from %g to %g, got %v", key, lo, hi, *v)
		}
		for _, d := range dst {
			*d *= *v
		}
		return nil
	}
	if err := scale("irisSize", o.IrisSize, .2, 2, &a.Iris); err != nil {
		return nil, 0, err
	}
	if err := scale("pupilSize", o.PupilSize, .1, 2.5, &a.Pupil); err != nil {
		return nil, 0, err
	}
	if err := scale("lineWidth", o.LineWidth, 0, 2.5, &a.Top, &a.Bottom, &a.Lash); err != nil {
		return nil, 0, err
	}
	if v := o.Aspect; v != nil {
		if !(*v >= .4 && *v <= 3) {
			return nil, 0, scenesculpt.SculptFieldErrFix(field("eye", "aspect"), "use a number from 0.4 to 3", "aspect is the eye's width over its height, from 0.4 to 3, got %v", *v)
		}
		a.Aspect = *v
	}
	if v := o.Bulge; v != nil {
		if !lens {
			return nil, 0, scenesculpt.SculptFieldErrFix(field("eye", "bulge"), "drop op: paint for an eye that stands out of the face, or drop bulge", "a painted eye is flat on the face")
		}
		if !(*v >= .08 && *v <= 1.2) {
			return nil, 0, scenesculpt.SculptFieldErrFix(field("eye", "bulge"), "use a number from 0.08 to 1.2, or op: paint for a flat eye", "bulge is how far the eye stands out, in half-heights, from 0.08 to 1.2, got %v", *v)
		}
		bulge = *v
	}
	if v := o.Highlights; v != nil {
		if *v < 0 || *v > 2 {
			return nil, 0, scenesculpt.SculptFieldErrFix(field("eye", "highlights"), "use 0, 1 or 2", "an eye has up to two highlights, got %d", *v)
		}
		a.Lights = *v
	}
	if err := scenesculpt.CheckFinite(field("eye", "look"), o.Look[:]...); err != nil {
		return nil, 0, err
	}
	if max(o.Look[0], -o.Look[0], o.Look[1], -o.Look[1]) > 1 {
		return nil, 0, scenesculpt.SculptFieldErrFix(field("eye", "look"), "use numbers from -1 to 1, about 0.3 for a clear glance", "look moves the iris by half-heights of the eye, from -1 to 1, got [%v, %v]", o.Look[0], o.Look[1])
	}
	a.LookX, a.LookY = o.Look[0], o.Look[1]
	if !(o.Tilt >= -1.2 && o.Tilt <= 1.2) {
		return nil, 0, scenesculpt.SculptFieldErrFix(field("eye", "tilt"), "use radians from -1.2 to 1.2", "tilt lifts the eye's outer corner by up to 1.2 radians, got %v", o.Tilt)
	}
	a.Tilt = o.Tilt
	a.Ready()
	return &a, bulge, nil
}

// Refuse refuses the keys an eye does not take.
func Refuse(p *scenesculpt.SculptPrimitive, field func(parts ...any) string) error {
	for _, k := range []struct {
		key, fix string
		set      bool
	}{
		{"snap", "drop snap: an eye lands on the surface nearest its pos by itself", p.Snap != nil},
		{"rot", "drop rot: an eye faces the way the surface does; eye: {tilt: 0.2} lifts its outer corner", p.Rot != [3]float64{}},
		{"k", "drop k", p.K != nil},
		{"radii", "give radius, half the eye's height, and eye: {aspect: 1.2} for its width", p.Radii != [3]float64{}},
		{"size", "give radius, half the eye's height", p.Size != [3]float64{}},
		{"gradient", "drop gradient: the iris is lit from below already", p.Gradient != nil},
		{"glow", "give it a material with emissive", p.Glow != nil},
		{"trim", "drop trim; eye: {line: '#201010', lineWidth: 1.5} changes the lid line", p.Trim != nil},
		{"detail", "drop detail", len(p.Detail) > 0},
		{"ornament", "put the ornament on a band", p.Ornament != nil},
		{"sharp", "drop sharp", p.Sharp},
		{"sharpWith", "drop sharpWith", len(p.SharpWith) > 0},
	} {
		if k.set {
			return scenesculpt.SculptFieldErrFix(field(k.key), k.fix, "an eye takes no %s", k.key)
		}
	}
	switch op := lower(p.Op); op {
	case "", "union", "paint":
	default:
		return scenesculpt.SculptFieldErrFix(field("op"), "drop op, or use paint for a flat eye", "an eye sits on the face, so it cannot be a %s", op)
	}
	if !(p.Radius > 0) {
		return scenesculpt.SculptFieldErrFix(field("radius"), "set radius to half the eye's height, about a tenth of the head's", "an eye needs a radius")
	}
	return nil
}
