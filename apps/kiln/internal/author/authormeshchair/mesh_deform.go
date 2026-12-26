package authormeshchair

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Mesh deform follows Blender's Mesh Deform modifier: a closed cage binds every target vertex to the cage's vertices, and moving the cage moves each vertex by the bound weighted sum of the cage vertices' offsets. The binding is mean value coordinates over the cage's triangles (Ju, Schaefer and Warren 2005), with the dihedral sines taken from the triple product rather than sqrt(1-c^2) so points close to a cage face keep full precision. Mean value coordinates reproduce any affine map of the cage and extrapolate smoothly to vertices outside it.

const (
	// MeshDeformMaxFrames is the most frames a baked cage clip may have.
	MeshDeformMaxFrames = 600
	// MeshDeformDefaultFPS is the sampling rate of a baked cage clip when none is given.
	MeshDeformDefaultFPS = 30

	// mdefMaxFrameVertices caps frames times target vertices of a bake, about 200 MiB of displacements.
	mdefMaxFrameVertices = 1 << 23
	mdefMoveEps          = 1e-9
	// mdefPlanarEps is the triple product of unit directions below which a point lies in a cage triangle's plane.
	mdefPlanarEps = 1e-12
	// mdefOnFaceEps is how far below pi half the angle sum may be for a coplanar point to lie inside the triangle.
	mdefOnFaceEps = 1e-6
	mdefSinEps    = 1e-12
)

// MeshDeformCage is a welded triangle cage in world space with one or more deformed poses of its vertices.
type MeshDeformCage struct {
	// Rest holds the welded cage vertices the target binds to.
	Rest [][3]float64
	// Tris indexes Rest.
	Tris [][3]int
	// Frames holds the deformed position of every Rest vertex: one pose for a deformed cage file, one per sample of a clip.
	Frames [][][3]float64
	// Times holds the sample time in seconds of each frame of a clip, nil for a deformed cage file.
	Times []float64
	// Clip and FPS name the sampled clip and its rate.
	Clip string
	FPS  int
	// Closed reports that every cage edge borders exactly two triangles of opposite winding.
	Closed bool
	// Warnings describe cage problems that still allow a bind.
	Warnings []string
}

// MeshDeformOptions configures MeshDeformBuilt.
type MeshDeformOptions struct {
	// Bind is the binding method; only mvc (mean value coordinates) is implemented.
	Bind string
	// Strength in [0, 1] blends between the input (0) and the full deformation (1).
	Strength float64
	// VGroup limits the deformation by a per-vertex weight: joint:<name> (that joint's skin weights) or color:r|g|b|a (a COLOR_0 channel). Empty deforms every vertex fully.
	VGroup string
}

// DefaultMeshDeformOptions returns full-strength mean value binding on every vertex.
func DefaultMeshDeformOptions() MeshDeformOptions {
	return MeshDeformOptions{Bind: "mvc", Strength: 1}
}

// MeshDeformReport summarizes a MeshDeformBuilt run.
type MeshDeformReport struct {
	Bind          string  `json:"bind"`
	Strength      float64 `json:"strength"`
	VGroup        string  `json:"vgroup,omitempty"`
	CageVertices  int     `json:"cageVertices"`
	CageTriangles int     `json:"cageTriangles"`
	CageClosed    bool    `json:"cageClosed"`
	// CageMoved counts cage vertices that move in any frame.
	CageMoved           int `json:"cageMoved"`
	PrimitivesProcessed int `json:"primitivesProcessed"`
	VerticesProcessed   int `json:"verticesProcessed"`
	// VerticesOutside counts vertices outside the cage, whose positions mean value coordinates extrapolate.
	VerticesOutside int `json:"verticesOutside"`
	// VerticesUnbound counts vertices whose coordinates are undefined (weights summing to zero); they stay put.
	VerticesUnbound int        `json:"verticesUnbound,omitempty"`
	VerticesMoved   int        `json:"verticesMoved"`
	MaxDisplacement float64    `json:"maxDisplacement"`
	BoundsMin       [3]float64 `json:"boundsMin"`
	BoundsMax       [3]float64 `json:"boundsMax"`
	Animated        bool       `json:"animated,omitempty"`
	Clip            string     `json:"clip,omitempty"`
	FPS             int        `json:"fps,omitempty"`
	Frames          int        `json:"frames,omitempty"`
	MorphTargets    int        `json:"morphTargets,omitempty"`
	Warnings        []string   `json:"warnings,omitempty"`
}

// ParseMeshDeformBind validates a binding method name.
func ParseMeshDeformBind(s string) (string, error) {
	switch v := strings.ToLower(strings.TrimSpace(s)); v {
	case "", "mvc":
		return "mvc", nil
	default:
		return "", fmt.Errorf("meshdeform: bind %q must be mvc", s)
	}
}

type mdefVGroup struct {
	Joint string `json:"-" yaml:"-" xml:"-"`
	Comp  int    `json:"-" yaml:"-" xml:"-"` // colour component, -1 for a joint group
}

// ParseMeshDeformVGroup validates a vertex group channel: joint:<name> or color:r|g|b|a.
func ParseMeshDeformVGroup(s string) error {
	_, err := MdefParseVGroup(s)
	return err
}

