package authormeshdecimate

import (
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// CardfitGLBOptions configures CardfitGLB.
type CardfitGLBOptions struct {
	Verts     int
	Threshold float64
	Dilate    float64
}

// CardfitGLBReport is what CardfitGLB did. Areas are in the squared units of each mesh's own space.
type CardfitGLBReport struct {
	Input  string `json:"input"`
	Output string `json:"output"`
	// Left is the maps the model could not keep; see sceneuvsets.ToFirst.
	Left []sceneuvsets.Left `json:"-"`
	// Parts is how many alpha-tested or blended textured parts were searched for cards; SkippedParts how many such parts were left alone because they are skinned, morphed, have LODs, custom attributes, packed 8-bit colors or a lightmap.
	Parts        int `json:"parts"`
	SkippedParts int `json:"skippedParts,omitempty"`
	// Cards is how many quads were found; Fitted how many were re-cut; Empty how many show no opaque texel and were kept.
	Cards  int `json:"cards"`
	Fitted int `json:"fitted"`
	Empty  int `json:"empty,omitempty"`
	// AreaBefore and AreaAfter are the cards' total surface area, the overdraw a camera facing them pays; Ratio is after over before.
	AreaBefore float64 `json:"areaBefore"`
	AreaAfter  float64 `json:"areaAfter"`
	Ratio      float64 `json:"ratio"`
	// TrianglesBefore and TrianglesAfter count the triangles of the searched parts.
	TrianglesBefore int `json:"trianglesBefore"`
	TrianglesAfter  int `json:"trianglesAfter"`
}

// CardfitGLB re-cuts the alpha-tested and blended quad cards of a model (foliage, hair cards, billboards) to the convex polygon of at most opts.Verts vertices around the opaque texels of each card's UV rectangle, and writes the model to outPath. A card is two triangles whose four corners take the four corners of an axis-aligned UV rectangle inside the texture. Each new vertex keeps the UV of its place in that rectangle exactly and takes its position, normal, tangent, colors and second UV bilinearly from the quad's corners, so on a flat parallelogram card every texel stays where it was; the polygon is drawn as a fan with the card's winding.
func CardfitGLB(inPath, outPath string, opts CardfitGLBOptions) (CardfitGLBReport, error) {
	rep := CardfitGLBReport{Input: inPath, Output: outPath}
	if !mediasprite.CardfitVertsValid(opts.Verts) {
		return rep, fmt.Errorf("cardfit: vertices must be 4, 6 or 8, got %d", opts.Verts)
	}
	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return rep, fmt.Errorf("cardfit: resolve %s: %w", inPath, err)
	}
	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return rep, fmt.Errorf("cardfit: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return rep, fmt.Errorf("cardfit: load %s: %s", inPath, d.Message)
			}
		}
		return rep, fmt.Errorf("cardfit: load %s: empty scene", inPath)
	}
	CardfitBuilt(sc.Built, opts, &rep)
	if rep.AreaBefore > 0 {
		rep.Ratio = math.Round(rep.AreaAfter/rep.AreaBefore*1e4) / 1e4
	}
	var anims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		anims = append(anims, mc.Animation)
	}
	out, _, err := sceneexportglb.ExportGLB(sc.Built, anims)
	if err != nil {
		return rep, fmt.Errorf("cardfit: export %s: %w", outPath, err)
	}
	if dir := filepath.Dir(outPath); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return rep, fmt.Errorf("cardfit: %w", err)
		}
	}
	if err := moptWriteFileAtomic(outPath, out); err != nil {
		return rep, fmt.Errorf("cardfit: write %s: %w", outPath, err)
	}
	return rep, nil
}

// CardfitBuilt re-cuts the cards of b in place, adding to rep; see CardfitGLB.
func CardfitBuilt(b *scenemodel.Built, opts CardfitGLBOptions, rep *CardfitGLBReport) {
	hasCards := func(_ *scenemodel.Drawable, p *scenemodel.Part) bool {
		m := &p.Material
		return m.BaseColorTexture != nil && m.BaseColorTexture.Image != nil && (m.AlphaMode != render3d.AlphaOpaque || m.AlphaHash) && len(p.Mesh.Positions) > 0 && len(p.Mesh.UVs) == len(p.Mesh.Positions)
	}
	// The cards are cut by the texels at Mesh.UVs, so the coordinates the base colour is read at go there first.
	rep.Left = append(rep.Left, sceneuvsets.ToFirst(b, hasCards)...)
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := p.Material
			if !hasCards(d, p) {
				continue
			}
			rep.Parts++
			if p.Skin != nil || len(p.LODs) > 0 || len(d.MorphTargets(pi)) > 0 || len(p.Mesh.Custom) > 0 || len(p.Mesh.Colors) > 0 || p.Lightmap != nil || m.UVTransform.Normalized() != render3d.IdentityUVTransform() {
				rep.SkippedParts++
				continue
			}
			cardfitPart(p, opts, rep)
		}
	}
}

