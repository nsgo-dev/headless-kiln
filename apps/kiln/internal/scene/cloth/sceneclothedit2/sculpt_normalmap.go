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

// NormalLayerDensity is the most texels per metre of sculpt space any `layer: normal` detail layer needs across its finest octave, or 0 without one: the density -normal-map auto asks of the UV atlas.
func (f *SculptField) NormalLayerDensity() float64 {
	need := 0.0
	f.eachDetail(func(c *scenesculpt.CompiledDetail) {
		for i := range c.Layers {
			if l := &c.Layers[i]; l.Normal {
				need = max(need, l.MinTexels()/(l.Finest()*c.S))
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

// ForMap is WithNormalLayers for a size x size map over the meshes' UVs, positioned in sculpt space by inv: stripes the map's texels are too coarse for are faded out, on every surface, instead of turning into moiré.
func (f *SculptField) ForMap(meshes []render3d.Mesh, inv math3d.Mat4, size int) *SculptField {
	full := f.WithNormalLayers()
	texel := mapTexel(meshes, inv, size)
	if texel <= 0 {
		return full
	}
	full.fadeStripes(texel)
	for k := range full.Shells {
		full.Shells[k].Field.fadeStripes(texel)
	}
	return full
}

// mapTubeSegments is about how many sub-segments the tubes of a sculpt may be divided into for a map.
const mapTubeSegments = 1 << 18

// SmoothTubes is a copy of the field, and of every shell's, whose tubes are divided finely enough that no map shows their sub-segments (Smoothed), or nil when none needs it. It moves the surface by far less than a texel and costs several times as much to read, so a bake takes its normals alone from it.
func (f *SculptField) SmoothTubes() *SculptField {
	segs := 0
	for i := range f.Prims {
		if t := f.Prims[i].Tube; t != nil && f.Prims[i].Op != "paint" {
			segs += len(t.Segs)
		}
	}
	if segs == 0 {
		return nil
	}
	smooth := *f
	smooth.Prims = slices.Clone(f.Prims)
	divided := false
	for i := range smooth.Prims {
		if cp := &smooth.Prims[i]; cp.Tube != nil && cp.Op != "paint" {
			t := cp.Tube.Smoothed(mapTubeSegments / segs)
			divided = divided || t != cp.Tube
			cp.Tube = t
		}
	}
	for i := range smooth.Prims {
		// A band over a tube is as smooth as the tube.
		if cp := &smooth.Prims[i]; cp.Relay != nil {
			cp.Lay = cp.Relay(smooth.Prims)
		}
	}
	if !divided {
		return nil
	}
	smooth.Shells = slices.Clone(f.Shells)
	for k := range smooth.Shells {
		sf := *f.Shells[k].Field
		sf.Prims = smooth.Prims
		smooth.Shells[k].Field = &sf
	}
	return &smooth
}

// fadeStripes replaces the field's detail by what texels of the given size carry of it, leaving the primitives and groups it shares with other fields as they are.
func (f *SculptField) fadeStripes(texel float64) {
	if f.Detail != nil {
		f.Detail = f.Detail.ForTexels(texel)
	}
	f.Prims = slices.Clone(f.Prims)
	for i := range f.Prims {
		if c := f.Prims[i].Detail; c != nil {
			f.Prims[i].Detail = c.ForTexels(texel)
		}
	}
	f.Groups = slices.Clone(f.Groups)
	for g := range f.Groups {
		if c := f.Groups[g].Detail; c != nil {
			f.Groups[g].Detail = c.ForTexels(texel)
		}
	}
}

// mapTexel is the side in sculpt units of a texel of a size x size map over the meshes' UVs, the same on every chart: the square root of the surface's area over its area in texels, or 0 when no triangle covers any.
func mapTexel(meshes []render3d.Mesh, inv math3d.Mat4, size int) float64 {
	var area, texArea float64
	for mi := range meshes {
		for t := 0; t+2 < len(meshes[mi].Indices); t += 3 {
			_, a, ta := mapTriangle(&meshes[mi], inv, t, size)
			area += a
			texArea += ta
		}
	}
	if texArea <= 0 {
		return 0
	}
	return math.Sqrt(area / texArea)
}

// mapTriangle is the triangle of m starting at index t in sculpt space, its area there and its area in texels of a size x size map.
func mapTriangle(m *render3d.Mesh, inv math3d.Mat4, t, size int) (p [3][3]float64, area, texArea float64) {
	var uv [3]math3d.Vec2
	for c := range 3 {
		v := m.Indices[t+c]
		p[c] = scenecore3.V64(inv.TransformPoint(m.Positions[v]))
		uv[c] = m.UVs[v]
	}
	area = 0.5 * scenesculpt.Norm3(scenecore3.Cross3(scenecore3.Sub3(p[1], p[0]), scenecore3.Sub3(p[2], p[0])))
	texArea = 0.5 * math.Abs(float64((uv[1].X-uv[0].X)*(uv[2].Y-uv[0].Y)-(uv[1].Y-uv[0].Y)*(uv[2].X-uv[0].X))) * float64(size) * float64(size)
	return p, area, texArea
}

// normalLayerTexels measures, for every `layer: normal` detail layer and every stripes layer, how many texels of a size x size map over the meshes' UVs (positioned in sculpt space by inv) span its finest octave on the triangles it moves: those whose centroid lies within the band of its owner's own surface, max(k, 2 voxels) of the primitive or of any member of the group, and inside its region and falloff. A repeat's copies add up under the repeated primitive's path, with the finest wavelength among them. A layer that moves no triangle is left out, and so is a mesh layer the map carries.
func (f *SculptField) NormalLayerTexels(meshes []render3d.Mesh, inv math3d.Mat4, size int) []scenesculpt.SculptNormalLayer {
	type acc struct {
		path          string
		finest, need  float64
		mesh          bool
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
		fin := l.Finest() * c.S
		if a := byPath[path]; a != nil {
			// A repeat's later copy: its own owner and frame are measured as one more source of the same entry.
			a.finest = min(a.finest, fin)
			accs = append(accs, &acc{path: path, owners: owners, c: c, layer: k, band: band})
			return
		}
		a := &acc{path: path, finest: fin, need: l.MinTexels(), mesh: !l.Normal, owners: owners, c: c, layer: k, band: band}
		byPath[path] = a
		accs = append(accs, a)
	}
	for i := range f.Prims {
		c := f.Prims[i].Detail
		if c == nil {
			continue
		}
		for k := range c.Layers {
			if l := &c.Layers[k]; l.Normal || l.Stripes() {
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
			if l := &c.Layers[k]; l.Normal || l.Stripes() {
				add(fmt.Sprintf("groups[%d].detail[%d]", g, k), c, k, owners, max(f.Groups[g].K, 2*f.InternalVoxel))
			}
		}
	}
	if len(accs) == 0 {
		return nil
	}
	for mi := range meshes {
		m := &meshes[mi]
		for t := 0; t+2 < len(m.Indices); t += 3 {
			p, area, texArea := mapTriangle(m, inv, t, size)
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
		texels := math.Round(a.finest*math.Sqrt(a.texArea/a.area)*1e3) / 1e3
		if a.mesh && texels >= a.need {
			continue
		}
		out = append(out, scenesculpt.SculptNormalLayer{Path: a.path, Finest: math.Round(a.finest*1e6) / 1e6, Texels: texels, Need: a.need})
	}
	return out
}