func MdefParseVGroup(s string) (*mdefVGroup, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	kind, name, ok := strings.Cut(s, ":")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return nil, fmt.Errorf("meshdeform: vgroup %q must be joint:<name> or color:r|g|b|a", s)
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "joint":
		return &mdefVGroup{Joint: name, Comp: -1}, nil
	case "color":
		comp := strings.Index("rgba", strings.ToLower(name))
		if len(name) != 1 || comp < 0 {
			return nil, fmt.Errorf("meshdeform: vgroup color channel %q must be r, g, b or a", name)
		}
		return &mdefVGroup{Comp: comp}, nil
	}
	return nil, fmt.Errorf("meshdeform: vgroup %q must be joint:<name> or color:r|g|b|a", s)
}

// mdefRawCage is the unwelded world triangles of a built scene's visible parts.
type mdefRawCage struct {
	pos  [][3]float64
	tris [][3]int
}

func mdefCollectCage(b *scenemodel.Built) mdefRawCage {
	var c mdefRawCage
	if b == nil {
		return c
	}
	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !msphNodeVisible(d.Node)) {
			continue
		}
		for pi := range d.Parts {
			posed, world := d.PosedMesh(pi)
			if len(posed.Positions) == 0 {
				continue
			}
			base := len(c.pos)
			for _, p := range posed.Positions {
				c.pos = append(c.pos, latdVec(world.TransformPoint(p)))
			}
			for _, t := range msphExtractTriangles(&posed) {
				c.tris = append(c.tris, [3]int{base + t[0], base + t[1], base + t[2]})
			}
		}
	}
	return c
}

func mdefDiag(pos [][3]float64) float64 {
	if len(pos) == 0 {
		return 0
	}
	lo, hi := pos[0], pos[0]
	for _, p := range pos {
		for a := range 3 {
			lo[a] = min(lo[a], p[a])
			hi[a] = max(hi[a], p[a])
		}
	}
	return math.Sqrt((hi[0]-lo[0])*(hi[0]-lo[0]) + (hi[1]-lo[1])*(hi[1]-lo[1]) + (hi[2]-lo[2])*(hi[2]-lo[2]))
}

// newMeshDeformCage welds raw by position and keeps, for each welded vertex, the raw vertex its deformed poses are read from.
func newMeshDeformCage(raw mdefRawCage) (*MeshDeformCage, []int, error) {
	if len(raw.tris) == 0 {
		return nil, nil, errors.New("meshdeform: cage has no triangles")
	}
	for _, p := range raw.pos {
		if math.IsNaN(p[0]+p[1]+p[2]) || math.IsInf(p[0]+p[1]+p[2], 0) {
			return nil, nil, errors.New("meshdeform: cage has a non-finite vertex")
		}
	}
	cell := max(mdefDiag(raw.pos)*1e-9, 1e-12)
	type key [3]int64
	welded := map[key]int{}
	remap := make([]int, len(raw.pos))
	var source []int
	c := &MeshDeformCage{}
	for i, p := range raw.pos {
		k := key{int64(math.Round(p[0] / cell)), int64(math.Round(p[1] / cell)), int64(math.Round(p[2] / cell))}
		wi, ok := welded[k]
		if !ok {
			wi = len(c.Rest)
			welded[k] = wi
			c.Rest = append(c.Rest, p)
			source = append(source, i)
		}
		remap[i] = wi
	}
	for _, t := range raw.tris {
		w := [3]int{remap[t[0]], remap[t[1]], remap[t[2]]}
		if w[0] == w[1] || w[1] == w[2] || w[2] == w[0] {
			continue
		}
		c.Tris = append(c.Tris, w)
	}
	if len(c.Rest) < 4 || len(c.Tris) < 4 {
		return nil, nil, fmt.Errorf("meshdeform: cage needs at least 4 vertices and 4 triangles enclosing a volume, got %d and %d", len(c.Rest), len(c.Tris))
	}
	directed := make(map[[2]int]int, 3*len(c.Tris))
	for _, t := range c.Tris {
		for e := range 3 {
			directed[[2]int{t[e], t[(e+1)%3]}]++
		}
	}
	c.Closed = true
	for e, n := range directed {
		if n > 1 {
			return nil, nil, fmt.Errorf("meshdeform: cage triangles are not consistently wound (edge %d-%d runs the same way in %d triangles)", e[0], e[1], n)
		}
		if directed[[2]int{e[1], e[0]}] != 1 {
			c.Closed = false
		}
	}
	if !c.Closed {
		c.Warnings = append(c.Warnings, "cage is open: mean value coordinates still bind, but affine cage moves are not reproduced exactly and inside/outside counts are approximate; close the cage as Blender's Mesh Deform expects")
	}
	return c, source, nil
}

func mdefFrame(raw mdefRawCage, source []int) [][3]float64 {
	out := make([][3]float64, len(source))
	for i, s := range source {
		out[i] = raw.pos[s]
	}
	return out
}

func mdefSameTopology(a, b mdefRawCage) bool {
	return len(a.pos) == len(b.pos) && slices.Equal(a.tris, b.tris)
}

