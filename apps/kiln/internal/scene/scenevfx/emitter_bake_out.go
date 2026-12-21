package scenevfx

import (
	"container/heap"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Names and versions of the baked particle files.
const (
	ParticleCacheFormat  = "kiln-particle-cache"
	ParticleVATFormat    = "kiln-particle-vat"
	ParticleBakeVersion  = 1
	ParticleBakeClipName = "particles"
	// ParticleSlotGap is the number of empty frames a slot keeps between two particles, so interpolating across them shrinks the old particle in place and grows the new one in place.
	ParticleSlotGap = 2
	// DefaultParticleVATWidth is the texel width a particle VAT wraps a frame's slots at by default.
	DefaultParticleVATWidth = 4096
)

// ParticleCacheAttributes are the per-particle attributes of every ParticleCacheFrame, in file order.
var ParticleCacheAttributes = []string{"id", "position", "velocity", "size", "age", "color"}

// ParticleCache is the points cache sequence of a bake, written as one JSON document: every spawned particle's life in spawn order, then every recorded frame's live particles as flat arrays, positions and velocities three values a particle, colours four (sRGB colour, linear alpha), sizes in metres and ages in seconds, values rounded to six decimals.
type ParticleCache struct {
	Format     string               `json:"format"`
	Version    int                  `json:"version"`
	Name       string               `json:"name"`
	Seed       int64                `json:"seed"`
	Attributes []string             `json:"attributes"`
	Stats      ParticleBakeStats    `json:"stats"`
	Particles  []ParticleRecord     `json:"particles"`
	Frames     []ParticleCacheFrame `json:"frames"`
}

// ParticleCacheFrame is one recorded frame of a ParticleCache.
type ParticleCacheFrame struct {
	Frame    int       `json:"frame"`
	Time     float64   `json:"time"`
	Count    int       `json:"count"`
	ID       []int     `json:"id"`
	Position []float64 `json:"position"`
	Velocity []float64 `json:"velocity"`
	Size     []float64 `json:"size"`
	Age      []float64 `json:"age"`
	Color    []float64 `json:"color"`
}

// PointsCache converts the bake to its points cache sequence.
func (b *ParticleBake) PointsCache() *ParticleCache {
	c := &ParticleCache{Format: ParticleCacheFormat, Version: ParticleBakeVersion, Name: b.Definition.Name, Seed: b.Definition.Seed, Attributes: ParticleCacheAttributes, Stats: b.Stats, Particles: make([]ParticleRecord, len(b.Records)), Frames: make([]ParticleCacheFrame, len(b.Frames))}
	r := scenescatter.Round6
	for i, rec := range b.Records {
		rec.Spawn, rec.Lifetime, rec.End = r(rec.Spawn), r(rec.Lifetime), r(rec.End)
		c.Particles[i] = rec
	}
	for fi, f := range b.Frames {
		n := len(f.IDs)
		cf := ParticleCacheFrame{Frame: fi, Time: r(f.Time), Count: n, ID: append([]int{}, f.IDs...), Position: make([]float64, 0, 3*n), Velocity: make([]float64, 0, 3*n), Size: make([]float64, 0, n), Age: make([]float64, 0, n), Color: make([]float64, 0, 4*n)}
		for i := range n {
			p, v, col := f.Positions[i], f.Velocities[i], f.Colors[i]
			cf.Position = append(cf.Position, r(p[0]), r(p[1]), r(p[2]))
			cf.Velocity = append(cf.Velocity, r(v[0]), r(v[1]), r(v[2]))
			cf.Size = append(cf.Size, r(f.Sizes[i]))
			cf.Age = append(cf.Age, r(f.Ages[i]))
			cf.Color = append(cf.Color, r(col[0]), r(col[1]), r(col[2]), r(col[3]))
		}
		c.Frames[fi] = cf
	}
	return c
}

// ParseParticleCache reads a points cache written by ParticleCache and checks its format, version, particle count and array lengths.
func ParseParticleCache(data []byte) (*ParticleCache, error) {
	var c ParticleCache
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("scene: particle cache: %w", err)
	}
	if c.Format != ParticleCacheFormat || c.Version != ParticleBakeVersion {
		return nil, fmt.Errorf("scene: particle cache: format %q version %d, want %s version %d", c.Format, c.Version, ParticleCacheFormat, ParticleBakeVersion)
	}
	if len(c.Frames) != c.Stats.Frames {
		return nil, fmt.Errorf("scene: particle cache: %d frames, stats say %d", len(c.Frames), c.Stats.Frames)
	}
	if len(c.Particles) != c.Stats.Spawned {
		return nil, fmt.Errorf("scene: particle cache: %d particles, stats say %d spawned", len(c.Particles), c.Stats.Spawned)
	}
	for i, f := range c.Frames {
		n := f.Count
		if f.Frame != i || len(f.ID) != n || len(f.Position) != 3*n || len(f.Velocity) != 3*n || len(f.Size) != n || len(f.Age) != n || len(f.Color) != 4*n {
			return nil, fmt.Errorf("scene: particle cache: frame %d arrays do not match its count %d", i, n)
		}
	}
	return &c, nil
}

