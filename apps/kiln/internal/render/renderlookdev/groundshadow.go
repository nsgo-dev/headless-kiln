package renderlookdev

import (
	"fmt"
	"os"
	"time"
	"math"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texsample"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// groundLampTan is the tangent of the angle a studio softbox spans from its middle to its edge as the ground sees it, which is what makes the shadow blur with distance.
	groundLampTan = 0.24
	// The ground is measured in two squares of the model's diagonal: a fine one close around the model and a coarse one that holds the far end of the shadow.
	groundNear, groundFar = 0.3, 2.0
	// groundTile is the side of the square of texels that share out the rays: each texel traces another sixteenth of them, and averaging a tile adds them up without noise.
	groundTile = 4
)

// GroundShadow is how much of a studio's light the visible geometry of a scene keeps from the horizontal plane under it: a broad lamp in the key light's direction and the light of the whole room, whose loss is what darkens the ground where something stands on it. It is measured once, for a pose, and looked up from any camera.
type GroundShadow struct {
	// Y is the height of the plane.
	Y         float32
	origin    math3d.Vec3
	scale     float32
	fine, far groundGrid
	// bvh holds the scene in units of its diagonal around origin.
	bvh *scBVH
}

// groundGrid is a square lattice over the plane, in units of the model's diagonal around its centre.
type groundGrid struct {
	n          int
	minX, minZ float32
	step       float32
	lamp, room []float32
}

var tune = func() (t struct {
	F, Levels           int
	Sigma, Tan, Slope float32
}) {
	t.F, t.Levels, t.Sigma, t.Tan, t.Slope = 1, 0, 0.05, groundLampTan, studioKeySlope
	fmt.Sscanf(os.Getenv("KGS"), "%d,%d,%f,%f,%f", &t.F, &t.Levels, &t.Sigma, &t.Tan, &t.Slope)
	return t
}()

// NewGroundShadow measures the shadow of b's visible geometry on the plane at height y, with keyDir pointing to the light. detail is the longer side of the picture it is made for, in pixels. It returns nil when nothing is drawn.
func NewGroundShadow(b *scenemodel.Built, keyDir math3d.Vec3, y float32, detail int) *GroundShadow {
	if b == nil {
		return nil
	}
	tris := collectShadowCatcherTris(b)
	if len(tris) == 0 {
		return nil
	}
	lo, hi := tris[0].min, tris[0].max
	for i := range tris {
		lo = math3d.Vec3{X: min(lo.X, tris[i].min.X), Y: min(lo.Y, tris[i].min.Y), Z: min(lo.Z, tris[i].min.Z)}
		hi = math3d.Vec3{X: max(hi.X, tris[i].max.X), Y: max(hi.Y, tris[i].max.Y), Z: max(hi.Z, tris[i].max.Z)}
	}
	diag := hi.Sub(lo).Len()
	if !(diag > 0) || math.IsInf(float64(diag), 0) {
		return nil
	}
	g := &GroundShadow{Y: y, origin: math3d.Vec3{X: (lo.X + hi.X) / 2, Y: y, Z: (lo.Z + hi.Z) / 2}, scale: 1 / diag}
	// Trace in units of the diagonal, so that a ring and a house are shaded alike.
	for i := range tris {
		t := &tris[i]
		t.v0, t.e1, t.e2 = t.v0.Sub(g.origin).Scale(g.scale), t.e1.Scale(g.scale), t.e2.Scale(g.scale)
		t.min, t.max = t.min.Sub(g.origin).Scale(g.scale), t.max.Sub(g.origin).Scale(g.scale)
		t.cx, t.cy, t.cz = (t.min.X+t.max.X)/2, (t.min.Y+t.max.Y)/2, (t.min.Z+t.max.Z)/2
	}
	half := max(hi.X-lo.X, hi.Z-lo.Z) / 2 * g.scale
	n := min(max(detail/4, 48), 384)
	g.fine = newGroundGrid(n, half+groundNear)
	g.far = newGroundGrid(max(n/2, 32), half+groundFar)
	bvh := buildSCBVH(tris)
	g.bvh = bvh
	began := time.Now()
	if d := math.Hypot(float64(keyDir.X), float64(keyDir.Z)); float64(keyDir.Y) < float64(tune.Slope)*d {
		keyDir.Y = tune.Slope * float32(d)
		keyDir = keyDir.Norm()
	}
	g.fine.trace(bvh, keyDir, nil)
	mid := time.Now()
	g.far.trace(bvh, keyDir, &g.fine)
	fmt.Fprintf(os.Stderr, "ground %d texels: fine %v far %v\n", g.fine.n, mid.Sub(began), time.Since(mid))
	return g
}

