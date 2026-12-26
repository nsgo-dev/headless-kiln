package sceneuvsets

import (
	"math"
	"slices"
	"strconv"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// File says what a model file format that holds both UV sets of a mesh, and the set and transform of each map, writes of a scene.
type File struct {
	// Writes returns the fields of m whose images the file holds.
	Writes func(m *scenemodel.Material) []**scenemodel.Texture
	// Scale keeps the scale and offset that all maps of a material share in Material.UVTransform instead of applying them to the coordinates.
	Scale bool
	// LODs says that the file holds the detail levels below the first, and the materials of their own.
	LODs bool
}

// InFile returns b and variants, scenes that draw other materials on b's geometry, as f writes them. A part whose written maps are all read at one place of the first UV set has them there as OneSet leaves them. Every other part keeps both sets and the coordinates of each map, which FileUV gives. b and variants are not changed.
func InFile(b *scenemodel.Built, variants []*scenemodel.Built, f File) (*scenemodel.Built, []*scenemodel.Built) {
	if b == nil {
		return nil, variants
	}
	keep := map[[2]int]bool{}
	for i, d := range b.Drawables {
		for pi := 0; d != nil && pi < len(d.Parts); pi++ {
			parts := []*scenemodel.Part{&d.Parts[pi]}
			for _, v := range variants {
				if v != nil && len(v.Drawables) == len(b.Drawables) && v.Drawables[i] != nil && pi < len(v.Drawables[i].Parts) {
					parts = append(parts, &v.Drawables[i].Parts[pi])
				}
			}
			keep[[2]int{i, pi}] = f.keeps(parts)
		}
	}
	out := slices.Clone(variants)
	for i, v := range out {
		if v != nil && len(v.Drawables) == len(b.Drawables) {
			out[i] = oneSet(v, b, f.Scale, keep)
		}
	}
	return oneSet(b, b, f.Scale, keep), out
}

// keeps reports whether parts, a part and what it is in the variant scenes, need their coordinates as they are to keep every map f writes.
func (f File) keeps(parts []*scenemodel.Part) bool {
	lead := partLead(parts[0])
	for _, p := range parts {
		if !f.fit(&p.Material, lead) {
			return true
		}
		for k := 1; f.LODs && k < len(p.LODs); k++ {
			lv := &p.LODs[k]
			if !f.fitOwn(lv.Material) {
				return true
			}
			for x := range lv.Extra {
				if !f.fitOwn(lv.Extra[x].Material) {
					return true
				}
			}
		}
	}
	return false
}

// fitOwn is fit for the own material of a detail level, or nil, whose meshes are moved for it alone.
func (f File) fitOwn(m *scenemodel.Material) bool {
	if m == nil {
		return true
	}
	lead, ok := leading(m)
	return !ok || f.fit(m, &lead)
}

// fit reports whether every map of m that f writes is still there when the first UV set takes the coordinates lead.
func (f File) fit(m *scenemodel.Material, lead *render3d.TextureUV) bool {
	if fixed(m) {
		return true
	}
	var at *render3d.TextureUV
	if lead != nil && !plain(*lead, f.Scale) {
		at = lead
	}
	writes := f.Writes(m)
	for s := range numMaps {
		if !slices.ContainsFunc(s.textures(m), func(t **scenemodel.Texture) bool { return *t != nil && slices.Contains(writes, t) }) {
			continue
		}
		uv := Resolve(m, s)
		if uv.UVSet == 1 || at != nil && uv != *at || at == nil && !plain(uv, f.Scale) {
			return false
		}
		at = &uv
	}
	return true
}

// hasSecond reports whether the meshes of p have the second UV set when a map of p is read at it.
func hasSecond(p *scenemodel.Part) bool {
	if !readsSecond(p) {
		return true
	}
	has := func(m *render3d.Mesh) bool { return len(m.UV2s) == len(m.Positions) }
	for i := range p.LODs {
		if !has(&p.LODs[i].Mesh) || slices.ContainsFunc(p.LODs[i].Extra, func(lv scenemodel.PartLOD) bool { return !has(&lv.Mesh) }) {
			return false
		}
	}
	return has(&p.Mesh)
}

// fillSecond gives the meshes of p without a second UV set a copy of the first, which a map on the second is read at then. A mesh with other UV sets may draw with the same material, so the material cannot say so.
func fillSecond(p *scenemodel.Part) {
	fill := func(m *render3d.Mesh) {
		if len(m.UV2s) != len(m.Positions) && len(m.UVs) == len(m.Positions) {
			m.UV2s = m.UVs
		}
	}
	fill(&p.Mesh)
	p.LODs = slices.Clone(p.LODs)
	for i := range p.LODs {
		fill(&p.LODs[i].Mesh)
		p.LODs[i].Extra = slices.Clone(p.LODs[i].Extra)
		for x := range p.LODs[i].Extra {
			fill(&p.LODs[i].Extra[x].Mesh)
		}
	}
}

// FileUV returns the coordinates a file InFile prepared gives m's map s. A material that projects its maps or reads them in its shader has them at the first set, with its own scale and offset when scale says that the format always holds those.
func FileUV(m *scenemodel.Material, s Map, scale bool) render3d.TextureUV {
	if !fixed(m) {
		return Resolve(m, s)
	}
	uv := render3d.TextureUV{Transform: render3d.IdentityUVTransform()}
	if scale {
		uv.Transform = render3d.UVTransform{Scale: m.UVTransform.Scale, Offset: m.UVTransform.Offset}
	}
	return canonical(uv)
}

// Placement is a transform of texture coordinates with V up, as FBX, USD and Collada files hold it: the coordinates are scaled, turned by Rotation degrees counter-clockwise about the origin, and then moved by Offset.
type Placement struct {
	Scale    [2]float64
	Rotation float64
	Offset   [2]float64
}

// PlacementOf returns t, whose coordinates have V down, with V up.
func PlacementOf(t render3d.UVTransform) Placement {
	t = canonical(render3d.TextureUV{Transform: t}).Transform
	p := Placement{Scale: [2]float64{float64(t.Scale[0]), float64(t.Scale[1])}}
	if t.Rotation == 0 {
		p.Offset = [2]float64{float64(t.Offset[0]), float64(1 - t.Scale[1] - t.Offset[1])}
		return p
	}
	s, c := sincos(float64(t.Rotation))
	p.Rotation = tidy(float64(t.Rotation) * 180 / math.Pi)
	p.Offset = [2]float64{tidy(float64(t.Offset[0]) + s*p.Scale[1]), tidy(1 - float64(t.Offset[1]) - c*p.Scale[1])}
	return p
}

// UVTransform returns p for coordinates with V down.
func (p Placement) UVTransform() render3d.UVTransform {
	t := render3d.UVTransform{Scale: [2]float32{float32(p.Scale[0]), float32(p.Scale[1])}}
	if p.Rotation == 0 {
		t.Offset = [2]float32{float32(p.Offset[0]), float32(1 - p.Scale[1] - p.Offset[1])}
		return t
	}
	a := p.Rotation * math.Pi / 180
	s, c := sincos(a)
	t.Rotation = float32(a)
	t.Offset = [2]float32{float32(tidy(p.Offset[0] - s*p.Scale[1])), float32(tidy(1 - c*p.Scale[1] - p.Offset[1]))}
	return t
}

// IsIdentity reports whether p leaves coordinates as they are.
func (p Placement) IsIdentity() bool { return p == Placement{Scale: [2]float64{1, 1}} }

// sincos is math.Sincos with the quarter turns, which no angle in radians is exactly, made exact.
func sincos(a float64) (s, c float64) {
	s, c = math.Sincos(a)
	if math.Abs(s) < 1e-6 || math.Abs(c) < 1e-6 {
		s, c = math.Round(s), math.Round(c)
	}
	return s, c
}

// tidy drops the noise single precision leaves in v.
func tidy(v float64) float64 { return math.Round(v*1e6) / 1e6 }

// Placed is a map as a file gives it, with the name or number the file has for its UV set.
type Placed struct {
	Map       Map
	Set       string
	Placement Placement
}

// Place makes m read the maps of at where the file does. set returns which UV set of the mesh a name is, or -1 for one the mesh does not keep: the maps on such a set are taken out of m and returned. Maps that all share one transform of the first set have it as the material's.
func Place(m *scenemodel.Material, at []Placed, set func(name string) int) (left []Map) {
	var uvs slots
	var first *render3d.TextureUV
	same := true
	for _, p := range at {
		if !p.Map.used(m) {
			continue
		}
		n := set(p.Set)
		if n < 0 {
			leave(m, p.Map)
			left = append(left, p.Map)
			continue
		}
		uv := canonical(render3d.TextureUV{UVSet: uint8(n), Transform: p.Placement.UVTransform()})
		*p.Map.slot(&uvs) = uv
		if first == nil {
			first = &uv
		}
		same = same && uv == *first
	}
	Clear(m)
	switch {
	case first == nil:
	case same && first.UVSet == 0:
		if !first.Transform.IsIdentity() {
			m.UVTransform, m.UVRotation = first.Transform, first.Transform.Rotation
			m.UVTransform.Rotation = 0
		}
	default:
		uvs.set(m)
	}
	return left
}

// Placer gives the materials of a file the UV sets of the meshes they are drawn on. The same set of the file may be the first of one mesh and the second of another, for which a material becomes two.
type Placer struct {
	// Materials are the file's, in the order its meshes name them by; At[i] is where the file reads the maps of the i-th.
	Materials []scenemodel.Material
	At        [][]Placed
	raw       map[int]scenemodel.Material
	index     map[string]int
}

// Use returns the index in p.Materials of material i for a mesh whose UV sets set numbers, as Place takes it, and the maps that are left out of it for want of their set. It is i but for a mesh that numbers the sets otherwise than the first one drawn with i, whose material is added at the end.
func (p *Placer) Use(i int, set func(name string) int) (int, []Map) {
	if i < 0 || i >= len(p.At) || len(p.At[i]) == 0 {
		return i, nil
	}
	if p.raw == nil {
		p.raw, p.index = map[int]scenemodel.Material{}, map[string]int{}
	}
	key := strconv.Itoa(i)
	for _, at := range p.At[i] {
		key += "," + strconv.Itoa(set(at.Set))
	}
	if n, ok := p.index[key]; ok {
		return n, nil
	}
	m, placed := p.raw[i]
	n := len(p.Materials)
	if !placed {
		m, n = p.Materials[i], i
		p.raw[i] = m
	}
	left := Place(&m, p.At[i], set)
	if placed {
		p.Materials = append(p.Materials, m)
	} else {
		p.Materials[i] = m
	}
	p.index[key] = n
	return n, left
}

// SetNumber returns the set function Place takes for a mesh that keeps the UV sets keep and leaves out left. A name that is neither, as a file may give for a mesh's only set, is the first.
func SetNumber(keep, left []string) func(name string) int {
	return func(name string) int {
		if slices.Contains(left, name) {
			return -1
		}
		return max(0, slices.Index(keep, name))
	}
}
