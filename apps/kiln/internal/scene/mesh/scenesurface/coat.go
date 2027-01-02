package scenesurface

import (
	"context"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenehollow"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenewater"
)

// coated is the surface of a material below its coats that has maps of its own or nothing to show but its colour; the others are drawn as Dress would.
const coated Surface = "coated"

// Coat lays coats on the materials of b, by name, over the maps they have or else the surface their name and look call for (Classify), where the whole model lets them settle. The coated parts get maps of their own on one atlas of size texels a side, or for 0 of one that suits the model. name tells a part's material and part what the part is called, either of which a coat may take its water from.
func Coat(ctx context.Context, b *scenemodel.Built, coats map[string][]scenelook.Coat, size int, name, part func(*scenemodel.Part) string) error {
	o := Options{Strength: 1, Size: size, coats: coats, part: part}
	pick, err := newPicker(b, Options{}, name)
	if err != nil {
		return err
	}
	surface := map[*scenemodel.Part]Surface{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			if surface[p] = Kept; len(coats[name(p)]) == 0 {
				continue
			}
			m := p.Material
			m.Name = name(p)
			if surface[p] = pick.surface(&m); surface[p] == Plain || surface[p] == Glaze || surface[p] == Sky {
				surface[p] = coated
			}
		}
	}
	return bakeWear(ctx, b, o, pick, surface, name, &Result{})
}

// coating is the coats of one bake, and how wet they find the model.
type coating struct {
	looks map[string]*scenelook.Look
	// wet has the model's waters by their waterKey.
	wet map[string]*scenewater.Wet
	// foot and top are the lowest and the highest point of the model.
	foot, top float64
	// seam is how wide the grooves are that a coat sits in first.
	seam float64
}

// waterKey tells apart the water a coat of material takes from others and that of the material itself, which a part may share its name with.
func waterKey(from, material string) string {
	if from == "" {
		return scenelook.FromSep + material
	}
	return from
}

// dressing is a part of the model for its coats: the first of its triangles and its names.
type dressing struct {
	first          int
	material, part string
}

// newCoating measures the model of tris, longest side e, whose parts of begin at their first triangle, for the coats of o. It is nil without any.
func newCoating(ctx context.Context, tris [][3]vec, of []dressing, e float64, o *Options) (*coating, error) {
	if len(o.coats) == 0 {
		return nil, nil
	}
	c := &coating{looks: map[string]*scenelook.Look{}, wet: map[string]*scenewater.Wet{}, foot: math.Inf(1), top: math.Inf(-1), seam: scenelook.GrooveReach(e)}
	for i := range tris {
		for _, p := range tris[i] {
			c.foot, c.top = min(c.foot, p[1]), max(c.top, p[1])
		}
	}
	var water *scenewater.Model
	for i := range of {
		name := of[i].material
		if c.looks[name] != nil || len(o.coats[name]) == 0 {
			continue
		}
		l := scenelook.NewLook(scenelook.Named(scenelook.Plain), 1, 0, o.coats[name], o.Seed)
		l.Fit(e, e)
		c.looks[name] = l
		for _, from := range l.Waters() {
			key := waterKey(from, name)
			names := []string{name}
			if from != "" {
				names = strings.Split(from, scenelook.FromSep)
			}
			for _, n := range names {
				if from != "" && !slices.ContainsFunc(of, func(d dressing) bool { return d.material == n || d.part == n }) {
					return nil, diag.Usagef("materials.%s.coats: from names %q, which is neither a material nor a part of the model", name, n)
				}
			}
			if water == nil {
				all := make([]scenehollow.Tri, len(tris))
				for i := range tris {
					all[i].V = tris[i]
				}
				var err error
				if water, err = scenewater.New(ctx, all, scenelook.ProcessReach(e), func(_ [3]float64, tri int) int32 {
					at, found := slices.BinarySearchFunc(of, tri, func(d dressing, t int) int { return d.first - t })
					if !found {
						at--
					}
					return int32(at)
				}); err != nil {
					return nil, err
				}
			}
			if c.wet[key] == nil {
				c.wet[key] = water.Run(func(i int32) bool {
					return slices.Contains(names, of[i].material) || from != "" && slices.Contains(names, of[i].part)
				})
			}
		}
	}
	return c, nil
}

// groove is how deep in a groove a point lies that is so far from the face across it, on maps of a texel's size.
func (c *coating) groove(gap, texel float64) float64 { return max(0, 1-gap/max(c.seam, 2.5*texel)) }

// lay lays the coats of the material name on a point of it, as scenelook.Look.At does.
func (c *coating) lay(name string, in *scenelook.Point) (scenelook.Sample, vec) {
	l := c.looks[name]
	var buf [4]scenelook.Water
	wet := buf[:0]
	for _, from := range l.Waters() {
		f := c.wet[waterKey(from, name)].At(in.P, in.Side)
		wet = append(wet, scenelook.Water{From: from, Source: f.Source, Run: f.Run, Hang: f.Hang, Rub: f.Rub, Worn: f.Worn, At: in.P})
	}
	in.Waters, in.Foot, in.Top = wet, c.foot, c.top
	s, slope := l.At(in)
	return s, slope
}
