// Package propkit builds the finished small props of kiln gen mesh, such as teapot, rug and floorlamp: closed shells with rounded edges, crease-aware normals and UVs in metres, materials that may carry painted maps, and the command around a prop's build function.
package propkit

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

// Model collects a prop's shells by material.
type Model struct {
	mats []*Mat
}

// Mat is one material of a model with the shells drawn in it.
type Mat struct {
	scenemodel.Material
	// Image says that the UVs are laid out for the material's own image and stay as they are.
	Image bool
	// Crease is the angle in degrees between faces past which their edge is drawn sharp, 40 when 0.
	Crease float64

	tiles  bool // the image repeats, so that UVs may be reflected
	pos    []math3d.Vec3
	nrm    []math3d.Vec3
	uv     []math3d.Vec2
	col    []math3d.Vec4
	idx    []uint32
	tinted bool
}

// Mat adds a material. Colours are sRGB #rrggbb.
func (m *Model) Mat(name, color string, roughness, metallic float64) *Mat {
	c := RGB(color)
	b := &Mat{Material: scenemodel.Material{Name: name, BaseColor: math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1}, Roughness: float32(roughness), Metallic: float32(metallic)}}
	m.mats = append(m.mats, b)
	return b
}

// Coat lays a clear coat over the material, as a glaze or varnish.
func (b *Mat) Coat(strength, roughness float64) *Mat {
	b.Clearcoat, b.ClearcoatRoughness = float32(strength), float32(roughness)
	return b
}

// Glow makes the material give off light of a colour.
func (b *Mat) Glow(color string, strength float64) *Mat {
	c := RGB(color)
	b.Emissive = math3d.Vec3{X: float32(c[0] * strength), Y: float32(c[1] * strength), Z: float32(c[2] * strength)}
	return b
}

// Glass makes the material let light through.
func (b *Mat) Glass(transmission float64) *Mat {
	b.Transmission, b.IOR = float32(transmission), 1.5
	return b
}

// Paint gives the material images, any of which may be nil, for UVs laid out for them. The base colour multiplies the image, so it becomes white.
func (b *Mat) Paint(base, normal, orm image.Image, repeat bool) *Mat {
	sampler := render3d.SamplerLinearClamp()
	if repeat {
		sampler = render3d.SamplerLinearRepeat()
	}
	tex := func(kind string, img image.Image) *scenemodel.Texture {
		return &scenemodel.Texture{Name: b.Name + "_" + kind, Image: img, Sampler: sampler, Mipmaps: true}
	}
	b.Image, b.tiles = true, repeat
	if base != nil {
		b.BaseColorTexture = tex("baseColor", base)
		b.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	}
	if normal != nil {
		b.NormalTexture, b.NormalScale = tex("normal", normal), 1
	}
	if orm != nil {
		b.MetallicRoughnessTexture = tex("orm", orm)
		b.Roughness, b.Metallic = 1, 1
	}
	return b
}

// Add draws shells in the material. Faces that meet at less than the crease angle are shaded as one surface, weighted by their area so that broad faces stay flat beside a rounded edge.
func (b *Mat) Add(shells ...*Shell) {
	for _, s := range shells {
		b.add(s)
	}
}

