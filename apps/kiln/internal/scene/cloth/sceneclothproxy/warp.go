package sceneclothproxy

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/surface/scenesurfacedeform"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvtransform"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// WarpMode is how Blender's Warp modifier blends a vertex toward its fully warped position.
type WarpMode string

const (
	// WarpOffset moves a vertex along the straight line to its fully warped position, Blender's default.
	WarpOffset WarpMode = "offset"
	// WarpTransform interpolates the from-to transform itself, rotating and scaling partly warped vertices about the from frame instead of cutting across; it is Blender's Preserve Volume.
	WarpTransform WarpMode = "transform"
)

// WarpSpec is one Warp modifier: vertices move by the transform taking the from frame to the to frame, scaled per vertex by Strength, the falloff within Radius of the from origin and the caller's vertex weight. A frame is a world point or a scene node's world transform; Rotate (XYZ Euler degrees) and Scale apply on top of the to frame.
type WarpSpec struct {
	From     *[3]float64 `yaml:"from,omitempty" json:"from,omitempty"`
	FromNode string      `yaml:"fromNode,omitempty" json:"fromNode,omitempty"`
	To       *[3]float64 `yaml:"to,omitempty" json:"to,omitempty"`
	ToNode   string      `yaml:"toNode,omitempty" json:"toNode,omitempty"`
	Rotate   *[3]float64 `yaml:"rotate,omitempty" json:"rotate,omitempty"`
	Scale    *[3]float64 `yaml:"scale,omitempty" json:"scale,omitempty"`
	Falloff  HookFalloff `yaml:"falloff,omitempty" json:"falloff,omitempty"`
	// Radius is the world distance from the from origin beyond which vertices stay put; it is ignored with falloff none.
	Radius float64 `yaml:"radius,omitempty" json:"radius,omitempty"`
	// Strength defaults to 1; a negative strength warps by the inverse rotation and scale with the translation reversed, as Blender's does.
	Strength *float64 `yaml:"strength,omitempty" json:"strength,omitempty"`
	Mode     WarpMode `yaml:"mode,omitempty" json:"mode,omitempty"`
}

func (s WarpSpec) InternalFalloff() HookFalloff {
	if s.Falloff == "" {
		return HookFalloffNone
	}
	return HookFalloff(strings.ToLower(strings.TrimSpace(string(s.Falloff))))
}

func (s WarpSpec) mode() WarpMode {
	if s.Mode == "" {
		return WarpOffset
	}
	return WarpMode(strings.ToLower(strings.TrimSpace(string(s.Mode))))
}

func (s WarpSpec) strength() float64 {
	if s.Strength == nil {
		return 1
	}
	return *s.Strength
}

// ValidateWarpSpec checks s without touching a scene.
func ValidateWarpSpec(s WarpSpec) error {
	if (s.From == nil) == (strings.TrimSpace(s.FromNode) == "") {
		return errors.New("warp needs exactly one of from and fromNode")
	}
	if (s.To == nil) == (strings.TrimSpace(s.ToNode) == "") {
		return errors.New("warp needs exactly one of to and toNode")
	}
	f := s.InternalFalloff()
	if !slices.Contains(HookFalloffs, f) {
		return fmt.Errorf("falloff %q must be one of none, linear, smooth, sphere, root, inverse-square, sharp or constant", s.Falloff)
	}
	if !scenecore2.FiniteFloat(s.Radius) || s.Radius < 0 {
		return fmt.Errorf("radius must be finite and >= 0, got %v", s.Radius)
	}
	if f != HookFalloffNone && s.Radius == 0 {
		return fmt.Errorf("falloff %s needs a radius > 0", f)
	}
	if !scenecore2.FiniteFloat(s.strength()) {
		return fmt.Errorf("strength must be finite, got %v", s.strength())
	}
	if m := s.mode(); m != WarpOffset && m != WarpTransform {
		return fmt.Errorf("mode %q must be offset or transform", s.Mode)
	}
	for _, v := range []struct {
		name string
		p    *[3]float64
	}{{"from", s.From}, {"to", s.To}, {"rotate", s.Rotate}, {"scale", s.Scale}} {
		if v.p != nil && !scenecore2.FiniteVec3(*v.p) {
			return fmt.Errorf("%s must be finite, got %v", v.name, *v.p)
		}
	}
	if s.Scale != nil && s.Scale[0]*s.Scale[1]*s.Scale[2] == 0 {
		return fmt.Errorf("scale must not be zero on any axis, got %v", *s.Scale)
	}
	return nil
}

