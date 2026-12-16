package scene

import (
	"errors"
	"fmt"
	"math"
	"path"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// VertexBakeType is what BakeVertexLightingGLB bakes, after Blender Cycles' bake types.
type VertexBakeType string

const (
	VertexBakeCombined VertexBakeType = "combined"
	VertexBakeDiffuse  VertexBakeType = "diffuse"
	VertexBakeDirect   VertexBakeType = "direct"
	VertexBakeIndirect VertexBakeType = "indirect"
	VertexBakeAO       VertexBakeType = "ao"
	VertexBakeShadow   VertexBakeType = "shadow"
)

// ParseVertexBakeType parses a vertex lighting bake type.
func ParseVertexBakeType(s string) (VertexBakeType, error) {
	switch t := VertexBakeType(strings.ToLower(strings.TrimSpace(s))); t {
	case VertexBakeCombined, VertexBakeDiffuse, VertexBakeDirect, VertexBakeIndirect, VertexBakeAO, VertexBakeShadow:
		return t, nil
	}
	return "", fmt.Errorf("unknown type %q (want combined, diffuse, direct, indirect, ao or shadow)", s)
}

// lit reports whether t bakes light (as opposed to the AO and shadow masks).
func (t VertexBakeType) lit() bool {
	return t != VertexBakeAO && t != VertexBakeShadow
}

// VertexBakeMode is how a vertex lighting bake combines with the COLOR_0 a part already has.
type VertexBakeMode string

const (
	VertexBakeReplace  VertexBakeMode = "replace"
	VertexBakeMultiply VertexBakeMode = "multiply"
	VertexBakeAdd      VertexBakeMode = "add"
)

// ParseVertexBakeMode parses a vertex lighting bake combine mode.
func ParseVertexBakeMode(s string) (VertexBakeMode, error) {
	switch m := VertexBakeMode(strings.ToLower(strings.TrimSpace(s))); m {
	case VertexBakeReplace, VertexBakeMultiply, VertexBakeAdd:
		return m, nil
	}
	return "", fmt.Errorf("unknown mode %q (want replace, multiply or add)", s)
}

// Defaults and limits of BakeVertexLightingGLB.
const (
	DefaultVertexBakeSamples = 64
	MaxVertexBakeSamples     = 4096
	DefaultVertexBakeBounces = 2
	MaxVertexBakeBounces     = 16
	// MaxVertexBakeVertices caps the vertices -subdivide-max-edge may grow the baked parts to.
	MaxVertexBakeVertices = 4 << 20

	vbkRayEps        = 1e-3
	vbkRayTMin       = 1e-4
	vbkMaxSubdivPass = 24
)

// VertexBakeOptions configures BakeVertexLightingGLB.
type VertexBakeOptions struct {
	Type    VertexBakeType
	Samples int
	// Bounces is the number of diffuse bounces indirect light takes before it reaches a vertex.
	Bounces int
	// Distance is the AO ray length; 0 uses a quarter of the scene's bounding diagonal.
	Distance float64
	// Objects and Exclude are path.Match patterns over object IDs choosing the baked objects; every visible object still shadows and bounces light.
	Objects, Exclude []string
	Mode             VertexBakeMode
	// Albedo multiplies the diffuse, direct and indirect passes by the surface's diffuse albedo, as Cycles' Color toggle does; combined always includes it.
	Albedo bool
	// Attr, when set, writes the bake as this FLOAT VEC4 vertex attribute (COLOR_1 and up, or a name with a leading underscore) and keeps COLOR_0.
	Attr string
	// SubdivideMaxEdge, when above 0, first splits every edge of the baked parts longer than this in world units.
	SubdivideMaxEdge float64
	Seed             int64
}

// DefaultVertexBakeOptions returns the defaults of kiln vbake.
func DefaultVertexBakeOptions() VertexBakeOptions {
	return VertexBakeOptions{Type: VertexBakeCombined, Samples: DefaultVertexBakeSamples, Bounces: DefaultVertexBakeBounces, Mode: VertexBakeReplace, Seed: 1}
}

func (o *VertexBakeOptions) validate() error {
	if _, err := ParseVertexBakeType(string(o.Type)); err != nil {
		return err
	}
	if _, err := ParseVertexBakeMode(string(o.Mode)); err != nil {
		return err
	}
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	switch {
	case o.Samples < 1 || o.Samples > MaxVertexBakeSamples:
		return fmt.Errorf("samples must be between 1 and %d, got %d", MaxVertexBakeSamples, o.Samples)
	case o.Bounces < 0 || o.Bounces > MaxVertexBakeBounces:
		return fmt.Errorf("bounces must be between 0 and %d, got %d", MaxVertexBakeBounces, o.Bounces)
	case !finite(o.Distance) || o.Distance < 0:
		return fmt.Errorf("distance must be a non-negative number, got %v", o.Distance)
	case !finite(o.SubdivideMaxEdge) || o.SubdivideMaxEdge < 0:
		return fmt.Errorf("subdivide max edge must be a non-negative number, got %v", o.SubdivideMaxEdge)
	}
	if o.Attr != "" {
		if err := ValidateVertexColorAttribute(o.Attr); err != nil {
			return err
		}
		if o.Mode != VertexBakeReplace {
			return fmt.Errorf("mode %s combines with COLOR_0 and cannot be used with a named attribute", o.Mode)
		}
	}
	for _, p := range append(append([]string{}, o.Objects...), o.Exclude...) {
		if _, err := path.Match(p, ""); err != nil {
			return fmt.Errorf("object pattern %q: %w", p, err)
		}
	}
	return nil
}

// ValidateVertexColorAttribute checks that name can carry a baked color besides COLOR_0: a further glTF COLOR_n set or an application-specific attribute, which glTF requires to start with an underscore.
func ValidateVertexColorAttribute(name string) error {
	if rest, ok := strings.CutPrefix(name, "COLOR_"); ok {
		if n, err := strconv.Atoi(rest); err == nil && n >= 1 && strconv.Itoa(n) == rest {
			return nil
		}
		return fmt.Errorf("attribute %q: COLOR_0 is the default target, name another set as COLOR_1, COLOR_2 and so on", name)
	}
	if !strings.HasPrefix(name, "_") || len(name) < 2 {
		return fmt.Errorf("attribute %q must be COLOR_<n> or start with an underscore, as glTF requires of application-specific attributes", name)
	}
	return nil
}

// VertexBakeReport summarizes a vertex lighting bake. Value statistics are the luminance of the baked values before they combine with existing colors and clamp to [0, 1].
type VertexBakeReport struct {
	Type              string  `json:"type"`
	Mode              string  `json:"mode"`
	Attr              string  `json:"attr,omitempty"`
	Objects           int     `json:"objects"`
	Parts             int     `json:"parts"`
	Vertices          int     `json:"vertices"`
	SubdividedParts   int     `json:"subdividedParts,omitempty"`
	AddedVertices     int     `json:"addedVertices,omitempty"`
	UnsubdividedParts int     `json:"unsubdividedParts,omitempty"`
	SceneTriangles    int     `json:"sceneTriangles"`
	Lights            int     `json:"lights"`
	AreaLights        int     `json:"ignoredAreaLights,omitempty"`
	Samples           int     `json:"samples,omitempty"`
	Bounces           int     `json:"bounces,omitempty"`
	Distance          float64 `json:"distance,omitempty"`
	Albedo            bool    `json:"albedo,omitempty"`
	MinValue          float64 `json:"minValue"`
	MeanValue         float64 `json:"meanValue"`
	MaxValue          float64 `json:"maxValue"`
	ClippedVertices   int     `json:"clippedVertices,omitempty"`
	Primitives        int     `json:"primitives,omitempty"`
	Unmatched         int     `json:"unmatched,omitempty"`
}

type vbkTarget struct {
	d       *scenemodel.Drawable
	pi      int
	wPos    [][3]float64
	wNorm   [][3]float64
	albedo  [][3]float64
	emitted [3]float64
	out     [][3]float64
}

// BakeVertexLightingGLB bakes the lighting of b's lights and sky into per-vertex colors of the chosen objects, as Blender Cycles bakes to a color attribute, and returns b exported as a GLB. Lit types store outgoing diffuse radiance in Kiln's units, the irradiance over pi that the rasterizer multiplies a diffuse albedo by, so a white surface facing a directional light of intensity 1 bakes to 1/pi; direct holds the lights, the sky (or ambient light where there is no sky) and emissive surfaces a vertex sees, and indirect the light that reaches it off other surfaces. Values are linear and clamped to [0, 1]. Materials are left as they are: glTF and NSGo multiply the base color by COLOR_0. It changes b's parts.
func BakeVertexLightingGLB(b *scenemodel.Built, opts VertexBakeOptions) ([]byte, VertexBakeReport, error) {
	rep := VertexBakeReport{Type: string(opts.Type), Mode: string(opts.Mode), Attr: opts.Attr}
	if b == nil {
		return nil, rep, errors.New("vbake: nil built scene")
	}
	if err := opts.validate(); err != nil {
		return nil, rep, fmt.Errorf("vbake: %w", err)
	}

	targets, objects, err := vbkSelectTargets(b, opts.Objects, opts.Exclude)
	if err != nil {
		return nil, rep, fmt.Errorf("vbake: %w", err)
	}
	rep.Objects = objects
	rep.Parts = len(targets)

	// Each baked part gets a MeshID of its own, so the exporter neither shares its vertex data with an instance lit differently nor with the unsplit mesh of an instance left out.
	nextID := uint32(0)
	for _, d := range b.Drawables {
		if d != nil {
			for _, p := range d.Parts {
				nextID = max(nextID, p.MeshID)
			}
		}
	}
	totalVerts := 0
	for i := range targets {
		t := &targets[i]
		p := &t.d.Parts[t.pi]
		if opts.SubdivideMaxEdge > 0 {
			if p.Skin != nil || len(t.d.MorphTargets(t.pi)) > 0 {
				rep.UnsubdividedParts++
			} else {
				world := t.d.Node.WorldMatrix()
				m, vc, added, err := vbkSubdivide(p.Mesh, p.VertexColors, world, opts.SubdivideMaxEdge, MaxVertexBakeVertices-totalVerts)
				if err != nil {
					return nil, rep, fmt.Errorf("vbake: object %q: %w", t.d.Object, err)
				}
				if added > 0 {
					p.Mesh, p.VertexColors = m, vc
					rep.SubdividedParts++
					rep.AddedVertices += added
				}
			}
		}
		nextID++
		p.MeshID = nextID
		totalVerts += len(p.Mesh.Positions)
	}

	tris, meta, lo, hi := extractProbeGeometry(b)
	if len(tris) == 0 {
		return nil, rep, errors.New("vbake: the scene has no visible triangles")
	}
	rep.SceneTriangles = len(tris)
	ctx := &vbkContext{
		bvh:     newSurfaceBVH(tris),
		meta:    meta,
		lights:  extractProbeLights(b, nil),
		sky:     buildProbeSkySampler(b, nil),
		typ:     opts.Type,
		samples: opts.Samples,
		bounces: opts.Bounces,
	}
	rep.Lights = len(ctx.lights.dirs) + len(ctx.lights.points) + len(ctx.lights.spots)
	if _, local := b.SceneLights(); len(local) > 0 {
		for _, l := range local {
			if l.Kind == render3d.ClusterLightArea {
				rep.AreaLights++
			}
		}
	}
	if opts.Type == VertexBakeAO {
		ctx.aoDist = opts.Distance
		if ctx.aoDist == 0 {
			ctx.aoDist = 0.25 * math.Sqrt(dot3(sub3(hi, lo), sub3(hi, lo)))
		}
		rep.Distance = round6(ctx.aoDist)
	}
	if opts.Type.lit() {
		rep.Samples = opts.Samples
		if opts.Type != VertexBakeDirect {
			rep.Bounces = opts.Bounces
		}
	} else if opts.Type == VertexBakeAO {
		rep.Samples = opts.Samples
	}
	useAlbedo := opts.Type == VertexBakeCombined || (opts.Albedo && opts.Type.lit())
	rep.Albedo = useAlbedo

	// Flatten every baked vertex into one list so workers split the work evenly and each vertex draws its own seeded samples.
	type ref struct{ t, v int }
	var refs []ref
	for i := range targets {
		t := &targets[i]
		vbkPrepareTarget(t, useAlbedo)
		for v := range t.wPos {
			refs = append(refs, ref{i, v})
		}
	}
	rep.Vertices = len(refs)
	if len(refs) == 0 {
		return nil, rep, errors.New("vbake: the chosen objects have no vertices")
	}
	parallelProbes(len(refs), func(start, end int) {
		for k := start; k < end; k++ {
			r := refs[k]
			t := &targets[r.t]
			pos, nrm := t.wPos[r.v], t.wNorm[r.v]
			rng := newVbkRNG(opts.Seed, pos, nrm)
			c := ctx.vertex(pos, nrm, &rng)
			if useAlbedo {
				a := t.albedo[r.v]
				c = [3]float64{c[0] * a[0], c[1] * a[1], c[2] * a[2]}
			}
			if opts.Type == VertexBakeCombined {
				c = add3(c, t.emitted)
			}
			t.out[r.v] = c
		}
	})

	rep.MinValue, rep.MaxValue = math.Inf(1), math.Inf(-1)
	sum := 0.0
	for _, r := range refs {
		c := targets[r.t].out[r.v]
		l := 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
		rep.MinValue, rep.MaxValue = min(rep.MinValue, l), max(rep.MaxValue, l)
		sum += l
	}
	rep.MeanValue = round6(sum / float64(len(refs)))
	rep.MinValue, rep.MaxValue = round6(rep.MinValue), round6(rep.MaxValue)

	var lookup *vbkLookup
	if opts.Attr == "" {
		for i := range targets {
			rep.ClippedVertices += vbkWriteColors(&targets[i], opts.Mode)
		}
	} else {
		diagLen := math.Sqrt(dot3(sub3(hi, lo), sub3(hi, lo)))
		lookup = newVbkLookup(1e-5*diagLen + 1e-6)
		for i := range targets {
			t := &targets[i]
			for v := range t.wPos {
				c := t.out[v]
				cl := [3]float64{clampF64(c[0], 0, 1), clampF64(c[1], 0, 1), clampF64(c[2], 0, 1)}
				if cl != c {
					rep.ClippedVertices++
				}
				lookup.add(t.wPos[v], t.wNorm[v], cl)
			}
		}
	}

	var anims []scenemodel.GLBAnimation
	clips, _ := ModelClips(b, 30)
	for _, mc := range clips {
		anims = append(anims, mc.Animation)
	}
	data, _, err := ExportGLB(b, anims)
	if err != nil {
		return nil, rep, fmt.Errorf("vbake: export: %w", err)
	}
	if lookup != nil {
		data, rep.Primitives, err = SetVertexVec4AttributeGLB(data, opts.Attr, func(pos, nrm [3]float64, hasNrm bool) [4]float32 {
			c, ok := lookup.find(pos, nrm, hasNrm)
			if !ok {
				rep.Unmatched++
				return [4]float32{0, 0, 0, 1}
			}
			return [4]float32{float32(c[0]), float32(c[1]), float32(c[2]), 1}
		})
		if err != nil {
			return nil, rep, fmt.Errorf("vbake: attribute %s: %w", opts.Attr, err)
		}
	}
	return data, rep, nil
}

// vbkSelectTargets returns the visible parts of the objects that match objects (all when empty) and none of exclude, and how many drawables they belong to. A pattern in objects that matches no object is an error, so a typo does not silently bake nothing.
func vbkSelectTargets(b *scenemodel.Built, objects, exclude []string) ([]vbkTarget, int, error) {
	matchAny := func(pats []string, id string) bool {
		for _, p := range pats {
			if ok, _ := path.Match(p, id); ok {
				return true
			}
		}
		return false
	}
	used := make([]bool, len(objects))
	var out []vbkTarget
	drawables := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) || len(d.Parts) == 0 {
			continue
		}
		if len(objects) > 0 {
			hit := false
			for i, p := range objects {
				if ok, _ := path.Match(p, d.Object); ok {
					used[i], hit = true, true
				}
			}
			if !hit {
				continue
			}
		}
		if matchAny(exclude, d.Object) {
			continue
		}
		drawables++
		for pi := range d.Parts {
			out = append(out, vbkTarget{d: d, pi: pi})
		}
	}
	for i, u := range used {
		if !u {
			return nil, 0, fmt.Errorf("no visible object matches %q", objects[i])
		}
	}
	if len(out) == 0 {
		return nil, 0, errors.New("every visible object is excluded")
	}
	return out, drawables, nil
}

