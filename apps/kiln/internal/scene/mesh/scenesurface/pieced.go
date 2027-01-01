package scenesurface

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// The texels along the longest side of a loose piece: as many where the atlas has room, and at least as many where it is full.
const (
	pieceTexels      = 80
	leastPieceTexels = 14
)

// heaped is a bake of loose pieces that lie together, such as the coals of a fire, each drawn by where it lies among the others.
type heaped struct {
	surface Surface
	tris    [][3]vec
	parts   []*baked
	base    []scenelook.RGB // by part
	of      []int           // the piece of each triangle
	long    []float64       // by piece
	heat    [][3]float64    // by triangle
	form    *shape
	seed    uint64
	texel   float64
}

// bakePieces gives the parts of the surface s, Ember or Bread, maps of their own on one atlas and keeps the other passes off them.
func bakePieces(ctx context.Context, b *scenemodel.Built, o Options, s Surface, surface map[*scenemodel.Part]Surface, name func(*scenemodel.Part) string, res *Result) error {
	h := &heaped{surface: s, seed: uint64(o.Seed)}
	var others [][3]vec
	var heats []float64
	light := 0.0
	var names []string
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			at := sceneassembly.NewBakePlacement(d, p, jms)
			q := &baked{d: d, p: p, first: len(h.tris), place: at.World, perVtx: at.PerVtx}
			world := q.triangles()
			if surface[p] != s {
				if p.Material.AlphaMode == render3d.AlphaOpaque && p.Material.Transmission == 0 {
					others = append(others, world...)
				}
				continue
			}
			surface[p] = Kept
			q.corners = 3 * len(world)
			h.tris = append(h.tris, world...)
			h.parts = append(h.parts, q)
			m := p.Material
			m.Name = name(p)
			h.base = append(h.base, scenelook.RGB{float64(m.BaseColor.X), float64(m.BaseColor.Y), float64(m.BaseColor.Z)})
			heat := 0.0
			if s == Ember && (burning(&m) || !named(&m, coalWords)) {
				heat = emberHeat(&m)
				light = max(light, float64(m.Emissive.X))
			}
			heats = append(heats, heat)
			names = append(names, m.Name)
		}
	}
	if len(h.parts) == 0 {
		return nil
	}
	size := h.apart(heats)
	if size <= 0 {
		return nil
	}
	for _, n := range names {
		res.note(n, s, size)
	}
	uv, side, err := unwrapWorn(h.tris, o.Size, detail{least: glazeAtlas, fine: pieceTexels / size, small: pieceTexels / size, coarse: leastPieceTexels / size})
	if err != nil {
		if small, ok := errors.AsType[*scenemesh.AtlasTooSmallError](err); ok {
			return fmt.Errorf("%s: the %d UV charts of its pieces do not fit an atlas of %d texels a side; give a larger -size, or larger and fewer pieces", s, small.Charts, small.Size)
		}
		return err
	}
	if err := spread(ctx, b, h.parts, uv); err != nil {
		return err
	}
	h.texel = texelSize(h.tris, uv, side)
	res.Size = max(res.Size, side)
	h.form = newShape(append(slices.Clone(h.tris), others...), 0.13*size, 3*h.texel)
	maps, err := h.draw(ctx, side, o.Strength)
	if err != nil {
		return err
	}
	// The crust takes light away, which the hot places make up for.
	glow := float32(min(6, max(1.2, 1.35*light)))
	for _, q := range h.parts {
		m := &q.p.Material
		m.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: m.BaseColor.W}
		m.Metallic, m.Roughness = 1, 1
		m.BaseColorTexture, m.NormalTexture, m.NormalScale = maps[0], maps[1], 1
		m.MetallicRoughnessTexture, m.OcclusionTexture, m.OcclusionStrength = maps[2], maps[2], 1
		m.UVTransform = render3d.UVTransform{}
		if s == Ember {
			m.EmissiveTexture, m.Emissive = maps[3], math3d.Vec3{X: glow, Y: glow, Z: glow}
		}
		q.p.VertexColors, q.p.Mesh.Colors, q.p.Mesh.LinearColors = nil, nil, nil
	}
	return nil
}