// warpXf is a resolved warp in world space.
type warpXf struct {
	from, fromInv hkAffine
	// full is the world map of a fully weighted vertex.
	full hkAffine
	// loc, quat (w, x, y, z) and size decompose the from-space transform for WarpTransform.
	loc      [3]float64
	quat     [4]float64
	size     [3]float64
	origin   [3]float64
	falloff  HookFalloff
	radius   float64
	strength float64
	mode     WarpMode
}

// resolveWarp validates s and turns it into world-space maps. The warp is expressed in the from frame: delta = from⁻¹·to takes a point given in from coordinates to where the to frame puts it, so a fully weighted vertex moves by from·delta·from⁻¹. A negative strength warps at its magnitude by the opposite delta, the inverse of its linear part with its translation reversed; this matches Blender 5.2's Warp modifier as recorded in internal/cli/clitests12/testdata/warp_blender.json.
func resolveWarp(b *scenemodel.Built, s WarpSpec) (warpXf, error) {
	if err := ValidateWarpSpec(s); err != nil {
		return warpXf{}, err
	}
	from, err := warpFrame(b, "from", s.From, s.FromNode)
	if err != nil {
		return warpXf{}, err
	}
	to, err := warpFrame(b, "to", s.To, s.ToNode)
	if err != nil {
		return warpXf{}, err
	}
	to = to.Mul(warpTurn(s.Rotate, s.Scale))
	fromInv, ok := from.Inverse()
	if !ok {
		return warpXf{}, errors.New("the from frame has zero scale and cannot be inverted")
	}
	delta := fromInv.Mul(to)
	strength := s.strength()
	if strength < 0 {
		inv, ok := scenesurfacedeform.SdefInverse(delta.m)
		if !ok {
			return warpXf{}, errors.New("a negative strength needs a to frame without zero scale")
		}
		strength = -strength
		delta = hkAffine{m: inv, t: [3]float64{-delta.t[0], -delta.t[1], -delta.t[2]}}
	}
	quat, size := warpRotSize(delta.m)
	loc := delta.t
	return warpXf{
		from:     from,
		fromInv:  fromInv,
		full:     from.Mul(delta).Mul(fromInv),
		loc:      loc,
		quat:     quat,
		size:     size,
		origin:   from.t,
		falloff:  s.InternalFalloff(),
		radius:   s.Radius,
		strength: strength,
		mode:     s.mode(),
	}, nil
}

// warpFrame is a warp frame in world space: a bare point is a translation, a node its world matrix.
func warpFrame(b *scenemodel.Built, which string, p *[3]float64, node string) (hkAffine, error) {
	if p != nil {
		f := hkIdentity()
		f.t = *p
		return f, nil
	}
	name := strings.TrimSpace(node)
	n := scenevertex.VwFindNode(b, name)
	if n == nil {
		return hkAffine{}, fmt.Errorf("%s: no node named %q", which, name)
	}
	return hkFromMat4(n.WorldMatrix()), nil
}

// warpTurn is the local rotation (XYZ Euler degrees, applied about x, then y, then z in fixed axes, as a Blender object's XYZ rotation mode) and scale WarpSpec adds on top of the to frame.
func warpTurn(rot, scale *[3]float64) hkAffine {
	t := hkIdentity()
	if rot != nil {
		const deg = math.Pi / 180
		sx, cx := math.Sincos(rot[0] * deg)
		sy, cy := math.Sincos(rot[1] * deg)
		sz, cz := math.Sincos(rot[2] * deg)
		rx := [3][3]float64{{1, 0, 0}, {0, cx, -sx}, {0, sx, cx}}
		ry := [3][3]float64{{cy, 0, sy}, {0, 1, 0}, {-sy, 0, cy}}
		rz := [3][3]float64{{cz, -sz, 0}, {sz, cz, 0}, {0, 0, 1}}
		t = hkAffine{m: rz}.Mul(hkAffine{m: ry}).Mul(hkAffine{m: rx})
	}
	if scale != nil {
		for i := range 3 {
			for c := range 3 {
				t.m[i][c] *= scale[c]
			}
		}
	}
	return t
}

