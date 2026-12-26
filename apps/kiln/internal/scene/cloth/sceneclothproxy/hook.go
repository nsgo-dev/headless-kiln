package sceneclothproxy

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/surface/scenesurfacedeform"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"go.yaml.in/yaml/v3"
)

// HookFalloff is the shape of Blender's Hook modifier falloff from the hook center out to its radius.
type HookFalloff string

const (
	HookFalloffNone          HookFalloff = "none"
	HookFalloffLinear        HookFalloff = "linear"
	HookFalloffSmooth        HookFalloff = "smooth"
	HookFalloffSphere        HookFalloff = "sphere"
	HookFalloffRoot          HookFalloff = "root"
	HookFalloffInverseSquare HookFalloff = "inverse-square"
	HookFalloffSharp         HookFalloff = "sharp"
	HookFalloffConstant      HookFalloff = "constant"
)

// HookFalloffs lists the falloff shapes in Blender's menu order.
var HookFalloffs = []HookFalloff{HookFalloffNone, HookFalloffLinear, HookFalloffSmooth, HookFalloffSphere, HookFalloffRoot, HookFalloffInverseSquare, HookFalloffSharp, HookFalloffConstant}

// HookSpec is one Hook modifier: the vertices of Group follow the controller Node from its rest transform, scaled by Strength and the falloff. Nil fields take the caller's defaults through WithDefaults.
type HookSpec struct {
	// Node names the controller: an empty, any scene node or a joint.
	Node string `yaml:"node" json:"node"`
	// Group is the vertex group the hook moves, joint:<name>, color:r|g|b|a or group:<name>; empty moves every vertex.
	Group    string      `yaml:"group,omitempty" json:"group,omitempty"`
	Falloff  HookFalloff `yaml:"falloff,omitempty" json:"falloff,omitempty"`
	Radius   *float64    `yaml:"radius,omitempty" json:"radius,omitempty"`
	Strength *float64    `yaml:"strength,omitempty" json:"strength,omitempty"`
	Center   *[3]float64 `yaml:"center,omitempty" json:"center,omitempty"`
	Uniform  *bool       `yaml:"uniform,omitempty" json:"uniform,omitempty"`
	Move     *[3]float64 `yaml:"move,omitempty" json:"move,omitempty"`
	Rotate   *[3]float64 `yaml:"rotate,omitempty" json:"rotate,omitempty"`
	Scale    *[3]float64 `yaml:"scale,omitempty" json:"scale,omitempty"`
}

// WithDefaults returns h with every unset field taken from def.
func (h HookSpec) WithDefaults(def HookSpec) HookSpec {
	if h.Falloff == "" {
		h.Falloff = def.Falloff
	}
	if h.Radius == nil {
		h.Radius = def.Radius
	}
	if h.Strength == nil {
		h.Strength = def.Strength
	}
	if h.Center == nil {
		h.Center = def.Center
	}
	if h.Uniform == nil {
		h.Uniform = def.Uniform
	}
	if h.Move == nil {
		h.Move = def.Move
	}
	if h.Rotate == nil {
		h.Rotate = def.Rotate
	}
	if h.Scale == nil {
		h.Scale = def.Scale
	}
	return h
}

// ParseHooksYAML decodes a YAML or JSON list of hooks strictly.
func ParseHooksYAML(data []byte) ([]HookSpec, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var hooks []HookSpec
	if err := dec.Decode(&hooks); err != nil {
		return nil, err
	}
	if len(hooks) == 0 {
		return nil, errors.New("no hooks listed")
	}
	return hooks, nil
}

