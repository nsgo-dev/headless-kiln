package blendgpmod

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// dashCyclic is GreasePencilDashModifierSegment.flag's Use Cyclic.
const dashCyclic = 1 << 0

// dash is the Dot Dash modifier: it repeats its segments' pattern along each selected stroke's points, a segment keeping dash points as a stroke of their own and skipping the gap after them, the pattern moved back by the offset. A cyclic stroke's pattern runs on over its closing point, but no dash starts there. Each dash takes its segment's material, unless that is -1, scales the points' radius and opacity by the segment's and is cyclic when the segment says so. The strokes not selected come first, then the dashes. A pattern of dashes of one point with no gaps leaves the strokes as they are, as Blender does.
func dash(e *Eval, md blend.Modifier) error {
	v := md.Value
	segs := v.Elems("segments_array")
	segs = segs[:min(len(segs), max(0, int(v.Int("segments_num"))))]
	period, trivial := 0, true
	for _, s := range segs {
		d, g := max(1, int(s.Int("dash"))), max(0, int(s.Int("gap")))
		period += d + g
		trivial = trivial && d == 1 && g == 0
	}
	if period == 0 || trivial {
		return nil
	}
	sel := e.Strokes(md)
	in := map[int]bool{}
	for _, i := range sel {
		in[i] = true
	}
	var out, dashes []blend.Stroke
	offset := int(v.Int("dash_offset"))
	for i, s := range e.Drawing.Strokes {
		if !in[i] {
			out = append(out, s)
			continue
		}
		n := len(s.Positions)
		ends := n
		if s.Cyclic {
			ends = n + 1
		}
		ps := points(&s)
		// The pattern starts at -offset, wrapped into the period before the first point.
		start := -(((offset % period) + period) % period)
		for start < n {
			for _, sg := range segs {
				d, g := max(1, int(sg.Int("dash"))), max(0, int(sg.Int("gap")))
				lo, hi := max(start, 0), min(start+d, ends)
				if lo < hi && lo < n {
					ds := cloneStroke(s)
					var dp []point
					for k := lo; k < hi; k++ {
						p := ps[k%n]
						p.radius *= sg.Float("radius")
						p.opacity *= sg.Float("opacity")
						dp = append(dp, p)
					}
					setPoints(&ds, dp)
					ds.Cyclic = sg.Int("flag")&dashCyclic != 0
					if m := int(sg.Int("mat_nr")); m >= 0 {
						ds.Material = m
					}
					dashes = append(dashes, ds)
				}
				start += d + g
				if start >= n {
					break
				}
			}
		}
	}
	e.Drawing.Strokes = append(out, dashes...)
	return nil
}

// texture is the Texture Mapping modifier, which changes only the texture coordinates of strokes and fills; kiln draws neither textured strokes nor textured fills, reporting them, so it leaves the drawing as it is.
func texture(e *Eval, md blend.Modifier) error {
	return nil
}