// particleSlots assigns every particle a recorded frame shows to an instance slot: the lowest one whose previous particle left ParticleSlotGap frames earlier. at[s][f] is the index of slot s's particle in frame f, or -1.
type particleSlots struct {
	count int
	at    [][]int
}

func (b *ParticleBake) slots() particleSlots {
	type span struct{ first, last int }
	spans := map[int]*span{}
	var order []int
	for fi, f := range b.Frames {
		for _, id := range f.IDs {
			if s, ok := spans[id]; ok {
				s.last = fi
			} else {
				spans[id] = &span{fi, fi}
				order = append(order, id)
			}
		}
	}
	// Particles come in order of their first frame, so a slot busy until frame f moves to the free set once a particle starts at f or later; the free set hands out its lowest slot.
	slotOf := map[int]int{}
	busy := &slotHeap{less: func(a, b [2]int) bool { return a[0] < b[0] || a[0] == b[0] && a[1] < b[1] }}
	free := &slotHeap{less: func(a, b [2]int) bool { return a[1] < b[1] }}
	count := 0
	for _, id := range order {
		s := spans[id]
		for busy.Len() > 0 && busy.items[0][0] <= s.first {
			heap.Push(free, heap.Pop(busy))
		}
		var slot int
		if free.Len() > 0 {
			slot = heap.Pop(free).([2]int)[1]
		} else {
			slot = count
			count++
		}
		heap.Push(busy, [2]int{s.last + 1 + ParticleSlotGap, slot})
		slotOf[id] = slot
	}
	ps := particleSlots{count: count, at: make([][]int, count)}
	for s := range ps.at {
		ps.at[s] = make([]int, len(b.Frames))
		for f := range ps.at[s] {
			ps.at[s][f] = -1
		}
	}
	for fi, f := range b.Frames {
		for i, id := range f.IDs {
			ps.at[slotOf[id]][fi] = i
		}
	}
	return ps
}

// slotHeap is a heap of (frame a slot is free from, slot) pairs ordered by less.
type slotHeap struct {
	items [][2]int
	less  func(a, b [2]int) bool
}

func (h *slotHeap) Len() int           { return len(h.items) }
func (h *slotHeap) Less(i, j int) bool { return h.less(h.items[i], h.items[j]) }
func (h *slotHeap) Swap(i, j int)      { h.items[i], h.items[j] = h.items[j], h.items[i] }
func (h *slotHeap) Push(x any)         { h.items = append(h.items, x.([2]int)) }
func (h *slotHeap) Pop() any {
	x := h.items[len(h.items)-1]
	h.items = h.items[:len(h.items)-1]
	return x
}

// slotTrack is slot s's centre and size at every frame: a particle's own where it is alive, and where it is not, the previous particle's last centre for the first empty frame and the next particle's first centre after that, with size 0.
func (b *ParticleBake) slotTrack(ps particleSlots, s int) ([][3]float64, []float64) {
	n := len(b.Frames)
	pos := make([][3]float64, n)
	size := make([]float64, n)
	for f := range n {
		if i := ps.at[s][f]; i >= 0 {
			pos[f], size[f] = b.Frames[f].Positions[i], b.Frames[f].Sizes[i]
		}
	}
	// next[f] is the first frame at or after f where the slot holds a particle, or n.
	next := make([]int, n+1)
	next[n] = n
	for f := n - 1; f >= 0; f-- {
		next[f] = next[f+1]
		if ps.at[s][f] >= 0 {
			next[f] = f
		}
	}
	var prev [3]float64
	hasPrev := false
	for f := range n {
		if ps.at[s][f] >= 0 {
			prev, hasPrev = pos[f], true
			continue
		}
		firstEmpty := f > 0 && ps.at[s][f-1] >= 0
		var np [3]float64
		ok := next[f] < n
		if ok {
			np = pos[next[f]]
		}
		if ok && !firstEmpty {
			pos[f] = np
		} else if hasPrev {
			pos[f] = prev
		} else if ok {
			pos[f] = np
		}
	}
	return pos, size
}