// weight is the falloff and strength factor at world point p.
func (x warpXf) weight(p [3]float64) float64 {
	if x.strength == 0 {
		return 0
	}
	return x.strength * HookFalloffWeight(x.falloff, scenesculpt.Norm3(scenecore3.Sub3(p, x.origin)), x.radius)
}

// apply warps world point p by factor f.
func (x warpXf) Apply(p [3]float64, f float64) [3]float64 {
	if f == 1 {
		return x.full.Apply(p)
	}
	if x.mode == WarpOffset {
		return scenecore1.Add3(p, scenesculpt.Scale3(scenecore3.Sub3(x.full.Apply(p), p), f))
	}
	q := warpSlerp([4]float64{1, 0, 0, 0}, x.quat, f)
	r := scenecore4.QuatMat3(q)
	var s [3]float64
	for i := range 3 {
		s[i] = 1 + (x.size[i]-1)*f
	}
	local := x.fromInv.Apply(p)
	local = [3]float64{local[0] * s[0], local[1] * s[1], local[2] * s[2]}
	local = scenecore1.Add3(scenecore2.Mul3(r, local), scenesculpt.Scale3(x.loc, f))
	return x.from.Apply(local)
}

// warpRotSize splits m into a rotation quaternion (w, x, y, z) and per-axis scale, negating both for a mirroring m so the rotation stays proper.
func warpRotSize(m [3][3]float64) ([4]float64, [3]float64) {
	var size [3]float64
	var r [3][3]float64
	for c := range 3 {
		size[c] = math.Sqrt(m[0][c]*m[0][c] + m[1][c]*m[1][c] + m[2][c]*m[2][c])
		for i := range 3 {
			if size[c] > 0 {
				r[i][c] = m[i][c] / size[c]
			}
		}
	}
	det := r[0][0]*(r[1][1]*r[2][2]-r[1][2]*r[2][1]) - r[0][1]*(r[1][0]*r[2][2]-r[1][2]*r[2][0]) + r[0][2]*(r[1][0]*r[2][1]-r[1][1]*r[2][0])
	if det < 0 {
		for c := range 3 {
			size[c] = -size[c]
			for i := range 3 {
				r[i][c] = -r[i][c]
			}
		}
	}
	return warpMat3Quat(r), size
}

// warpMat3Quat converts the rotation matrix r to a unit quaternion (w, x, y, z) with w >= 0.
func warpMat3Quat(r [3][3]float64) [4]float64 {
	var q [4]float64
	tr := r[0][0] + r[1][1] + r[2][2]
	switch {
	case tr > 0:
		s := math.Sqrt(tr+1) * 2
		q = [4]float64{s / 4, (r[2][1] - r[1][2]) / s, (r[0][2] - r[2][0]) / s, (r[1][0] - r[0][1]) / s}
	case r[0][0] > r[1][1] && r[0][0] > r[2][2]:
		s := math.Sqrt(1+r[0][0]-r[1][1]-r[2][2]) * 2
		q = [4]float64{(r[2][1] - r[1][2]) / s, s / 4, (r[0][1] + r[1][0]) / s, (r[0][2] + r[2][0]) / s}
	case r[1][1] > r[2][2]:
		s := math.Sqrt(1+r[1][1]-r[0][0]-r[2][2]) * 2
		q = [4]float64{(r[0][2] - r[2][0]) / s, (r[0][1] + r[1][0]) / s, s / 4, (r[1][2] + r[2][1]) / s}
	default:
		s := math.Sqrt(1+r[2][2]-r[0][0]-r[1][1]) * 2
		q = [4]float64{(r[1][0] - r[0][1]) / s, (r[0][2] + r[2][0]) / s, (r[1][2] + r[2][1]) / s, s / 4}
	}
	l := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if q[0] < 0 {
		l = -l
	}
	return [4]float64{q[0] / l, q[1] / l, q[2] / l, q[3] / l}
}