func newGroundGrid(n int, half float32) groundGrid {
	return groundGrid{n: n, minX: -half, minZ: -half, step: 2 * half / float32(n), lamp: make([]float32, n*n), room: make([]float32, n*n)}
}

// trace fills the grid. Texels well inside done are left at zero, since At never reads them.
func (g *groundGrid) trace(bvh *scBVH, keyDir math3d.Vec3, done *groundGrid) {
	type share = *[groundTile * groundTile][groundTile * groundTile]math3d.Vec3
	var lamps, rooms []share
	for f := range tune.F {
		l, r := groundRaysOf(keyDir, f, tune.F)
		lamps, rooms = append(lamps, l), append(rooms, r)
	}
	inside := float32(-1)
	if done != nil {
		inside = -done.minX - 0.4*groundNear
	}
	spreadRows(g.n, func(j int) {
		z := g.minZ + (float32(j)+0.5)*g.step
		for i := range g.n {
			x := g.minX + (float32(i)+0.5)*g.step
			if max(x, -x, z, -z) < inside {
				continue
			}
			p := math3d.Vec3{X: x, Y: 2e-4, Z: z}
			k := (i % groundTile) + groundTile*(j%groundTile)
			for f := range lamps {
				g.lamp[j*g.n+i] += bvh.blocked(p, &lamps[f][k]) / float32(len(lamps))
				g.room[j*g.n+i] += bvh.blocked(p, &rooms[f][k]) / float32(len(lamps))
			}
		}
	})
	for _, v := range [][]float32{g.lamp, g.room} {
		blurTiles(v, g.n)
		for l := range tune.Levels {
			calm(v, g.n, 1<<l, tune.Sigma)
		}
	}
}

// blocked is the share of the light along rays that does not reach p.
func (b *scBVH) blocked(p math3d.Vec3, rays *[groundTile * groundTile]math3d.Vec3) float32 {
	fan := rayFan{from: p}
	for i := range rays {
		fan.add(rays[i], math.MaxFloat32)
	}
	b.through(&fan)
	var open float32
	for _, l := range fan.light {
		open += l
	}
	return 1 - open/float32(len(rays))
}

// blurTiles averages v, n by n, with a kernel that weighs every place of a tile alike.
func blurTiles(v []float32, n int) {
	tmp := make([]float32, len(v))
	at := func(i int) int { return min(max(i, 0), n-1) }
	spreadRows(n, func(j int) {
		row := v[j*n : (j+1)*n]
		for i := range n {
			tmp[j*n+i] = (row[at(i-2)] + 2*(row[at(i-1)]+row[i]+row[at(i+1)]) + row[at(i+2)]) / 8
		}
	})
	spreadRows(n, func(j int) {
		a, b, c, d, e := tmp[at(j-2)*n:], tmp[at(j-1)*n:], tmp[j*n:], tmp[at(j+1)*n:], tmp[at(j+2)*n:]
		for i := range n {
			v[j*n+i] = (a[i] + 2*(b[i]+c[i]+d[i]) + e[i]) / 8
		}
	})
}