// vbkPrepareTarget fills t's world positions and normals as the part is drawn in its current pose and, when wantAlbedo, its per-vertex diffuse albedo: the base color times one minus metallic, times the base color texture at the vertex's UV.
func vbkPrepareTarget(t *vbkTarget, wantAlbedo bool) {
	p := &t.d.Parts[t.pi]
	m, world := t.d.PosedMesh(t.pi)
	n := len(m.Positions)
	t.wPos = make([][3]float64, n)
	for i, pos := range m.Positions {
		w := world.TransformPoint(pos)
		t.wPos[i] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
	}
	m3 := world.Mat3()
	normalMat := m3
	if inv, ok := m3.Inverse(); ok {
		normalMat = inv.Transpose()
	}
	t.wNorm = computeWorldNormals(&m, t.wPos, normalMat, mat3Det(world) < 0)
	t.out = make([][3]float64, n)
	mat := &p.Material
	t.emitted = [3]float64{max(0, float64(mat.Emissive.X)), max(0, float64(mat.Emissive.Y)), max(0, float64(mat.Emissive.Z))}
	if !wantAlbedo {
		return
	}
	k := 1 - clampF64(float64(mat.Metallic), 0, 1)
	base := [3]float64{max(0, float64(mat.BaseColor.X)) * k, max(0, float64(mat.BaseColor.Y)) * k, max(0, float64(mat.BaseColor.Z)) * k}
	var tex *bakeTex
	if mat.BaseColorTexture != nil && len(m.UVs) == n {
		if bt, err := newBakeTex(mat.BaseColorTexture); err == nil {
			tex = bt
		}
	}
	uvt := mat.UVTransform.Normalized()
	t.albedo = make([][3]float64, n)
	for i := range n {
		a := base
		if tex != nil {
			u := float64(m.UVs[i].X)*float64(uvt.Scale[0]) + float64(uvt.Offset[0])
			v := float64(m.UVs[i].Y)*float64(uvt.Scale[1]) + float64(uvt.Offset[1])
			s := tex.sampleBilinear(u, v, true)
			a = [3]float64{a[0] * s[0], a[1] * s[1], a[2] * s[2]}
		}
		t.albedo[i] = a
	}
}

