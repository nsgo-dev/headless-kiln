package scenemeshops

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelodshell"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// partBuilder collects the triangles of one part with the attributes the part has. Tangents are left out, for ApplyMeshModifiers to generate again.
type partBuilder struct {
	from *scenemodel.Part
	mesh render3d.Mesh
	vc   []math3d.Vec4
	skin *scenemodel.PartSkin
	// at holds the new index of each source vertex copied, and made that of each vertex made for a face.
	at   map[int32]uint32
	made map[madeVertex]uint32
	has  struct{ normals, uvs, uv2s, colors, linear, vc bool }
}

// madeVertex is what tells the vertices made for the faces of a shell apart.
type madeVertex struct {
	p, n   math3d.Vec3
	uv     math3d.Vec2
	uv2    math3d.Vec2
	color  core.Color
	linear math3d.Vec4
	vc     math3d.Vec4
}

func newPartBuilder(p *scenemodel.Part) *partBuilder {
	n := len(p.Mesh.Positions)
	b := &partBuilder{from: p, at: map[int32]uint32{}, made: map[madeVertex]uint32{}}
	b.has.normals = len(p.Mesh.Normals) == n
	b.has.uvs = len(p.Mesh.UVs) == n
	b.has.uv2s = len(p.Mesh.UV2s) == n
	b.has.colors = len(p.Mesh.Colors) == n
	b.has.linear = len(p.Mesh.LinearColors) == n
	b.has.vc = len(p.VertexColors) == n
	if p.Skin != nil {
		b.skin = &scenemodel.PartSkin{}
	}
	return b
}

// copyTriangle adds the source triangle tri, whose vertices count from first.
func (b *partBuilder) copyTriangle(tri [3]int32, first int32) {
	m := &b.from.Mesh
	for _, v := range tri {
		v -= first
		at, ok := b.at[v]
		if !ok {
			at = uint32(len(b.mesh.Positions))
			b.at[v] = at
			b.mesh.Positions = append(b.mesh.Positions, m.Positions[v])
			if b.has.normals {
				b.mesh.Normals = append(b.mesh.Normals, m.Normals[v])
			}
			if b.has.uvs {
				b.mesh.UVs = append(b.mesh.UVs, m.UVs[v])
			}
			if b.has.uv2s {
				b.mesh.UV2s = append(b.mesh.UV2s, m.UV2s[v])
			}
			if b.has.colors {
				b.mesh.Colors = append(b.mesh.Colors, m.Colors[v])
			}
			if b.has.linear {
				b.mesh.LinearColors = append(b.mesh.LinearColors, m.LinearColors[v])
			}
			if b.has.vc {
				b.vc = append(b.vc, b.from.VertexColors[v])
			}
			if b.skin != nil {
				b.skin.Joints = append(b.skin.Joints, b.from.Skin.Joints[v])
				b.skin.Weights = append(b.skin.Weights, b.from.Skin.Weights[v])
			}
		}
		b.mesh.Indices = append(b.mesh.Indices, at)
	}
}

// append adds the whole of p, a decimated piece of the part, with the normals shade gives the corners of its triangles where they lie far from the vertex's own.
func (b *partBuilder) append(p *scenemodel.Part, shade func(tri [3]math3d.Vec3, k int) (math3d.Vec3, bool)) {
	m := &p.Mesh
	type variant struct {
		n  math3d.Vec3
		at uint32
	}
	made := make([][]variant, len(m.Positions))
	for i := 0; i+2 < len(m.Indices); i += 3 {
		tri := [3]math3d.Vec3{m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]}
		for k, v := range m.Indices[i : i+3] {
			var n math3d.Vec3
			if b.has.normals {
				n = m.Normals[v]
				if shade != nil {
					if own, ok := shade(tri, k); ok && own.Dot(n) < shadeOff {
						n = own
					}
				}
			}
			at := slices.IndexFunc(made[v], func(o variant) bool { return o.n == n || b.has.normals && o.n.Dot(n) > shadeSame && n != m.Normals[v] })
			if at < 0 {
				at = len(made[v])
				made[v] = append(made[v], variant{n, uint32(len(b.mesh.Positions))})
				b.mesh.Positions = append(b.mesh.Positions, m.Positions[v])
				if b.has.normals {
					b.mesh.Normals = append(b.mesh.Normals, n)
				}
				if b.has.uvs {
					b.mesh.UVs = append(b.mesh.UVs, m.UVs[v])
				}
				if b.has.uv2s {
					b.mesh.UV2s = append(b.mesh.UV2s, m.UV2s[v])
				}
				if b.has.colors {
					b.mesh.Colors = append(b.mesh.Colors, m.Colors[v])
				}
				if b.has.linear {
					b.mesh.LinearColors = append(b.mesh.LinearColors, m.LinearColors[v])
				}
				if b.has.vc {
					b.vc = append(b.vc, p.VertexColors[v])
				}
				if b.skin != nil {
					b.skin.Joints = append(b.skin.Joints, p.Skin.Joints[v])
					b.skin.Weights = append(b.skin.Weights, p.Skin.Weights[v])
				}
			}
			b.mesh.Indices = append(b.mesh.Indices, made[v][at].at)
		}
	}
}