// ValidateHookSpec checks one hook's values.
func ValidateHookSpec(h HookSpec) error {
	if strings.TrimSpace(h.Node) == "" {
		return errors.New("a hook needs a controller node")
	}
	if h.Group != "" {
		if _, err := scenevertex.ParseVWeightChannel(h.Group); err != nil {
			return fmt.Errorf("hook %s: group: %w", h.Node, err)
		}
	}
	f := h.InternalFalloff()
	if !slices.Contains(HookFalloffs, f) {
		return fmt.Errorf("hook %s: falloff %q must be one of none, linear, smooth, sphere, root, inverse-square, sharp or constant", h.Node, h.Falloff)
	}
	r := h.radius()
	if math.IsNaN(r) || math.IsInf(r, 0) || r < 0 {
		return fmt.Errorf("hook %s: radius must be finite and >= 0, got %v", h.Node, r)
	}
	if f != HookFalloffNone && r == 0 {
		return fmt.Errorf("hook %s: falloff %s needs a radius > 0", h.Node, f)
	}
	if s := h.strength(); math.IsNaN(s) || s < 0 || s > 1 {
		return fmt.Errorf("hook %s: strength must be in [0, 1], got %v", h.Node, s)
	}
	for _, v := range []struct {
		name string
		p    *[3]float64
	}{{"center", h.Center}, {"move", h.Move}, {"rotate", h.Rotate}, {"scale", h.Scale}} {
		if v.p == nil {
			continue
		}
		for _, c := range v.p {
			if math.IsNaN(c) || math.IsInf(c, 0) {
				return fmt.Errorf("hook %s: %s must be finite, got %v", h.Node, v.name, *v.p)
			}
		}
	}
	if h.Scale != nil && h.Scale[0]*h.Scale[1]*h.Scale[2] == 0 {
		return fmt.Errorf("hook %s: scale must not be zero on any axis, got %v", h.Node, *h.Scale)
	}
	return nil
}

func (h HookSpec) InternalFalloff() HookFalloff {
	if h.Falloff == "" {
		return HookFalloffNone
	}
	return HookFalloff(strings.ToLower(strings.TrimSpace(string(h.Falloff))))
}

func (h HookSpec) radius() float64 {
	if h.Radius == nil {
		return 0
	}
	return *h.Radius
}

func (h HookSpec) strength() float64 {
	if h.Strength == nil {
		return 1
	}
	return *h.Strength
}

// offset is the hook's extra world move, rotation (degrees, XYZ) and scale about the controller's origin o.
func (h HookSpec) offset(o [3]float64) (hkAffine, bool) {
	if h.Move == nil && h.Rotate == nil && h.Scale == nil {
		return hkIdentity(), false
	}
	var mv, rot [3]float64
	sc := [3]float64{1, 1, 1}
	if h.Move != nil {
		mv = *h.Move
	}
	if h.Rotate != nil {
		rot = *h.Rotate
	}
	if h.Scale != nil {
		sc = *h.Scale
	}
	if mv == ([3]float64{}) && rot == ([3]float64{}) && sc == ([3]float64{1, 1, 1}) {
		return hkIdentity(), false
	}
	const deg = math.Pi / 180
	q := math3d.QuatFromEulerXYZ(float32(rot[0]*deg), float32(rot[1]*deg), float32(rot[2]*deg))
	rs := hkFromMat4(math3d.TRS(math3d.Vec3{}, q, math3d.Vec3{X: float32(sc[0]), Y: float32(sc[1]), Z: float32(sc[2])}))
	// T(o + move) * R * S * T(-o)
	rs.t = scenecore3.Sub3(scenecore1.Add3(o, mv), scenesurfacedeform.SdefMulVec(rs.m, o))
	return rs, true
}

// HookFalloffWeight is the falloff factor at distance d from the hook center with radius r: 1 at the center, 0 beyond r, and 1 everywhere for none.
func HookFalloffWeight(f HookFalloff, d, r float64) float64 {
	if f == HookFalloffNone || f == "" || r <= 0 {
		return 1
	}
	if d > r {
		return 0
	}
	switch f {
	case HookFalloffConstant:
		return 1
	case HookFalloffInverseSquare:
		return 1 - (d*d)/(r*r)
	}
	x := 1 - d/r
	switch f {
	case HookFalloffSharp:
		return x * x
	case HookFalloffSmooth:
		return 3*x*x - 2*x*x*x
	case HookFalloffRoot:
		return math.Sqrt(x)
	case HookFalloffSphere:
		return math.Sqrt(max(0, 2*x-x*x))
	}
	return x
}

