package scenetemple

import (
	"context"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// colorStep is how far apart, of 255, the colours of neighbouring texels may lie for the larger colour map to take what lies between them from the two; further apart there is an edge, which it finds itself.
const colorStep = 4

// colorSpot is a texel of the smaller maps as the larger colour map reads it: where it lies and how it faces, its surface and its mesh, which is -1 for a texel that holds none, and its colour, its open sky and its curvature as they were measured.
type colorSpot struct {
	p, n      [3]float32
	tag, mesh int32
	open      float32
	curv      float32
	shown     [3]uint8
	// faded is set where the texels of the smaller maps are too coarse for the pattern of the surface.
	faded bool
}

// fineColors is the base colour map of a bake at a larger size than its other maps, in linear light, with the triangle each of its texels belongs to. Where the colours of the smaller maps (base, at the texels spots) change little it lies between them; where they change, at the edge of a stripe or a patch, or where the smaller maps are too coarse for the weave of a cloth, it finds the surface and lays the colour itself. With from, the smaller normal map, it makes that larger in the same way, for the relief of the weave.
func (b *colorBake) fineColors(ctx context.Context, size int, base []float32, spots []colorSpot, from *scenepagoda.NormalTexels) ([]float32, *scenepagoda.NormalTexels, []int32, error) {
	at, f := b.at.Resized(size), b.f
	shader := f.NewSurfaceShader(at.Meshes, b.inv, size)
	edges, _ := f.EdgeBands(at.Meshes, b.inv, size)
	var around, seams *hollows
	if shader != nil {
		var err error
		if around, err = newHollows(ctx, f, at, nil, nil, shader, b.aoRadius); err != nil {
			return nil, nil, nil, err
		}
		if shader.Grooved() {
			if seams, err = newGrooves(ctx, f, at, nil, nil, shader); err != nil {
				return nil, nil, nil, err
			}
		}
	}
	out := make([]float32, size*size*3)
	var normals *scenepagoda.NormalTexels
	if from != nil {
		normals = from.Finer(at)
	}
	samplers := scenepagoda.Samplers()
	scale, side := float64(b.at.Size)/float64(size), b.at.Size
	far := 3 * b.at.TexelSize()
	err := scenesculpt.ParallelCtx(ctx, size, func(y int) {
		s := samplers.Get().(*scenepagoda.Sampler)
		defer samplers.Put(s)
		w, under := make([]float64, len(f.Prims)), make([]float64, len(f.Prims))
		near, seam := around.view(), seams.view()
		var wets []scenelook.Water
		v := (float64(y)+0.5)*scale - 0.5
		cy := int(math.Floor(v))
		fy := v - float64(cy)
		for x := range size {
			if x&63 == 0 && ctx.Err() != nil {
				return
			}
			t, ok := at.Place(x, y)
			if !ok {
				continue
			}
			o := y*size + x
			u := (float64(x)+0.5)*scale - 0.5
			cx := int(math.Floor(u))
			fx := u - float64(cx)
			facing := single(scenepagoda.BakeUnit(t.Normal))
			var c, slope [3]float64
			var open, curv, sum float64
			lo, hi := [3]uint8{255, 255, 255}, [3]uint8{}
			faded := false
			for k := range 4 {
				qx, qy := cx+k&1, cy+k>>1
				if qx < 0 || qy < 0 || qx >= side || qy >= side {
					continue
				}
				q := &spots[qy*side+qx]
				if q.mesh != int32(t.Tri.Mesh) || q.tag != t.Tag || q.n[0]*facing[0]+q.n[1]*facing[1]+q.n[2]*facing[2] < 0.5 || scenesculpt.Norm3(scenecore3.Sub3(t.Point, double(q.p))) > far {
					continue
				}
				wx, wy := 1-fx, 1-fy
				if k&1 == 1 {
					wx = fx
				}
				if k>>1 == 1 {
					wy = fy
				}
				p := wx * wy
				faded = faded || q.faded
				sum += p
				open, curv = open+p*float64(q.open), curv+p*float64(q.curv)
				for a := range 3 {
					c[a] += p * float64(base[3*(qy*side+qx)+a])
					lo[a], hi[a] = min(lo[a], q.shown[a]), max(hi[a], q.shown[a])
				}
				if from != nil {
					g := from.At(qx, qy)
					slope = [3]float64{slope[0] + p*g[0], slope[1] + p*g[1], slope[2] + p*g[2]}
				}
			}
			if sum > 0 && !faded && hi[0]-lo[0] <= colorStep && hi[1]-lo[1] <= colorStep && hi[2]-lo[2] <= colorStep {
				for a := range 3 {
					out[3*o+a] = float32(c[a] / sum)
				}
				if normals != nil {
					normals.Set(x, y, slope)
				}
				continue
			}
			at.Settle(s, &t)
			n := at.ShadingAt(s, &t)
			if sum > 0 {
				open, curv = open/sum, curv/sum
			} else {
				open, curv = b.measure(s, t.Hit, n)
			}
			sf := f.SurfaceField(t.Tag)
			keep := b.keepAt(sf, t.Tag, t.Point)
			if shader == nil {
				sf.BlendOf(keep, t.Point[0], t.Point[1], t.Point[2], edges[t.Tri.Mesh][t.Tri.Tri], w, nil, scenesculpt.BlendTexel)
				b.put(out[3*o:3*o+3], f.BlendColorAt(w, t.Point[0], t.Point[1], t.Point[2]), w, open)
				continue
			}
			sf.BlendLook(keep, t.Point, faceIn(&at.Meshes[t.Tri.Mesh], t.Tri.Idx, b.inv), edges[t.Tri.Mesh][t.Tri.Tri], w)
			ground := w
			if shader.Tinted(w) {
				ground = under
				sf.BlendOf(keep, t.Point[0], t.Point[1], t.Point[2], 0, ground, nil, scenesculpt.BlendGround)
			}
			seen := near.at(x, y, &t, n, open, ground)
			if len(seen) > 0 && seen[0].Reach == 0 {
				open = seen[0].Open
			}
			if g := seam.at(x, y, &t, n, 1, ground); len(g) > 0 {
				seen = append(seen, scenelook.Around{Reach: -1, Groove: 1 - g[0].Open})
			}
			wets = b.wet.at(wets, t.Point, n)
			if st, ok := shader.Shade(w, ground, t.Hit, n, open, curv, wets, seen...); ok {
				b.put(out[3*o:3*o+3], st.Color, ground, open*st.Open)
				n = st.Normal
			} else {
				b.put(out[3*o:3*o+3], f.BlendColorAt(w, t.Point[0], t.Point[1], t.Point[2]), w, open)
			}
			if normals != nil {
				normals.Put(x, y, &t, n)
			}
		}
	})
	return out, normals, at.Owner, err
}

// colorBake is what the larger colour map shares with the bake of the smaller ones.
type colorBake struct {
	at       *scenepagoda.AtlasBake
	f        *sceneclothedit2.SculptField
	inv      math3d.Mat4
	aoRadius float64
	finest   float64
	wet      *waters
	// keepAt is the primitives whose colour reaches the brick of surface tag, whose field is sf, around p.
	keepAt func(sf *sceneclothedit2.SculptField, tag int32, p [3]float64) *scenesculpt.SculptKeep
	needAO bool
}

// put writes the colour c of a texel that leaves open of the sky, darkened as much as the materials of the weights w ask.
func (b *colorBake) put(to []float32, c [3]float64, w []float64, open float64) {
	_, _, dark, _ := b.f.BlendPBR(w)
	factor := scenesculpt.ClampF64(1-dark*(1-open), 0, 1)
	to[0], to[1], to[2] = float32(c[0]*factor), float32(c[1]*factor), float32(c[2]*factor)
}

// measure is the open sky and the curvature at hit, where the surface s is on has the unit normal n.
func (b *colorBake) measure(s *scenepagoda.Sampler, hit, n [3]float64) (open, curv float64) {
	open = 1
	v := s.Own()
	if b.needAO {
		if open = evalSculptAO(s, hit, n, b.aoRadius); v != nil {
			open = 1 - (1-open)*v.Shade()
		}
	}
	if v == nil {
		curv = evalSculptCurvature(s, hit, b.finest)
	}
	return open, curv
}
