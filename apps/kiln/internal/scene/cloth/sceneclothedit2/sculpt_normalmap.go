package sceneclothedit2

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// NormalLayerDensity is the most texels per metre of sculpt space any `layer: normal` detail layer needs, SculptNormalMinTexels across its finest octave, or 0 without one: the density -normal-map auto asks of the UV atlas.
func (f *SculptField) NormalLayerDensity() float64 {
	need := 0.0
	f.eachDetail(func(c *scenesculpt.CompiledDetail) {
		for i := range c.Layers {
			if l := &c.Layers[i]; l.Normal {
				need = max(need, scenesculpt.SculptNormalMinTexels/(l.Scale*c.S/math.Pow(2, float64(l.Octaves-1))))
			}
		}
	})
	return need
}

// withNormalLayers is a copy of the field, and of every shell's, that also evaluates the `layer: normal` detail layers: the detailed surface BakeSculptNormals searches for.
func (f *SculptField) WithNormalLayers() *SculptField {
	full := *f
	full.NormalLayers = true
	if len(f.Shells) > 0 {
		full.Shells = slices.Clone(f.Shells)
		for k := range full.Shells {
			sf := *f.Shells[k].Field
			sf.NormalLayers = true
			full.Shells[k].Field = &sf
		}
	}
	return &full
}

// normalLayerTexels measures, for every `layer: normal` detail layer, how many texels of a size x size map over the meshes' UVs (positioned in sculpt space by inv) span its finest octave on the triangles it moves: those whose centroid lies within the band of its owner's own surface, max(k, 2 voxels) of the primitive or of any member of the group, and inside its region and falloff. A repeat's copies add up under the repeated primitive's path, with the finest wavelength among them. A layer that moves no triangle is left out.
func (f *SculptField) NormalLayerTexels(meshes []render3d.Mesh, inv math3d.Mat4, size int) []scenesculpt.SculptNormalLayer {
	type acc struct {
		path          string
		finest        float64
		area, texArea float64
		owners        []int
		c             *scenesculpt.CompiledDetail
		layer         int
		band          float64
	}
	var accs []*acc
	byPath := map[string]*acc{}
	add := func(path string, c *scenesculpt.CompiledDetail, k int, owners []int, band float64) {
		l := &c.Layers[k]
		fin := l.Scale * c.S / math.Pow(2, float64(l.Octaves-1))
		if a := byPath[path]; a != nil {
			// A repeat's later copy: its own owner and frame are measured as one more source of the same entry.
			a.finest = min(a.finest, fin)
			accs = append(accs, &acc{path: path, owners: owners, c: c, layer: k, band: band})
			return
		}
		a := &acc{path: path, finest: fin, owners: owners, c: c, layer: k, band: band}
		byPath[path] = a
		accs = append(accs, a)
	}
	for i := range f.Prims {
		c := f.Prims[i].Detail
		if c == nil {
			continue
		}
		for k := range c.Layers {
			if c.Layers[k].Normal {
				add(fmt.Sprintf("primitives[%d].detail[%d]", f.Srcs[i], k), c, k, []int{i}, max(f.Prims[i].K, 2*f.InternalVoxel))
			}
		}
	}
	for g := range f.Groups {
		c := f.Groups[g].Detail
		if c == nil {
			continue
		}
		var owners []int
		for _, m := range f.Groups[g].Members {
			owners = append(owners, int(m))
		}
		for k := range c.Layers {
			if c.Layers[k].Normal {
				add(fmt.Sprintf("groups[%d].detail[%d]", g, k), c, k, owners, max(f.Groups[g].K, 2*f.InternalVoxel))
			}
		}
	}
	if len(accs) == 0 {
		return nil
	}
	fs := float64(size)
	for mi := range meshes {
		m := &meshes[mi]
		for t := 0; t+2 < len(m.Indices); t += 3 {
			var p [3][3]float64
			var uv [3]math3d.Vec2
			for c := range 3 {
				v := m.Indices[t+c]
				p[c] = scenecore3.V64(inv.TransformPoint(m.Positions[v]))
				uv[c] = m.UVs[v]
			}
			area := 0.5 * scenesculpt.Norm3(scenecore3.Cross3(scenecore3.Sub3(p[1], p[0]), scenecore3.Sub3(p[2], p[0])))
			texArea := 0.5 * math.Abs(float64((uv[1].X-uv[0].X)*(uv[2].Y-uv[0].Y)-(uv[1].Y-uv[0].Y)*(uv[2].X-uv[0].X))) * fs * fs
			cen := scenesculpt.Scale3(scenecore3.Vec3Add(scenecore3.Vec3Add(p[0], p[1]), p[2]), 1.0/3)
			for _, a := range accs {
				near := false
				for _, i := range a.owners {
					if f.Prims[i].Op == "paint" {
						continue
					}
					if d, _ := f.PrimDistance(i, cen[0], cen[1], cen[2]); math.Abs(d) <= a.band {
						near = true
						break
					}
				}
				if !near {
					continue
				}
				l := &a.c.Layers[a.layer]
				if l.Region != nil {
					lp := a.c.Local(cen[0], cen[1], cen[2])
					if scenesculpt.EvalPrim(l.Region, lp[0], lp[1], lp[2]) >= l.Falloff {
						continue
					}
				}
				dst := byPath[a.path]
				dst.area += area
				dst.texArea += texArea
			}
		}
	}
	var out []scenesculpt.SculptNormalLayer
	for _, a := range accs {
		if byPath[a.path] != a || a.area <= 0 {
			continue
		}
		out = append(out, scenesculpt.SculptNormalLayer{Path: a.path, Finest: math.Round(a.finest*1e6) / 1e6, Texels: math.Round(a.finest*math.Sqrt(a.texArea/a.area)*1e3) / 1e3})
	}
	return out
}
