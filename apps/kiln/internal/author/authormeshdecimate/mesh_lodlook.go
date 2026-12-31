package authormeshdecimate

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelodshell"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// lookSize is the width and height in pixels of the pictures the levels are compared in.
	lookSize = 192
	// lookTolerance is how far, as a share of LOD0's diagonal, a level with all of its triangles may lie from it before it shows; a level with fewer is drawn smaller and may lie farther, by the root of the triangles it has left (lookAllowed).
	lookTolerance = 0.005
	// lookLost is the share of what a small part stands out by that has to be gone for the part to be.
	lookLost = 0.5
	// lookAll is how many times farther than allowed small parts may stand out and all of a kind still go together.
	lookAll = 3.5
	// lookOut weighs leaving a part out against drawing it wrong by the same distance.
	lookOut = 1.5
	// lookShown is how many pixels of all the pictures together a shell needs to count as seen.
	lookShown = 3
	// lookSmall is the share of LOD0's diagonal up to which a shell is a small part.
	lookSmall = 0.15
	// lookOutlinePct, lookShadingPct, lookFoldedPct and lookHolePct are the largest differences a level passes with, all but the folds for one with a quarter of the triangles.
	lookOutlinePct = 6.0
	lookShadingPct = 5.0
	lookFoldedPct  = 0.15
	lookHolePct    = 0.25
)

// lookAllowed is how far a level with ratio of LOD0's triangles may lie from it, as a share of its diagonal.
func lookAllowed(ratio float64) float64 {
	return lookTolerance / math.Sqrt(min(max(ratio, 0.01), 1))
}

// lookMesh is a level of the chain ready to be drawn and compared.
type lookMesh struct {
	tris    [][3][3]float64
	normals [][3][3]float64
	faces   [][3]float64
	// color tells the materials apart.
	color []string
	src   scenelodshell.Source
	bvh   *scenecore7.SurfaceBVH
}

func newLookMesh(b *scenemodel.Built) *lookMesh {
	m := &lookMesh{}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !mdcmNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			at := scenecore5.RestVertexMatrices(d, p, jms)
			base := uint32(len(m.src.Pos))
			hasNormals := len(p.Mesh.Normals) == len(p.Mesh.Positions)
			normals := make([][3]float64, len(p.Mesh.Positions))
			for v, q := range p.Mesh.Positions {
				w := at(v)
				m.src.Pos = append(m.src.Pos, lookVec(w.TransformPoint(q)))
				if hasNormals {
					normals[v] = lookVec(w.TransformDir(p.Mesh.Normals[v]))
				}
			}
			f := p.Material.BaseColor
			color := fmt.Sprintf("%s %v", p.Material.Name, f)
			for _, t := range mdcmExtractTriangles(&p.Mesh) {
				tri := [3][3]float64{m.src.Pos[base+t[0]], m.src.Pos[base+t[1]], m.src.Pos[base+t[2]]}
				n := scenecore3.Cross3(scenecore3.Sub3(tri[1], tri[0]), scenecore3.Sub3(tri[2], tri[0]))
				l := scenecore4.Vec3Len(n)
				if l == 0 || !mlckIsFinite(l) {
					continue
				}
				n = lookScale(n, 1/l)
				ns := [3][3]float64{n, n, n}
				if hasNormals {
					ns = [3][3]float64{normals[t[0]], normals[t[1]], normals[t[2]]}
				}
				m.tris, m.faces, m.normals, m.color = append(m.tris, tri), append(m.faces, n), append(m.normals, ns), append(m.color, color)
				m.src.Tris = append(m.src.Tris, [3]int32{int32(base + t[0]), int32(base + t[1]), int32(base + t[2])})
				m.src.Parts = append(m.src.Parts, 0)
			}
		}
	}
	m.bvh = scenecore8.NewSurfaceBVH(m.tris)
	return m
}

func lookVec(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func lookScale(v [3]float64, s float64) [3]float64 {
	return [3]float64{v[0] * s, v[1] * s, v[2] * s}
}

// lookPainted reports whether every visible surface of b is cut out by the alpha of its texture, as the cards of a far level are: such a level shows in its texture, which the pictures here do not draw, and its triangles only carry it.
func lookPainted(b *scenemodel.Built) bool {
	painted := false
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !mdcmNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			if p.Material.AlphaMode == render3d.AlphaOpaque || p.Material.BaseColorTexture == nil {
				return false
			}
			painted = true
		}
	}
	return painted
}

// lookPixels is an orthographic picture: the triangle each pixel shows, or -1, and how brightly it is lit.
type lookPixels struct {
	tri   []int32
	light []float64
}