// warpSlerp interpolates the unit quaternions a and b along the shorter arc; t outside [0, 1] extrapolates.
func warpSlerp(a, b [4]float64, t float64) [4]float64 {
	d := a[0]*b[0] + a[1]*b[1] + a[2]*b[2] + a[3]*b[3]
	if d < 0 {
		d = -d
		b = [4]float64{-b[0], -b[1], -b[2], -b[3]}
	}
	if d > 1-1e-12 {
		var out [4]float64
		for i := range 4 {
			out[i] = a[i] + (b[i]-a[i])*t
		}
		return out
	}
	th := math.Acos(min(d, 1))
	sa, sb := math.Sin((1-t)*th)/math.Sin(th), math.Sin(t*th)/math.Sin(th)
	return [4]float64{sa*a[0] + sb*b[0], sa*a[1] + sb*b[1], sa*a[2] + sb*b[2], sa*a[3] + sb*b[3]}
}

// WarpOptions configures Warp.
type WarpOptions struct {
	Warp WarpSpec
	// Group is the vertex group weighting the warp, joint:<name>, color:r|g|b|a or group:<name>; empty weights every vertex 1.
	Group string
	// Groups holds the procedural vertex groups group: channels read.
	Groups map[string]scenecore5.MaskSpec
	// Object limits the warp to the drawables under this node.
	Object string
	// Clip names an embedded glTF clip that moves the from or to node; it is resampled at FPS and the warp of every frame is baked into one morph target the clip plays. Empty warps the mesh once.
	Clip string
	FPS  int
}

// WarpReport summarises a warp.
type WarpReport struct {
	Vertices        int      `json:"vertices"`
	Weighted        int      `json:"weighted"`
	Moved           int      `json:"moved"`
	MaxDisplacement float64  `json:"maxDisplacement"`
	Frames          int      `json:"frames,omitempty"`
	Morphs          int      `json:"morphs,omitempty"`
	Warnings        []string `json:"warnings,omitempty"`
	// Animations are the model's clips to export, with a clip the baked one carrying the frame morph weights.
	Animations []scenemodel.GLBAnimation `json:"-"`
}

// Warp is Blender's Warp modifier on b's visible meshes in place: every vertex moves in world space by the transform from the from frame to the to frame, scaled by its group weight, the strength and the falloff from the from origin. The meshes of the from and to nodes are left alone. With a clip, the frames and the falloff origin follow the from and to nodes through it and every frame's warp becomes a morph target the clip plays. Moved parts get their normals recomputed; UVs, materials and skins are kept.
func Warp(b *scenemodel.Built, opts WarpOptions) (WarpReport, error) {
	var rep WarpReport
	if b == nil {
		return rep, errors.New("scene is not built")
	}
	x, err := resolveWarp(b, opts.Warp)
	if err != nil {
		return rep, err
	}
	if opts.Clip != "" && strings.TrimSpace(opts.Warp.FromNode) == "" && strings.TrimSpace(opts.Warp.ToNode) == "" {
		return rep, errors.New("a clip needs a from or to node to move the warp")
	}
	// Each frame node becomes a weightless hook so hkParts leaves its meshes out and reads the group once per node.
	h := &hkHook{spec: HookSpec{Node: "warp", Group: strings.TrimSpace(opts.Group)}}
	if h.spec.Group != "" {
		if h.grp, err = scenevertex.ParseVWeightChannel(h.spec.Group); err != nil {
			return rep, fmt.Errorf("group: %w", err)
		}
		if h.grp.Kind == scenevertex.VwGroup {
			if _, ok := opts.Groups[h.grp.Name]; !ok {
				return rep, fmt.Errorf("unknown vertex group %q", h.grp.Name)
			}
		}
	}
	hooks := []*hkHook{h}
	for _, name := range []string{opts.Warp.FromNode, opts.Warp.ToNode} {
		if name = strings.TrimSpace(name); name != "" {
			hooks = append(hooks, &hkHook{spec: HookSpec{Node: name}, node: scenevertex.VwFindNode(b, name)})
		}
	}
	var object *scene3d.Node
	if opts.Object != "" {
		if object = scenevertex.VwFindNode(b, opts.Object); object == nil {
			return rep, fmt.Errorf("no node named %q", opts.Object)
		}
	}
	var hrep HookReport
	for range hooks {
		hrep.Hooks = append(hrep.Hooks, HookStat{})
	}
	parts, err := hkParts(b, hooks, object, opts.Groups, &hrep)
	if err != nil {
		return rep, err
	}
	rep.Vertices = hrep.Vertices
	hit := map[*hkPart][]bool{}
	for _, p := range parts {
		hit[p] = make([]bool, len(p.co))
	}
	if opts.Clip != "" {
		bake, err := bakeClipMorphs(b, parts, opts.Clip, opts.FPS, "warp", func() (clipFrameDeform, error) {
			x, err := resolveWarp(b, opts.Warp)
			if err != nil {
				return nil, err
			}
			return func(p *hkPart, cur hkAffine) [][3]float64 { return warpPart(p, x, &cur, hit[p]) }, nil
		})
		rep.Frames, rep.Morphs, rep.Moved, rep.MaxDisplacement = bake.frames, bake.morphs, bake.moved, scenesurfacedeform.SdefRound(bake.maxDisplacement)
		rep.Weighted = warpHits(hit)
		rep.Warnings = append(rep.Warnings, bake.warnings...)
		rep.Animations = bake.animations
		return rep, err
	}
	for _, p := range parts {
		hkApplyStatic(p, warpPart(p, x, nil, hit[p]), &hrep)
	}
	rep.Moved = hrep.Moved
	rep.MaxDisplacement = scenesurfacedeform.SdefRound(hrep.MaxDisplacement)
	if rep.Weighted = warpHits(hit); rep.Weighted == 0 {
		rep.Warnings = append(rep.Warnings, "the warp moves no vertex: its group, strength and radius weight nothing")
	}
	if err := scenesurfacedeform.SdefRebaseMorphs(b); err != nil {
		return rep, err
	}
	clips, _ := scenefbx.ModelClips(b, 30)
	for _, mc := range clips {
		rep.Animations = append(rep.Animations, mc.Animation)
	}
	return rep, nil
}