// NewMeshDeformCage builds a cage from a rest scene and a deformed scene of identical topology: the same visible parts with the same vertex counts and triangles, in the same order.
func NewMeshDeformCage(rest, deformed *scenemodel.Built) (*MeshDeformCage, error) {
	r := mdefCollectCage(rest)
	d := mdefCollectCage(deformed)
	if !mdefSameTopology(r, d) {
		return nil, fmt.Errorf("meshdeform: cage topology mismatch: rest cage has %d vertices and %d triangles, deformed cage %d vertices and %d triangles; the deformed cage must be the rest cage with its vertices moved", len(r.pos), len(r.tris), len(d.pos), len(d.tris))
	}
	for _, p := range d.pos {
		if math.IsNaN(p[0]+p[1]+p[2]) || math.IsInf(p[0]+p[1]+p[2], 0) {
			return nil, errors.New("meshdeform: deformed cage has a non-finite vertex")
		}
	}
	c, source, err := newMeshDeformCage(r)
	if err != nil {
		return nil, err
	}
	c.Frames = [][][3]float64{mdefFrame(d, source)}
	return c, nil
}

// NewMeshDeformCageClip builds a cage from the rest pose of b's visible parts and samples its embedded glTF clip (the only one when clip is empty, failing when there are several) every 1/fps seconds, morph weights, node transforms and skins included.
func NewMeshDeformCageClip(b *scenemodel.Built, clip string, fps int) (*MeshDeformCage, error) {
	if b == nil {
		return nil, errors.New("meshdeform: nil cage scene")
	}
	if fps < 1 || fps > 240 {
		return nil, fmt.Errorf("meshdeform: fps must be in [1, 240], got %d", fps)
	}
	model, a, name, err := mdefFindClip(b, clip)
	if err != nil {
		return nil, err
	}
	duration := mdefClipDuration(a)
	n := int(math.Round(duration*float64(fps))) + 1
	if n > MeshDeformMaxFrames {
		return nil, fmt.Errorf("meshdeform: clip %q lasts %.4gs, %d frames at %d fps, more than %d", name, duration, n, fps, MeshDeformMaxFrames)
	}
	times := make([]float64, n)
	for i := range times {
		times[i] = min(float64(i)/float64(fps), duration)
	}

	rest := mdefCollectCage(b)
	c, source, err := newMeshDeformCage(rest)
	if err != nil {
		return nil, err
	}

	locals := make([]math3d.Transform, len(model.Nodes))
	for i, nd := range model.Nodes {
		if nd != nil {
			locals[i] = nd.Local
		}
	}
	byNode := map[*scene3d.Node][]*scenemodel.Drawable{}
	weights := map[*scenemodel.Drawable][]float32{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil {
			byNode[d.Node] = append(byNode[d.Node], d)
		}
		weights[d] = d.MorphWeights()
	}
	defer func() {
		for i, nd := range model.Nodes {
			if nd != nil {
				nd.SetLocal(locals[i])
			}
		}
		for d, w := range weights {
			_ = d.SetMorphWeights(w)
		}
	}()

	c.Times, c.Clip, c.FPS = times, name, fps
	for _, t := range times {
		mdefApplyClip(model, a, byNode, float32(t))
		raw := mdefCollectCage(b)
		if !mdefSameTopology(rest, raw) {
			return nil, fmt.Errorf("meshdeform: cage clip %q changes the cage's topology at %.4gs", name, t)
		}
		for _, p := range raw.pos {
			if math.IsNaN(p[0]+p[1]+p[2]) || math.IsInf(p[0]+p[1]+p[2], 0) {
				return nil, fmt.Errorf("meshdeform: cage clip %q gives a non-finite vertex at %.4gs", name, t)
			}
		}
		c.Frames = append(c.Frames, mdefFrame(raw, source))
	}
	return c, nil
}

