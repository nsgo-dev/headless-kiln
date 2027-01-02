package scenefeather

import (
	"errors"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneeyes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneplume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Crystals reports whether p is a cover of crystals.
func Crystals(p *scenesculpt.SculptPrimitive) bool { return lower(p.Shape) == sceneplume.Crystals }

// crystalGroup is the group crystals without one get, and crystalMaterial their material, both in d.
func crystalGroup(d *scenesculpt.SculptDoc) string {
	name := sceneeyes.Free("crystals", func(n string) bool {
		return slices.ContainsFunc(d.Groups, func(g scenesculpt.SculptGroup) bool { return strings.TrimSpace(g.Name) == n })
	})
	res, none := resolution, 0
	d.Groups = append(slices.Clip(d.Groups), scenesculpt.SculptGroup{Name: name, Surface: "separate", Shells: "member", Resolution: &res, Smooth: &none})
	return name
}

func crystalMaterial(d *scenesculpt.SculptDoc) string {
	name := sceneeyes.Free("crystal", func(n string) bool {
		return slices.ContainsFunc(d.Materials, func(m scenesculpt.SculptMaterial) bool { return strings.TrimSpace(m.Name) == n })
	})
	zero := 0.0
	d.Materials = append(slices.Clip(d.Materials), scenesculpt.SculptMaterial{Name: name, Surface: scenelook.Crystal, CurvatureRoughness: &zero})
	return name
}

// LayCrystals grows the crystals p over bodies.
func LayCrystals(p *scenesculpt.SculptPrimitive, xf *scenesculpt.RepeatXform, bodies []Body, color math3d.Vec4, field func(parts ...any) string) (*sceneplume.Plumage, error) {
	for _, k := range []struct {
		key string
		set bool
	}{
		{"feathers", p.Feathers != nil}, {"rot", p.Sets("rot", p.Rot != vec{})}, {"points", p.Sets("points", len(p.Points) > 0)}, {"up", p.Up != nil},
		{"radii", p.Radii != vec{}}, {"size", p.Size != vec{}}, {"a", p.A != vec{}}, {"b", p.B != vec{}}, {"tubeRadius", p.TubeRadius != 0}, {"snap", p.Snap != nil}, {"detail", len(p.Detail) > 0}, {"gradient", p.Gradient != nil},
	} {
		if k.set {
			return nil, scenesculpt.SculptFieldErrFix(field(k.key), "drop "+k.key+"; crystals take on, length, pos, radius and dir", "crystals take no %s", k.key)
		}
	}
	l := placer{p: p, xf: xf, field: field}
	d := sceneplume.Druse{}
	var err error
	if d.Length, err = l.length("how far the longest crystal stands out,"); err != nil {
		return nil, err
	}
	if d.Dir, err = l.dir(); err != nil {
		return nil, err
	}
	switch at := p.Sets("pos", p.Pos != vec{}); {
	case p.Radius < 0:
		return nil, scenesculpt.SculptFieldErr(field("radius"), "must be positive, got %v", p.Radius)
	case p.Radius > 0 && !at:
		return nil, scenesculpt.SculptFieldErrFix(field("radius"), "give pos, the middle of the stretch the crystals grow on, or drop radius to cover the whole body", "nothing says what the radius is measured from")
	case at:
		pos := l.point(p.Pos)
		d.At, d.Radius = &pos, 1.2*d.Length
		if p.Radius > 0 {
			d.Radius = p.Radius
			if xf != nil {
				d.Radius = xf.InternalLength(p.Radius)
			}
		}
	}
	on := make([]sceneplume.DruseBody, 0, len(bodies))
	for k := range bodies {
		b := &bodies[k]
		on = append(on, sceneplume.DruseBody{Solid: b.Skin, Lo: b.Lo, Hi: b.Hi, Blocked: b.Blocked, Bare: b.Bare})
	}
	out, err := sceneplume.Grow(d, on, l.seed())
	if pe, ok := errors.AsType[*sceneplume.Error](err); ok {
		return nil, scenesculpt.SculptFieldErrFix(field(pe.Key), pe.Fix, "%s", pe.Msg)
	}
	if err != nil {
		return nil, err
	}
	out.Paint(sceneplume.Art{Run: []sceneplume.RGB{{float64(color.X), float64(color.Y), float64(color.Z)}}})
	return out, nil
}
