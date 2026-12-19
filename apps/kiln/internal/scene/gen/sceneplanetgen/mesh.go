package sceneplanetgen

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// SplatAttribute1 carries layers 4 to 7 of a planet's splat weights, after sceneterraingen.TerrainSplatAttribute's 0 to 3, when it has more than four layers.
const SplatAttribute1 = "_SPLAT1"

// meshBuilder accumulates one mesh's vertices.
type meshBuilder struct {
	m      render3d.Mesh
	splat  []float32
	layers int
}

func newMeshBuilder(layers int) *meshBuilder { return &meshBuilder{layers: layers} }

func (mb *meshBuilder) add(p math3d.Vec3, n math3d.Vec3, uv math3d.Vec2, c math3d.Vec4, w []float32) uint32 {
	i := uint32(len(mb.m.Positions))
	mb.m.Positions = append(mb.m.Positions, p)
	mb.m.Normals = append(mb.m.Normals, n)
	mb.m.UVs = append(mb.m.UVs, uv)
	if mb.layers > 0 {
		mb.m.LinearColors = append(mb.m.LinearColors, c)
		var pad [8]float32
		copy(pad[:], w)
		mb.splat = append(mb.splat, pad[:4*((mb.layers+3)/4)]...)
	}
	return i
}

// copyVertex appends a copy of vertex i at position p.
func (mb *meshBuilder) copyVertex(i uint32, p math3d.Vec3) uint32 {
	m := &mb.m
	j := uint32(len(m.Positions))
	m.Positions = append(m.Positions, p)
	m.Normals = append(m.Normals, m.Normals[i])
	m.UVs = append(m.UVs, m.UVs[i])
	if mb.layers > 0 {
		m.LinearColors = append(m.LinearColors, m.LinearColors[i])
		stride := uint32(4 * ((mb.layers + 3) / 4))
		mb.splat = append(mb.splat, mb.splat[i*stride:(i+1)*stride]...)
	}
	return j
}

// finish moves the splat weights into their custom attributes, four layers to each.
func (mb *meshBuilder) finish() render3d.Mesh {
	m := mb.m
	if mb.layers == 0 {
		return m
	}
	groups := (mb.layers + 3) / 4
	names := []string{sceneterraingen.TerrainSplatAttribute, SplatAttribute1}
	for g := range groups {
		data := make([]float32, 0, 4*len(m.Positions))
		for v := range m.Positions {
			data = append(data, mb.splat[v*4*groups+4*g:v*4*groups+4*g+4]...)
		}
		m.Custom = scenecore1.WithCustomAttribute(m.Custom, names[g], 4, data)
	}
	return m
}

func vec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func linearColor(c [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1}
}

// tileMesh builds LOD l of tile (tx, ty) of face f: its grid at every 2^l-th LOD0 vertex, then, with skirt > 0, a strip hanging skirt metres toward the centre from each edge. It returns the mesh and its count of top-surface triangles.
func (b *builder) tileMesh(f Face, tx, ty, l int, skirt float64) (render3d.Mesh, int) {
	r := b.opts.TileRes
	step := 1 << l
	cells := r >> l
	side := cells + 1
	mb := newMeshBuilder(len(b.rules))
	w64 := make([]float64, len(b.rules))
	for c := range side {
		for a := range side {
			i, j := tx*r+a*step, ty*r+c*step
			v := b.at(f, i, j)
			w := b.weightsAt(f, i, j)
			for k, x := range w {
				w64[k] = float64(x)
			}
			mb.add(vec3(v.pos), v.normal, math3d.Vec2{X: float32(a) / float32(cells), Y: 1 - float32(c)/float32(cells)}, linearColor(previewColor(w64)), w)
		}
	}
	for c := range cells {
		for a := range cells {
			v00 := uint32(c*side + a)
			v10, v01 := v00+1, v00+uint32(side)
			v11 := v01 + 1
			mb.m.Indices = append(mb.m.Indices, v00, v10, v11, v00, v11, v01)
		}
	}
	top := len(mb.m.Indices) / 3
	if skirt > 0 {
		mid := mb.m.Positions[(cells/2)*side+cells/2]
		edges := [4]func(k int) uint32{
			func(k int) uint32 { return uint32(k) },              // south
			func(k int) uint32 { return uint32(cells*side + k) }, // north
			func(k int) uint32 { return uint32(k * side) },       // west
			func(k int) uint32 { return uint32(k*side + cells) }, // east
		}
		for _, edge := range edges {
			b.addSkirt(mb, edge, side, skirt, mid)
		}
	}
	return mb.finish(), top
}