func mdefFindClip(b *scenemodel.Built, clip string) (*scenemodel.Model, *gltf.Animation, string, error) {
	ids := make([]string, 0, len(b.Models))
	for id := range b.Models {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var available []string
	var onlyM *scenemodel.Model
	var onlyA *gltf.Animation
	for _, id := range ids {
		m := b.Models[id]
		if m == nil || m.Doc == nil {
			continue
		}
		for ai := range m.Doc.Animations {
			a := &m.Doc.Animations[ai]
			name := a.Name
			if name == "" {
				name = fmt.Sprintf("animation%d", ai)
			}
			if clip != "" && name == clip {
				return m, a, name, nil
			}
			if onlyA == nil {
				onlyM, onlyA = m, a
			}
			available = append(available, name)
		}
	}
	if len(available) == 0 {
		return nil, nil, "", errors.New("meshdeform: cage has no glTF animation clip to bake")
	}
	if clip == "" {
		if len(available) == 1 {
			return onlyM, onlyA, available[0], nil
		}
		return nil, nil, "", diag.Usagef("meshdeform: the cage has %d clips (%s); name the one to bake with -clip", len(available), strings.Join(available, ", "))
	}
	if m, a, ok := scenecore3.FindModelClip(b, clip); ok {
		return m, a, scenecore3.ResolveClip(b, clip), nil
	}
	return nil, nil, "", diag.Usagef("meshdeform: cage has no clip %q (available: %s)", clip, strings.Join(available, ", "))
}

func mdefClipDuration(a *gltf.Animation) float64 {
	var end float64
	if d := float64(a.Duration); d > 0 && !math.IsInf(d, 0) {
		end = d
	}
	for ci := range a.Channels {
		for _, t := range a.Channels[ci].Times {
			if v := float64(t); !math.IsNaN(v) && !math.IsInf(v, 0) && v > end {
				end = v
			}
		}
	}
	return end
}

func mdefApplyClip(m *scenemodel.Model, a *gltf.Animation, byNode map[*scene3d.Node][]*scenemodel.Drawable, t float32) {
	for ci := range a.Channels {
		ch := &a.Channels[ci]
		if ch.TargetNode < 0 || ch.TargetNode >= len(m.Nodes) || m.Nodes[ch.TargetNode] == nil || len(ch.Times) == 0 {
			continue
		}
		node := m.Nodes[ch.TargetNode]
		s := ch.Sample(t)
		switch ch.Path {
		case gltf.PathTranslation:
			node.SetPosition(s.Translation)
		case gltf.PathRotation:
			node.SetRotation(s.Rotation.Norm())
		case gltf.PathScale:
			node.SetScale(s.Scale)
		case gltf.PathWeights:
			for _, d := range byNode[node] {
				cur := d.MorphWeights()
				if len(cur) == 0 {
					continue
				}
				w := make([]float32, len(cur))
				copy(w, s.Weights)
				_ = d.SetMorphWeights(w)
			}
		}
	}
}

// mdefBinder evaluates mean value coordinates against one cage.
type mdefBinder struct {
	cage *MeshDeformCage
	eps  float64
}

// weights writes the normalized mean value coordinates of x into w (one per cage vertex), using u and d as scratch, and reports whether they are defined and whether x is inside the cage (on the cage counts as inside).
func (b *mdefBinder) weights(x [3]float64, w []float64, u [][3]float64, d []float64) (ok, inside bool) {
	rest := b.cage.Rest
	for j, p := range rest {
		v := [3]float64{p[0] - x[0], p[1] - x[1], p[2] - x[2]}
		dj := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		if dj < b.eps {
			clear(w)
			w[j] = 1
			return true, true
		}
		d[j] = dj
		u[j] = [3]float64{v[0] / dj, v[1] / dj, v[2] / dj}
	}
	clear(w)
	var solid float64
	for _, t := range b.cage.Tris {
		uu := [3][3]float64{u[t[0]], u[t[1]], u[t[2]]}
		var theta, sinT [3]float64
		var h float64
		for i := range 3 {
			a, c := uu[(i+1)%3], uu[(i+2)%3]
			l := math.Sqrt((a[0]-c[0])*(a[0]-c[0]) + (a[1]-c[1])*(a[1]-c[1]) + (a[2]-c[2])*(a[2]-c[2]))
			theta[i] = 2 * math.Asin(min(l/2, 1))
			sinT[i] = math.Sin(theta[i])
			h += theta[i]
		}
		h /= 2
		det := mdefDot(uu[0], mdefCross(uu[1], uu[2]))
		solid += 2 * math.Atan2(det, 1+mdefDot(uu[0], uu[1])+mdefDot(uu[1], uu[2])+mdefDot(uu[2], uu[0]))
		if math.Abs(det) < mdefPlanarEps {
			if math.Pi-h < mdefOnFaceEps {
				// x lies on this triangle: its coordinates are the triangle's barycentric ones.
				clear(w)
				var sum float64
				for i := range 3 {
					wi := sinT[i] * d[t[(i+2)%3]] * d[t[(i+1)%3]]
					w[t[i]] += wi
					sum += wi
				}
				if sum <= 0 || math.IsNaN(sum) {
					return false, true
				}
				for i := range 3 {
					w[t[i]] /= sum
				}
				return true, true
			}
			// Coplanar but outside the triangle: it subtends no solid angle.
			continue
		}
		if sinT[0] < mdefSinEps || sinT[1] < mdefSinEps || sinT[2] < mdefSinEps {
			continue
		}
		// c is the cosine and s the signed sine of the dihedral angle at each cage edge x-p_i, both read straight off the unit directions.
		var c, s [3]float64
		for i := range 3 {
			ui, un, up := uu[i], uu[(i+1)%3], uu[(i+2)%3]
			denom := sinT[(i+1)%3] * sinT[(i+2)%3]
			c[i] = min(max(mdefDot(mdefCross(ui, un), mdefCross(ui, up))/denom, -1), 1)
			s[i] = det / denom
		}
		for i := range 3 {
			in, ip := (i+1)%3, (i+2)%3
			w[t[i]] += (theta[i] - c[in]*theta[ip] - c[ip]*theta[in]) / (d[t[i]] * sinT[in] * s[ip])
		}
	}
	var sum float64
	for _, v := range w {
		sum += v
	}
	inside = math.Abs(solid) > 2*math.Pi
	if math.Abs(sum) < 1e-300 || math.IsNaN(sum) || math.IsInf(sum, 0) {
		return false, inside
	}
	for j := range w {
		w[j] /= sum
	}
	return true, inside
}

func mdefDot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func mdefCross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// mdefBindResult holds, for each target vertex, its world displacement in every cage frame.
type mdefBindResult struct {
	disp    [][][3]float64 // [frame][vertex]
	outside []bool
	unbound []bool
}

// bind evaluates the coordinates of every point in parallel and accumulates the cage offsets of each frame. Each point is computed independently in a fixed order, so the result is deterministic.
func (b *mdefBinder) bind(points [][3]float64, offsets [][][3]float64, moving [][]int) mdefBindResult {
	n := len(points)
	res := mdefBindResult{disp: make([][][3]float64, len(offsets)), outside: make([]bool, n), unbound: make([]bool, n)}
	for f := range offsets {
		res.disp[f] = make([][3]float64, n)
	}
	nc := len(b.cage.Rest)
	workers := min(max(runtime.GOMAXPROCS(0), 1), max(n/64, 1))
	chunk := (n + workers - 1) / workers
	var wg sync.WaitGroup
	for start := 0; start < n; start += chunk {
		end := min(start+chunk, n)
		wg.Go(func() {
			w := make([]float64, nc)
			u := make([][3]float64, nc)
			d := make([]float64, nc)
			for i := start; i < end; i++ {
				ok, inside := b.weights(points[i], w, u, d)
				res.outside[i] = !inside
				if !ok {
					res.unbound[i] = true
					continue
				}
				for f, off := range offsets {
					var acc [3]float64
					for _, j := range moving[f] {
						acc[0] += w[j] * off[j][0]
						acc[1] += w[j] * off[j][1]
						acc[2] += w[j] * off[j][2]
					}
					res.disp[f][i] = acc
				}
			}
		})
	}
	wg.Wait()
	return res
}

type MdefPart struct {
	D       *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
	pi      int
	lod     int            // -1 for the part's own mesh
	Mesh    *render3d.Mesh `json:"-" yaml:"-" xml:"-"`
	Colors  []math3d.Vec4
	Skin    *scenemodel.PartSkin
	wm      math3d.Mat4
	m3, inv [9]float64
	base    int
}

func MdefVGroupWeights(p MdefPart, vg *mdefVGroup) ([]float64, bool) {
	n := len(p.Mesh.Positions)
	out := make([]float64, n)
	if vg == nil {
		for i := range out {
			out[i] = 1
		}
		return out, false
	}
	if vg.Comp < 0 {
		if p.D.Skin == nil || p.Skin == nil || len(p.Skin.Joints) != n || len(p.Skin.Weights) != n {
			return out, false
		}
		ji := -1
		for i, j := range p.D.Skin.Joints {
			if j != nil && j.Name == vg.Joint {
				ji = i
				break
			}
		}
		if ji < 0 {
			return out, false
		}
		for v := range n {
			ws := p.Skin.Weights[v]
			wv := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
			for k := range 4 {
				if int(p.Skin.Joints[v][k]) == ji && wv[k] > 0 {
					out[v] += float64(wv[k])
				}
			}
			out[v] = min(out[v], 1)
		}
		return out, true
	}
	cols := p.Colors
	if len(cols) != n {
		cols = p.Mesh.LinearColors
	}
	switch {
	case len(cols) == n:
		for v, c := range cols {
			out[v] = min(max(float64([4]float32{c.X, c.Y, c.Z, c.W}[vg.Comp]), 0), 1)
		}
	case len(p.Mesh.Colors) == n:
		shift := uint(24 - 8*vg.Comp)
		for v, c := range p.Mesh.Colors {
			out[v] = float64((uint32(c)>>shift)&0xFF) / 255
		}
	default:
		// A part without COLOR_0 reads as white, as it renders.
		for v := range out {
			out[v] = 1
		}
	}
	return out, true
}

// mdefSmoothGroups groups vertices sharing a position and an original normal, so recomputed normals stay split along hard edges and smooth across UV seams.
func mdefSmoothGroups(m *render3d.Mesh) ([]int, int) {
	type key struct {
		p [3]uint32
		n [3]int64
	}
	hasN := len(m.Normals) == len(m.Positions)
	idx := make(map[key]int, len(m.Positions))
	out := make([]int, len(m.Positions))
	for i, p := range m.Positions {
		k := key{p: [3]uint32{math.Float32bits(p.X + 0), math.Float32bits(p.Y + 0), math.Float32bits(p.Z + 0)}}
		if hasN {
			nv := m.Normals[i]
			k.n = [3]int64{int64(math.Round(float64(nv.X) * 1e3)), int64(math.Round(float64(nv.Y) * 1e3)), int64(math.Round(float64(nv.Z) * 1e3))}
		}
		g, ok := idx[k]
		if !ok {
			g = len(idx)
			idx[k] = g
		}
		out[i] = g
	}
	return out, len(idx)
}

// mdefNormals returns area-weighted world normals per smoothing group, taken back to the part's local space through m3^T, as unit vectors; a vertex without area keeps fallback.
func mdefNormals(world [][3]float64, tris [][3]int, groups []int, nG int, m3 [9]float64, fallback []math3d.Vec3) []math3d.Vec3 {
	acc := make([][3]float64, nG)
	for _, t := range tris {
		a, b, c := world[t[0]], world[t[1]], world[t[2]]
		fn := mdefCross([3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}, [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]})
		for _, v := range t {
			g := &acc[groups[v]]
			g[0] += fn[0]
			g[1] += fn[1]
			g[2] += fn[2]
		}
	}
	out := make([]math3d.Vec3, len(world))
	for i := range world {
		if nl, ok := latdUnit(latdMulT(m3, acc[groups[i]])); ok {
			out[i] = latdVec32(nl)
		} else if i < len(fallback) {
			out[i] = fallback[i]
		} else {
			out[i] = math3d.Vec3{Y: 1}
		}
	}
	return out
}