// apart tells the pieces apart, spreads the heats of the parts over them and returns the size of a usual piece. The heat of a place is that of the pieces around it, so that no two zones of a bed meet in a line and its rim, where fewer lie, is the coolest.
func (h *heaped) apart(heats []float64) float64 {
	n := 0
	for _, q := range h.parts {
		// Two parts are two pieces even where their corners meet: whether those are equal to the last bit differs between machines.
		pos := make([]vec, 0, q.corners)
		for _, t := range h.tris[q.first : q.first+q.corners/3] {
			pos = append(pos, t[0], t[1], t[2])
		}
		of, own := pieces(pos)
		for _, k := range of {
			h.of = append(h.of, n+k)
		}
		n += own
	}
	h.long = make([]float64, n)
	lo, hi := make([]vec, n), make([]vec, n)
	own := make([]float64, n)
	for i := range n {
		lo[i], hi[i] = vec{math.Inf(1), math.Inf(1), math.Inf(1)}, vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	}
	for i, q := range h.parts {
		for t := q.first; t < q.first+q.corners/3; t++ {
			k := h.of[t]
			own[k] = heats[i]
			for _, p := range h.tris[t] {
				for a := range 3 {
					lo[k][a], hi[k][a] = min(lo[k][a], p[a]), max(hi[k][a], p[a])
				}
			}
		}
	}
	mid := make([]vec, n)
	for k := range n {
		for a := range 3 {
			h.long[k] = max(h.long[k], hi[k][a]-lo[k][a])
			mid[k][a] = (lo[k][a] + hi[k][a]) / 2
		}
		if h.long[k] > 0.25 {
			// A bed made in one piece is drawn as the coals it stands for.
			h.long[k] = max(0.1, h.long[k]/8)
		}
	}
	sorted := slices.Sorted(slices.Values(h.long))
	size := sorted[n/2]
	h.heat = make([][3]float64, len(h.tris))
	if h.surface != Ember || size <= 0 {
		return size
	}
	wide := 1.2 * size
	around := func(p vec) (heat, weight float64) {
		for k, m := range mid {
			d := sub(m, p)
			if e := dot(d, d) / (2 * wide * wide); e < 9 {
				w := math.Exp(-e)
				heat, weight = heat+w*own[k], weight+w
			}
		}
		return heat, weight
	}
	full := make([]float64, n)
	for k := range n {
		_, full[k] = around(mid[k])
	}
	slices.Sort(full)
	for t := range h.tris {
		for c, p := range h.tris[t] {
			if heat, weight := around(p); weight > 0 {
				h.heat[t][c] = heat / max(weight, 0.9*full[n/2])
			} else {
				h.heat[t][c] = own[h.of[t]]
			}
		}
	}
	return size
}

// draw paints the atlas and returns its base colour, normal, occlusion-roughness-metallic and, for embers, emissive maps.
func (h *heaped) draw(ctx context.Context, n int, strength float64) ([4]*scenemodel.Texture, error) {
	var out [4]*scenemodel.Texture
	colour, normal, orm, glow := make([]float32, 3*n*n), make([]float32, 3*n*n), make([]float32, 3*n*n), make([]float32, 3*n*n)
	owner, err := rasterPieces(ctx, n, h.parts, func(o int, t int32, bw vec, f *frame) {
		in := h.at(t, bw, unit(f.n))
		s, g := h.look(&in)
		// The relief is measured to the sides, along the surface.
		u, v := scenesculpt.OrthoBasis(h.form.normal[t])
		step := max(h.texel, 0.004*in.Long)
		bump := unit(f.n)
		for _, d := range []vec{u, v} {
			to := in
			for a := range 3 {
				to.P[a] += step * d[a]
			}
			next, _ := h.look(&to)
			rise := strength * (next.Height - s.Height) / step
			for a := range 3 {
				bump[a] -= rise * d[a]
			}
		}
		tn := f.local(unit(bump))
		for a := range 3 {
			colour[3*o+a], normal[3*o+a], glow[3*o+a] = float32(min(1, max(0, s.Color[a]))), float32(tn[a]), float32(g[a])
		}
		orm[3*o], orm[3*o+1], orm[3*o+2] = float32(1-s.Shade), float32(min(1, max(0.04, s.Rough))), 0
	})
	if err != nil {
		return out, err
	}
	pad := scenesculpt.ColorTextureDilation
	c, _ := sceneassembly.FinishSRGBAtlasPair(n, colour, owner, pad, false)
	nm, _ := sceneassembly.FinishNormalAtlasPair(n, normal, owner, pad, false)
	r, _ := sceneassembly.FinishLinearAtlasPair(n, orm, owner, [3]float64{1, 0.5, 0}, pad, false)
	e, _ := sceneassembly.FinishSRGBAtlasPair(n, glow, owner, pad, false)
	for i, img := range []*image.NRGBA{c, nm, r, e} {
		out[i] = &scenemodel.Texture{Name: string(h.surface) + "_" + [4]string{"baseColor", "normal", "orm", "emissive"}[i], Image: img, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}
	}
	return out, nil
}

// at is the barycentric point bw of the triangle t, whose smooth normal is n.
func (h *heaped) at(t int32, bw, n vec) scenelook.Piece {
	if n == (vec{}) {
		n = h.form.normal[t]
	}
	k := h.of[t]
	in := scenelook.Piece{Long: h.long[k], Up: n[1], Seed: h.seed + uint64(k+1)*0x9e3779b97f4a7c15}
	for i := range 3 {
		for a := range 3 {
			in.P[a] += bw[i] * h.tris[t][i][a]
		}
		in.Heat += bw[i] * h.heat[t][i]
	}
	in.Gap = h.form.creviceAt(t, in.P)
	i, _ := slices.BinarySearchFunc(h.parts, int(t), func(q *baked, t int) int {
		if q.first+q.corners/3 <= t {
			return -1
		}
		return 1
	})
	in.Base = h.base[i]
	return in
}

func (h *heaped) look(in *scenelook.Piece) (scenelook.Sample, scenelook.RGB) {
	if h.surface == Ember {
		return in.Ember()
	}
	return in.Bread(), scenelook.RGB{}
}