type cfQuad struct {
	tris [2]int
	// corner holds the vertex at UV corner (s, t) as corner[t*2+s], s along u and t along v.
	corner     [4]uint32
	u0, u1     float32
	v0, v1     float32
	triOrient  float64
	areaBefore float64
}

func cardfitPart(p *scenemodel.Part, opts CardfitGLBOptions, rep *CardfitGLBReport) {
	m := &p.Mesh
	idx := m.Indices
	if len(idx) == 0 {
		idx = make([]uint32, len(m.Positions))
		for i := range idx {
			idx[i] = uint32(i)
		}
	}
	nTri := len(idx) / 3
	rep.TrianglesBefore += nTri

	// Weld vertices by position and UV, so cards stored with their two triangles' corners unshared are found too.
	type vkey struct{ px, py, pz, u, v uint32 }
	weld := make([]int, len(m.Positions))
	firstOf := map[vkey]int{}
	for i, pos := range m.Positions {
		k := vkey{math.Float32bits(pos.X), math.Float32bits(pos.Y), math.Float32bits(pos.Z), math.Float32bits(m.UVs[i].X), math.Float32bits(m.UVs[i].Y)}
		if f, ok := firstOf[k]; ok {
			weld[i] = f
		} else {
			firstOf[k] = i
			weld[i] = i
		}
	}
	type ekey struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}
	edgeKey := func(a, b int) ekey {
		if a > b {
			a, b = b, a
		}
		return ekey{a, b}
	}
	edges := map[ekey][]int{}
	for t := range nTri {
		for e := range 3 {
			a, b := weld[idx[t*3+e]], weld[idx[t*3+(e+1)%3]]
			edges[edgeKey(a, b)] = append(edges[edgeKey(a, b)], t)
		}
	}

	img := mediasprite.ToNRGBA(p.Material.BaseColorTexture.Image)
	iw, ih := float64(img.Bounds().Dx()), float64(img.Bounds().Dy())
	used := make([]bool, nTri)
	replace := map[int][]uint32{}
	drop := make([]bool, nTri)
	for t := range nTri {
		if used[t] {
			continue
		}
		for e := 0; e < 3 && !used[t]; e++ {
			a, b := weld[idx[t*3+e]], weld[idx[t*3+(e+1)%3]]
			for _, t2 := range edges[edgeKey(a, b)] {
				if t2 <= t || used[t2] {
					continue
				}
				q, ok := cardfitQuad(m, idx, weld, t, t2, a, b)
				if !ok {
					continue
				}
				used[t], used[t2] = true, true
				rep.Cards++
				rep.AreaBefore += q.areaBefore
				region := mediasprite.CardfitRegion{X0: float64(q.u0) * iw, Y0: float64(q.v0) * ih, X1: float64(q.u1) * iw, Y1: float64(q.v1) * ih}
				pts, _, any := mediasprite.CardfitPoints(img, region, opts.Threshold, opts.Dilate)
				if !any {
					rep.Empty++
					rep.AreaAfter += q.areaBefore
					break
				}
				poly := mediasprite.CardfitPolygon(pts, region.W(), region.H(), opts.Verts)
				if len(poly) < 3 || mediasprite.CardfitArea(poly) >= region.W()*region.H()*(1-1e-9) {
					rep.AreaAfter += q.areaBefore
					break
				}
				tris, area := cardfitEmit(p, q, poly, region)
				rep.Fitted++
				rep.AreaAfter += area
				replace[t] = tris
				drop[t2] = true
				break
			}
		}
	}
	if len(replace) == 0 {
		rep.TrianglesAfter += nTri
		return
	}
	var out []uint32
	for t := range nTri {
		switch {
		case drop[t]:
		case replace[t] != nil:
			out = append(out, replace[t]...)
		default:
			out = append(out, idx[t*3:t*3+3]...)
		}
	}
	m.Indices, m.Faces = out, nil
	rep.TrianglesAfter += len(out) / 3
	cardfitCompact(p)
}