type vbkContext struct {
	bvh     *surfaceBVH
	meta    []probeTri
	lights  probeLightSet
	sky     func([3]float64) [3]float64
	typ     VertexBakeType
	samples int
	bounces int
	aoDist  float64
}

// vertex bakes the vertex at pos with unit normal nrm; AO and shadow return their mask in all three channels.
func (c *vbkContext) vertex(pos, nrm [3]float64, rng *vbkRNG) [3]float64 {
	switch c.typ {
	case VertexBakeAO:
		v := c.ao(pos, nrm, rng)
		return [3]float64{v, v, v}
	case VertexBakeShadow:
		v := c.shadow(pos, nrm)
		return [3]float64{v, v, v}
	}
	wantDirect := c.typ != VertexBakeIndirect
	wantIndirect := c.typ != VertexBakeDirect && c.bounces > 0
	var direct [3]float64
	if wantDirect {
		direct = scale3(evalDirectIrradiance(pos, nrm, -1, c.bvh, c.lights), 1/math.Pi)
	}
	o := add3(pos, scale3(nrm, vbkRayEps))
	var dsum, isum [3]float64
	for range c.samples {
		dir := vbkCosineDir(nrm, rng)
		ti, t, hit := c.bvh.closestHit(o, dir, vbkRayTMin, math.Inf(1), -1)
		if !hit {
			if wantDirect {
				dsum = add3(dsum, c.sky(dir))
			}
			continue
		}
		tri := &c.meta[ti]
		if tri.unlit {
			if wantDirect {
				dsum = add3(dsum, tri.baseColor)
			}
			continue
		}
		if wantDirect {
			dsum = add3(dsum, tri.emissive)
		}
		if wantIndirect {
			hp := add3(o, scale3(dir, t))
			in := c.incoming(hp, vbkFacing(tri.normal, dir), ti, c.bounces-1, rng)
			isum = add3(isum, [3]float64{tri.albedo[0] * in[0], tri.albedo[1] * in[1], tri.albedo[2] * in[2]})
		}
	}
	inv := 1 / float64(c.samples)
	return add3(add3(direct, scale3(dsum, inv)), scale3(isum, inv))
}