// HookOptions says which hooks to apply and whether to bake a clip.
type HookOptions struct {
	Hooks []HookSpec
	// Groups holds the procedural vertex groups group: channels read.
	Groups map[string]scenecore5.MaskSpec
	// Object limits the deformation to the drawables under this node.
	Object string
	// Clip names an embedded glTF clip that moves the controllers; it is resampled at FPS and the hooks' deformation is baked into one morph target per frame played by the clip. Empty deforms the mesh once.
	Clip string
	FPS  int
}

// HookStat summarises one hook.
type HookStat struct {
	Node     string `json:"node"`
	Group    string `json:"group,omitempty"`
	Weighted int    `json:"weighted"`
}

// HookReport summarises a hook deform.
type HookReport struct {
	Vertices        int        `json:"vertices"`
	Moved           int        `json:"moved"`
	MaxDisplacement float64    `json:"maxDisplacement"`
	Hooks           []HookStat `json:"hooks"`
	Frames          int        `json:"frames,omitempty"`
	Morphs          int        `json:"morphs,omitempty"`
	Warnings        []string   `json:"warnings,omitempty"`
	// Animations are the model's clips to export, the baked clip carrying the frame morph weights.
	Animations []scenemodel.GLBAnimation `json:"-"`
}

// hkAffine is an affine map in double precision: m (rows) times a point plus t.
type hkAffine struct {
	m [3][3]float64
	t [3]float64
}

func hkIdentity() hkAffine {
	return hkAffine{m: [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}}
}

func hkFromMat4(m math3d.Mat4) hkAffine {
	return hkAffine{m: scenesurfacedeform.SdefMat3(m), t: [3]float64{float64(m[12]), float64(m[13]), float64(m[14])}}
}

func (a hkAffine) Apply(p [3]float64) [3]float64 {
	return scenecore1.Add3(scenesurfacedeform.SdefMulVec(a.m, p), a.t)
}

func (a hkAffine) Mul(b hkAffine) hkAffine {
	var r hkAffine
	for i := range 3 {
		for j := range 3 {
			r.m[i][j] = a.m[i][0]*b.m[0][j] + a.m[i][1]*b.m[1][j] + a.m[i][2]*b.m[2][j]
		}
	}
	r.t = a.Apply(b.t)
	return r
}

func (a hkAffine) Inverse() (hkAffine, bool) {
	inv, ok := scenesurfacedeform.SdefInverse(a.m)
	if !ok {
		return a, false
	}
	r := hkAffine{m: inv}
	t := scenesurfacedeform.SdefMulVec(inv, a.t)
	r.t = [3]float64{-t[0], -t[1], -t[2]}
	return r, true
}

// hkHook is one resolved hook.
type hkHook struct {
	spec    HookSpec
	node    *scene3d.Node
	rest    hkAffine
	restInv hkAffine
	center  [3]float64
	falloff HookFalloff
	radius  float64
	uniform bool
	grp     scenevertex.VwChannel
}

// hkPart is one deformed part: its rest positions, the per-vertex rest matrices and, per hook, the weight of each vertex.
type hkPart struct {
	d       *scenemodel.Drawable
	pi      int
	skinned bool
	co      [][3]float64
	rest    []hkAffine // per vertex; one entry for a rigid part
	restInv []hkAffine
	weights [][]float64 // per hook, per vertex
	restN   []math3d.Vec3
}

func (p *hkPart) restAt(v int) (hkAffine, hkAffine) {
	if len(p.rest) == 1 {
		return p.rest[0], p.restInv[0]
	}
	return p.rest[v], p.restInv[v]
}