// calm averages v with its neighbours step texels away that differ by little.
func calm(v []float32, n, step int, sigma float32) {
	out := make([]float32, len(v))
	w := [5]float32{1, 4, 6, 4, 1}
	spreadRows(n, func(j int) {
		for i := range n {
			c := v[j*n+i]
			var sum, all float32
			for b := -2; b <= 2; b++ {
				for a := -2; a <= 2; a++ {
					x, y := i+a*step, j+b*step
					if x < 0 || y < 0 || x >= n || y >= n {
						continue
					}
					u := v[y*n+x]
					d := (u - c) / sigma
					k := w[a+2] * w[b+2] / (1 + d*d*d*d)
					sum, all = sum+k*u, all+k
				}
			}
			out[j*n+i] = sum / all
		}
	})
	copy(v, out)
}

// At returns the shares of the lamp's and the room's light, 0 to 1, that do not reach the plane at world x, z.
func (g *GroundShadow) At(x, z float32) (lamp, room float32) {
	x, z = (x-g.origin.X)*g.scale, (z-g.origin.Z)*g.scale
	r := max(x, -x, z, -z)
	edge := -g.far.minX
	if !(r < edge) {
		return 0, 0
	}
	fineEdge := -g.fine.minX - 2*g.fine.step
	inner := fineEdge - 0.3*groundNear
	if r < inner {
		return g.fine.at(x, z)
	}
	lamp, room = g.far.at(x, z)
	if r < fineEdge {
		t := smooth((r - inner) / (fineEdge - inner))
		l, m := g.fine.at(x, z)
		lamp, room = l+(lamp-l)*t, m+(room-m)*t
	}
	// Fade out instead of ending at the edge of the coarse square.
	fade := smooth((edge - r) / (0.4 * groundFar))
	return lamp * fade, room * fade
}

func (g *groundGrid) at(x, z float32) (lamp, room float32) {
	u, v := (x-g.minX)/g.step-0.5, (z-g.minZ)/g.step-0.5
	i, j := int(math.Floor(float64(u))), int(math.Floor(float64(v)))
	fu, fv := u-float32(i), v-float32(j)
	at := func(i int) int { return min(max(i, 0), g.n-1) }
	a, b := at(j)*g.n, at(j+1)*g.n
	i0, i1 := at(i), at(i+1)
	mix := func(v []float32) float32 {
		top := v[a+i0] + (v[a+i1]-v[a+i0])*fu
		low := v[b+i0] + (v[b+i1]-v[b+i0])*fu
		return top + (low-top)*fv
	}
	return mix(g.lamp), mix(g.room)
}

func smooth(t float32) float32 {
	t = min(max(t, 0), 1)
	return t * t * (3 - 2*t)
}

// groundRays returns, for each texel of a tile, its share of the directions to a round lamp around keyDir and to the room above the plane, the latter spread by the cosine that a level surface receives light with. Each share covers the whole lamp and room evenly, and those of a tile lie between each other's.
func groundRays(keyDir math3d.Vec3) (lamp, room *[groundTile * groundTile][groundTile * groundTile]math3d.Vec3) {
	return groundRaysOf(keyDir, 0, 1)
}