// incoming estimates, with one path, the radiance a Lambertian surface at x with normal n on triangle tri gathers, divided by its albedo: its lights over pi plus what one cosine-sampled ray brings back, which reflects further only while bounces remain.
func (c *vbkContext) incoming(x, n [3]float64, tri int32, bounces int, rng *vbkRNG) [3]float64 {
	l := scale3(evalDirectIrradiance(x, n, tri, c.bvh, c.lights), 1/math.Pi)
	dir := vbkCosineDir(n, rng)
	o := add3(x, scale3(n, vbkRayEps))
	ti, t, hit := c.bvh.closestHit(o, dir, vbkRayTMin, math.Inf(1), tri)
	if !hit {
		return add3(l, c.sky(dir))
	}
	h := &c.meta[ti]
	if h.unlit {
		return add3(l, h.baseColor)
	}
	l = add3(l, h.emissive)
	if bounces > 0 {
		in := c.incoming(add3(o, scale3(dir, t)), vbkFacing(h.normal, dir), ti, bounces-1, rng)
		l = add3(l, [3]float64{h.albedo[0] * in[0], h.albedo[1] * in[1], h.albedo[2] * in[2]})
	}
	return l
}

// ao is the share of cosine-weighted rays that leave pos without hitting anything within the AO distance.
func (c *vbkContext) ao(pos, nrm [3]float64, rng *vbkRNG) float64 {
	o := add3(pos, scale3(nrm, vbkRayEps))
	open := 0
	for range c.samples {
		if !c.bvh.anyHit(o, vbkCosineDir(nrm, rng), vbkRayTMin, c.aoDist, -1) {
			open++
		}
	}
	return float64(open) / float64(c.samples)
}