// Hook is Blender's Hook modifier: each hook's vertices follow its controller node from the controller's rest transform, the one the model loads with, to its current one, blended per vertex by the group weight, strength and falloff, hooks applied in order as a modifier stack. Without a clip the current transform is the rest transform with the hook's move, rotate and scale, and the mesh is deformed in place; with one, the controllers follow the clip and the deformation of every frame becomes a morph target the clip plays. The falloff distance is measured from the center (default the controller's rest origin) in the mesh's own space, or with Uniform in world space. Moved parts get their normals recomputed; UVs, materials and skins are kept.
func Hook(b *scenemodel.Built, opts HookOptions) (HookReport, error) {
	var rep HookReport
	if b == nil {
		return rep, errors.New("scene is not built")
	}
	if len(opts.Hooks) == 0 {
		return rep, errors.New("no hooks")
	}
	hooks := make([]*hkHook, len(opts.Hooks))
	for i, spec := range opts.Hooks {
		if err := ValidateHookSpec(spec); err != nil {
			return rep, err
		}
		n := scenevertex.VwFindNode(b, spec.Node)
		if n == nil {
			return rep, fmt.Errorf("hook %d: no node named %q", i+1, spec.Node)
		}
		h := &hkHook{spec: spec, node: n, rest: hkFromMat4(n.WorldMatrix()), falloff: spec.InternalFalloff(), radius: spec.radius()}
		var ok bool
		if h.restInv, ok = h.rest.Inverse(); !ok {
			return rep, fmt.Errorf("hook %s: the controller's world matrix is singular", spec.Node)
		}
		h.center = h.rest.t
		if spec.Center != nil {
			h.center = *spec.Center
		}
		h.uniform = spec.Uniform != nil && *spec.Uniform
		if spec.Group != "" {
			h.grp, _ = scenevertex.ParseVWeightChannel(spec.Group)
			if h.grp.Kind == scenevertex.VwGroup {
				if _, ok := opts.Groups[h.grp.Name]; !ok {
					return rep, fmt.Errorf("hook %s: unknown vertex group %q", spec.Node, h.grp.Name)
				}
			}
		}
		hooks[i] = h
		rep.Hooks = append(rep.Hooks, HookStat{Node: spec.Node, Group: spec.Group})
	}
	var object *scene3d.Node
	if opts.Object != "" {
		if object = scenevertex.VwFindNode(b, opts.Object); object == nil {
			return rep, fmt.Errorf("no node named %q", opts.Object)
		}
	}

	parts, err := hkParts(b, hooks, object, opts.Groups, &rep)
	if err != nil {
		return rep, err
	}
	for hi := range hooks {
		if rep.Hooks[hi].Weighted == 0 {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("hook %s moves no vertex: its group and strength weight nothing", hooks[hi].spec.Node))
		}
	}

	if opts.Clip == "" {
		ds := make([]hkAffine, len(hooks))
		moving := make([]bool, len(hooks))
		for hi, h := range hooks {
			ds[hi], moving[hi] = h.spec.offset(h.rest.t)
		}
		for _, p := range parts {
			def := hkDeform(p, hooks, ds, moving, nil)
			hkApplyStatic(p, def, &rep)
		}
		rep.MaxDisplacement = scenesurfacedeform.SdefRound(rep.MaxDisplacement)
		if err := scenesurfacedeform.SdefRebaseMorphs(b); err != nil {
			return rep, err
		}
		clips, _ := scenefbx.ModelClips(b, 30)
		for _, mc := range clips {
			rep.Animations = append(rep.Animations, mc.Animation)
		}
		return rep, nil
	}
	moving := make([]bool, len(hooks))
	for i := range moving {
		moving[i] = true
	}
	bake, err := bakeClipMorphs(b, parts, opts.Clip, opts.FPS, "hook", func() (clipFrameDeform, error) {
		ds := make([]hkAffine, len(hooks))
		for hi, h := range hooks {
			cur := hkFromMat4(h.node.WorldMatrix())
			off, _ := h.spec.offset(cur.t)
			ds[hi] = off.Mul(cur).Mul(h.restInv)
		}
		return func(p *hkPart, cur hkAffine) [][3]float64 { return hkDeform(p, hooks, ds, moving, &cur) }, nil
	})
	rep.Frames, rep.Morphs, rep.Moved, rep.MaxDisplacement = bake.frames, bake.morphs, bake.moved, bake.maxDisplacement
	rep.Warnings = append(rep.Warnings, bake.warnings...)
	rep.Animations = bake.animations
	if err != nil {
		return rep, err
	}
	rep.MaxDisplacement = scenesurfacedeform.SdefRound(rep.MaxDisplacement)
	return rep, nil
}

