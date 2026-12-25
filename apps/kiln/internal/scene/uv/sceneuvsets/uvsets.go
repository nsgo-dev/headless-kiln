// Package sceneuvsets says which coordinates each map of a material is read at, and moves them into a mesh's first UV set for the formats and tools that know only that one.
package sceneuvsets

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Map is a kind of material map with a UV set and transform of its own.
type Map uint8

// The maps a material gives coordinates of their own. The others, such as sheen or transmission, follow the base colour.
const (
	BaseColor Map = iota
	MetallicRoughness
	Normal
	Occlusion
	Emissive
	Alpha
	Bump
	Displacement
	Detail
	Flow
	numMaps
)

var mapNames = [numMaps]string{"base colour", "metallic-roughness", "normal", "occlusion", "emissive", "alpha", "bump", "displacement", "detail", "anisotropy flow"}

func (s Map) String() string { return mapNames[s] }

// slot returns where uvs keeps the coordinates of s.
func (s Map) slot(uvs *render3d.MaterialSlotUVs) *render3d.TextureUV {
	return [numMaps]*render3d.TextureUV{&uvs.BaseColor, &uvs.MetallicRoughness, &uvs.Normal, &uvs.Occlusion, &uvs.Emissive, &uvs.Alpha, &uvs.Bump, &uvs.Displacement, &uvs.Detail, &uvs.FlowMap}[s]
}

// textures returns the fields of m that hold the images of s.
func (s Map) textures(m *scenemodel.Material) []**scenemodel.Texture {
	switch s {
	case BaseColor:
		return []**scenemodel.Texture{&m.BaseColorTexture}
	case MetallicRoughness:
		return []**scenemodel.Texture{&m.MetallicRoughnessTexture, &m.RoughnessTexture}
	case Normal:
		return []**scenemodel.Texture{&m.NormalTexture}
	case Occlusion:
		return []**scenemodel.Texture{&m.OcclusionTexture}
	case Emissive:
		return []**scenemodel.Texture{&m.EmissiveTexture}
	case Alpha:
		return []**scenemodel.Texture{&m.AlphaMap}
	case Bump:
		return []**scenemodel.Texture{&m.BumpMap}
	case Displacement:
		return []**scenemodel.Texture{&m.DisplacementMap, &m.DisplacementTexture}
	case Detail:
		return []**scenemodel.Texture{&m.DetailAlbedoTexture, &m.DetailNormalTexture}
	}
	return []**scenemodel.Texture{&m.AnisotropyFlowMap}
}

func (s Map) used(m *scenemodel.Material) bool {
	return slices.ContainsFunc(s.textures(m), func(t **scenemodel.Texture) bool { return *t != nil })
}

// followers returns the images of m that have no coordinates of their own.
func followers(m *scenemodel.Material) []*scenemodel.Texture {
	return []*scenemodel.Texture{
		m.ClearcoatTexture, m.ClearcoatRoughnessTexture, m.ClearcoatNormalTexture, m.TransmissionTexture, m.HeightTexture, m.TintMaskTexture,
		m.SheenColorTexture, m.SheenRoughnessTexture, m.SubsurfaceTexture, m.SubsurfaceColorTexture, m.ThicknessTexture, m.AnisotropyTexture,
		m.SpecularTexture, m.SpecularColorTexture, m.IridescenceTexture, m.IridescenceThicknessTexture,
	}
}

func hasFollowers(m *scenemodel.Material) bool {
	return slices.ContainsFunc(followers(m), func(t *scenemodel.Texture) bool { return t != nil })
}

// HasMaps reports whether m has a map.
func HasMaps(m *scenemodel.Material) bool {
	_, ok := leading(m)
	return ok
}

// canonical writes uv so that coordinates that are the same compare equal.
func canonical(uv render3d.TextureUV) render3d.TextureUV {
	uv = uv.Sanitized()
	if uv.Transform.IsIdentity() {
		uv.Transform = render3d.IdentityUVTransform()
		return uv
	}
	uv.Transform = uv.Transform.Normalized()
	return uv
}

// shared returns the coordinates m gives the maps that have none of their own.
func shared(m *scenemodel.Material) render3d.TextureUV {
	uv := render3d.TextureUV{Transform: m.UVTransform.Sanitized()}
	if uv.Transform.Rotation == 0 {
		uv.Transform.Rotation = m.UVRotation
	}
	if m.UVTexCoord == 1 {
		uv.UVSet = 1
	}
	return canonical(uv)
}