// shadow is the share of the lights' strength that reaches pos unblocked, each light weighted by the luminance of its color, intensity, falloff and cone at pos; a light behind the surface counts as blocked, and with no light reaching pos at all the vertex is lit.
func (c *vbkContext) shadow(pos, nrm [3]float64) float64 {
	o := add3(pos, scale3(nrm, vbkRayEps))
	lum := func(col [3]float64) float64 { return 0.2126*col[0] + 0.7152*col[1] + 0.0722*col[2] }
	var lit, total float64
	try := func(w float64, dir [3]float64, maxT float64) {
		if w <= 0 {
			return
		}
		total += w
		if dot3(nrm, dir) > 0 && !c.bvh.anyHit(o, dir, vbkRayTMin, maxT, -1) {
			lit += w
		}
	}
	for _, dl := range c.lights.dirs {
		try(lum(dl.color), dl.toLight, math.Inf(1))
	}
	local := func(lp, col [3]float64, rng float64, axis [3]float64, innerCos, outerCos float64, spot bool) {
		toL := sub3(lp, pos)
		d2 := dot3(toL, toL)
		if d2 < 1e-12 {
			return
		}
		d := math.Sqrt(d2)
		if rng > 0 && d >= rng {
			return
		}
		dir := scale3(toL, 1/d)
		w := lum(col) * pointAttenuationProbe(d, d2, rng)
		if spot {
			cosT := -dot3(dir, axis)
			if cosT <= outerCos {
				return
			}
			if cosT < innerCos {
				t := clampF64Probe((cosT-outerCos)/max(1e-6, innerCos-outerCos), 0, 1)
				w *= t * t
			}
		}
		try(w, dir, max(vbkRayTMin, d-2e-3))
	}
	for _, pl := range c.lights.points {
		local(pl.pos, pl.color, pl.lightRng, [3]float64{}, 0, 0, false)
	}
	for _, sl := range c.lights.spots {
		local(sl.pos, sl.color, sl.lightRng, sl.dir, sl.innerCos, sl.outerCos, true)
	}
	if total == 0 {
		return 1
	}
	return lit / total
}