// warpPart returns p's vertices after warp x in the part's own space, marking in hit the vertices it weights. cur is the part's current world matrix for a rigid part; nil keeps it at rest.
func warpPart(p *hkPart, x warpXf, cur *hkAffine, hit []bool) [][3]float64 {
	def := slices.Clone(p.co)
	var curInv hkAffine
	moved := cur != nil && !p.skinned
	if moved {
		curInv, _ = cur.Inverse()
	}
	for v, co := range p.co {
		g := p.weights[0][v]
		if g <= 0 {
			continue
		}
		r, rInv := p.restAt(v)
		if moved {
			r, rInv = *cur, curInv
		}
		w := r.Apply(co)
		f := g * x.weight(w)
		if f == 0 {
			continue
		}
		hit[v] = true
		def[v] = rInv.Apply(x.Apply(w, f))
	}
	return def
}

func warpHits(hit map[*hkPart][]bool) int {
	n := 0
	for _, h := range hit {
		for _, ok := range h {
			if ok {
				n++
			}
		}
	}
	return n
}

// warpMesh warps the world-space mesh m, weighting each vertex by weights (nil weights every vertex 1), and recomputes its normals per smoothing group.
func warpMesh(m render3d.Mesh, x warpXf, weights []float64) render3d.Mesh {
	out := scenecore2.CloneMesh(m)
	groups, nG := scenemesh.SmoothGroups(out)
	moved := false
	for i, p := range out.Positions {
		g := 1.0
		if weights != nil {
			g = weights[i]
		}
		if g <= 0 {
			continue
		}
		w := scenesurfacedeform.SdefVec(p)
		if f := g * x.weight(w); f != 0 {
			out.Positions[i] = scenesurfacedeform.SdefF32(x.Apply(w, f))
			moved = true
		}
	}
	if !moved {
		return m
	}
	scenemesh.RecomputeSmoothNormals(&out, groups, nG)
	return out
}

// UVWarpSpec is one uv_warp step, Blender's UV Warp modifier: the UVs move about Center (0.5, 0.5 when unset) by Offset, turn counter-clockwise by Degrees and scale by Scale (1, 1 when unset), then move by the transform taking the from frame to the to frame, its AxisU and AxisV axes (x and y when unset) read as U and V. A frame is a world point or a scene node's world transform; without either pair the frames are left out. The step's mask blends the warped UVs in.
type UVWarpSpec struct {
	Center   *[2]float64 `yaml:"center,omitempty" json:"center,omitempty"`
	Offset   *[2]float64 `yaml:"offset,omitempty" json:"offset,omitempty"`
	Scale    *[2]float64 `yaml:"scale,omitempty" json:"scale,omitempty"`
	Degrees  float64     `yaml:"degrees,omitempty" json:"degrees,omitempty"`
	From     *[3]float64 `yaml:"from,omitempty" json:"from,omitempty"`
	FromNode string      `yaml:"fromNode,omitempty" json:"fromNode,omitempty"`
	To       *[3]float64 `yaml:"to,omitempty" json:"to,omitempty"`
	ToNode   string      `yaml:"toNode,omitempty" json:"toNode,omitempty"`
	AxisU    string      `yaml:"axisU,omitempty" json:"axisU,omitempty"`
	AxisV    string      `yaml:"axisV,omitempty" json:"axisV,omitempty"`
}