// ParticleVATDecode spells out how a shader reads a particle VAT.
type ParticleVATDecode struct {
	Frame    string `json:"frame"`
	Texel    string `json:"texel"`
	Position string `json:"position"`
	Size     string `json:"size"`
	Vertex   string `json:"vertex"`
	Color    string `json:"color"`
}

// ParticleVATMetadata is the vat.json sidecar of a particle VAT bundle.
type ParticleVATMetadata struct {
	Format       string            `json:"format"`
	Version      int               `json:"version"`
	Name         string            `json:"name"`
	Frames       int               `json:"frames"`
	FPS          int               `json:"fps"`
	Duration     float64           `json:"duration"`
	Loop         bool              `json:"loop"`
	Slots        int               `json:"slots"`
	TexWidth     int               `json:"texWidth"`
	TexHeight    int               `json:"texHeight"`
	RowsPerFrame int               `json:"rowsPerFrame"`
	BitDepth     int               `json:"bitDepth"`
	BoundsMin    [3]float64        `json:"boundsMin"`
	BoundsMax    [3]float64        `json:"boundsMax"`
	MaxSize      float64           `json:"maxSize"`
	PosTexture   string            `json:"posTexture"`
	ColorTexture string            `json:"colorTexture"`
	MeshFile     string            `json:"meshFile"`
	Decode       ParticleVATDecode `json:"decode"`
}

// ParticleVAT is a particle Vertex Animation Texture bundle: one texel a slot a frame in a position and size texture and a colour texture, both 16-bit RGBA, and a GLB of one unit quad a slot carrying its texel in TEXCOORD_1.
type ParticleVAT struct {
	Metadata ParticleVATMetadata
	Position *image.NRGBA64
	Color    *image.NRGBA64
	MeshGLB  []byte
}

// File names a particle VAT bundle uses inside its directory.
const (
	ParticleVATPosFile   = "vat_pos.png"
	ParticleVATColorFile = "vat_color.png"
	ParticleVATMeshFile  = "vat_mesh.glb"
)