const (
	// shadeIn is how far from a corner towards the middle of its triangle the source's surface is looked at for the normal the corner should have.
	shadeIn = 0.25
	// shadeOff is the cosine of the angle past which that normal takes the place of the vertex's own, and shadeSame that up to which two of one vertex count as the same.
	shadeOff  = 0.966
	shadeSame = 0.978
)

// shader returns what append shades the triangles of u's decimated pieces with: the normal of the source's surface under each triangle. A vertex left where a bevel was carries the normal of the bevel's middle, which would smear light and dark over the flat faces around it.
func (u *shellUnit) shader() func(tri [3]math3d.Vec3, k int) (math3d.Vec3, bool) {
	src := u.in.src
	if len(src.Normals) == 0 {
		return nil
	}
	if u.surface == nil {
		tris := make([][3][3]float64, len(u.tris))
		for i, t := range u.tris {
			for k, v := range src.Tris[t] {
				tris[i][k] = src.Pos[v]
			}
		}
		u.surface = scenecore8.NewSurfaceBVH(tris)
	}
	face := func(t [3][3]float64) [3]float64 {
		return scenecore3.Cross3(scenecore3.Sub3(t[1], t[0]), scenecore3.Sub3(t[2], t[0]))
	}
	return func(tri [3]math3d.Vec3, k int) (math3d.Vec3, bool) {
		t := [3][3]float64{vec64(tri[0]), vec64(tri[1]), vec64(tri[2])}
		n := face(t)
		var q [3]float64
		for a := range 3 {
			q[a] = t[k][a] + shadeIn*((t[0][a]+t[1][a]+t[2][a])/3-t[k][a])
		}
		at, _ := u.surface.Closest(q, func(i int32) bool { return scenecore3.Dot3(n, face(u.surface.Tris[i])) > 0 })
		if at < 0 {
			return math3d.Vec3{}, false
		}
		// The weights of the spot under q in the source triangle, held inside it.
		s := u.surface.Tris[at]
		f := face(s)
		var w [3]float64
		sum := 0.0
		for i := range 3 {
			w[i] = max(0, scenecore3.Dot3(f, scenecore3.Cross3(scenecore3.Sub3(s[(i+1)%3], q), scenecore3.Sub3(s[(i+2)%3], q))))
			sum += w[i]
		}
		if sum == 0 {
			return math3d.Vec3{}, false
		}
		var out [3]float64
		for i, v := range src.Tris[u.tris[at]] {
			for a := range 3 {
				out[a] += w[i] / sum * src.Normals[v][a]
			}
		}
		l := scenecore4.Vec3Len(out)
		if l == 0 {
			return math3d.Vec3{}, false
		}
		return vec32(scale3(out, 1/l)), true
	}
}