// hasFrames reports whether the spec names a from or to frame.
func (s UVWarpSpec) hasFrames() bool {
	return s.From != nil || s.To != nil || strings.TrimSpace(s.FromNode) != "" || strings.TrimSpace(s.ToNode) != ""
}

// axes returns the frame axes read as U and V.
func (s UVWarpSpec) axes() (int, int, error) {
	u, err := normalizeAxis(s.AxisU, "x")
	if err != nil {
		return 0, 0, fmt.Errorf("axisU: %w", err)
	}
	v, err := normalizeAxis(s.AxisV, "y")
	if err != nil {
		return 0, 0, fmt.Errorf("axisV: %w", err)
	}
	if u == v {
		return 0, 0, fmt.Errorf("axisU and axisV must differ, both are %s", u)
	}
	return int(u[0] - 'x'), int(v[0] - 'x'), nil
}

// ValidateUVWarpSpec checks a uv_warp step's settings.
func ValidateUVWarpSpec(s UVWarpSpec) error {
	if s.hasFrames() {
		if (s.From == nil) == (strings.TrimSpace(s.FromNode) == "") {
			return errors.New("uv_warp needs exactly one of from and fromNode when it has frames")
		}
		if (s.To == nil) == (strings.TrimSpace(s.ToNode) == "") {
			return errors.New("uv_warp needs exactly one of to and toNode when it has frames")
		}
	}
	if _, _, err := s.axes(); err != nil {
		return err
	}
	if !scenecore2.FiniteFloat(s.Degrees) {
		return fmt.Errorf("degrees must be finite, got %v", s.Degrees)
	}
	for _, v := range []struct {
		name string
		p    *[2]float64
	}{{"center", s.Center}, {"offset", s.Offset}, {"scale", s.Scale}} {
		if v.p != nil && (!scenecore2.FiniteFloat(v.p[0]) || !scenecore2.FiniteFloat(v.p[1])) {
			return fmt.Errorf("%s must be finite, got %v", v.name, *v.p)
		}
	}
	for _, v := range []struct {
		name string
		p    *[3]float64
	}{{"from", s.From}, {"to", s.To}} {
		if v.p != nil && !scenecore2.FiniteVec3(*v.p) {
			return fmt.Errorf("%s must be finite, got %v", v.name, *v.p)
		}
	}
	return nil
}

// resolveUVWarp turns a uv_warp step into the options of sceneuvtransform.WarpUVs, reading its frames from b.
func resolveUVWarp(b *scenemodel.Built, s UVWarpSpec) (sceneuvtransform.UVWarpOptions, error) {
	if err := ValidateUVWarpSpec(s); err != nil {
		return sceneuvtransform.UVWarpOptions{}, err
	}
	o := sceneuvtransform.UVWarpOptions{RotateDeg: s.Degrees, Scale: [2]float64{1, 1}}
	o.AxisU, o.AxisV, _ = s.axes()
	if s.Center != nil {
		o.Center, o.HasCenter = *s.Center, true
	}
	if s.Offset != nil {
		o.Offset = *s.Offset
	}
	if s.Scale != nil {
		o.Scale = *s.Scale
	}
	if s.hasFrames() {
		from, err := warpFrame(b, "from", s.From, s.FromNode)
		if err != nil {
			return o, err
		}
		to, err := warpFrame(b, "to", s.To, s.ToNode)
		if err != nil {
			return o, err
		}
		f, t := from.mat16(), to.mat16()
		o.From, o.To = &f, &t
	}
	return o, nil
}

// mat16 is the transform as a column-major 4x4 matrix.
func (a hkAffine) mat16() [16]float64 {
	var m [16]float64
	for i := range 3 {
		for j := range 3 {
			m[j*4+i] = a.m[i][j]
		}
		m[12+i] = a.t[i]
	}
	m[15] = 1
	return m
}