// VAT bakes the instance slots into a particle VAT bundle, wrapping a frame's slots over rows at maxWidth texels (0 means 4096).
func (b *ParticleBake) VAT(maxWidth int) (*ParticleVAT, error) {
	if maxWidth == 0 {
		maxWidth = DefaultParticleVATWidth
	}
	if maxWidth < 1 || maxWidth > 16384 {
		return nil, fmt.Errorf("scene: particle vat width must be in 1..16384, got %d", maxWidth)
	}
	ps := b.slots()
	if ps.count == 0 {
		return nil, errors.New("scene: particle bake recorded no particles, so there is no VAT to write")
	}
	frames := len(b.Frames)
	width := min(ps.count, maxWidth)
	rows := (ps.count + width - 1) / width
	height := frames * rows
	lo, hi := b.Stats.Bounds.Min, b.Stats.Bounds.Max
	var span [3]float64
	for k := range 3 {
		span[k] = math.Max(hi[k]-lo[k], 1e-6)
	}
	maxSize := 0.0
	for _, f := range b.Frames {
		for _, s := range f.Sizes {
			maxSize = math.Max(maxSize, s)
		}
	}
	if !(maxSize > 0) {
		maxSize = 1
	}
	q := func(v float64) uint16 { return uint16(math.Round(emitterClamp01(v) * 65535)) }
	rect := image.Rect(0, 0, width, height)
	posImg, colImg := image.NewNRGBA64(rect), image.NewNRGBA64(rect)
	for s := range ps.count {
		pos, size := b.slotTrack(ps, s)
		x := s % width
		for f := range frames {
			y := f*rows + s/width
			p := pos[f]
			posImg.SetNRGBA64(x, y, color.NRGBA64{R: q((p[0] - lo[0]) / span[0]), G: q((p[1] - lo[1]) / span[1]), B: q((p[2] - lo[2]) / span[2]), A: q(size[f] / maxSize)})
			if i := ps.at[s][f]; i >= 0 {
				c := b.Frames[f].Colors[i]
				colImg.SetNRGBA64(x, y, color.NRGBA64{R: q(c[0]), G: q(c[1]), B: q(c[2]), A: q(c[3])})
			}
		}
	}

	positions := make([]math3d.Vec3, 0, 4*ps.count)
	normals := make([]math3d.Vec3, 0, 4*ps.count)
	uvs := make([]math3d.Vec2, 0, 4*ps.count)
	uv2s := make([]math3d.Vec2, 0, 4*ps.count)
	indices := make([]uint32, 0, 6*ps.count)
	for s := range ps.count {
		lookup := math3d.Vec2{X: float32((float64(s%width) + 0.5) / float64(width)), Y: float32((float64(s/width) + 0.5) / float64(height))}
		base := uint32(len(positions))
		positions = append(positions, math3d.Vec3{X: -0.5, Y: -0.5}, math3d.Vec3{X: 0.5, Y: -0.5}, math3d.Vec3{X: 0.5, Y: 0.5}, math3d.Vec3{X: -0.5, Y: 0.5})
		for range 4 {
			normals = append(normals, math3d.Vec3{Z: 1})
			uv2s = append(uv2s, lookup)
		}
		uvs = append(uvs, math3d.Vec2{X: 0, Y: 1}, math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0, Y: 0})
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}
	mesh := render3d.Mesh{Positions: positions, Normals: normals, UVs: uvs, UV2s: uv2s, Indices: indices}
	mat := scenemodel.Material{Name: b.Definition.Name + "_vat", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 1, AlphaMode: render3d.AlphaBlend, DoubleSided: true, Unlit: true}
	glb, err := particleGLB(b.Definition.Name+"_vat", []string{b.Definition.Name + "_vat"}, mesh, mat, nil)
	if err != nil {
		return nil, err
	}

	meta := ParticleVATMetadata{
		Format: ParticleVATFormat, Version: ParticleBakeVersion, Name: b.Definition.Name,
		Frames: frames, FPS: b.Stats.FPS, Duration: b.Stats.Duration, Loop: b.Definition.Looping,
		Slots: ps.count, TexWidth: width, TexHeight: height, RowsPerFrame: rows, BitDepth: 16,
		BoundsMin: lo, BoundsMax: hi, MaxSize: scenescatter.Round6(maxSize),
		PosTexture: ParticleVATPosFile, ColorTexture: ParticleVATColorFile, MeshFile: ParticleVATMeshFile,
		Decode: ParticleVATDecode{
			Frame:    "f = time * fps, frame = floor(f) (mod frames when loop, else clamped to frames - 1), blended with the next frame by fract(f)",
			Texel:    "uv = TEXCOORD_1 + (0, frame * rowsPerFrame / texHeight), sampled with point filtering",
			Position: "centre = boundsMin + posTexture.rgb * (boundsMax - boundsMin)",
			Size:     "size = posTexture.a * maxSize; 0 is an empty slot, so collapse the quad",
			Vertex:   "world = centre + (cameraRight * POSITION.x + cameraUp * POSITION.y) * size",
			Color:    "colour = colorTexture.rgb (sRGB) with alpha colorTexture.a",
		},
	}
	return &ParticleVAT{Metadata: meta, Position: posImg, Color: colImg, MeshGLB: glb}, nil
}

// ParticleGLBStats describes an animated instanced particle GLB.
type ParticleGLBStats struct {
	Slots    int    `json:"slots"`
	Frames   int    `json:"frames"`
	Channels int    `json:"channels"`
	Clip     string `json:"clip"`
	Bytes    int    `json:"bytes"`
}