// cardfitQuad checks whether triangles t and t2, sharing the welded edge a-b, form a card: four corners on the four corners of an axis-aligned UV rectangle inside [0,1], with the shared edge a diagonal.
func cardfitQuad(m *render3d.Mesh, idx []uint32, weld []int, t, t2, a, b int) (cfQuad, bool) {
	var q cfQuad
	var verts []uint32
	seen := map[int]bool{}
	for _, tt := range []int{t, t2} {
		for e := range 3 {
			v := idx[tt*3+e]
			if !seen[weld[v]] {
				seen[weld[v]] = true
				verts = append(verts, v)
			}
		}
	}
	if len(verts) != 4 {
		return q, false
	}
	q.u0, q.v0 = float32(math.Inf(1)), float32(math.Inf(1))
	q.u1, q.v1 = float32(math.Inf(-1)), float32(math.Inf(-1))
	for _, v := range verts {
		uv := m.UVs[v]
		q.u0, q.u1 = min(q.u0, uv.X), max(q.u1, uv.X)
		q.v0, q.v1 = min(q.v0, uv.Y), max(q.v1, uv.Y)
	}
	const eps = 1e-6
	if q.u1-q.u0 < 1e-5 || q.v1-q.v0 < 1e-5 || q.u0 < -eps || q.v0 < -eps || q.u1 > 1+eps || q.v1 > 1+eps {
		return q, false
	}
	filled := [4]bool{}
	for _, v := range verts {
		uv := m.UVs[v]
		s, tt := -1, -1
		switch {
		case math.Abs(float64(uv.X-q.u0)) <= eps:
			s = 0
		case math.Abs(float64(uv.X-q.u1)) <= eps:
			s = 1
		}
		switch {
		case math.Abs(float64(uv.Y-q.v0)) <= eps:
			tt = 0
		case math.Abs(float64(uv.Y-q.v1)) <= eps:
			tt = 1
		}
		if s < 0 || tt < 0 || filled[tt*2+s] {
			return q, false
		}
		filled[tt*2+s] = true
		q.corner[tt*2+s] = v
	}
	// The shared edge must join opposite corners.
	ca, cb := -1, -1
	for c, v := range q.corner {
		if weld[v] == a {
			ca = c
		}
		if weld[v] == b {
			cb = c
		}
	}
	if ca+cb != 3 {
		return q, false
	}
	q.tris = [2]int{t, t2}
	i0, i1, i2 := idx[t*3], idx[t*3+1], idx[t*3+2]
	uva, uvb, uvc := m.UVs[i0], m.UVs[i1], m.UVs[i2]
	q.triOrient = float64((uvb.X-uva.X)*(uvc.Y-uva.Y) - (uvb.Y-uva.Y)*(uvc.X-uva.X))
	for _, tt := range q.tris {
		q.areaBefore += triArea3(m.Positions[idx[tt*3]], m.Positions[idx[tt*3+1]], m.Positions[idx[tt*3+2]])
	}
	return q, true
}

func triArea3(a, b, c math3d.Vec3) float64 {
	ux, uy, uz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
	vx, vy, vz := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
	return 0.5 * math.Sqrt((uy*vz-uz*vy)*(uy*vz-uz*vy)+(uz*vx-ux*vz)*(uz*vx-ux*vz)+(ux*vy-uy*vx)*(ux*vy-uy*vx))
}