// Resolve returns the UV set and transform m's map s is read at, as NSGo Game's renderer resolves them: its own, or the material's for what it leaves out.
func Resolve(m *scenemodel.Material, s Map) render3d.TextureUV {
	uv, all := canonical(*s.slot(&m.SlotUVs)), shared(m)
	if uv.Transform.IsIdentity() {
		uv.Transform = all.Transform
	}
	if uv.UVSet == 0 {
		uv.UVSet = all.UVSet
	}
	if s == Detail && uv.UVSet == 0 && m.DetailUVSet == 1 {
		uv.UVSet = 1
	}
	return uv
}

// Plain reports whether m's map s reads the first UV set as it is.
func Plain(m *scenemodel.Material, s Map) bool { return plain(Resolve(m, s), false) }

// Of returns the coordinates each vertex of mesh reads m's map s at. It is mesh.UVs itself when the map reads the first set as it is, and nil when the mesh has no coordinates.
func Of(mesh *render3d.Mesh, m *scenemodel.Material, s Map) []math3d.Vec2 {
	return apply(mesh, Resolve(m, s))
}

// apply returns the coordinates uv reads of mesh, from the first set when it lacks the second.
func apply(mesh *render3d.Mesh, uv render3d.TextureUV) []math3d.Vec2 {
	raw := mesh.UVs
	if uv.UVSet == 1 && len(mesh.UV2s) == len(mesh.Positions) {
		raw = mesh.UV2s
	}
	if uv.Transform.IsIdentity() {
		return raw
	}
	out := make([]math3d.Vec2, len(raw))
	for i, v := range raw {
		out[i] = uv.Transform.Apply(v)
	}
	return out
}

// Clear makes every map of m read the first UV set as it is, for a tool that gives the mesh new coordinates and the material new maps.
func Clear(m *scenemodel.Material) {
	m.SlotUVs, m.UVTransform, m.UVRotation, m.UVTexCoord, m.DetailUVSet = render3d.MaterialSlotUVs{}, render3d.UVTransform{}, 0, 0, 0
}

// UseFirst makes m's maps read the first UV set as it is, for a tool that gives a material new maps on it. The other maps with coordinates of their own stay where they are read; those without, which follow the material's, move with the new ones.
func UseFirst(m *scenemodel.Material, maps ...Map) {
	if shared(m) != canonical(render3d.TextureUV{}) || m.DetailUVSet != 0 {
		var uvs render3d.MaterialSlotUVs
		for s := range numMaps {
			if s.used(m) {
				*s.slot(&uvs) = Resolve(m, s)
			}
		}
		Clear(m)
		m.SlotUVs = uvs
	}
	for _, s := range maps {
		*s.slot(&m.SlotUVs) = render3d.TextureUV{}
	}
}

// NormalTurn returns the matrix {xx, xy, yx, yy} that takes the X and Y m's normal map holds on the triangle tri of mesh from the tangent frame it is read in, that of its UV set before the transform, into the frame of the first UV set. It is the identity for a map on the first set, but for the axes a negative scale mirrors.
func NormalTurn(mesh *render3d.Mesh, m *scenemodel.Material, tri [3]int) [4]float64 {
	uv := Resolve(m, Normal)
	su, sv := 1.0, 1.0
	if uv.Transform.Scale[0] < 0 {
		su = -1
	}
	if uv.Transform.Scale[1] < 0 {
		sv = -1
	}
	if uv.UVSet == 0 || len(mesh.UV2s) != len(mesh.Positions) {
		return [4]float64{su, 0, 0, sv}
	}
	e1, e2 := mesh.Positions[tri[1]].Sub(mesh.Positions[tri[0]]), mesh.Positions[tri[2]].Sub(mesh.Positions[tri[0]])
	n := e1.Cross(e2)
	// frame returns the direction U grows in on the triangle and the one V falls in, square to each other as in glTF.
	frame := func(uvs []math3d.Vec2) (t, b math3d.Vec3, ok bool) {
		a, c := uvs[tri[1]].Sub(uvs[tri[0]]), uvs[tri[2]].Sub(uvs[tri[0]])
		det := a.X*c.Y - c.X*a.Y
		t = e1.Scale(c.Y).Sub(e2.Scale(a.Y)).Scale(sign(det))
		b = n.Cross(t).Scale(-sign(det))
		if lt, lb := t.Len(), b.Len(); det != 0 && lt > 0 && lb > 0 {
			return t.Scale(1 / lt), b.Scale(1 / lb), true
		}
		return t, b, false
	}
	t0, b0, ok0 := frame(mesh.UVs)
	t1, b1, ok1 := frame(mesh.UV2s)
	if !ok0 || !ok1 {
		return [4]float64{su, 0, 0, sv}
	}
	return [4]float64{su * float64(t1.Dot(t0)), sv * float64(b1.Dot(t0)), su * float64(t1.Dot(b0)), sv * float64(b1.Dot(b0))}
}