// vbkFacing returns the face normal n turned to face back along the ray direction dir that hit it.
func vbkFacing(n, dir [3]float64) [3]float64 {
	if dot3(n, dir) > 0 {
		return scale3(n, -1)
	}
	return n
}

// vbkRNG is a SplitMix64 stream.
type vbkRNG struct{ s uint64 }

// newVbkRNG seeds a vertex's stream from seed and its quantized position and normal, so coincident vertices split by UV seams bake alike and the result does not depend on vertex order or worker count.
func newVbkRNG(seed int64, pos, nrm [3]float64) vbkRNG {
	h := splitmix64(uint64(seed))
	for _, v := range [6]float64{pos[0], pos[1], pos[2], nrm[0], nrm[1], nrm[2]} {
		h = splitmix64(h ^ uint64(int64(math.Round(v*1e5))))
	}
	return vbkRNG{s: h}
}

func (r *vbkRNG) float() float64 {
	r.s += 0x9e3779b97f4a7c15
	return float64(splitmix64(r.s)>>11) / (1 << 53)
}

// vbkCosineDir draws a cosine-weighted direction about unit normal n.
func vbkCosineDir(n [3]float64, rng *vbkRNG) [3]float64 {
	u1, u2 := rng.float(), rng.float()
	r := math.Sqrt(u1)
	phi := 2 * math.Pi * u2
	x, y := r*math.Cos(phi), r*math.Sin(phi)
	z := math.Sqrt(max(0, 1-u1))
	t, b := orthoBasis(n)
	return [3]float64{
		t[0]*x + b[0]*y + n[0]*z,
		t[1]*x + b[1]*y + n[1]*z,
		t[2]*x + b[2]*y + n[2]*z,
	}
}

// vbkWriteColors combines t's baked values with the part's COLOR_0 by mode, clamps them to [0, 1] keeping the existing alpha, and stores them as new slices so a mesh other parts share keeps its colors. It returns how many vertices clamped.
func vbkWriteColors(t *vbkTarget, mode VertexBakeMode) int {
	p := &t.d.Parts[t.pi]
	m := &p.Mesh
	n := len(m.Positions)
	existing, had := readPartLinearColors(p, m)
	clipped := 0
	dst := make([]math3d.Vec4, n)
	for v := range n {
		e := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
		if had {
			e = existing[v]
		}
		c := t.out[v]
		switch mode {
		case VertexBakeMultiply:
			c = [3]float64{c[0] * float64(e.X), c[1] * float64(e.Y), c[2] * float64(e.Z)}
		case VertexBakeAdd:
			if had {
				c = add3(c, [3]float64{float64(e.X), float64(e.Y), float64(e.Z)})
			}
		}
		cl := [3]float64{clampF64(c[0], 0, 1), clampF64(c[1], 0, 1), clampF64(c[2], 0, 1)}
		if cl != c {
			clipped++
		}
		dst[v] = math3d.Vec4{X: float32(cl[0]), Y: float32(cl[1]), Z: float32(cl[2]), W: e.W}
	}
	hadPacked := len(m.Colors) == n
	p.VertexColors = dst
	m.LinearColors = dst
	if hadPacked {
		m.Colors = make([]core.Color, n)
		for v, c := range dst {
			m.Colors[v] = packLinearColor(c)
		}
	}
	return clipped
}