// mdefRetarget turns v by the shortest rotation taking unit a to unit b.
func mdefRetarget(v, a, b math3d.Vec3) math3d.Vec3 {
	av, bv, vv := latdVec(a), latdVec(b), latdVec(v)
	c := mdefDot(av, bv)
	if c < -1+1e-6 {
		return b
	}
	k := mdefCross(av, bv)
	kv := mdefCross(k, vv)
	kd := mdefDot(k, vv) / (1 + c)
	r := [3]float64{vv[0]*c + kv[0] + k[0]*kd, vv[1]*c + kv[1] + k[1]*kd, vv[2]*c + kv[2] + k[2]*kd}
	if u, ok := latdUnit(r); ok {
		return latdVec32(u)
	}
	return b
}

// MeshDeformBuilt binds the visible geometry of b to cage with mean value coordinates and deforms it by the cage's frames. With one frame (a deformed cage file) the vertices move in place; normals are recomputed per smoothing group, each authored normal turning with its group's recomputed normal so hard edges and custom normals survive, and tangents are re-orthogonalized; UVs, skins, materials and morph target deltas are kept. With a sampled clip the meshes keep their rest shape and gain one morph target per frame, which the caller animates with a weights clip (MeshDeformClipGLB); a target that already has morph targets is refused. LOD levels deform with a deformed cage file and are left at rest by a clip.
func MeshDeformBuilt(b *scenemodel.Built, cage *MeshDeformCage, opts MeshDeformOptions) (MeshDeformReport, error) {
	if b == nil {
		return MeshDeformReport{}, errors.New("meshdeform: nil built scene")
	}
	if cage == nil || len(cage.Frames) == 0 {
		return MeshDeformReport{}, errors.New("meshdeform: cage has no deformed pose")
	}
	bind, err := ParseMeshDeformBind(opts.Bind)
	if err != nil {
		return MeshDeformReport{}, err
	}
	if math.IsNaN(opts.Strength) || opts.Strength < 0 || opts.Strength > 1 {
		return MeshDeformReport{}, fmt.Errorf("meshdeform: strength must be in [0, 1], got %v", opts.Strength)
	}
	vg, err := MdefParseVGroup(opts.VGroup)
	if err != nil {
		return MeshDeformReport{}, err
	}
	animated := cage.Times != nil
	rep := MeshDeformReport{
		Bind:          bind,
		Strength:      opts.Strength,
		VGroup:        strings.TrimSpace(opts.VGroup),
		CageVertices:  len(cage.Rest),
		CageTriangles: len(cage.Tris),
		CageClosed:    cage.Closed,
		Warnings:      slices.Clone(cage.Warnings),
	}
	if animated {
		rep.Animated, rep.Clip, rep.FPS, rep.Frames = true, cage.Clip, cage.FPS, len(cage.Frames)
	}

	// Cage offsets per frame, and the cage vertices that move in each.
	offsets := make([][][3]float64, len(cage.Frames))
	moving := make([][]int, len(cage.Frames))
	movedAny := make([]bool, len(cage.Rest))
	for f, fr := range cage.Frames {
		if len(fr) != len(cage.Rest) {
			return rep, fmt.Errorf("meshdeform: cage frame %d has %d vertices, the rest cage %d", f, len(fr), len(cage.Rest))
		}
		offsets[f] = make([][3]float64, len(fr))
		for j, p := range fr {
			o := [3]float64{p[0] - cage.Rest[j][0], p[1] - cage.Rest[j][1], p[2] - cage.Rest[j][2]}
			offsets[f][j] = o
			if o != ([3]float64{}) {
				moving[f] = append(moving[f], j)
				movedAny[j] = true
			}
		}
	}
	for _, m := range movedAny {
		if m {
			rep.CageMoved++
		}
	}

	ident := math3d.Mat4Identity()
	var parts []MdefPart
	nVerts := 0
	hasLODs := false
	jointFound := vg == nil || vg.Comp >= 0
	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !msphNodeVisible(d.Node)) {
			continue
		}
		wm := ident
		if d.Node != nil && (d.Skin == nil || !d.Skin.WorldSpace) {
			wm = d.Node.WorldMatrix()
		}
		ref := MdefPart{D: d, wm: wm, m3: latdMat3(math3d.Mat3Identity()), inv: latdMat3(math3d.Mat3Identity())}
		if wm != ident {
			m3 := wm.Mat3()
			ref.m3 = latdMat3(m3)
			if inv, ok := m3.Inverse(); ok {
				ref.inv = latdMat3(inv)
			}
		}
		if vg != nil && vg.Comp < 0 && d.Skin != nil {
			for _, j := range d.Skin.Joints {
				if j != nil && j.Name == vg.Joint {
					jointFound = true
				}
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			if animated && len(d.MorphTargets(pi)) > 0 {
				return rep, fmt.Errorf("meshdeform: object %q already has morph targets; a baked cage clip adds its own, so bake onto a mesh without them", d.Object)
			}
			rep.PrimitivesProcessed++
			r := ref
			r.pi, r.lod, r.Mesh, r.Colors, r.Skin, r.base = pi, -1, &p.Mesh, p.VertexColors, p.Skin, nVerts
			parts = append(parts, r)
			nVerts += len(p.Mesh.Positions)
			for li := range p.LODs {
				l := &p.LODs[li]
				if len(l.Mesh.Positions) == 0 {
					continue
				}
				hasLODs = true
				if animated {
					continue
				}
				r := ref
				r.pi, r.lod, r.Mesh, r.Colors, r.Skin, r.base = pi, li, &l.Mesh, l.VertexColors, l.Skin, nVerts
				parts = append(parts, r)
				nVerts += len(l.Mesh.Positions)
			}
		}
	}
	if !jointFound {
		return rep, fmt.Errorf("meshdeform: vgroup %s: no visible skin has a joint named %q", rep.VGroup, vg.Joint)
	}
	if animated && hasLODs {
		rep.Warnings = append(rep.Warnings, "LOD levels keep their rest shape: morph targets animate only each part's finest level")
	}
	if animated && nVerts*len(cage.Frames) > mdefMaxFrameVertices {
		return rep, fmt.Errorf("meshdeform: %d vertices over %d frames exceeds %d vertex-frames; lower -fps or bake a shorter clip", nVerts, len(cage.Frames), mdefMaxFrameVertices)
	}

	points := make([][3]float64, nVerts)
	for _, p := range parts {
		for i, pos := range p.Mesh.Positions {
			wp := pos
			if p.wm != ident {
				wp = p.wm.TransformPoint(pos)
			}
			points[p.base+i] = latdVec(wp)
		}
	}
	binder := &mdefBinder{cage: cage, eps: max(mdefDiag(cage.Rest)*1e-10, 1e-15)}
	res := binder.bind(points, offsets, moving)

	var fMin, fMax [3]float64
	hasFinal := false
	for _, p := range parts {
		m := p.Mesh
		n := len(m.Positions)
		vw, _ := MdefVGroupWeights(p, vg)
		tris := msphExtractTriangles(m)
		groups, nG := mdefSmoothGroups(m)
		hasNormals := len(m.Normals) == n
		counted := p.lod < 0
		if counted {
			rep.VerticesProcessed += n
		}
		moved := make([]bool, n)
		frameWorld := func(f int) [][3]float64 {
			out := make([][3]float64, n)
			for i := range n {
				out[i] = points[p.base+i]
				s := opts.Strength * vw[i]
				if s == 0 || res.unbound[p.base+i] {
					continue
				}
				dw := res.disp[f][p.base+i]
				out[i] = [3]float64{out[i][0] + s*dw[0], out[i][1] + s*dw[1], out[i][2] + s*dw[2]}
			}
			return out
		}
		localPos := func(world [][3]float64) []math3d.Vec3 {
			out := slices.Clone(m.Positions)
			for i := range n {
				dw := [3]float64{world[i][0] - points[p.base+i][0], world[i][1] - points[p.base+i][1], world[i][2] - points[p.base+i][2]}
				if dw == ([3]float64{}) {
					continue
				}
				dist := math.Sqrt(dw[0]*dw[0] + dw[1]*dw[1] + dw[2]*dw[2])
				if dist > mdefMoveEps {
					moved[i] = true
				}
				if counted {
					rep.MaxDisplacement = max(rep.MaxDisplacement, dist)
				}
				dl := latdMul(p.inv, dw)
				o := latdVec(m.Positions[i])
				out[i] = latdVec32([3]float64{o[0] + dl[0], o[1] + dl[1], o[2] + dl[2]})
			}
			return out
		}

		restCN := mdefNormals(points[p.base:p.base+n], tris, groups, nG, p.m3, nil)
		authored := restCN
		if hasNormals {
			authored = m.Normals
		}
		// framedNormals follows each authored normal by the turn its recomputed smoothing-group normal makes, so vertices whose surroundings do not move keep their normals exactly.
		framedNormals := func(world [][3]float64) []math3d.Vec3 {
			cn := mdefNormals(world, tris, groups, nG, p.m3, restCN)
			out := slices.Clone(authored)
			for i := range n {
				if cn[i] != restCN[i] {
					out[i] = mdefRetarget(authored[i], restCN[i], cn[i])
				}
			}
			return out
		}

		if !animated {
			world := frameWorld(0)
			newPos := localPos(world)
			if slices.Contains(moved, true) || !hasNormals {
				m.Positions = newPos
				m.Normals = framedNormals(world)
				if len(m.Tangents) == n {
					tangents := slices.Clone(m.Tangents)
					for i, t := range tangents {
						nv := latdVec(m.Normals[i])
						tv := [3]float64{float64(t.X), float64(t.Y), float64(t.Z)}
						dp := mdefDot(nv, tv)
						if tu, ok := latdUnit([3]float64{tv[0] - dp*nv[0], tv[1] - dp*nv[1], tv[2] - dp*nv[2]}); ok {
							tangents[i] = math3d.Vec4{X: float32(tu[0]), Y: float32(tu[1]), Z: float32(tu[2]), W: t.W}
						}
					}
					m.Tangents = tangents
				}
				if p.lod < 0 {
					if targets := p.D.MorphTargets(p.pi); len(targets) > 0 {
						w := p.D.MorphWeights()
						if err := p.D.SetMorphTargets(p.pi, targets); err != nil {
							return rep, err
						}
						_ = p.D.SetMorphWeights(w)
					}
				}
			}
		} else {
			if !hasNormals {
				m.Normals = authored
			}
			targets := make([]scenemodel.MorphTarget, len(cage.Frames))
			for f := range cage.Frames {
				world := frameWorld(f)
				pos := localPos(world)
				nrm := framedNormals(world)
				dp := make([]math3d.Vec3, n)
				dn := make([]math3d.Vec3, n)
				for i := range n {
					dp[i] = pos[i].Sub(m.Positions[i])
					dn[i] = nrm[i].Sub(authored[i])
				}
				targets[f] = scenemodel.MorphTarget{Name: fmt.Sprintf("meshdeform_%03d", f), Positions: dp, Normals: dn}
			}
			if err := p.D.SetMorphTargets(p.pi, targets); err != nil {
				return rep, err
			}
			rep.MorphTargets = len(targets)
		}

		if !counted {
			continue
		}
		for i := range n {
			if moved[i] {
				rep.VerticesMoved++
			}
			if res.outside[p.base+i] {
				rep.VerticesOutside++
			}
			if res.unbound[p.base+i] {
				rep.VerticesUnbound++
			}
			fp := m.Positions[i]
			if p.wm != ident {
				fp = p.wm.TransformPoint(fp)
			}
			msphIncludeBounds(latdVec(fp), &fMin, &fMax, &hasFinal)
		}
	}
	if animated {
		for _, d := range b.Drawables {
			if n := len(d.MorphWeights()); n > 0 && n == len(cage.Frames) {
				w := make([]float32, n)
				w[0] = 1
				_ = d.SetMorphWeights(w)
			}
		}
	}
	rep.MaxDisplacement = msphCleanZero64(rep.MaxDisplacement)
	if hasFinal {
		rep.BoundsMin = msphCleanVec3_64(fMin)
		rep.BoundsMax = msphCleanVec3_64(fMax)
	}
	if rep.VerticesOutside > 0 {
		rep.Warnings = append(rep.Warnings, fmt.Sprintf("%d of %d vertices lie outside the cage; mean value coordinates extrapolate them, so enlarge the cage if they should follow it closely", rep.VerticesOutside, rep.VerticesProcessed))
	}
	return rep, nil
}