// lookViews are the directions the levels are looked at from: around at eye level, around from above, and from right above and below.
var lookViews = func() [][3]float64 {
	var out [][3]float64
	for i := range 8 {
		a := math.Pi/8 + 2*math.Pi*float64(i)/8
		y := 0.1
		if i%2 == 1 {
			y = 0.7
		}
		out = append(out, [3]float64{math.Cos(a), y, math.Sin(a)})
	}
	return append(out, [3]float64{0.001, 1, 0}, [3]float64{0.001, -1, 0})
}()

// draw renders m from direction from, framed by the sphere around center.
func (m *lookMesh) draw(from, center [3]float64, radius float64) lookPixels {
	z := lookScale(from, 1/scenecore4.Vec3Len(from))
	x := scenecore3.Cross3([3]float64{0, 1, 0}, z)
	x = lookScale(x, 1/scenecore4.Vec3Len(x))
	y := scenecore3.Cross3(z, x)
	light := scenecore1.Add3(z, scenecore1.Add3(lookScale(y, 0.8), lookScale(x, -0.6)))
	light = lookScale(light, 1/scenecore4.Vec3Len(light))
	out := lookPixels{tri: make([]int32, lookSize*lookSize), light: make([]float64, lookSize*lookSize)}
	depth := make([]float64, lookSize*lookSize)
	for i := range depth {
		out.tri[i], depth[i] = -1, math.Inf(-1)
	}
	scale := lookSize / (2 * radius)
	for t := range m.tris {
		var p [3][3]float64
		for k, q := range m.tris[t] {
			d := scenecore3.Sub3(q, center)
			p[k] = [3]float64{lookSize/2 + scale*scenecore3.Dot3(d, x), lookSize/2 - scale*scenecore3.Dot3(d, y), scenecore3.Dot3(d, z)}
		}
		area := (p[1][0]-p[0][0])*(p[2][1]-p[0][1]) - (p[1][1]-p[0][1])*(p[2][0]-p[0][0])
		if area == 0 {
			continue
		}
		x0, x1 := max(0, int(min(p[0][0], p[1][0], p[2][0]))), min(lookSize-1, int(max(p[0][0], p[1][0], p[2][0])))
		y0, y1 := max(0, int(min(p[0][1], p[1][1], p[2][1]))), min(lookSize-1, int(max(p[0][1], p[1][1], p[2][1])))
		for py := y0; py <= y1; py++ {
			for px := x0; px <= x1; px++ {
				cx, cy := float64(px)+0.5, float64(py)+0.5
				a := ((p[1][0]-cx)*(p[2][1]-cy) - (p[1][1]-cy)*(p[2][0]-cx)) / area
				b := ((p[2][0]-cx)*(p[0][1]-cy) - (p[2][1]-cy)*(p[0][0]-cx)) / area
				c := 1 - a - b
				if a < 0 || b < 0 || c < 0 {
					continue
				}
				i := py*lookSize + px
				if d := a*p[0][2] + b*p[1][2] + c*p[2][2]; d > depth[i] {
					depth[i], out.tri[i] = d, int32(t)
					n := scenecore1.Add3(lookScale(m.normals[t][0], a), scenecore1.Add3(lookScale(m.normals[t][1], b), lookScale(m.normals[t][2], c)))
					if l := scenecore4.Vec3Len(n); l > 0 {
						n = lookScale(n, 1/l)
					}
					// Wrapped around the back, so that shapes facing away from the light still tell apart.
					out.light[i] = 0.5 + 0.5*scenecore3.Dot3(n, light)
				}
			}
		}
	}
	return out
}

// MeshLODLook is how a level differs from LOD0 to the eye, in pictures of both from ten sides.
type MeshLODLook struct {
	// LostParts counts the small parts of LOD0, such as bolts, that the level leaves out though they still show at its distance.
	LostParts int `json:"lostParts"`
	// FoldedFaces counts the triangles that face against the surface they stand for, and FoldedPct is their share of the level's area.
	FoldedFaces int     `json:"foldedFaces"`
	FoldedPct   float64 `json:"foldedPct"`
	// Spikes counts the corners far outside LOD0's surface.
	Spikes int `json:"spikes"`
	// OutlinePct is the share of the pictures' pixels that show only one of the two, HolePct that of those well inside LOD0's outline that show nothing, and ShadingPct the mean difference in light of the others.
	OutlinePct float64 `json:"outlinePct"`
	HolePct    float64 `json:"holePct"`
	ShadingPct float64 `json:"shadingPct"`
}