// hkParts gathers the visible parts the hooks deform, leaving out the controllers' own meshes, and reads each hook's group weights.
func hkParts(b *scenemodel.Built, hooks []*hkHook, object *scene3d.Node, groups map[string]scenecore5.MaskSpec, rep *HookReport) ([]*hkPart, error) {
	bounds, _ := scenemesh.RestWorldBounds(b)
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	joints := map[*scenemodel.Skin]map[string]int{}
	var parts []*hkPart
	for _, dp := range scenecore5.VisibleDrawableParts(b) {
		d := dp.D
		if object != nil && !scenevertex.VwUnder(d.Node, object) {
			continue
		}
		under := false
		for _, h := range hooks {
			under = under || scenevertex.VwUnder(d.Node, h.node)
		}
		if under {
			continue
		}
		p := &d.Parts[dp.Pi]
		n := len(p.Mesh.Positions)
		if n == 0 {
			continue
		}
		hp := &hkPart{d: d, pi: dp.Pi, skinned: scenecore2.PartSkinned(d, p) && scenecore2.SkinLengthsMatch(p), co: make([][3]float64, n), restN: p.Mesh.Normals}
		mf := scenecore5.RestVertexMatrices(d, p, jms)
		count := 1
		if hp.skinned {
			count = n
		}
		for v := range count {
			r := hkFromMat4(mf(v))
			inv, ok := r.Inverse()
			if !ok {
				return nil, fmt.Errorf("part %d of %s: vertex %d has a singular rest matrix", dp.Pi, scenecore3.DrawableLabel(d), v)
			}
			hp.rest = append(hp.rest, r)
			hp.restInv = append(hp.restInv, inv)
		}
		vp := &vwPart{d: d, pi: dp.Pi, wpos: make([]math3d.Vec3, n)}
		for v, pos := range p.Mesh.Positions {
			hp.co[v] = scenesurfacedeform.SdefVec(pos)
			r, _ := hp.restAt(v)
			vp.wpos[v] = scenesurfacedeform.SdefF32(r.Apply(hp.co[v]))
		}
		if hp.skinned {
			if joints[d.Skin] == nil {
				joints[d.Skin] = scenevertex.VwJointIndex(d.Skin)
			}
			vp.joint = joints[d.Skin]
		}
		for hi, h := range hooks {
			w := make([]float64, n)
			s := h.spec.strength()
			if h.grp.Set() {
				vals, mem, err := vp.Read(h.grp, groups, bounds)
				if err != nil {
					return nil, fmt.Errorf("hook %s: %w", h.spec.Node, err)
				}
				for v := range n {
					if mem[v] {
						w[v] = min(max(vals[v], 0), 1) * s
					}
				}
			} else {
				for v := range n {
					w[v] = s
				}
			}
			for v := range n {
				if w[v] > 0 {
					rep.Hooks[hi].Weighted++
				}
			}
			hp.weights = append(hp.weights, w)
		}
		rep.Vertices += n
		parts = append(parts, hp)
	}
	if len(parts) == 0 {
		return nil, errors.New("no visible mesh to deform outside the controllers")
	}
	return parts, nil
}

// hkDeform returns p's vertices after the hooks, each moving by its world deformation ds[i] (skipped where moving[i] is false), in the part's own space. meshW gives the part's current world matrix for a rigid part; nil keeps it at rest.
func hkDeform(p *hkPart, hooks []*hkHook, ds []hkAffine, moving []bool, meshW *hkAffine) [][3]float64 {
	out := slices.Clone(p.co)
	var curInv hkAffine
	moved := meshW != nil && !p.skinned
	if moved {
		curInv, _ = meshW.Inverse()
	}
	for hi, h := range hooks {
		if !moving[hi] {
			continue
		}
		hookAt := func(v int) (hkAffine, [3]float64) {
			r, rInv := p.restAt(v)
			back := rInv
			if moved {
				back = curInv
			}
			return back.Mul(ds[hi]).Mul(r), rInv.Apply(h.center)
		}
		var hRigid hkAffine
		var cRigid [3]float64
		if !p.skinned {
			hRigid, cRigid = hookAt(0)
		}
		for v := range out {
			w := p.weights[hi][v]
			if w <= 0 {
				continue
			}
			hm, c := hRigid, cRigid
			if p.skinned {
				hm, c = hookAt(v)
			}
			r, _ := p.restAt(v)
			co := out[v]
			var dist float64
			if h.uniform {
				dist = scenesculpt.Norm3(scenecore3.Sub3(r.Apply(co), h.center))
			} else {
				dist = scenesculpt.Norm3(scenecore3.Sub3(co, c))
			}
			f := w * HookFalloffWeight(h.falloff, dist, h.radius)
			if f == 0 {
				continue
			}
			to := hm.Apply(co)
			out[v] = scenecore1.Add3(co, scenesculpt.Scale3(scenecore3.Sub3(to, co), f))
		}
	}
	return out
}