// MeshDeformClip is the weights animation MeshDeformClipGLB appends, on b's nodes for the encoders that take clips on a built scene: one baked morph target per frame on every drawable carrying them after MeshDeformBuilt baked cage's clip. ok is false when cage holds no clip.
func MeshDeformClip(b *scenemodel.Built, cage *MeshDeformCage) (a scenemodel.GLBAnimation, ok bool, err error) {
	if cage == nil || cage.Times == nil || b == nil {
		return a, false, nil
	}
	nf := len(cage.Frames)
	a.Name = cage.Clip
	if a.Name == "" {
		a.Name = "meshdeform"
	}
	a.Times = make([]float32, nf)
	weights := make([][]float32, nf)
	for f := range nf {
		a.Times[f] = float32(cage.Times[f])
		weights[f] = make([]float32, nf)
		weights[f][f] = 1
	}
	seen := map[*scene3d.Node]bool{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || seen[d.Node] || len(d.MorphWeights()) != nf {
			continue
		}
		seen[d.Node] = true
		a.Channels = append(a.Channels, scenemodel.GLBChannel{Node: d.Node, NodeName: d.Node.Name, Path: scenemodel.GLBPathWeights, Weights: weights})
	}
	if len(a.Channels) == 0 {
		return a, false, errors.New("meshdeform: no drawable carries the baked morph targets")
	}
	return a, true, nil
}