// addSkirt hangs a strip depth metres toward the planet's centre from the edge whose k-th vertex is edge(k), wound to face away from the tile's centre vertex mid, where a neighbour at a coarser or finer LOD leaves its crack.
func (b *builder) addSkirt(mb *meshBuilder, edge func(k int) uint32, side int, depth float64, mid math3d.Vec3) {
	tops := make([]uint32, side)
	bots := make([]uint32, side)
	for k := range side {
		src := edge(k)
		p := mb.m.Positions[src]
		d := unit([3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
		tops[k] = mb.copyVertex(src, p)
		bots[k] = mb.copyVertex(src, math3d.Vec3{
			X: p.X - float32(d[0]*depth),
			Y: p.Y - float32(d[1]*depth),
			Z: p.Z - float32(d[2]*depth),
		})
	}
	pos := func(i uint32) [3]float64 {
		p := mb.m.Positions[i]
		return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	k := side / 2
	if k == side-1 {
		k--
	}
	nrm := cross(sub(pos(bots[k]), pos(tops[k])), sub(pos(bots[k+1]), pos(tops[k])))
	out := sub(pos(tops[k]), [3]float64{float64(mid.X), float64(mid.Y), float64(mid.Z)})
	flip := dot(nrm, out) < 0
	for k := range side - 1 {
		t0, b0, t1, b1 := tops[k], bots[k], tops[k+1], bots[k+1]
		if flip {
			mb.m.Indices = append(mb.m.Indices, t0, b1, b0, t0, t1, b1)
		} else {
			mb.m.Indices = append(mb.m.Indices, t0, b0, b1, t0, b1, t1)
		}
	}
}

// oceanMesh is the sea's spherified cube shell at radius r.
func oceanMesh(r float64) render3d.Mesh {
	mb := newMeshBuilder(0)
	side := oceanCells + 1
	for f := range Face(6) {
		base := uint32(len(mb.m.Positions))
		for j := range side {
			for i := range side {
				d := faceDir(f, i, j, oceanCells)
				mb.add(vec3(scale(d, r)), vec3(d), math3d.Vec2{X: float32(i) / oceanCells, Y: 1 - float32(j)/oceanCells}, math3d.Vec4{}, nil)
			}
		}
		for j := range oceanCells {
			for i := range oceanCells {
				v00 := base + uint32(j*side+i)
				v10, v01 := v00+1, v00+uint32(side)
				v11 := v01 + 1
				mb.m.Indices = append(mb.m.Indices, v00, v10, v11, v00, v11, v01)
			}
		}
	}
	return mb.finish()
}

// previewMesh merges every tile's coarsest LOD, without skirts, into one mesh.
func (b *builder) previewMesh() render3d.Mesh {
	l := b.opts.LODs - 1
	n := b.opts.tilesPerEdge()
	mb := newMeshBuilder(len(b.rules))
	for f := range Face(6) {
		for ty := range n {
			for tx := range n {
				t, top := b.tileMesh(f, tx, ty, l, 0)
				base := uint32(len(mb.m.Positions))
				groups := (len(b.rules) + 3) / 4
				names := []string{sceneterraingen.TerrainSplatAttribute, SplatAttribute1}
				for v := range t.Positions {
					w := make([]float32, 0, 4*groups)
					for g := range groups {
						a := t.Custom[names[g]].Data
						w = append(w, a[4*v:4*v+4]...)
					}
					mb.add(t.Positions[v], t.Normals[v], t.UVs[v], t.LinearColors[v], w)
				}
				for _, i := range t.Indices[:3*top] {
					mb.m.Indices = append(mb.m.Indices, base+i)
				}
			}
		}
	}
	return mb.finish()
}

// previewMap renders an equirectangular map of the planet's biomes and ocean, longitude 0 facing +Z, and measures from it, weighting each row by its area, the share of the surface under the sea and each layer's share.
func (b *builder) previewMap() (*image.NRGBA, float64, []Layer) {
	w := b.opts.PreviewSize
	h := w / 2
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	cover := make([]float64, len(b.rules))
	ocean, total := 0.0, 0.0
	light := unit([3]float64{-0.6, 0.7, 0.4})
	seaH := b.field.seaH
	for py := range h {
		lat := (0.5 - (float64(py)+0.5)/float64(h)) * math.Pi
		area := math.Cos(lat)
		for px := range w {
			lon := (float64(px)+0.5)/float64(w)*2*math.Pi - math.Pi
			d := [3]float64{math.Cos(lat) * math.Sin(lon), math.Sin(lat), math.Cos(lat) * math.Cos(lon)}
			s := b.field.sample(d)
			wt := biomeWeights(b.rules, s)
			for i, v := range wt {
				cover[i] += area * v
			}
			total += area
			var c [3]float64
			if b.field.ocean && s.h01 < seaH {
				ocean += area
				shallow := math.Pow(s.h01/seaH, 6)
				for k := range 3 {
					c[k] = oceanColor[k] + shallow*0.6*(layerColors[1][k]-oceanColor[k])
				}
			} else {
				c = previewColor(wt)
				shade := math.Min(1.3, math.Max(0.55, 1+4*dot(sub(s.normal, d), light)))
				c = scale(c, shade)
			}
			img.SetNRGBA(px, py, color.NRGBA{R: srgb8(c[0]), G: srgb8(c[1]), B: srgb8(c[2]), A: 255})
		}
	}
	layers := make([]Layer, len(b.rules))
	for i, r := range b.rules {
		layers[i] = Layer{Name: r.Name, CoveragePct: scenescatter.Round6(math.Round(cover[i]/total*10000) / 100)}
	}
	return img, scenescatter.Round6(math.Round(ocean/total*10000) / 10000), layers
}

func srgb8(v float64) uint8 {
	v = math.Min(1, math.Max(0, v))
	if v <= 0.0031308 {
		v *= 12.92
	} else {
		v = 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	return uint8(math.Round(v * 255))
}