// Raw draws a mesh that has its normals already.
func (b *Mat) Raw(pos, nrm []math3d.Vec3, uv []math3d.Vec2, idx []uint32) {
	base := uint32(len(b.pos))
	b.pos, b.nrm, b.uv = append(b.pos, pos...), append(b.nrm, nrm...), append(b.uv, uv...)
	for range pos {
		b.col = append(b.col, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	}
	for _, i := range idx {
		b.idx = append(b.idx, base+i)
	}
}

// AppendTo adds the shell to the arrays of a mesh that another builder keeps, shaded as Mat.Add shades it but with creases from 60 degrees only, so that a tube of eight sides is round.
func (s *Shell) AppendTo(pos, nrm *[]math3d.Vec3, uv *[]math3d.Vec2, idx *[]uint32) {
	b := Mat{Crease: 60}
	b.add(s)
	base := uint32(len(*pos))
	*pos, *nrm, *uv = append(*pos, b.pos...), append(*nrm, b.nrm...), append(*uv, b.uv...)
	for _, i := range b.idx {
		*idx = append(*idx, base+i)
	}
}

func (b *Mat) add(s *Shell) {
	crease := b.Crease
	if crease == 0 {
		crease = 40
	}
	limit := math.Cos(crease * math.Pi / 180)
	at := map[[3]int64]int{}
	weld := make([]int, len(s.P))
	for i, p := range s.P {
		k := [3]int64{int64(math.Round(p[0] * 1e6)), int64(math.Round(p[1] * 1e6)), int64(math.Round(p[2] * 1e6))}
		if _, ok := at[k]; !ok {
			at[k] = len(at)
		}
		weld[i] = at[k]
	}
	type corner struct {
		face  int
		angle float64
	}
	area, flat := make([]Vec, len(s.T)), make([]Vec, len(s.T))
	around := make([][]corner, len(at))
	for f, t := range s.T {
		a, c, d := s.P[t[0]], s.P[t[1]], s.P[t[2]]
		area[f] = Cross(Sub(c, a), Sub(d, a))
		if Len(area[f]) < 1e-14 {
			continue
		}
		flat[f] = Unit(area[f])
		for k := range 3 {
			p, q, r := s.P[t[k]], s.P[t[(k+1)%3]], s.P[t[(k+2)%3]]
			angle := math.Acos(Clamp(Dot(Unit(Sub(q, p)), Unit(Sub(r, p))), -1, 1))
			around[weld[t[k]]] = append(around[weld[t[k]]], corner{f, angle})
		}
	}
	type vertex struct {
		p int
		n [3]int32
		m bool
	}
	made := map[vertex]uint32{}
	tint := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	if s.Color != nil {
		tint = math3d.Vec4{X: float32(s.Color[0]), Y: float32(s.Color[1]), Z: float32(s.Color[2]), W: 1}
		b.tinted = true
	}
	for f, t := range s.T {
		if flat[f] == (Vec{}) {
			continue
		}
		mirrored := b.tiles && mirroredUV(s, t)
		for _, i := range t {
			var n Vec
			for _, c := range around[weld[i]] {
				if Dot(flat[f], flat[c.face]) >= limit {
					n = Add(n, Scale(area[c.face], c.angle))
				}
			}
			n = Unit(n)
			v := vertex{i, [3]int32{int32(math.Round(n[0] * 2e3)), int32(math.Round(n[1] * 2e3)), int32(math.Round(n[2] * 2e3))}, mirrored}
			id, ok := made[v]
			if !ok {
				id = uint32(len(b.pos))
				made[v] = id
				p := s.P[i]
				b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
				b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
				uv := math3d.Vec2{X: float32(s.UV[i][0]), Y: float32(s.UV[i][1])}
				if mirrored {
					uv.X = -uv.X
				}
				b.uv = append(b.uv, uv)
				b.col = append(b.col, tint)
			}
			b.idx = append(b.idx, id)
		}
	}
}

// mirroredUV reports whether triangle t of s shows its image mirrored: V points down an image, so a counter-clockwise face reads right when its UV area is negative.
func mirroredUV(s *Shell, t [3]int) bool {
	a, b, c := s.UV[t[0]], s.UV[t[1]], s.UV[t[2]]
	return (b[0]-a[0])*(c[1]-a[1])-(c[0]-a[0])*(b[1]-a[1]) > 0
}

// Rest drops or lifts the whole model so that it stands on y = 0.
func (m *Model) Rest() {
	low := float32(math.MaxFloat32)
	for _, b := range m.mats {
		for _, p := range b.pos {
			low = min(low, p.Y)
		}
	}
	for _, b := range m.mats {
		for i := range b.pos {
			b.pos[i].Y -= low
		}
	}
}

// Built returns the model as one object called name.
func (m *Model) Built(name string) (*scenemodel.Built, error) {
	var parts []scenemodel.Part
	for _, b := range m.mats {
		if len(b.idx) == 0 {
			continue
		}
		mesh := render3d.Mesh{Positions: b.pos, Normals: b.nrm, UVs: b.uv}
		if b.tinted {
			mesh.LinearColors = b.col
		}
		if b.Image {
			mesh.Indices = authorwinding.WithArea(b.pos, b.idx)
		} else {
			mesh.Indices = authorwinding.FaceOutward(b.pos, b.nrm, b.idx)
			mesh = sceneuvupright.Mesh(mesh)
		}
		if b.NormalTexture != nil {
			if err := scenemesh.GltfTangents(&mesh); err != nil {
				return nil, fmt.Errorf("%s: %w", b.Name, err)
			}
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{Mesh: mesh, MeshID: id, MaterialID: id, Material: b.Material, VertexColors: mesh.LinearColors})
	}
	root, node := scene3d.NewNode("main"), scene3d.NewNode(name)
	if err := root.AddChild(node); err != nil {
		return nil, err
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: name, Parts: parts}},
		Meshes:    len(parts),
		Materials: len(parts),
	}, nil
}

// ParseColor reads an sRGB #rrggbb colour as linear RGB.
func ParseColor(s string) (Vec, error) {
	if len(s) == 7 && s[0] == '#' {
		if r, g, b := nibbles[s[1]]<<4|nibbles[s[2]], nibbles[s[3]]<<4|nibbles[s[4]], nibbles[s[5]]<<4|nibbles[s[6]]; r|g|b >= 0 {
			return Vec{linearByte[r], linearByte[g], linearByte[b]}, nil
		}
	}
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil || len(h) != 6 {
		return Vec{}, clikit.Usagef("a colour is #rrggbb, got %q", s)
	}
	return Vec{linearByte[v>>16&255], linearByte[v>>8&255], linearByte[v&255]}, nil
}

// nibbles is the value of every hexadecimal digit and -1 for any other byte.
var nibbles = func() (t [256]int) {
	for i := range t {
		t[i] = -1
	}
	for i, c := range "0123456789abcdef" {
		t[c] = i
	}
	for i, c := range "ABCDEF" {
		t[c] = 10 + i
	}
	return t
}()

// linearByte is linear for every byte, since the painters ask for a colour again and again.
var linearByte = func() (t [256]float64) {
	for i := range t {
		t[i] = linear(float64(i) / 255)
	}
	return t
}()

// RGB is ParseColor for a colour written in the source or already checked.
func RGB(s string) Vec {
	c, err := ParseColor(s)
	if err != nil {
		panic(err)
	}
	return c
}

func linear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func srgb(c float64) float64 {
	c = Clamp(c, 0, 1)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}