// MeshDeformClipGLB appends to glb, a GLB exported after MeshDeformBuilt baked cage's clip, the weights animation that plays one baked morph target per frame on every node whose mesh carries them.
func MeshDeformClipGLB(glb []byte, cage *MeshDeformCage) ([]byte, error) {
	if cage == nil || cage.Times == nil {
		return glb, nil
	}
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("meshdeform: not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("meshdeform: truncated GLB JSON chunk")
	}
	var doc struct {
		Nodes []struct {
			Mesh *int `json:"mesh"`
		} `json:"nodes"`
		Meshes []struct {
			Primitives []struct {
				Targets []json.RawMessage `json:"targets"`
			} `json:"primitives"`
		} `json:"meshes"`
	}
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, fmt.Errorf("meshdeform: %w", err)
	}
	nf := len(cage.Frames)
	times := make([]float32, nf)
	values := make([]float32, nf*nf)
	for f := range nf {
		times[f] = float32(cage.Times[f])
		values[f*nf+f] = 1
	}
	var channels []scenecore2.GLBNodeChannel
	for ni, n := range doc.Nodes {
		if n.Mesh == nil || *n.Mesh < 0 || *n.Mesh >= len(doc.Meshes) {
			continue
		}
		prims := doc.Meshes[*n.Mesh].Primitives
		if len(prims) == 0 || len(prims[0].Targets) != nf {
			continue
		}
		channels = append(channels, scenecore2.GLBNodeChannel{Node: ni, Path: "weights", Values: values, Interpolation: "LINEAR"})
	}
	if len(channels) == 0 {
		return nil, errors.New("meshdeform: exported GLB has no node with the baked morph targets")
	}
	name := cage.Clip
	if name == "" {
		name = "meshdeform"
	}
	out, _, err := scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{{Name: name, Times: times, Channels: channels}})
	return out, err
}