// Coordinates is what Same compares: where each map of a material is read, and what the maps without coordinates of their own follow.
type Coordinates struct {
	Maps [numMaps]render3d.TextureUV
	Rest render3d.TextureUV
}

// CoordinatesOf returns the coordinates of m's maps, the same for two materials that spell them differently. A map m does not have counts as read at the first set.
func CoordinatesOf(m *scenemodel.Material) Coordinates {
	var c Coordinates
	textured := false
	for s := range numMaps {
		if s.used(m) {
			c.Maps[s], textured = Resolve(m, s), true
		}
	}
	if !textured || hasFollowers(m) || fixed(m) {
		c.Rest = shared(m)
	}
	return c
}

// Same reports whether every map of a is read where b's is.
func Same(a, b *scenemodel.Material) bool { return CoordinatesOf(a) == CoordinatesOf(b) }

// Lead returns the coordinates a tool that knows one place per vertex reads m's maps at: the base colour's, or without one those most of its maps share, and the first UV set as it is for a material without maps.
func Lead(m *scenemodel.Material) render3d.TextureUV {
	if uv, ok := leading(m); ok {
		return uv
	}
	return canonical(render3d.TextureUV{})
}

// leading returns the coordinates the first UV set is to hold for m: the base colour's, or without one those most of its maps share, the first of them on a tie. ok is false when m has no map.
func leading(m *scenemodel.Material) (uv render3d.TextureUV, ok bool) {
	if BaseColor.used(m) {
		return Resolve(m, BaseColor), true
	}
	best := 0
	for s := range numMaps {
		if !s.used(m) {
			continue
		}
		at, n := Resolve(m, s), 0
		for o := range numMaps {
			if o.used(m) && Resolve(m, o) == at {
				n++
			}
		}
		if n > best {
			uv, best = at, n
		}
	}
	if best == 0 && hasFollowers(m) {
		return shared(m), true
	}
	return uv, best > 0
}

// relative returns the transform that reads at t what is already transformed by lead, and false when it needs a shear.
func relative(t, lead render3d.UVTransform) (render3d.UVTransform, bool) {
	a, b := t.Affine2x3(), lead.Affine2x3()
	det := float64(b[0])*float64(b[4]) - float64(b[1])*float64(b[3])
	if math.Abs(det) < 1e-12 {
		return render3d.UVTransform{}, false
	}
	inv := [4]float64{float64(b[4]) / det, -float64(b[1]) / det, -float64(b[3]) / det, float64(b[0]) / det}
	m := [4]float64{
		float64(a[0])*inv[0] + float64(a[1])*inv[2], float64(a[0])*inv[1] + float64(a[1])*inv[3],
		float64(a[3])*inv[0] + float64(a[4])*inv[2], float64(a[3])*inv[1] + float64(a[4])*inv[3],
	}
	// Rotation times scale has perpendicular columns: (cos, -sin) times the U scale and (sin, cos) times the V scale.
	su, sv := math.Hypot(m[0], m[2]), math.Hypot(m[1], m[3])
	if su == 0 || sv == 0 || math.Abs(m[0]*m[1]+m[2]*m[3]) > 1e-6*su*sv {
		return render3d.UVTransform{}, false
	}
	rot := math.Atan2(-m[2], m[0])
	if m[0]*m[3]-m[1]*m[2] < 0 {
		sv = -sv
	}
	if math.Abs(m[1]) <= 1e-6*math.Abs(sv) && math.Abs(m[2]) <= 1e-6*su { // no turn, so keep the signs on the scales
		su, sv, rot = m[0], m[3], 0
	}
	out := render3d.UVTransform{Scale: [2]float32{float32(su), float32(sv)}, Rotation: float32(rot)}
	out.Offset = [2]float32{
		float32(float64(a[2]) - m[0]*float64(b[2]) - m[1]*float64(b[5])),
		float32(float64(a[5]) - m[2]*float64(b[2]) - m[3]*float64(b[5])),
	}
	return canonical(render3d.TextureUV{Transform: out}).Transform, true
}
