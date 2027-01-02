// Package sceneanimal lays out a sculpt's animal, written as one line, into the primitives of its trunk, neck, tail and legs, from a table of proportions for each kind.
package sceneanimal

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const (
	// resolution and triangles are what an animal is sampled at and cut down to where its file says nothing, coatTriangles being the share of its fur.
	resolution    = 360
	triangles     = 120000
	coatTriangles = 90000
	// least and most bound an animal's height at the withers, in metres.
	least, most = .01, 20
	// bends are the points kiln puts along each stretch between two sections of a table, so that the thickness runs as smoothly as the centre line.
	trunkBends, limbBends = 8, 6
)

func lower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// Kinds are the animals kiln knows, in table order.
func Kinds() []string {
	out := make([]string, len(kinds))
	for i := range kinds {
		out[i] = kinds[i].name
	}
	return out
}

func kindOf(a *scenesculpt.SculptAnimal) *kind {
	if i := slices.IndexFunc(kinds, func(k kind) bool { return k.name == lower(a.Kind) }); i >= 0 {
		return &kinds[i]
	}
	return nil
}

func heightOf(a *scenesculpt.SculptAnimal, k *kind) float64 {
	if a.Height != nil {
		return *a.Height
	}
	return k.height
}

// parts are the names of the primitives of k, in the order they fold.
func (k *kind) parts() []string {
	out := []string{"trunk", "neck", "tail"}
	for _, m := range k.muscles {
		out = append(out, m.name)
	}
	out = append(out, "spine")
	for _, l := range k.lumps {
		out = append(out, l.name)
	}
	for _, l := range k.legs {
		out = append(out, l.name)
	}
	return out
}

// Check is the error of doc's animal, nil for a good one and for none.
func Check(doc *scenesculpt.SculptDoc) error {
	a := doc.Animal
	if a == nil {
		return nil
	}
	k := kindOf(a)
	if k == nil {
		if strings.TrimSpace(a.Kind) == "" {
			return scenesculpt.SculptFieldErrFix("animal.kind", "write kind: "+Kinds()[0], "an animal needs its kind (%s)", strings.Join(Kinds(), ", "))
		}
		return scenesculpt.SculptFieldErrFix("animal.kind", formspec.ValueFix("kind", a.Kind, Kinds(), ""), "unknown kind %q of animal (want %s)", a.Kind, strings.Join(Kinds(), ", "))
	}
	if h := heightOf(a, k); !(h >= least && h <= most) {
		return scenesculpt.SculptFieldErrFix("animal.height", fmt.Sprintf("give the height at the withers in metres, %g for a %s", k.height, k.name), "must be between %g and %g, got %g", least, most, h)
	}
	for i, n := range a.Without {
		if !slices.Contains(k.parts(), strings.TrimSpace(n)) {
			return scenesculpt.SculptFieldErrFix(fmt.Sprintf("animal.without[%d]", i), formspec.ValueFix("without", n, k.parts(), ""), "a %s has no part %q (it has %s)", k.name, n, strings.Join(k.parts(), ", "))
		}
	}
	if m := lower(doc.Mirror); m != "" && m != "x" {
		return scenesculpt.SculptFieldErrFix("mirror", "write mirror: x, or drop it", "an animal looks along +z and is mirrored across x, not %s", m)
	}
	return nil
}

// Complete is doc with its animal laid out: its parts after the primitives of the file, so that those keep their places in it, and a coat, a colour and a sampling where the file says nothing of them. A part the file leaves out or has a primitive of the same name for is not laid. A document without an animal, or with one Check refuses, comes back as it is.
func Complete(doc *scenesculpt.SculptDoc) *scenesculpt.SculptDoc {
	if doc == nil || doc.Animal == nil || slices.ContainsFunc(doc.Primitives, func(p scenesculpt.SculptPrimitive) bool { return p.OfAnimal }) || Check(doc) != nil {
		return doc
	}
	d := *doc
	k := kindOf(d.Animal)
	h := heightOf(d.Animal, k)
	d.Primitives = slices.Clone(doc.Primitives)
	if lower(d.Mirror) == "" {
		// The parts are mirrored, what the file writes without a mirror is not.
		d.Mirror = "x"
		for i := range d.Primitives {
			if d.Primitives[i].Mirror == nil {
				d.Primitives[i].Mirror = new(bool)
			}
		}
	}
	dress(&d, k, h)
	for _, p := range k.lay(h) {
		if slices.ContainsFunc(d.Animal.Without, func(n string) bool { return strings.TrimSpace(n) == p.Name }) ||
			slices.ContainsFunc(doc.Primitives, func(q scenesculpt.SculptPrimitive) bool { return q.Name == p.Name }) {
			continue
		}
		p.OfAnimal = true
		d.Primitives = append(d.Primitives, p)
	}
	return &d
}