// AnimatedGLB writes the bake as a binary glTF: one node a slot (particle_0000, ...) instancing a single shared octahedron of unit diameter in the colour the particles have at mid-life, and one clip, ParticleBakeClipName, keying each node's translation and uniform scale (the particle size, 0 while the slot is empty) at every frame.
func (b *ParticleBake) AnimatedGLB() ([]byte, ParticleGLBStats, error) {
	ps := b.slots()
	if ps.count == 0 {
		return nil, ParticleGLBStats{}, errors.New("scene: particle bake recorded no particles, so there is no GLB to write")
	}
	frames := len(b.Frames)
	times := make([]float32, frames)
	for f := range frames {
		times[f] = float32(scenescatter.Round6(b.Frames[f].Time))
	}
	names := make([]string, ps.count)
	var channels []scenemodel.GLBChannel
	tracks := make([][][3]float64, ps.count)
	sizes := make([][]float64, ps.count)
	for s := range ps.count {
		names[s] = fmt.Sprintf("particle_%04d", s)
		tracks[s], sizes[s] = b.slotTrack(ps, s)
		tr := make([]math3d.Vec3, frames)
		sc := make([]math3d.Vec3, frames)
		for f := range frames {
			tr[f] = toVec3F32(tracks[s][f])
			v := float32(sizes[s][f])
			sc[f] = math3d.Vec3{X: v, Y: v, Z: v}
		}
		channels = append(channels, scenemodel.GLBChannel{NodeName: names[s], Path: scenemodel.GLBPathTranslation, Translations: tr}, scenemodel.GLBChannel{NodeName: names[s], Path: scenemodel.GLBPathScale, Scales: sc})
	}
	c := EvaluateColorOverLife(b.Definition.ColorOverLife, 0.5)
	mat := scenemodel.Material{Name: b.Definition.Name + "_particle", BaseColor: math3d.Vec4{X: srgbUnitToLinear(c[0]), Y: srgbUnitToLinear(c[1]), Z: srgbUnitToLinear(c[2]), W: 1}, Roughness: 1, AlphaMode: render3d.AlphaOpaque, Unlit: true}
	place := func(n *scene3d.Node, s int) {
		n.SetPosition(toVec3F32(tracks[s][0]))
		v := float32(sizes[s][0])
		n.SetScale(math3d.Vec3{X: v, Y: v, Z: v})
	}
	glb, err := particleGLB(b.Definition.Name, names, particleOctahedron(), mat, place, scenemodel.GLBAnimation{Name: ParticleBakeClipName, Times: times, Channels: channels})
	if err != nil {
		return nil, ParticleGLBStats{}, err
	}
	return glb, ParticleGLBStats{Slots: ps.count, Frames: frames, Channels: len(channels), Clip: ParticleBakeClipName, Bytes: len(glb)}, nil
}

// particleGLB exports one node per name drawing the same mesh and material, so they share one glTF mesh, with place setting each node's transform.
func particleGLB(name string, nodes []string, mesh render3d.Mesh, mat scenemodel.Material, place func(*scene3d.Node, int), anims ...scenemodel.GLBAnimation) ([]byte, error) {
	root := scene3d.NewNode("main")
	built := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}, Meshes: 1, Materials: 1}
	for i, nm := range nodes {
		n := scene3d.NewNode(nm)
		if place != nil {
			place(n, i)
		}
		if err := root.AddChild(n); err != nil {
			return nil, err
		}
		built.Objects[nm] = n
		built.Drawables = append(built.Drawables, &scenemodel.Drawable{Node: n, Object: nm, Parts: []scenemodel.Part{{Mesh: mesh, MeshID: 1, MaterialID: 1, Material: mat}}})
	}
	glb, _, err := sceneexportglb.ExportGLB(built, anims)
	if err != nil {
		return nil, fmt.Errorf("scene: particle glb %s: %w", name, err)
	}
	return glb, nil
}

// particleOctahedron is a flat-shaded octahedron of unit diameter.
func particleOctahedron() render3d.Mesh {
	const r = 0.5
	tips := [6]math3d.Vec3{{X: r}, {X: -r}, {Y: r}, {Y: -r}, {Z: r}, {Z: -r}}
	var m render3d.Mesh
	for _, sx := range []int{0, 1} {
		for _, sy := range []int{2, 3} {
			for _, sz := range []int{4, 5} {
				a, b, c := tips[sx], tips[sy], tips[sz]
				n := math3d.Vec3{X: a.X + b.X + c.X, Y: a.Y + b.Y + c.Y, Z: a.Z + b.Z + c.Z}
				// Each mirrored axis flips the winding, so an odd number of them is swapped back to counter-clockwise from outside.
				if (sx+sy+sz)%2 == 1 {
					b, c = c, b
				}
				l := float32(math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z)))
				n = math3d.Vec3{X: n.X / l, Y: n.Y / l, Z: n.Z / l}
				base := uint32(len(m.Positions))
				m.Positions = append(m.Positions, a, b, c)
				m.Normals = append(m.Normals, n, n, n)
				m.UVs = append(m.UVs, math3d.Vec2{X: 0.5, Y: 0}, math3d.Vec2{X: 0, Y: 1}, math3d.Vec2{X: 1, Y: 1})
				m.Indices = append(m.Indices, base, base+1, base+2)
			}
		}
	}
	return m
}