// hkNormals recomputes p's normals on positions pos.
func hkNormals(p *hkPart, pos [][3]float64) []math3d.Vec3 {
	mesh := p.d.Parts[p.pi].Mesh
	m := render3d.Mesh{Positions: make([]math3d.Vec3, len(pos)), Indices: mesh.Indices, Normals: mesh.Normals}
	for v := range pos {
		m.Positions[v] = scenesurfacedeform.SdefF32(pos[v])
	}
	scenescatter.RecomputePivotNormals(&m)
	return m.Normals
}

// hkNormalDelta is the change of p's recomputed normals from its rest to def, nil when p has no normals.
func hkNormalDelta(p *hkPart, def [][3]float64) []math3d.Vec3 {
	if len(p.restN) != len(p.co) {
		return nil
	}
	a, c := hkNormals(p, p.co), hkNormals(p, def)
	out := make([]math3d.Vec3, len(a))
	for v := range a {
		out[v] = c[v].Sub(a[v])
	}
	return out
}

// hkWorldDisp is the world length of vertex v's move from its rest position to q.
func hkWorldDisp(p *hkPart, v int, q [3]float64) float64 {
	r, _ := p.restAt(v)
	return scenesculpt.Norm3(scenesurfacedeform.SdefMulVec(r.m, scenecore3.Sub3(q, p.co[v])))
}

func hkApplyStatic(p *hkPart, def [][3]float64, rep *HookReport) {
	moved := 0
	for v := range def {
		if def[v] != p.co[v] {
			moved++
			rep.MaxDisplacement = max(rep.MaxDisplacement, hkWorldDisp(p, v, def[v]))
		}
	}
	if moved == 0 {
		return
	}
	rep.Moved += moved
	part := &p.d.Parts[p.pi]
	dn := hkNormalDelta(p, def)
	part.Mesh.Positions = make([]math3d.Vec3, len(def))
	for v := range def {
		part.Mesh.Positions[v] = scenesurfacedeform.SdefF32(def[v])
	}
	if dn != nil {
		ns := make([]math3d.Vec3, len(dn))
		for v := range dn {
			n := p.restN[v].Add(dn[v])
			if n.LenSq() > 1e-12 {
				n = n.Norm()
			}
			ns[v] = n
		}
		part.Mesh.Normals = ns
	}
}

// clipFrameDeform deforms part p, whose current world matrix is cur, with the scene posed at one frame of a clip, returning its vertices in the part's own space.
type clipFrameDeform func(p *hkPart, cur hkAffine) [][3]float64

// clipBake is the outcome of bakeClipMorphs.
type clipBake struct {
	frames, morphs, moved int
	maxDisplacement       float64
	warnings              []string
	animations            []scenemodel.GLBAnimation
}