// addFace adds a triangle of a redrawn shell, whose source vertices count from first.
func (b *partBuilder) addFace(f *scenelodshell.Face, first int32) {
	m := &b.from.Mesh
	for _, v := range f.V {
		key := madeVertex{p: vec32(v.Pos)}
		if b.has.normals {
			key.n = vec32(v.Normal)
		}
		// Texture coordinates may be carried on past their face; what cannot leave its range is not.
		inside, sum := v.Weight, 0.0
		for k := range inside {
			inside[k] = max(inside[k], 0)
			sum += inside[k]
		}
		for k := range inside {
			inside[k] /= sum
		}
		if b.has.uvs {
			key.uv = blend2(m.UVs, v.Src, v.Weight, first)
		}
		if b.has.uv2s {
			key.uv2 = blend2(m.UV2s, v.Src, v.Weight, first)
		}
		if b.has.colors {
			for shift := 0; shift < 32; shift += 8 {
				c := 0.0
				for k, s := range v.Src {
					if inside[k] > 0 {
						c += inside[k] * float64((m.Colors[s-first]>>shift)&0xFF)
					}
				}
				key.color |= core.Color(math.Round(c)) << shift
			}
		}
		if b.has.linear {
			key.linear = blend4(m.LinearColors, v.Src, inside, first)
		}
		if b.has.vc {
			key.vc = blend4(b.from.VertexColors, v.Src, inside, first)
		}
		at, ok := b.made[key]
		if !ok {
			at = uint32(len(b.mesh.Positions))
			b.made[key] = at
			b.mesh.Positions = append(b.mesh.Positions, key.p)
			if b.has.normals {
				b.mesh.Normals = append(b.mesh.Normals, key.n)
			}
			if b.has.uvs {
				b.mesh.UVs = append(b.mesh.UVs, key.uv)
			}
			if b.has.uv2s {
				b.mesh.UV2s = append(b.mesh.UV2s, key.uv2)
			}
			if b.has.colors {
				b.mesh.Colors = append(b.mesh.Colors, key.color)
			}
			if b.has.linear {
				b.mesh.LinearColors = append(b.mesh.LinearColors, key.linear)
			}
			if b.has.vc {
				b.vc = append(b.vc, key.vc)
			}
			if b.skin != nil {
				j, w := blendSkin(b.from.Skin, v.Src, inside, first)
				b.skin.Joints, b.skin.Weights = append(b.skin.Joints, j), append(b.skin.Weights, w)
			}
		}
		b.mesh.Indices = append(b.mesh.Indices, at)
	}
}

func vec32(v [3]float64) math3d.Vec3 {
	// Adding 0 turns a negative zero, which would tell two equal vertices apart, into zero.
	return math3d.Vec3{X: float32(v[0]) + 0, Y: float32(v[1]) + 0, Z: float32(v[2]) + 0}
}

func blend2(from []math3d.Vec2, src [4]int32, w [4]float64, first int32) math3d.Vec2 {
	var x, y float64
	for k, s := range src {
		if w[k] != 0 {
			x, y = x+w[k]*float64(from[s-first].X), y+w[k]*float64(from[s-first].Y)
		}
	}
	return math3d.Vec2{X: float32(x), Y: float32(y)}
}

func blend4(from []math3d.Vec4, src [4]int32, w [4]float64, first int32) math3d.Vec4 {
	var c [4]float64
	for k, s := range src {
		if w[k] != 0 {
			v := from[s-first]
			c[0], c[1], c[2], c[3] = c[0]+w[k]*float64(v.X), c[1]+w[k]*float64(v.Y), c[2]+w[k]*float64(v.Z), c[3]+w[k]*float64(v.W)
		}
	}
	return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: float32(c[3])}
}

// blendSkin returns the four strongest joints of the blended vertices, their weights summing to one.
func blendSkin(from *scenemodel.PartSkin, src [4]int32, w [4]float64, first int32) ([4]uint16, math3d.Vec4) {
	type influence struct {
		joint  uint16
		weight float64
	}
	var all []influence
	for k, s := range src {
		if w[k] == 0 {
			continue
		}
		j, jw := from.Joints[s-first], from.Weights[s-first]
		for i, x := range [4]float32{jw.X, jw.Y, jw.Z, jw.W} {
			if x == 0 {
				continue
			}
			at := slices.IndexFunc(all, func(in influence) bool { return in.joint == j[i] })
			if at < 0 {
				at = len(all)
				all = append(all, influence{joint: j[i]})
			}
			all[at].weight += w[k] * float64(x)
		}
	}
	slices.SortStableFunc(all, func(a, b influence) int {
		if a.weight != b.weight {
			if a.weight > b.weight {
				return -1
			}
			return 1
		}
		return int(a.joint) - int(b.joint)
	})
	all = all[:min(len(all), 4)]
	sum := 0.0
	for _, in := range all {
		sum += in.weight
	}
	var joints [4]uint16
	var weights [4]float32
	for i, in := range all {
		joints[i], weights[i] = in.joint, float32(in.weight/sum)
	}
	return joints, math3d.Vec4{X: weights[0], Y: weights[1], Z: weights[2], W: weights[3]}
}
