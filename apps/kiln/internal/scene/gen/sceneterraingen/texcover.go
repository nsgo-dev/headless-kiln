package sceneterraingen

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// ThinLayer is a texture layer whose single value never fills the mask it is given, since a single value covers by the pattern's own brightness.
type ThinLayer struct {
	// Index is the layer's place in the file's layers and Name its name, "" when it has none.
	Index int
	Name  string
	// Cover is how much of the mask the layer covers in the middle of its range, 0 to 1.
	Cover float64
}

// ThinLayers returns the masked layers of st that paint one value through a pattern left as it comes, such as fbm, whose field stays well under 1: the layer shows at about half strength where its author most often meant to fill the mask. A layer that shapes its field, repeats a mask as a pattern or paints a ramp says what it covers and is left alone.
func ThinLayers(st *sceneassembly.TextureStack, scale float64, seed int64) []ThinLayer {
	const size = 128
	if st == nil || st.IsTrimSheet() || st.Spatial || st.Graph {
		return nil
	}
	var picked []int
	for i := range st.Layers {
		l := &st.Layers[i]
		single := len(l.Color) == 1 || len(l.Rough) == 1 || len(l.Metal) == 1 || len(l.Emissive) == 1
		shaped := l.HasLevels || l.HasMapRange || l.MathOp != sceneassembly.MathNone || l.Pow != 0 || l.Steps != 0 || l.Invert
		if single && !shaped && l.Mask != sceneassembly.RefNone && l.Opacity > 0 && l.Blend == sceneassembly.BlendMix && l.Kind != sceneassembly.PatSum && l.Kind != sceneassembly.PatProduct {
			picked = append(picked, i)
		}
	}
	if len(picked) == 0 {
		return nil
	}
	if scale <= 0 {
		scale = 1
	}
	e := newTexEval(st, size, size, scale, seed)
	pass := e.plan(picked, false)
	fields := make([][]float64, len(picked))
	sc := e.scratch()
	for y := range size {
		for x := range size {
			clear(sc.have)
			for _, i := range pass.fields {
				sc.field[i] = e.Field(i, sc, x, y, (float64(x)+0.5)/size, (float64(y)+0.5)/size)
			}
			for k, i := range picked {
				l := &st.Layers[i]
				if e.Ref(l.Mask, l.Stage, x, y, sc) > 0.5 {
					fields[k] = append(fields[k], scenesculpt.ClampF64(sc.field[i], 0, 1))
				}
			}
		}
	}
	var out []ThinLayer
	for k, f := range fields {
		if len(f) == 0 {
			continue
		}
		slices.Sort(f)
		if f[len(f)*95/100] < 0.9 {
			out = append(out, ThinLayer{Index: picked[k], Name: st.Layers[picked[k]].Name(), Cover: f[len(f)/2]})
		}
	}
	return out
}