// bakeClipMorphs resamples clip at fps and its own key times, poses the scene at each time, asks frame for that frame's deformer, writes one morph target per frame named <clip>_<tag>_<frame> onto every drawable it moves, and returns the model's clips with the baked one playing them.
func bakeClipMorphs(b *scenemodel.Built, parts []*hkPart, clip string, fps int, tag string, frame func() (clipFrameDeform, error)) (clipBake, error) {
	var rep clipBake
	if fps <= 0 {
		return rep, fmt.Errorf("fps must be positive, got %d", fps)
	}
	clip = scenecore3.ResolveClip(b, clip)
	m, a, ok := scenecore3.FindModelClip(b, clip)
	if !ok {
		return rep, fmt.Errorf("the model has no embedded clip %q", clip)
	}
	dur, _ := scenecore5.GLTFClipDuration(b, clip)
	set := map[float32]bool{}
	for k := 0; float64(k)/float64(fps) < dur-1e-9; k++ {
		set[float32(float64(k)/float64(fps))] = true
	}
	set[float32(dur)] = true
	for ci := range a.Channels {
		for _, t := range a.Channels[ci].Times {
			if !math.IsNaN(float64(t)) && t >= 0 && float64(t) <= dur {
				set[t] = true
			}
		}
	}
	times := make([]float32, 0, len(set))
	for t := range set {
		times = append(times, t)
	}
	slices.Sort(times)
	frames := len(times)

	for _, p := range parts {
		if p.skinned {
			rep.warnings = append(rep.warnings, "the mesh is skinned: its frame morph targets add to its own skinning and its skeleton's motion is not followed")
			break
		}
	}

	restore := scenecore5.SnapshotNodeLocals(b)
	defer restore()
	anim, err := hkResample(m, a, clip, times)
	if err != nil {
		return rep, err
	}
	// outs[f][part] holds the per-vertex morph of frame f.
	outs := make([][][]scenesurfacedeform.SdefMorphOut, frames)
	maxPart := make([]float64, len(parts))
	for f, t := range times {
		if _, err := scenecore5.PoseGLTFClip(b, clip, float64(t)); err != nil {
			return rep, err
		}
		deform, err := frame()
		if err != nil {
			return rep, err
		}
		outs[f] = make([][]scenesurfacedeform.SdefMorphOut, len(parts))
		for pi, p := range parts {
			def := deform(p, hkFromMat4(p.d.Node.WorldMatrix()))
			o := make([]scenesurfacedeform.SdefMorphOut, len(def))
			for v := range def {
				o[v].Pos = scenesurfacedeform.SdefF32(scenecore3.Sub3(def[v], p.co[v]))
				o[v].World = hkWorldDisp(p, v, def[v])
				maxPart[pi] = max(maxPart[pi], o[v].World)
			}
			if dn := hkNormalDelta(p, def); dn != nil {
				for v := range dn {
					o[v].Nrm = dn[v]
				}
			}
			outs[f][pi] = o
		}
	}
	restore()

	// Only drawables with a part that moves in some frame get morph targets.
	moves := map[*scenemodel.Drawable]bool{}
	for pi, p := range parts {
		if maxPart[pi] > 1e-9 {
			moves[p.d] = true
		}
	}
	var verts []scenesurfacedeform.SdefVertex
	var keep []int
	for pi, p := range parts {
		if !moves[p.d] {
			continue
		}
		keep = append(keep, pi)
		for v := range p.co {
			verts = append(verts, scenesurfacedeform.SdefVertex{D: p.d, Pi: p.pi, Vi: v, HasN: len(p.restN) == len(p.co)})
		}
	}
	var drawables []*scenemodel.Drawable
	for _, pi := range keep {
		if d := parts[pi].d; !slices.Contains(drawables, d) {
			drawables = append(drawables, d)
		}
	}
	for _, mc := range func() []scenefbx.ModelClip { c, _ := scenefbx.ModelClips(b, 30); return c }() {
		if mc.Animation.Name != clip {
			continue
		}
		for _, ch := range mc.Animation.Channels {
			if ch.Path != scenemodel.GLBPathWeights {
				continue
			}
			for _, d := range drawables {
				if ch.Node == d.Node {
					return rep, fmt.Errorf("clip %q already animates the morph weights of %s", clip, scenecore3.DrawableLabel(d))
				}
			}
		}
	}
	prevLen := map[*scenemodel.Drawable]int{}
	for _, d := range drawables {
		prevLen[d] = len(d.MorphWeights())
	}
	if len(verts) > 0 {
		names := make([]string, frames)
		targets := make([][]scenesurfacedeform.SdefMorphOut, frames)
		for f := range frames {
			names[f] = fmt.Sprintf("%s_%s_%03d", clip, tag, f)
			for _, pi := range keep {
				targets[f] = append(targets[f], outs[f][pi]...)
			}
		}
		morphs, maxD, err := scenesurfacedeform.SdefWriteMorphs(b, verts, names, targets)
		if err != nil {
			return rep, err
		}
		rep.morphs = len(morphs)
		rep.maxDisplacement = maxD
		for _, pi := range keep {
			moved := 0
			for v := range parts[pi].co {
				for f := range frames {
					if outs[f][pi][v].World > 1e-9 {
						moved++
						break
					}
				}
			}
			rep.moved += moved
		}
	} else {
		rep.warnings = append(rep.warnings, fmt.Sprintf("clip %q moves no %sed vertex", clip, tag))
	}
	rep.frames = frames

	for _, d := range drawables {
		base := d.MorphWeights()
		start := len(base) - frames
		ch := scenemodel.GLBChannel{Node: d.Node, NodeName: d.Node.Name, Path: scenemodel.GLBPathWeights, Weights: make([][]float32, frames)}
		for f := range frames {
			w := slices.Clone(base)
			w[start+f] = 1
			ch.Weights[f] = w
		}
		anim.Channels = append(anim.Channels, ch)
	}
	clips, _ := scenefbx.ModelClips(b, 30)
	for _, mc := range clips {
		if mc.Animation.Name == clip {
			// The baked clip keeps the source clip's time base, so its events stay where they were.
			anim.Events = mc.Animation.Events
			rep.animations = append(rep.animations, anim)
			continue
		}
		// Other clips' weights of the drawables that gained morph targets keep the new ones at 0.
		for ci := range mc.Animation.Channels {
			ch := &mc.Animation.Channels[ci]
			if ch.Path != scenemodel.GLBPathWeights {
				continue
			}
			for _, d := range drawables {
				if ch.Node != d.Node {
					continue
				}
				for k := range ch.Weights {
					ch.Weights[k] = append(ch.Weights[k], make([]float32, len(d.MorphWeights())-prevLen[d])...)
				}
			}
		}
		rep.animations = append(rep.animations, mc.Animation)
	}
	return rep, nil
}

