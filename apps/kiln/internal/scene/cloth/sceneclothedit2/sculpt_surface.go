package sceneclothedit2

import (
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefeather"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenepiece"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// HasLooks reports whether a painting primitive's material has a surface or coats, or it is stitched, a beard or a piece of a cover, whose colour, roughness and relief only baked maps carry.
func (f *SculptField) HasLooks() bool {
	for i := range f.Prims {
		if f.Prims[i].Paints && (f.hasFine(i) || f.Prims[i].Plate) {
			return true
		}
	}
	for _, m := range f.UsedMaterials() {
		if f.Materials[m].Look != nil {
			return true
		}
	}
	return false
}

// surfaceTexelsPerScale is how many texels a map needs across a surface's length scale to draw its lines and cells.
const surfaceTexelsPerScale = 14

// LookDensity is the most texels per metre any used surface needs, or 0 without one: the density the automatic map sizes ask of the UV atlas.
func (f *SculptField) LookDensity() float64 {
	need := f.fineDensity()
	for _, m := range f.UsedMaterials() {
		if l := f.Materials[m].Look; l != nil {
			need = max(need, surfaceTexelsPerScale/l.Scale)
		}
	}
	return need
}

// SurfaceShader draws the surfaces of the sculpt's materials into the texels of its maps. It only reads the field, so the rows of a bake share one.
type SurfaceShader struct {
	f     *SculptField
	texel float64
	relit []bool
	// foot and top are the heights of the solid's lowest and highest point.
	foot, top float64
	// tints are the paints that name only a colour.
	tints []int32
	// fine are the primitives with stitches or strands.
	fine []int32
	// pieces are those of the sculpt's covers, nil without any.
	pieces *scenepiece.Set
	// vanes are the feathers of each primitive, nil for one that has none.
	vanes []*scenefeather.Vanes
	// reaches are how far the coats look round on the whole sculpt, and sees the places in it of those of each material.
	reaches []float64
	sees    [][]int
	// grooved holds for each material whether a coat of it sits in seams and grooves.
	grooved []bool
	// points holds the looks' points between texels, which would otherwise each be one more for the garbage collector.
	points sync.Pool
}

// NewSurfaceShader is the shader of a size x size bake over the meshes' UVs, positioned in sculpt space by inv, or nil when no used material has a surface.
func (f *SculptField) NewSurfaceShader(meshes []render3d.Mesh, inv math3d.Mat4, size int) *SurfaceShader {
	if !f.HasLooks() {
		return nil
	}
	sh := &SurfaceShader{f: f, texel: MapTexel(meshes, inv, size), relit: make([]bool, len(f.Materials)), pieces: scenepiece.New(f.Prims)}
	sh.vanes = make([]*scenefeather.Vanes, len(f.Prims))
	for i := range f.Prims {
		sh.vanes[i] = f.vanesOf(i)
	}
	sh.foot, sh.top = math.Inf(1), math.Inf(-1)
	for i := range meshes {
		for _, p := range meshes[i].Positions {
			y := float64(inv.TransformPoint(p).Y)
			sh.foot, sh.top = min(sh.foot, y), max(sh.top, y)
		}
	}
	for m := range f.Materials {
		if l := f.Materials[m].Look; l != nil {
			sh.relit[m] = l.ReadsRelief()
		}
	}
	for _, m := range f.UsedMaterials() {
		if l := f.Materials[m].Look; l != nil {
			for _, r := range l.Reaches() {
				if len(sh.reaches) == 0 && f.HasShells() {
					// The occlusion the maps hold looks as far as the coats without a reach do.
					sh.reaches = append(sh.reaches, 0)
				}
				// A sculpt of one surface already sees all of itself as far as its occlusion reaches.
				if r > 0 && !slices.Contains(sh.reaches, r) {
					sh.reaches = append(sh.reaches, r)
				}
			}
		}
	}
	sh.sees, sh.grooved = make([][]int, len(f.Materials)), make([]bool, len(f.Materials))
	for m := range f.Materials {
		if l := f.Materials[m].Look; l != nil {
			sh.grooved[m] = l.Grooved()
			for _, r := range l.Reaches() {
				if i := slices.Index(sh.reaches, r); i >= 0 {
					sh.sees[m] = append(sh.sees[m], i)
				}
			}
		}
	}
	for i := range f.Prims {
		if f.Prims[i].Tints {
			sh.tints = append(sh.tints, int32(i))
		}
		if f.hasFine(i) {
			sh.fine = append(sh.fine, int32(i))
		}
	}
	return sh
}

// Reaches are how far in metres the coats look round on the whole sculpt, each once and a first 0 for AORadius, or none when what each surface knows of itself is enough.
func (sh *SurfaceShader) Reaches() []float64 { return sh.reaches }

// Sees sets in need, which has a place for each of Reaches, those that Shade reads where the primitives hold the shares ground.
func (sh *SurfaceShader) Sees(ground []float64, need []bool) {
	clear(need)
	for i, w := range ground {
		if w == 0 || sh.f.Prims[i].Tints {
			continue
		}
		for _, k := range sh.sees[sh.f.Prims[i].Mat] {
			need[k] = true
		}
	}
}

// Grooved reports whether a coat of any material sits in seams and grooves (scenelook.Around.Groove).
func (sh *SurfaceShader) Grooved() bool { return slices.Contains(sh.grooved, true) }

// Grooves is Grooved for the materials whose primitives hold the shares ground.
func (sh *SurfaceShader) Grooves(ground []float64) bool {
	for i, w := range ground {
		if w != 0 && !sh.f.Prims[i].Tints && sh.grooved[sh.f.Prims[i].Mat] {
			return true
		}
	}
	return false
}

// Faded are the materials whose pattern maps of this shader's texels show fainter or softer than ones of texels full wide do, nil when there are none.
func (sh *SurfaceShader) Faded(full float64) []bool {
	var faded []bool
	for i := range sh.f.Materials {
		if l := sh.f.Materials[i].Look; l != nil && l.Fades(sh.texel, full) {
			if faded == nil {
				faded = make([]bool, len(sh.f.Materials))
			}
			faded[i] = true
		}
	}
	return faded
}

// Waters are the materials from which coats take the water they grow by, as Look.Waters names them, each once.
func (sh *SurfaceShader) Waters() []string {
	var out []string
	for _, m := range sh.f.UsedMaterials() {
		if l := sh.f.Materials[m].Look; l != nil {
			for _, from := range l.Waters() {
				if !slices.Contains(out, from) {
					out = append(out, from)
				}
			}
		}
	}
	return out
}

// Wets tells on which materials the water of from gathers: on those it names or, for "", on all that wear a coat grown by their own water.
func (sh *SurfaceShader) Wets(from string) func(mat int32) bool {
	wets := make([]bool, len(sh.f.Materials))
	names := strings.Split(from, scenelook.FromSep)
	for m := range wets {
		s := &sh.f.Materials[m]
		if from != "" {
			wets[m] = slices.Contains(names, s.Name)
		} else if s.Look != nil {
			wets[m] = slices.Contains(s.Look.Waters(), "")
		}
	}
	return func(mat int32) bool { return wets[mat] }
}

// Span is the longest side of the sculpt in metres.
func (f *SculptField) Span() float64 { return f.span }

// ShadedTexel is a texel with its surface drawn: the linear base colour, roughness and metalness, the light its own creases let through, from 0 to 1, and the unit normal of its relief.
type ShadedTexel struct {
	Color        [3]float64
	Rough, Metal float64
	Open         float64
	Normal       [3]float64
}

// lookShare is one surface's share of a texel: its material, its weight and the base colour and member number of the primitives that brought it.
type lookShare struct {
	mat    int
	prim   int
	w      float64
	base   [3]float64
	member float64
	mark   scenepiece.Mark
}

// maxLooks is the most surfaces mixed at one texel; blends of more are too narrow to see.
const maxLooks = 4

// Tinted reports whether a paint that names only a colour holds a share of the colour weights w, so that Shade also needs the weights of the materials under it (scenesculpt.BlendGround).
func (sh *SurfaceShader) Tinted(w []float64) bool {
	for _, i := range sh.tints {
		if w[i] > 0 {
			return true
		}
	}
	return false
}

// Shade draws the point p, whose colour weights are w and without the tinting paints ground, on the surface with unit normal n, open to the sky by ao and curved by curv; wets is how wet it is, by Waters, and around what its coats see of the whole sculpt, by Reaches, of which those that Sees leaves out may be missing. It reports false where no primitive with a surface paints.
//
// A pattern in sculpt space is drawn once for all the primitives of its material, so it runs on across their blends, and one that follows the grain, or lies on a piece of a cover, once per primitive. A paint that names only a colour tints what lies under it instead of covering its pattern.
func (sh *SurfaceShader) Shade(w, ground []float64, p, n [3]float64, ao, curv float64, wets []scenelook.Water, around ...scenelook.Around) (ShadedTexel, bool) {
	f := sh.f
	var looks [maxLooks]lookShare
	count := 0
	var plain, tint [3]float64
	var plainW, tintW, plainR, plainM float64
	var slope [3]float64
	pieces := false
	for _, i := range sh.tints {
		if wi := w[i]; wi > 0 {
			c := f.primColorAt(int(i), p[0], p[1], p[2])
			tintW += wi
			for a := range 3 {
				tint[a] += wi * c[a]
			}
		}
	}
	for i, wi := range ground {
		if wi == 0 || f.Prims[i].Tints {
			continue
		}
		cp := &f.Prims[i]
		c := f.primColorAt(i, p[0], p[1], p[2])
		surf := &f.Materials[cp.Mat]
		piece := sh.pieces.Has(i)
		var mark scenepiece.Mark
		if piece {
			pieces = true
			mark = sh.pieces.At(i, f.unwarped(i, p), n, sh.texel)
			for a := range 3 {
				slope[a] += wi * mark.Slope[a]
			}
		}
		switch {
		case surf.Look == nil:
			if piece {
				c = scenelook.Part(c, mark.Joint, mark.Lean)
			}
			plainW += wi
			plainR += wi * float64(surf.Mat.Roughness)
			plainM += wi * float64(surf.Mat.Metallic)
			for a := range 3 {
				plain[a] += wi * c[a]
			}
		default:
			k := 0
			for k < count && (looks[k].mat != cp.Mat || ((surf.Look.Kind.Grain || surf.Look.Kind.Rows || piece) && looks[k].prim != i)) {
				k++
			}
			if k == count {
				if count == maxLooks {
					// Too many meet here: the last one takes the rest.
					k--
				} else {
					looks[k] = lookShare{mat: cp.Mat, prim: i, mark: mark}
					count++
				}
			}
			l := &looks[k]
			l.w += wi
			l.member += wi * memberOf(i)
			for a := range 3 {
				l.base[a] += wi * c[a]
			}
		}
	}
	if count == 0 && !pieces && !slices.ContainsFunc(sh.fine, func(i int32) bool { return ground[i] > 0 || f.Prims[i].Tints && w[i] > 0 }) {
		return ShadedTexel{}, false
	}
	solid := plainW
	for k := range count {
		solid += looks[k].w
	}
	// The ground is the whole surface, and the tints lie over their share of it.
	share := min(1, tintW)
	var out ShadedTexel
	var shade float64
	if plainW > 0 {
		t := plainW / solid
		for a := range 3 {
			out.Color[a] = t * tinted(plain[a]/plainW, tint[a], tintW, share)
		}
		out.Rough, out.Metal = t*plainR/plainW, t*plainM/plainW
	}
	in, _ := sh.points.Get().(*scenelook.Point)
	if in == nil {
		in = new(scenelook.Point)
	}
	for k := range count {
		l := &looks[k]
		surf := &f.Materials[l.mat]
		*in = scenelook.Point{P: p, Up: n[1], Open: ao, Curv: curv, Around: around, Waters: wets, Side: n, Along: -1, Low: -1, Foot: sh.foot, Top: sh.top, Member: l.member / l.w, Rough: float64(surf.Mat.Roughness), Metal: float64(surf.Mat.Metallic), Texel: sh.texel, Own: l.mark.Frame, Joint: l.mark.Joint, Lean: l.mark.Lean}
		for a := range 3 {
			in.Base[a] = tinted(l.base[a]/l.w, tint[a], tintW, share)
		}
		if g := f.Prims[l.prim].Group; g >= 0 && f.Groups[g].Separate && f.Groups[g].PerMember {
			in.Piece = uint64(l.prim) + 1
		}
		if v := sh.vanes[l.prim]; v != nil {
			var id int
			id, in.Nest, in.Rim = v.Lie(v.Written(p))
			in.Piece = uint64(l.prim+1)<<32 + uint64(id)
		}
		if sh.relit[l.mat] {
			in.Low = f.reliefAt(w, p)
		}
		var g scenesculpt.GrainFrame
		var jac *[3][3]float64
		flip := -1
		framed := surf.Look.Kind.Grain || surf.Look.Kind.Rows
		if framed {
			var q, m [3]float64
			q, m, jac = sh.undeformed(l.prim, p, n)
			if flip = f.reflected(l.prim, q); flip >= 0 {
				q[flip], m[flip] = -q[flip], -m[flip]
			}
			if surf.Look.Kind.Rows {
				g, in.Shape = f.Prims[l.prim].Rows(q[0], q[1], q[2])
			} else {
				g = f.Prims[l.prim].Grain(q[0], q[1], q[2])
				if surf.Look.Kind.Glows() {
					// Its growth lines go round without a break, and its faces are cut where it has none.
					g.Q[2], in.Round = g.Long, f.Prims[l.prim].Rounded()
				}
			}
			in.P, in.Along = g.Q, g.Along
			if in.Own != nil {
				along := in.Own.Along()
				in.Own = &along
			}
			in.Side = [3]float64{scenecore3.Dot3(m, g.Axes[0]), scenecore3.Dot3(m, g.Axes[1]), scenecore3.Dot3(m, g.Axes[2])}
			if t := f.Prims[l.prim].Tube; t != nil && t.Colors != nil {
				// The tube's own gradient says how its colour runs from root to tip.
				in.Along = -1
			}
		}
		s, d := surf.Look.At(in)
		if framed {
			var v [3]float64
			for a := range 3 {
				v[a] = d[0]*g.Axes[0][a] + d[1]*g.Axes[1][a] + d[2]*g.Axes[2][a]
			}
			if flip >= 0 {
				v[flip] = -v[flip]
			}
			if jac != nil {
				// The slope is the gradient of a height over the undeformed shape, so the deform's derivative carries it over.
				v = [3]float64{scenecore3.Dot3(jac[0], v), scenecore3.Dot3(jac[1], v), scenecore3.Dot3(jac[2], v)}
			}
			d = v
		}
		t := l.w / solid
		for a := range 3 {
			out.Color[a] += t * s.Color[a]
			slope[a] += t * d[a]
		}
		out.Rough += t * s.Rough
		out.Metal += t * s.Metal
		shade += t * s.Shade
	}
	sh.points.Put(in)
	for _, i := range sh.fine {
		wi := ground[i]
		if f.Prims[i].Tints {
			// An ornament that only colours stands up from the ground it leaves as it is.
			wi = w[i]
		}
		if wi == 0 {
			continue
		}
		c, rise := f.fineAt(int(i), p, n, sh.texel)
		for a := range 3 {
			slope[a] += wi * rise[a]
		}
		if t := c.Share * wi; t > 0 {
			thread := f.Prims[i].Trim.Thread
			for a, v := range [3]float64{float64(thread.X), float64(thread.Y), float64(thread.Z)} {
				out.Color[a] += t * (v - out.Color[a])
			}
			out.Rough += t * (.75 - out.Rough)
			out.Metal -= t * out.Metal
		}
		for a := range 3 {
			out.Color[a] *= 1 - wi*c.Dark
		}
		shade += wi * c.Dark
	}
	for a := range 3 {
		out.Normal[a] = n[a] - slope[a]
	}
	l := math.Sqrt(out.Normal[0]*out.Normal[0] + float64(out.Normal[1]*out.Normal[1]) + out.Normal[2]*out.Normal[2])
	out.Normal = scenesculpt.Scale3(out.Normal, 1/l)
	out.Open = 1 - 0.65*shade
	return out, true
}

// undeformed takes the point p and unit normal n back through the document's deform and that of primitive i's group, to where the primitive's grain runs straight along it, with the derivative of that map by each of p's coordinates, nil without a deform.
func (sh *SurfaceShader) undeformed(i int, p, n [3]float64) (q, m [3]float64, jac *[3][3]float64) {
	f := sh.f
	var group *scenesculpt.CompiledDeform
	if g := f.Prims[i].Group; g >= 0 {
		group = f.Groups[g].Deform
	}
	if f.deform == nil && group == nil {
		return p, n, nil
	}
	at := func(p [3]float64) [3]float64 { return f.unwarped(i, p) }
	q = at(p)
	e := 1e-4 * f.span
	jac = new([3][3]float64)
	for a := range 3 {
		b := p
		b[a] += e
		jac[a] = scenesculpt.Scale3(scenecore3.Sub3(at(b), q), 1/e)
		for c := range 3 {
			m[c] += n[a] * jac[a][c]
		}
	}
	l := scenesculpt.Norm3(m)
	if !(l > 1e-9) {
		return p, n, nil
	}
	return q, scenesculpt.Scale3(m, 1/l), jac
}

// unwarped takes the point p back through the document's deform and that of primitive i's group.
func (f *SculptField) unwarped(i int, p [3]float64) [3]float64 {
	if f.deform != nil {
		p[0], p[1], p[2] = f.deform.Inv(p[0], p[1], p[2])
	}
	if g := f.Prims[i].Group; g >= 0 && f.Groups[g].Deform != nil {
		p[0], p[1], p[2] = f.Groups[g].Deform.Inv(p[0], p[1], p[2])
	}
	return p
}

// tinted is the colour v under a share of the paints that only colour, whose weighted colour is tint over the weight w.
func tinted(v, tint, w, share float64) float64 {
	if w == 0 {
		return v
	}
	return v + (tint/w-v)*share
}

// memberOf is primitive i's own number in [-1, 1).
func memberOf(i int) float64 {
	return float64(scenesculpt.Splitmix64(uint64(i)*0x9e3779b97f4a7c15+0x51)>>11)*(2.0/(1<<53)) - 1
}

// reflected is the axis primitive i's reflection is taken across when p lies nearer to that than to the primitive itself, or -1.
func (f *SculptField) reflected(i int, p [3]float64) int {
	cp := &f.Prims[i]
	if cp.MirrorAxis == "" {
		return -1
	}
	a := scenesculpt.AxisIdx(cp.MirrorAxis)
	q := p
	q[a] = -q[a]
	if scenesculpt.EvalPrimSegs(cp, nil, math.Inf(1), q[0], q[1], q[2]) < scenesculpt.EvalPrimSegs(cp, nil, math.Inf(1), p[0], p[1], p[2]) {
		return a
	}
	return -1
}

// reliefAt is how deep p lies in the detail of the primitives that paint it, their groups and the document, from 0 to 1, or -1 where none has any.
func (f *SculptField) reliefAt(w []float64, p [3]float64) float64 {
	var sum, n float64
	add := func(c *scenesculpt.CompiledDetail, p [3]float64, w float64) {
		if c == nil {
			return
		}
		if r := c.Relief(p[0], p[1], p[2]); r >= 0 {
			sum += w * r
			n += w
		}
	}
	add(f.Detail, p, 1)
	for i, wi := range w {
		if wi == 0 || f.Prims[i].Op == "paint" {
			continue
		}
		cp := &f.Prims[i]
		if cp.Detail != nil {
			q := p
			if a := f.reflected(i, p); a >= 0 {
				q[a] = -q[a]
			}
			add(cp.Detail, q, wi)
		}
		if cp.Group >= 0 {
			add(f.Groups[cp.Group].Detail, p, wi)
		}
	}
	if n == 0 {
		return -1
	}
	return sum / n
}