func groundRaysOf(keyDir math3d.Vec3, f, fans int) (lamp, room *[groundTile * groundTile][groundTile * groundTile]math3d.Vec3) {
	lamp, room = new([groundTile * groundTile][groundTile * groundTile]math3d.Vec3), new([groundTile * groundTile][groundTile * groundTile]math3d.Vec3)
	up := math3d.Vec3{Y: 1}
	if math.Abs(float64(keyDir.Y)) > 0.95 {
		up = math3d.Vec3{X: 1}
	}
	tu := up.Cross(keyDir).Norm()
	tv := keyDir.Cross(tu).Norm()
	const n = groundTile
	root := int(math.Sqrt(float64(fans)))
	N := n * root
	for k := range n * n {
		// Neighbouring texels take cells far apart.
		sx, sy := (k%n)*2%n+(k%n)/2, (k/n)*2%n+(k/n)/2
		sx, sy = sx*root+f%root, sy*root+f/root
		for s := range n * n {
			u := (float64(s%n) + (float64((sx+s/n)%N)+0.5)/float64(N)) / n
			v := (float64(s/n) + (float64((sy+s%n)%N)+0.5)/float64(N)) / n
			r, a := math.Sqrt(u), 2*math.Pi*v
			dx, dy := float32(r*math.Cos(a)), float32(r*math.Sin(a))
			d := keyDir.Add(tu.Scale(dx * tune.Tan)).Add(tv.Scale(dy * tune.Tan))
			d.Y = max(d.Y, 0.02)
			lamp[k][s] = d.Norm()
			room[k][s] = math3d.Vec3{X: dx, Y: float32(math.Sqrt(max(1-u, 1e-4))), Z: dy}.Norm()
		}
	}
	return lamp, room
}

// triPass returns the share of light that triangle a, b, c of p lets through, by vertex index: glass most of it, and cutouts and blended surfaces what their alpha leaves open on average. It is nil for an opaque part.
func triPass(p *scenemodel.Part, m *render3d.Mesh, textures map[*scenemodel.Texture]*texsample.Sampler) func(a, b, c int) float32 {
	mat := &p.Material
	clear := 0.85 * min(max(mat.Transmission, 0), 1)
	if mat.AlphaMode != render3d.AlphaMask && mat.AlphaMode != render3d.AlphaBlend {
		if clear == 0 {
			return nil
		}
		return func(int, int, int) float32 { return clear }
	}
	uv := sceneuvsets.Resolve(mat, sceneuvsets.BaseColor)
	uvs := m.UVs
	if uv.UVSet == 1 {
		uvs = m.UV2s
	}
	var tex *texsample.Sampler
	if t := mat.BaseColorTexture; t != nil && len(uvs) == len(m.Positions) && !mat.Triplanar {
		var ok bool
		if tex, ok = textures[t]; !ok {
			// A texture that cannot be read fails the render itself; the shadow takes the surface as solid.
			tex, _ = texsample.New(t)
			textures[t] = tex
		}
	}
	colors := p.VertexColors
	if len(colors) != len(m.Positions) {
		colors = nil
	}
	return func(a, b, c int) float32 {
		var solid float32
		const n = 4
		taken := 0
		for i := range n {
			for j := range n - i {
				w0, w1 := (float32(i)+1.0/3)/n, (float32(j)+1.0/3)/n
				w2 := 1 - w0 - w1
				alpha := mat.BaseColor.W
				if colors != nil {
					alpha *= colors[a].W*w0 + colors[b].W*w1 + colors[c].W*w2
				}
				if tex != nil {
					at := uv.Transform.Apply(math3d.Vec2{X: uvs[a].X*w0 + uvs[b].X*w1 + uvs[c].X*w2, Y: uvs[a].Y*w0 + uvs[b].Y*w1 + uvs[c].Y*w2})
					alpha *= float32(tex.Sample(float64(at.X), float64(at.Y), true)[3])
				}
				if mat.AlphaMode == render3d.AlphaMask {
					if alpha >= mat.AlphaCutoff {
						alpha = 1
					} else {
						alpha = 0
					}
				}
				solid += min(max(alpha, 0), 1)
				taken++
			}
		}
		solid /= float32(taken)
		return 1 - solid*(1-clear)
	}
}

// spreadRows calls row for 0 to n-1, on every core when there are enough of them. Rows must not depend on each other.
func spreadRows(n int, row func(int)) {
	workers := min(runtime.GOMAXPROCS(0), n/8)
	if workers <= 1 {
		for i := range n {
			row(i)
		}
		return
	}
	var wg sync.WaitGroup
	// Each worker takes the next row when it is done with one, because the rows through the model cost the most.
	var next atomic.Int64
	for range workers {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				row(i)
			}
		})
	}
	wg.Wait()
}