// hkResample samples the translation, rotation, scale and weights channels of a on model m's nodes at times.
func hkResample(m *scenemodel.Model, a *gltf.Animation, name string, times []float32) (scenemodel.GLBAnimation, error) {
	type key struct {
		node int
		path gltf.TargetPath
	}
	anim := scenemodel.GLBAnimation{Name: name, Times: times}
	seen := map[key]bool{}
	for ci := range a.Channels {
		ch := &a.Channels[ci]
		switch ch.Path {
		case gltf.PathTranslation, gltf.PathRotation, gltf.PathScale, gltf.PathWeights:
		default:
			continue
		}
		if ch.TargetNode < 0 || ch.TargetNode >= len(m.Nodes) || m.Nodes[ch.TargetNode] == nil || len(ch.Times) == 0 {
			continue
		}
		k := key{ch.TargetNode, ch.Path}
		if seen[k] {
			continue
		}
		seen[k] = true
		gc := scenemodel.GLBChannel{Node: m.Nodes[ch.TargetNode]}
		switch ch.Path {
		case gltf.PathTranslation:
			gc.Path = scenemodel.GLBPathTranslation
			gc.Translations = make([]math3d.Vec3, len(times))
		case gltf.PathRotation:
			gc.Path = scenemodel.GLBPathRotation
			gc.Rotations = make([]math3d.Quat, len(times))
		case gltf.PathScale:
			gc.Path = scenemodel.GLBPathScale
			gc.Scales = make([]math3d.Vec3, len(times))
		case gltf.PathWeights:
			gc.Path = scenemodel.GLBPathWeights
			gc.Weights = make([][]float32, len(times))
		}
		for i, t := range times {
			s := ch.Sample(t)
			switch ch.Path {
			case gltf.PathTranslation:
				gc.Translations[i] = s.Translation
			case gltf.PathRotation:
				q := s.Rotation.Norm()
				if i > 0 && gc.Rotations[i-1].Dot(q) < 0 {
					q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
				}
				gc.Rotations[i] = q
			case gltf.PathScale:
				gc.Scales[i] = s.Scale
			case gltf.PathWeights:
				gc.Weights[i] = slices.Clone(s.Weights)
			}
		}
		anim.Channels = append(anim.Channels, gc)
	}
	if len(anim.Channels) == 0 {
		return anim, fmt.Errorf("clip %q has no node channels", name)
	}
	return anim, nil
}
