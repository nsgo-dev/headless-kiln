package sceneclothedit2

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// paintCoverage counts, for every paint primitive, the vertices of positions (in the mesh's space, which inv maps back to sculpt space) where its own share, paintShare over its colorBlend, is above 0.
func (f *SculptField) PaintCoverage(positions []math3d.Vec3, inv math3d.Mat4) []scenesculpt.SculptPaintUse {
	var out []scenesculpt.SculptPaintUse
	for i := range f.Prims {
		cp := &f.Prims[i]
		if cp.Op != "paint" {
			continue
		}
		n := 0
		for _, v := range positions {
			q := inv.TransformPoint(v)
			dp, _ := f.PrimDistance(i, float64(q.X), float64(q.Y), float64(q.Z))
			if scenesculpt.PaintShare(dp, cp.Cb) > 0 {
				n++
			}
		}
		out = append(out, scenesculpt.SculptPaintUse{Primitive: f.Srcs[i], Field: f.Label(f.Paths[i]), Vertices: n, Tag: f.Tag(f.Paths[i])})
	}
	return out
}

// hasPaint reports whether any primitive is a paint (op: paint).
func (f *SculptField) HasPaint() bool {
	for i := range f.Prims {
		if f.Prims[i].Op == "paint" {
			return true
		}
	}
	return false
}

// usedMaterials returns the indices of the materials painting primitives use, in material list order.
func (f *SculptField) UsedMaterials() []int {
	seen := make([]bool, len(f.Materials))
	for i := range f.Prims {
		if f.Prims[i].Paints {
			seen[f.Prims[i].Mat] = true
		}
	}
	var used []int
	for m, ok := range seen {
		if ok {
			used = append(used, m)
		}
	}
	return used
}

// uniformColor returns the colour every painting primitive shares, or false when they differ.
func (f *SculptField) UniformColor() (math3d.Vec4, bool) {
	var c math3d.Vec4
	first := true
	for i := range f.Prims {
		if !f.Prims[i].Paints {
			continue
		}
		if t := f.Prims[i].Tube; (t != nil && t.Colors != nil) || f.Prims[i].Trim != nil {
			return math3d.Vec4{}, false
		}
		if first {
			c, first = f.Prims[i].Color, false
			continue
		}
		if f.Prims[i].Color != c {
			return math3d.Vec4{}, false
		}
	}
	return c, true
}

// BaseMaterial is the material the sculpt's single extracted part starts with: the first material its primitives use, with their shared colour as the base colour, or white when the colours differ and PaintSculpt will add vertex colours for glTF to multiply it by.
func (f *SculptField) BaseMaterial() scenemodel.Material {
	mat := f.Materials[f.UsedMaterials()[0]].Mat
	if c, ok := f.UniformColor(); ok {
		mat.BaseColor = scenesculpt.WithAlpha(c, mat.BaseColor)
	} else {
		mat.BaseColor = scenesculpt.WithAlpha(math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, mat.BaseColor)
	}
	return mat
}