// cardfitEmit appends the polygon's vertices to p's mesh and returns its fan triangles, wound as the card was, and their area.
func cardfitEmit(p *scenemodel.Part, q cfQuad, poly [][2]float64, region mediasprite.CardfitRegion) ([]uint32, float64) {
	m := &p.Mesh
	base := uint32(len(m.Positions))
	c := q.corner
	bil := func(s, t float64, f func(i uint32) [4]float64) [4]float64 {
		a, b, cc, d := f(c[0]), f(c[1]), f(c[2]), f(c[3])
		var o [4]float64
		for k := range 4 {
			o[k] = (1-t)*((1-s)*a[k]+s*b[k]) + t*((1-s)*cc[k]+s*d[k])
		}
		return o
	}
	norm3 := func(v [4]float64) [4]float64 {
		l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		if l > 0 {
			v[0], v[1], v[2] = v[0]/l, v[1]/l, v[2]/l
		}
		return v
	}
	shared := len(p.VertexColors) > 0 && len(m.LinearColors) > 0 && &p.VertexColors[0] == &m.LinearColors[0]
	for _, pt := range poly {
		s := min(max(pt[0]/region.W(), 0), 1)
		t := min(max(pt[1]/region.H(), 0), 1)
		pos := bil(s, t, func(i uint32) [4]float64 {
			v := m.Positions[i]
			return [4]float64{float64(v.X), float64(v.Y), float64(v.Z)}
		})
		m.Positions = append(m.Positions, math3d.Vec3{X: float32(pos[0]), Y: float32(pos[1]), Z: float32(pos[2])})
		m.UVs = append(m.UVs, math3d.Vec2{X: q.u0 + float32(s)*(q.u1-q.u0), Y: q.v0 + float32(t)*(q.v1-q.v0)})
		if len(m.Normals) > 0 {
			n := norm3(bil(s, t, func(i uint32) [4]float64 {
				v := m.Normals[i]
				return [4]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			}))
			m.Normals = append(m.Normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
		}
		if len(m.Tangents) > 0 {
			tg := norm3(bil(s, t, func(i uint32) [4]float64 {
				v := m.Tangents[i]
				return [4]float64{float64(v.X), float64(v.Y), float64(v.Z), float64(v.W)}
			}))
			m.Tangents = append(m.Tangents, math3d.Vec4{X: float32(tg[0]), Y: float32(tg[1]), Z: float32(tg[2]), W: m.Tangents[c[0]].W})
		}
		if len(m.UV2s) > 0 {
			v := bil(s, t, func(i uint32) [4]float64 { v := m.UV2s[i]; return [4]float64{float64(v.X), float64(v.Y)} })
			m.UV2s = append(m.UV2s, math3d.Vec2{X: float32(v[0]), Y: float32(v[1])})
		}
		lin := func(src []math3d.Vec4) []math3d.Vec4 {
			v := bil(s, t, func(i uint32) [4]float64 {
				c := src[i]
				return [4]float64{float64(c.X), float64(c.Y), float64(c.Z), float64(c.W)}
			})
			return append(src, math3d.Vec4{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2]), W: float32(v[3])})
		}
		if len(m.LinearColors) > 0 {
			m.LinearColors = lin(m.LinearColors)
		}
		if shared {
			p.VertexColors = m.LinearColors
		} else if len(p.VertexColors) > 0 {
			p.VertexColors = lin(p.VertexColors)
		}
	}
	n := len(poly)
	// The polygon runs counter-clockwise in its region's (u, v) frame; flip the fan when the card's first triangle runs the other way in UV.
	flip := q.triOrient < 0
	var tris []uint32
	area := 0.0
	for _, f := range mediasprite.CardfitFan(n) {
		i0, i1, i2 := base+uint32(f[0]), base+uint32(f[1]), base+uint32(f[2])
		if flip {
			i1, i2 = i2, i1
		}
		tris = append(tris, i0, i1, i2)
		area += triArea3(m.Positions[i0], m.Positions[i1], m.Positions[i2])
	}
	return tris, area
}

// cardfitCompact drops the vertices no triangle uses any more, keeping the others in order.
func cardfitCompact(p *scenemodel.Part) {
	m := &p.Mesh
	n := len(m.Positions)
	remap := make([]int, n)
	for i := range remap {
		remap[i] = -1
	}
	for _, i := range m.Indices {
		remap[i] = 0
	}
	next := 0
	for i := range remap {
		if remap[i] == 0 {
			remap[i] = next
			next++
		}
	}
	if next == n {
		return
	}
	shared := len(p.VertexColors) > 0 && len(m.LinearColors) > 0 && &p.VertexColors[0] == &m.LinearColors[0]
	m.Positions = cfKeep(m.Positions, remap, next)
	m.Normals = cfKeep(m.Normals, remap, next)
	m.UVs = cfKeep(m.UVs, remap, next)
	m.Tangents = cfKeep(m.Tangents, remap, next)
	m.UV2s = cfKeep(m.UV2s, remap, next)
	m.LinearColors = cfKeep(m.LinearColors, remap, next)
	if shared {
		p.VertexColors = m.LinearColors
	} else {
		p.VertexColors = cfKeep(p.VertexColors, remap, next)
	}
	for k, i := range m.Indices {
		m.Indices[k] = uint32(remap[i])
	}
}

func cfKeep[T any](s []T, remap []int, n int) []T {
	if len(s) == 0 {
		return s
	}
	out := make([]T, n)
	for i, v := range s {
		if remap[i] >= 0 {
			out[remap[i]] = v
		}
	}
	return out
}