type vbkLookupEntry struct {
	pos, nrm [3]float64
	c        [3]float64
}

// vbkLookup finds the baked value of an exported vertex by its world position, and among coincident vertices by the closest normal, so hard edges keep their per-side lighting.
type vbkLookup struct {
	tol   float64
	cells map[[3]int64][]vbkLookupEntry
}

func newVbkLookup(tol float64) *vbkLookup {
	return &vbkLookup{tol: tol, cells: make(map[[3]int64][]vbkLookupEntry)}
}

func (l *vbkLookup) cell(p [3]float64) [3]int64 {
	return [3]int64{int64(math.Floor(p[0] / l.tol)), int64(math.Floor(p[1] / l.tol)), int64(math.Floor(p[2] / l.tol))}
}

func (l *vbkLookup) add(p, n, c [3]float64) {
	k := l.cell(p)
	l.cells[k] = append(l.cells[k], vbkLookupEntry{p, n, c})
}

func (l *vbkLookup) find(p, n [3]float64, hasNrm bool) ([3]float64, bool) {
	k := l.cell(p)
	var best *vbkLookupEntry
	bestScore := math.Inf(-1)
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dz := int64(-1); dz <= 1; dz++ {
				es := l.cells[[3]int64{k[0] + dx, k[1] + dy, k[2] + dz}]
				for i := range es {
					d := sub3(es[i].pos, p)
					if dot3(d, d) > l.tol*l.tol {
						continue
					}
					score := -dot3(d, d)
					if hasNrm {
						score = dot3(es[i].nrm, n)
					}
					if score > bestScore {
						best, bestScore = &es[i], score
					}
				}
			}
		}
	}
	if best == nil {
		return [3]float64{}, false
	}
	return best.c, true
}