// violations says what is wrong with a level that has ratio of LOD0's triangles.
func (l MeshLODLook) violations(ratio float64) []string {
	var out []string
	// A level is drawn at the size its triangles are for, so the coarser it is, the larger the share of its picture a pixel takes.
	loose := lookAllowed(ratio) / lookAllowed(0.25)
	if l.LostParts > 0 {
		out = append(out, fmt.Sprintf("leaves out %d small parts that still show at its distance", l.LostParts))
	}
	if l.FoldedPct > lookFoldedPct {
		out = append(out, fmt.Sprintf("has %d folded faces, %.2f%% of its area", l.FoldedFaces, l.FoldedPct))
	}
	if l.Spikes > 0 {
		out = append(out, fmt.Sprintf("has %d corners pulled out of the surface", l.Spikes))
	}
	if l.HolePct > lookHolePct*loose {
		out = append(out, fmt.Sprintf("has holes or gaps in %.2f%% of its picture", l.HolePct))
	}
	if l.OutlinePct > lookOutlinePct*loose {
		out = append(out, fmt.Sprintf("differs from LOD0 in %.1f%% of its outline, more than %.1f%%", l.OutlinePct, lookOutlinePct*loose))
	}
	if l.ShadingPct > lookShadingPct*loose {
		out = append(out, fmt.Sprintf("is lit %.1f%% differently from LOD0, more than %.1f%%", l.ShadingPct, lookShadingPct*loose))
	}
	return out
}

// lookReference is what every level is compared with.
type lookReference struct {
	*lookMesh
	// painted is lookPainted of LOD0.
	painted      bool
	center       [3]float64
	radius, diag float64
	views        []lookPixels
	small        []lookShell
	// buried are the triangles of the shells too few pixels show, which a level may leave out.
	buried []bool
}

// lookShell is a small part of LOD0 that shows in one of its pictures.
type lookShell struct {
	points [][3]float64
	color  string
	// out is how far the shell stands out from the rest of the model, and patch what it shows as when it has another color than what it lies on: half its width.
	out, patch float64
	// like is the number of the small parts that look alike, such as the bolts of a flange.
	like int
}

func newLookReference(m *lookMesh) *lookReference {
	r := &lookReference{lookMesh: m}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, t := range m.tris {
		for _, p := range t {
			for a := range 3 {
				lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
			}
		}
	}
	r.center = lookScale(scenecore1.Add3(lo, hi), 0.5)
	r.diag = scenecore4.Vec3Len(scenecore3.Sub3(hi, lo))
	r.radius = 0.52 * r.diag
	shells := m.src.Shells()
	of := make([]int32, len(m.tris))
	for i, s := range shells {
		for _, t := range s {
			of[t] = int32(i)
		}
	}
	shown := make([]int, len(shells))
	for _, v := range lookViews {
		px := m.draw(v, r.center, r.radius)
		for _, t := range px.tri {
			if t >= 0 {
				shown[of[t]]++
			}
		}
		r.views = append(r.views, px)
	}
	r.buried = make([]bool, len(m.tris))
	kinds := map[lookKind]int{}
	for i, s := range shells {
		// A pixel or two is where a buried shell touches the one around it, not a sight of it.
		if shown[i] < lookShown {
			for _, t := range s {
				r.buried[t] = true
			}
		}
		if shown[i] < lookShown || len(shells) == 1 {
			continue
		}
		slo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		shi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		sh := lookShell{color: m.color[s[0]]}
		for k, t := range s {
			for _, p := range m.tris[t] {
				for a := range 3 {
					slo[a], shi[a] = min(slo[a], p[a]), max(shi[a], p[a])
				}
			}
			if k%max(1, len(s)/64) == 0 {
				sh.points = append(sh.points, m.tris[t][0], m.tris[t][1], m.tris[t][2], lookMiddle(&m.tris[t]))
			}
		}
		size := scenecore3.Sub3(shi, slo)
		if scenecore4.Vec3Len(size) > lookSmall*r.diag {
			continue
		}
		odd := 0
		for _, p := range sh.points {
			ti, d := m.bvh.Closest(p, func(ti int32) bool { return of[ti] != int32(i) })
			sh.out = max(sh.out, d)
			if ti >= 0 && m.color[ti] != sh.color {
				odd++
			}
		}
		if 2*odd > len(sh.points) {
			sh.patch = 0.5 * (size[0] + size[1] + size[2] - max(size[0], size[1], size[2]) - min(size[0], size[1], size[2]))
		}
		kind := lookKind{len(s), sh.color, int(math.Round(2 * math.Log2(scenecore4.Vec3Len(size))))}
		if _, ok := kinds[kind]; !ok {
			kinds[kind] = len(kinds)
		}
		sh.like = kinds[kind]
		r.small = append(r.small, sh)
	}
	return r
}

// shown returns the triangles of r's shells that some picture shows.
func (r *lookReference) shown() []mlckTri {
	var out []mlckTri
	for i, t := range r.tris {
		if !r.buried[i] {
			out = append(out, mlckTri{v0: t[0], v1: t[1], v2: t[2], area: 0.5 * mlckLen(mlckCross(mlckSub(t[1], t[0]), mlckSub(t[2], t[0])))})
		}
	}
	return out
}