// dress gives d, whose animal is a k of height h, what its file leaves out.
func dress(d *scenesculpt.SculptDoc, k *kind, h float64) {
	if d.Resolution == 0 {
		d.Resolution = resolution
	}
	if d.Triangles == 0 {
		d.Triangles = triangles
	}
	if d.Smoothness == 0 {
		d.Smoothness = .04 * h
	}
	if d.ColorBlend == nil {
		v := .008 * h
		d.ColorBlend = &v
	}
	if d.Color == "" && d.Surface == "" {
		d.Color = k.coat.color
	}
	if d.Roughness == nil {
		v := .9
		d.Roughness = &v
	}
	if d.Fur == nil {
		length, clump, n := k.coat.length*h, k.coat.clump, coatTriangles
		d.Fur = &scenesculpt.SculptFur{Length: &length, Clump: &clump, Triangles: &n}
	}
}

// lay is the parts of k at height h.
func (k *kind) lay(h float64) []scenesculpt.SculptPrimitive {
	size := func(v float64) *float64 { v *= h; return &v }
	middle := new(bool)
	// tube is a tube along rows of x, y, z, half depth and half width, round where the width is 0.
	tube := func(name string, rows [][5]float64, seam float64, n int) scenesculpt.SculptPrimitive {
		p := scenesculpt.SculptPrimitive{Name: name, Shape: "tube", Section: "ellipse", Edge: new(float64), Up: &[3]float64{1, 0, 0}, K: size(seam)}
		for _, r := range smooth(rows, n) {
			q := scenesculpt.SculptTubePoint{Pos: [3]float64{r[0] * h, r[1] * h, r[2] * h}, Radius: r[3] * h}
			if r[4] > 0 && r[4] < r[3] {
				q.Radius, q.Width = r[4]*h, (r[3]-r[4])*h
			}
			p.Points = append(p.Points, q)
		}
		return p
	}
	central := func(p scenesculpt.SculptPrimitive) scenesculpt.SculptPrimitive {
		p.Mirror = middle
		return p
	}
	var trunk [][5]float64
	for _, s := range k.trunk {
		trunk = append(trunk, [5]float64{0, (s.back + s.belly) / 2, s.z, (s.back - s.belly) / 2, s.half})
	}
	limbs := func(l []limb) (out [][5]float64) {
		for _, s := range l {
			out = append(out, [5]float64{0, s.y, s.z, s.deep, s.half})
		}
		return out
	}
	out := []scenesculpt.SculptPrimitive{
		central(tube("trunk", trunk, k.trunkK, trunkBends)),
		central(tube("neck", limbs(k.neck), k.neckK, limbBends)),
		central(tube("tail", limbs(k.tail), k.tailK, limbBends)),
	}
	for _, m := range k.muscles {
		out = append(out, tube(m.name, m.rows, m.seam, limbBends))
	}
	out = append(out, central(tube("spine", limbs(k.spine), k.spineK, limbBends)))
	for _, l := range k.lumps {
		out = append(out, central(scenesculpt.SculptPrimitive{Name: l.name, Shape: "ellipsoid", Pos: [3]float64{0, l.y * h, l.z * h},
			Radii: [3]float64{l.radii[0] * h, l.radii[1] * h, l.radii[2] * h}, Rot: [3]float64{l.pitch, 0, 0}, K: size(l.seam)}))
	}
	for _, l := range k.legs {
		hind := l.hind
		out = append(out, scenesculpt.SculptPrimitive{Name: l.name, Shape: "leg", Style: l.style, Leg: &scenelay.LegSpec{Hind: &hind}, K: size(l.seam),
			A: [3]float64{l.a[0] * h, l.a[1] * h, l.a[2] * h}, B: [3]float64{l.b[0] * h, l.b[1] * h, l.b[2] * h}})
	}
	return out
}

// smooth is rows with n points for each stretch between two of them, along the uniform Catmull-Rom spline through them.
func smooth(rows [][5]float64, n int) [][5]float64 {
	out := make([][5]float64, 0, (len(rows)-1)*n+1)
	for i := range len(rows) - 1 {
		a, b, c, d := rows[max(i-1, 0)], rows[i], rows[i+1], rows[min(i+2, len(rows)-1)]
		for k := range n {
			t := float64(k) / float64(n)
			var q [5]float64
			for j := range q {
				q[j] = .5 * (2*b[j] + (c[j]-a[j])*t + (2*a[j]-5*b[j]+4*c[j]-d[j])*t*t + (3*b[j]-a[j]-3*c[j]+d[j])*t*t*t)
			}
			out = append(out, q)
		}
	}
	return append(out, rows[len(rows)-1])
}

// First moves the parts of doc's animal to the front of the expanded list, as the body everything the file writes is laid on, and gives the first of them the joints of the trunk.
func First(doc *scenesculpt.SculptDoc, list []scenesculpt.ExpandedPrim) []scenesculpt.ExpandedPrim {
	if doc.Animal == nil {
		return list
	}
	var body, rest []scenesculpt.ExpandedPrim
	for _, e := range list {
		if e.P.OfAnimal {
			body = append(body, e)
		} else {
			rest = append(rest, e)
		}
	}
	if k := kindOf(doc.Animal); k != nil && len(body) > 0 {
		h, joints := heightOf(doc.Animal, k), maps.Clone(body[0].Joints)
		if joints == nil {
			joints = map[string][3]float64{}
		}
		for n, at := range k.joints {
			joints[n] = [3]float64{0, at[0] * h, at[1] * h}
		}
		body[0].Joints = joints
	}
	return append(body, rest...)
}
