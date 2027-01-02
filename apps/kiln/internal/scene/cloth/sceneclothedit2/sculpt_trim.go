package sceneclothedit2

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneplume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// trimDepth is how far (x, y, z) lies in from the edge prim i's trim runs along, on the primitive or, mirrored, on whichever of it and its reflection is nearer.
func (f *SculptField) trimDepth(i int, x, y, z float64) float64 {
	cp := &f.Prims[i]
	depth, d := cp.EdgeDepth(x, y, z)
	if cp.MirrorAxis != "" {
		q := [3]float64{x, y, z}
		ax := scenesculpt.AxisIdx(cp.MirrorAxis)
		q[ax] = -q[ax]
		if dm, ddm := cp.EdgeDepth(q[0], q[1], q[2]); ddm < d {
			depth = dm
		}
	}
	return depth
}

// fineTexels is how many texels a map needs across a thread for its round to show.
const fineTexels = 2.5

// hasFine reports whether primitive i has relief only the maps carry: a beard's strands, a stitched edge, a raised ornament, the crumbs at the edge of a layer or the shafts and barbs of feathers.
func (f *SculptField) hasFine(i int) bool {
	cp := &f.Prims[i]
	if in := cp.Inlay(); in != nil {
		return in.Raised()
	}
	return cp.Shape == "beard" || cp.Shape == "layer" && cp.Op == "paint" || cp.Lay != nil && cp.OwnMesh() && cp.Shape != "eye" || cp.Trim != nil && cp.Trim.Stitch != nil
}

// fineDensity is the texels per metre the stitches ask of the maps.
func (f *SculptField) fineDensity() float64 {
	need := 0.0
	for i := range f.Prims {
		if tr := f.Prims[i].Trim; tr != nil && tr.Stitch != nil {
			need = max(need, fineTexels/tr.Stitch.Width)
		}
		if in := f.Prims[i].Inlay(); in != nil && in.Raised() {
			need = max(need, fineTexels/in.Stroke())
		}
		if pl, ok := f.Prims[i].Lay.(*sceneplume.Plumage); ok {
			need = max(need, shaftTexels/pl.Detail())
		}
	}
	return need
}

// StripeWidth is the width of the narrowest stripe of colour that a trim, a painted band or an ornament draws on a surface, or 0 without one: under a few texels its edges fray.
func (f *SculptField) StripeWidth() float64 {
	width := math.Inf(1)
	for i := range f.Prims {
		cp := &f.Prims[i]
		if tr := cp.Trim; tr != nil && tr.Striped() {
			width = min(width, tr.Width())
		}
		if in := cp.Inlay(); in != nil {
			width = min(width, in.Stroke())
		}
		if b, ok := cp.Lay.(*scenelay.Band); ok && cp.Op == "paint" {
			width = min(width, b.Width)
		}
	}
	if math.IsInf(width, 1) {
		return 0
	}
	return width
}

// LostDetail names the fine detail that maps of texels this wide, colour wide in the colour map, leave out and ones of texels full wide show, such as "the weave of shirt and tunic". Layers are how finely the normal map among them samples the detail layers.
func (f *SculptField) LostDetail(texel, colour, full float64, layers []scenesculpt.SculptNormalLayer) []string {
	var order []string
	of := map[string][]string{}
	add := func(what, name string) {
		if of[what] == nil {
			order = append(order, what)
		}
		if name != "" && !slices.Contains(of[what], name) {
			of[what] = append(of[what], name)
		}
	}
	for _, m := range f.UsedMaterials() {
		if l := f.Materials[m].Look; l != nil {
			if p := l.Lost(colour, full); p != "" {
				add(p, f.Materials[m].Name)
			}
		}
	}
	for i := range f.Prims {
		cp := &f.Prims[i]
		if tr := cp.Trim; tr != nil && tr.Stitch != nil && tr.Stitch.Width < colour && tr.Stitch.Width >= full {
			add("stitches", f.Names[f.Srcs[i]])
		}
		if in := cp.Inlay(); in != nil && in.Stroke() < colour && in.Stroke() >= full {
			add("ornament", f.Names[f.Srcs[i]])
		}
	}
	for _, l := range layers {
		if l.Texels >= l.Need || l.Texels*texel/full < l.Need {
			continue
		}
		name, i := l.Path, 0
		if n, _ := fmt.Sscanf(l.Path, "primitives[%d]", &i); n == 1 && i < len(f.Names) && f.Names[i] != "" {
			name = f.Names[i]
		}
		add("detail", name)
	}
	said := make([]string, len(order))
	for i, what := range order {
		said[i] = "the " + what
		if names := of[what]; len(names) > 0 {
			said[i] += " of " + listed(names)
		}
	}
	return said
}

// listed is names as a sentence lists them.
func listed(names []string) string {
	if n := len(names); n > 1 {
		return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
	return names[0]
}

// shaftTexels is how many texels auto wants across the shaft of a feather.
const shaftTexels = 1.5

// fineAt is the relief of primitive i at p, on the surface with unit normal n: its share of thread or hair, how much it darkens there, and the slope to take from the normal.
func (f *SculptField) fineAt(i int, p, n [3]float64, texel float64) (scenelay.Fine, [3]float64) {
	cp := &f.Prims[i]
	flip := f.reflected(i, p)
	if flip >= 0 {
		p[flip], n[flip] = -p[flip], -n[flip]
	}
	at := func(p [3]float64) scenelay.Fine {
		if cp.Trim != nil && cp.Trim.Stitch != nil {
			s, _ := cp.Seam(p[0], p[1], p[2])
			return cp.Trim.Stitch.At(s)
		}
		return cp.Lay.Fine(p, texel)
	}
	c := at(p)
	var slope [3]float64
	if c == (scenelay.Fine{}) {
		return c, slope
	}
	step := max(.5*texel, 1e-5)
	u := scenesculpt.Unit3(scenecore3.Cross3(n, [3]float64{1, 0, 0}))
	if math.Abs(n[0]) > .8 {
		u = scenesculpt.Unit3(scenecore3.Cross3(n, [3]float64{0, 1, 0}))
	}
	for _, t := range [][3]float64{u, scenecore3.Cross3(n, u)} {
		d := scenesculpt.Scale3(t, step)
		rise := (at(scenecore3.Vec3Add(p, d)).Height - at(scenecore3.Sub3(p, d)).Height) / (2 * step)
		slope = scenecore3.Vec3Add(slope, scenesculpt.Scale3(t, max(-2, min(2, rise))))
	}
	if flip >= 0 {
		slope[flip] = -slope[flip]
	}
	return c, slope
}