// lookKind tells the small parts that look alike from the others: their triangles, color and size.
type lookKind struct {
	tris  int
	color string
	size  int
}

func lookMiddle(t *[3][3]float64) [3]float64 {
	return lookScale(scenecore1.Add3(t[0], scenecore1.Add3(t[1], t[2])), 1.0/3)
}

// compare looks at the level m, which has ratio of the triangles of r.
func (r *lookReference) compare(m *lookMesh, ratio float64) MeshLODLook {
	var out MeshLODLook
	allowed := lookAllowed(ratio) * r.diag
	// A level with a material LOD0 has not, such as one that draws all of them from one atlas, may have the color of a missing one in it.
	known, kept := map[string]bool{}, map[string]bool{}
	for _, c := range r.color {
		known[c] = true
	}
	merged := false
	for _, c := range m.color {
		kept[c] = true
		merged = merged || !known[c]
	}
	// gone counts the small parts of each kind the level leaves out, and missed is how far the worst of them shows.
	gone, all, missed := map[int]int{}, map[int]int{}, map[int]float64{}
	for _, s := range r.small {
		all[s.like]++
		far, same := 0.0, 0
		for _, p := range s.points {
			ti, d := m.bvh.Closest(p, nil)
			far = max(far, d)
			if ti >= 0 && m.color[ti] == s.color {
				same++
			}
		}
		shows := 0.0
		if far > lookLost*s.out {
			shows = lookOut * s.out
		}
		if 4*same < len(s.points) && (kept[s.color] || !merged) {
			shows = max(shows, s.patch)
		}
		if shows > 0.5*allowed {
			gone[s.like]++
			missed[s.like] = max(missed[s.like], shows)
		}
	}
	for like, n := range gone {
		// All of a kind may go sooner than some of them, whose gaps show.
		if missed[like] > allowed && n < all[like] || missed[like] > lookAll*allowed {
			out.LostParts += n
		}
	}

	drawn := make([]bool, len(m.tris))
	covered, off, shade, holes := 0, 0, 0.0, 0
	for i, v := range lookViews {
		a, b := &r.views[i], m.draw(v, r.center, r.radius)
		for y := 2; y < lookSize-2; y++ {
			for x := 2; x < lookSize-2; x++ {
				k := y*lookSize + x
				in, now := a.tri[k] >= 0, b.tri[k] >= 0
				if now {
					drawn[b.tri[k]] = true
				}
				if in {
					covered++
				}
				switch {
				case in != now:
					off++
					// Open to the background two pixels inside the outline: a hole or a gap.
					if in && lookInside(a, k) {
						holes++
					}
				case in:
					shade += math.Abs(a.light[k] - b.light[k])
				}
			}
		}
	}

	area, folded := 0.0, 0.0
	for t := range m.tris {
		tri := &m.tris[t]
		a := scenecore4.Vec3Len(scenecore3.Cross3(scenecore3.Sub3(tri[1], tri[0]), scenecore3.Sub3(tri[2], tri[0]))) / 2
		area += a
		mid := lookMiddle(tri)
		_, near := r.bvh.Closest(mid, nil)
		if near > 3*allowed {
			if drawn[t] {
				out.Spikes++
			}
			continue
		}
		// Folded: no surface of LOD0 around the triangle faces its way, though the triangle is no sliver whose direction says little.
		long := 0.0
		for k := range 3 {
			long = max(long, scenecore4.Vec3Len(scenecore3.Sub3(tri[k], tri[(k+1)%3])))
		}
		if a < 0.02*long*long {
			continue
		}
		n := m.faces[t]
		if _, d := r.bvh.ClosestWithin(mid, func(ti int32) bool { return scenecore3.Dot3(r.faces[ti], n) > -0.1 }, near+2*allowed); d >= near+2*allowed {
			out.FoldedFaces++
			folded += a
		}
	}
	far := map[[3]float64]bool{}
	for t := range m.tris {
		if !drawn[t] {
			continue
		}
		for _, p := range m.tris[t] {
			if _, d := r.bvh.Closest(p, nil); d > 3*allowed && !far[p] {
				far[p] = true
				out.Spikes++
			}
		}
	}
	if area > 0 {
		out.FoldedPct = 100 * folded / area
	}

	if covered > 0 {
		out.OutlinePct = 100 * float64(off) / float64(covered)
		out.ShadingPct = 100 * shade / float64(covered)
		out.HolePct = 100 * float64(holes) / float64(covered)
	}
	return out
}

// lookInside reports whether every pixel within two of k shows the model.
func lookInside(p *lookPixels, k int) bool {
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			if p.tri[k+dy*lookSize+dx] < 0 {
				return false
			}
		}
	}
	return true
}