// vbkSubdivide splits every edge of m longer than maxEdge in world space (through world) at its midpoint until none is, retriangulating each triangle by how many of its edges split, so neighbours sharing an edge split it alike and no crack opens. Every per-vertex attribute, and colors (Part.VertexColors), interpolates. It returns the new mesh and colors and the number of vertices added, or an error past budget vertices.
func vbkSubdivide(m render3d.Mesh, colors []math3d.Vec4, world math3d.Mat4, maxEdge float64, budget int) (render3d.Mesh, []math3d.Vec4, int, error) {
	n0 := len(m.Positions)
	out := render3d.Mesh{Positions: append([]math3d.Vec3(nil), m.Positions...)}
	has := func(l int) bool { return l == n0 && n0 > 0 }
	if has(len(m.Normals)) {
		out.Normals = append([]math3d.Vec3(nil), m.Normals...)
	}
	if has(len(m.UVs)) {
		out.UVs = append([]math3d.Vec2(nil), m.UVs...)
	}
	if has(len(m.UV2s)) {
		out.UV2s = append([]math3d.Vec2(nil), m.UV2s...)
	}
	if has(len(m.Tangents)) {
		out.Tangents = append([]math3d.Vec4(nil), m.Tangents...)
	}
	if has(len(m.LinearColors)) {
		out.LinearColors = append([]math3d.Vec4(nil), m.LinearColors...)
	}
	if has(len(m.Colors)) {
		out.Colors = append(out.Colors, m.Colors...)
	}
	var vc []math3d.Vec4
	if has(len(colors)) {
		vc = append([]math3d.Vec4(nil), colors...)
	}
	idx := m.Indices
	if len(idx) < 3 {
		idx = make([]uint32, n0-n0%3)
		for i := range idx {
			idx[i] = uint32(i)
		}
	} else {
		idx = append([]uint32(nil), idx[:len(idx)-len(idx)%3]...)
	}
	wp := make([][3]float64, 0, n0)
	for _, p := range m.Positions {
		w := world.TransformPoint(p)
		wp = append(wp, [3]float64{float64(w.X), float64(w.Y), float64(w.Z)})
	}
	lerp4 := func(a, b math3d.Vec4) math3d.Vec4 {
		return math3d.Vec4{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2, Z: (a.Z + b.Z) / 2, W: (a.W + b.W) / 2}
	}
	mid := func(a, b uint32) uint32 {
		i := uint32(len(out.Positions))
		pa, pb := out.Positions[a], out.Positions[b]
		out.Positions = append(out.Positions, math3d.Vec3{X: (pa.X + pb.X) / 2, Y: (pa.Y + pb.Y) / 2, Z: (pa.Z + pb.Z) / 2})
		wp = append(wp, scale3(add3(wp[a], wp[b]), 0.5))
		if out.Normals != nil {
			s := out.Normals[a].Add(out.Normals[b])
			if s.LenSq() > 1e-12 {
				s = s.Norm()
			} else {
				s = out.Normals[a]
			}
			out.Normals = append(out.Normals, s)
		}
		if out.UVs != nil {
			out.UVs = append(out.UVs, math3d.Vec2{X: (out.UVs[a].X + out.UVs[b].X) / 2, Y: (out.UVs[a].Y + out.UVs[b].Y) / 2})
		}
		if out.UV2s != nil {
			out.UV2s = append(out.UV2s, math3d.Vec2{X: (out.UV2s[a].X + out.UV2s[b].X) / 2, Y: (out.UV2s[a].Y + out.UV2s[b].Y) / 2})
		}
		if out.Tangents != nil {
			ta, tb := out.Tangents[a], out.Tangents[b]
			s := math3d.Vec3{X: ta.X + tb.X, Y: ta.Y + tb.Y, Z: ta.Z + tb.Z}
			if s.LenSq() > 1e-12 {
				s = s.Norm()
			} else {
				s = math3d.Vec3{X: ta.X, Y: ta.Y, Z: ta.Z}
			}
			out.Tangents = append(out.Tangents, math3d.Vec4{X: s.X, Y: s.Y, Z: s.Z, W: ta.W})
		}
		if out.LinearColors != nil {
			out.LinearColors = append(out.LinearColors, lerp4(out.LinearColors[a], out.LinearColors[b]))
		}
		if out.Colors != nil {
			out.Colors = append(out.Colors, packLinearColor(lerp4(unpackLinearColor(out.Colors[a]), unpackLinearColor(out.Colors[b]))))
		}
		if vc != nil {
			vc = append(vc, lerp4(vc[a], vc[b]))
		}
		return i
	}
	limit2 := maxEdge * maxEdge
	type edge struct{ a, b uint32 }
	key := func(a, b uint32) edge {
		if a > b {
			a, b = b, a
		}
		return edge{a, b}
	}
	for range vbkMaxSubdivPass {
		mids := map[edge]uint32{}
		// Edges split in index order, so the new vertices number deterministically.
		for t := 0; t < len(idx); t += 3 {
			for e := range 3 {
				a, b := idx[t+e], idx[t+(e+1)%3]
				d := sub3(wp[a], wp[b])
				if dot3(d, d) <= limit2 {
					continue
				}
				k := key(a, b)
				if _, ok := mids[k]; !ok {
					if len(out.Positions)+1 > budget {
						return m, colors, 0, fmt.Errorf("splitting edges longer than %g needs more than %d vertices; raise the edge length", maxEdge, MaxVertexBakeVertices)
					}
					mids[k] = mid(k.a, k.b)
				}
			}
		}
		if len(mids) == 0 {
			break
		}
		next := make([]uint32, 0, len(idx)*2)
		for t := 0; t < len(idx); t += 3 {
			v := [3]uint32{idx[t], idx[t+1], idx[t+2]}
			var mv [3]uint32
			var split [3]bool
			cnt := 0
			for e := range 3 {
				mv[e], split[e] = mids[key(v[e], v[(e+1)%3])]
				if split[e] {
					cnt++
				}
			}
			// Rotate so the first split edge, or for two splits the unsplit edge last, comes first.
			r := 0
			switch cnt {
			case 1:
				for !split[r] {
					r++
				}
			case 2:
				for split[(r+2)%3] {
					r++
				}
			}
			a, b, c := v[r], v[(r+1)%3], v[(r+2)%3]
			m0, m1, m2 := mv[r], mv[(r+1)%3], mv[(r+2)%3]
			switch cnt {
			case 0:
				next = append(next, a, b, c)
			case 1:
				next = append(next, a, m0, c, m0, b, c)
			case 2:
				next = append(next, m0, b, m1, a, m0, m1, a, m1, c)
			case 3:
				next = append(next, a, m0, m2, m0, b, m1, m2, m1, c, m0, m1, m2)
			}
		}
		idx = next
	}
	out.Indices = idx
	return out, vc, len(out.Positions) - n0, nil
}
