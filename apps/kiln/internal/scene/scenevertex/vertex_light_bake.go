package scenevertex

import (
	"errors"
	"fmt"
	"math"
	"path"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepyramid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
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

func (o *VertexBakeOptions) Validate() error {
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
		if err := scenecore4.ValidateVertexColorAttribute(o.Attr); err != nil {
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
	if err := opts.Validate(); err != nil {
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

	tris, meta, lo, hi := scenepyramid.ExtractProbeGeometry(b)
	if len(tris) == 0 {
		return nil, rep, errors.New("vbake: the scene has no visible triangles")
	}
	rep.SceneTriangles = len(tris)
	ctx := &vbkContext{
		bvh:     scenecore8.NewSurfaceBVH(tris),
		meta:    meta,
		lights:  scenepyramid.ExtractProbeLights(b, nil),
		sky:     scenepyramid.BuildProbeSkySampler(b, nil),
		typ:     opts.Type,
		samples: opts.Samples,
		bounces: opts.Bounces,
	}
	rep.Lights = len(ctx.lights.Dirs) + len(ctx.lights.Points) + len(ctx.lights.Spots)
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
			ctx.aoDist = 0.25 * math.Sqrt(scenecore3.Dot3(scenecore3.Sub3(hi, lo), scenecore3.Sub3(hi, lo)))
		}
		rep.Distance = scenescatter.Round6(ctx.aoDist)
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
	scenepyramid.ParallelProbes(len(refs), func(start, end int) {
		for k := start; k < end; k++ {
			r := refs[k]
			t := &targets[r.t]
			pos, nrm := t.wPos[r.v], t.wNorm[r.v]
			rng := newVbkRNG(opts.Seed, pos, nrm)
			c := ctx.Vertex(pos, nrm, &rng)
			if useAlbedo {
				a := t.albedo[r.v]
				c = [3]float64{c[0] * a[0], c[1] * a[1], c[2] * a[2]}
			}
			if opts.Type == VertexBakeCombined {
				c = scenecore1.Add3(c, t.emitted)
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
	rep.MeanValue = scenescatter.Round6(sum / float64(len(refs)))
	rep.MinValue, rep.MaxValue = scenescatter.Round6(rep.MinValue), scenescatter.Round6(rep.MaxValue)

	var lookup *vbkLookup
	if opts.Attr == "" {
		for i := range targets {
			rep.ClippedVertices += vbkWriteColors(&targets[i], opts.Mode)
		}
	} else {
		diagLen := math.Sqrt(scenecore3.Dot3(scenecore3.Sub3(hi, lo), scenecore3.Sub3(hi, lo)))
		lookup = newVbkLookup(1e-5*diagLen + 1e-6)
		for i := range targets {
			t := &targets[i]
			for v := range t.wPos {
				c := t.out[v]
				cl := [3]float64{scenesculpt.ClampF64(c[0], 0, 1), scenesculpt.ClampF64(c[1], 0, 1), scenesculpt.ClampF64(c[2], 0, 1)}
				if cl != c {
					rep.ClippedVertices++
				}
				lookup.Add(t.wPos[v], t.wNorm[v], cl)
			}
		}
	}

	var anims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(b, 30)
	for _, mc := range clips {
		anims = append(anims, mc.Animation)
	}
	data, _, err := sceneexportglb.ExportGLB(b, anims)
	if err != nil {
		return nil, rep, fmt.Errorf("vbake: export: %w", err)
	}
	if lookup != nil {
		data, rep.Primitives, err = scenecore8.SetVertexVec4AttributeGLB(data, opts.Attr, func(pos, nrm [3]float64, hasNrm bool) [4]float32 {
			c, ok := lookup.Find(pos, nrm, hasNrm)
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
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || len(d.Parts) == 0 {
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
	t.wNorm = scenevetclinic.ComputeWorldNormals(&m, t.wPos, normalMat, scenecore1.Mat3Det(world) < 0)
	t.out = make([][3]float64, n)
	mat := &p.Material
	t.emitted = [3]float64{max(0, float64(mat.Emissive.X)), max(0, float64(mat.Emissive.Y)), max(0, float64(mat.Emissive.Z))}
	if !wantAlbedo {
		return
	}
	k := 1 - scenesculpt.ClampF64(float64(mat.Metallic), 0, 1)
	base := [3]float64{max(0, float64(mat.BaseColor.X)) * k, max(0, float64(mat.BaseColor.Y)) * k, max(0, float64(mat.BaseColor.Z)) * k}
	var tex *scenecore4.BakeTex
	if mat.BaseColorTexture != nil && len(m.UVs) == n {
		if bt, err := scenecore5.NewBakeTex(mat.BaseColorTexture); err == nil {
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
			s := tex.SampleBilinear(u, v, true)
			a = [3]float64{a[0] * s[0], a[1] * s[1], a[2] * s[2]}
		}
		t.albedo[i] = a
	}
}

type vbkContext struct {
	bvh     *scenecore7.SurfaceBVH
	meta    []scenepyramid.ProbeTri
	lights  scenepyramid.ProbeLightSet
	sky     func([3]float64) [3]float64
	typ     VertexBakeType
	samples int
	bounces int
	aoDist  float64
}

// vertex bakes the vertex at pos with unit normal nrm; AO and shadow return their mask in all three channels.
func (c *vbkContext) Vertex(pos, nrm [3]float64, rng *vbkRNG) [3]float64 {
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
		direct = scenesculpt.Scale3(scenepyramid.EvalDirectIrradiance(pos, nrm, -1, c.bvh, c.lights), 1/math.Pi)
	}
	o := scenecore1.Add3(pos, scenesculpt.Scale3(nrm, vbkRayEps))
	var dsum, isum [3]float64
	for range c.samples {
		dir := vbkCosineDir(nrm, rng)
		ti, t, hit := c.bvh.ClosestHit(o, dir, vbkRayTMin, math.Inf(1), -1)
		if !hit {
			if wantDirect {
				dsum = scenecore1.Add3(dsum, c.sky(dir))
			}
			continue
		}
		tri := &c.meta[ti]
		if tri.Unlit {
			if wantDirect {
				dsum = scenecore1.Add3(dsum, tri.BaseColor)
			}
			continue
		}
		if wantDirect {
			dsum = scenecore1.Add3(dsum, tri.Emissive)
		}
		if wantIndirect {
			hp := scenecore1.Add3(o, scenesculpt.Scale3(dir, t))
			in := c.incoming(hp, vbkFacing(tri.Normal, dir), ti, c.bounces-1, rng)
			isum = scenecore1.Add3(isum, [3]float64{tri.Albedo[0] * in[0], tri.Albedo[1] * in[1], tri.Albedo[2] * in[2]})
		}
	}
	inv := 1 / float64(c.samples)
	return scenecore1.Add3(scenecore1.Add3(direct, scenesculpt.Scale3(dsum, inv)), scenesculpt.Scale3(isum, inv))
}

// incoming estimates, with one path, the radiance a Lambertian surface at x with normal n on triangle tri gathers, divided by its albedo: its lights over pi plus what one cosine-sampled ray brings back, which reflects further only while bounces remain.
func (c *vbkContext) incoming(x, n [3]float64, tri int32, bounces int, rng *vbkRNG) [3]float64 {
	l := scenesculpt.Scale3(scenepyramid.EvalDirectIrradiance(x, n, tri, c.bvh, c.lights), 1/math.Pi)
	dir := vbkCosineDir(n, rng)
	o := scenecore1.Add3(x, scenesculpt.Scale3(n, vbkRayEps))
	ti, t, hit := c.bvh.ClosestHit(o, dir, vbkRayTMin, math.Inf(1), tri)
	if !hit {
		return scenecore1.Add3(l, c.sky(dir))
	}
	h := &c.meta[ti]
	if h.Unlit {
		return scenecore1.Add3(l, h.BaseColor)
	}
	l = scenecore1.Add3(l, h.Emissive)
	if bounces > 0 {
		in := c.incoming(scenecore1.Add3(o, scenesculpt.Scale3(dir, t)), vbkFacing(h.Normal, dir), ti, bounces-1, rng)
		l = scenecore1.Add3(l, [3]float64{h.Albedo[0] * in[0], h.Albedo[1] * in[1], h.Albedo[2] * in[2]})
	}
	return l
}

// ao is the share of cosine-weighted rays that leave pos without hitting anything within the AO distance.
func (c *vbkContext) ao(pos, nrm [3]float64, rng *vbkRNG) float64 {
	o := scenecore1.Add3(pos, scenesculpt.Scale3(nrm, vbkRayEps))
	open := 0
	for range c.samples {
		if !c.bvh.AnyHit(o, vbkCosineDir(nrm, rng), vbkRayTMin, c.aoDist, -1) {
			open++
		}
	}
	return float64(open) / float64(c.samples)
}

// shadow is the share of the lights' strength that reaches pos unblocked, each light weighted by the luminance of its color, intensity, falloff and cone at pos; a light behind the surface counts as blocked, and with no light reaching pos at all the vertex is lit.
func (c *vbkContext) shadow(pos, nrm [3]float64) float64 {
	o := scenecore1.Add3(pos, scenesculpt.Scale3(nrm, vbkRayEps))
	lum := func(col [3]float64) float64 { return 0.2126*col[0] + 0.7152*col[1] + 0.0722*col[2] }
	var lit, total float64
	try := func(w float64, dir [3]float64, maxT float64) {
		if w <= 0 {
			return
		}
		total += w
		if scenecore3.Dot3(nrm, dir) > 0 && !c.bvh.AnyHit(o, dir, vbkRayTMin, maxT, -1) {
			lit += w
		}
	}
	for _, dl := range c.lights.Dirs {
		try(lum(dl.Color), dl.ToLight, math.Inf(1))
	}
	local := func(lp, col [3]float64, rng float64, axis [3]float64, innerCos, outerCos float64, spot bool) {
		toL := scenecore3.Sub3(lp, pos)
		d2 := scenecore3.Dot3(toL, toL)
		if d2 < 1e-12 {
			return
		}
		d := math.Sqrt(d2)
		if rng > 0 && d >= rng {
			return
		}
		dir := scenesculpt.Scale3(toL, 1/d)
		w := lum(col) * scenepyramid.PointAttenuationProbe(d, d2, rng)
		if spot {
			cosT := -scenecore3.Dot3(dir, axis)
			if cosT <= outerCos {
				return
			}
			if cosT < innerCos {
				t := scenepyramid.ClampF64Probe((cosT-outerCos)/max(1e-6, innerCos-outerCos), 0, 1)
				w *= t * t
			}
		}
		try(w, dir, max(vbkRayTMin, d-2e-3))
	}
	for _, pl := range c.lights.Points {
		local(pl.Pos, pl.Color, pl.LightRng, [3]float64{}, 0, 0, false)
	}
	for _, sl := range c.lights.Spots {
		local(sl.Pos, sl.Color, sl.LightRng, sl.Dir, sl.InnerCos, sl.OuterCos, true)
	}
	if total == 0 {
		return 1
	}
	return lit / total
}

// vbkFacing returns the face normal n turned to face back along the ray direction dir that hit it.
func vbkFacing(n, dir [3]float64) [3]float64 {
	if scenecore3.Dot3(n, dir) > 0 {
		return scenesculpt.Scale3(n, -1)
	}
	return n
}

// vbkRNG is a SplitMix64 stream.
type vbkRNG struct{ s uint64 }

// newVbkRNG seeds a vertex's stream from seed and its quantized position and normal, so coincident vertices split by UV seams bake alike and the result does not depend on vertex order or worker count.
func newVbkRNG(seed int64, pos, nrm [3]float64) vbkRNG {
	h := scenesculpt.Splitmix64(uint64(seed))
	for _, v := range [6]float64{pos[0], pos[1], pos[2], nrm[0], nrm[1], nrm[2]} {
		h = scenesculpt.Splitmix64(h ^ uint64(int64(math.Round(v*1e5))))
	}
	return vbkRNG{s: h}
}

func (r *vbkRNG) Float() float64 {
	r.s += 0x9e3779b97f4a7c15
	return float64(scenesculpt.Splitmix64(r.s)>>11) / (1 << 53)
}

// vbkCosineDir draws a cosine-weighted direction about unit normal n.
func vbkCosineDir(n [3]float64, rng *vbkRNG) [3]float64 {
	u1, u2 := rng.Float(), rng.Float()
	r := math.Sqrt(u1)
	phi := 2 * math.Pi * u2
	x, y := r*math.Cos(phi), r*math.Sin(phi)
	z := math.Sqrt(max(0, 1-u1))
	t, b := scenesculpt.OrthoBasis(n)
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
	existing, had := scenemesh.ReadPartLinearColors(p, m)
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
				c = scenecore1.Add3(c, [3]float64{float64(e.X), float64(e.Y), float64(e.Z)})
			}
		}
		cl := [3]float64{scenesculpt.ClampF64(c[0], 0, 1), scenesculpt.ClampF64(c[1], 0, 1), scenesculpt.ClampF64(c[2], 0, 1)}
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
			m.Colors[v] = scenemesh.PackLinearColor(c)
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

func (l *vbkLookup) Cell(p [3]float64) [3]int64 {
	return [3]int64{int64(math.Floor(p[0] / l.tol)), int64(math.Floor(p[1] / l.tol)), int64(math.Floor(p[2] / l.tol))}
}

func (l *vbkLookup) Add(p, n, c [3]float64) {
	k := l.Cell(p)
	l.cells[k] = append(l.cells[k], vbkLookupEntry{p, n, c})
}

func (l *vbkLookup) Find(p, n [3]float64, hasNrm bool) ([3]float64, bool) {
	k := l.Cell(p)
	var best *vbkLookupEntry
	bestScore := math.Inf(-1)
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dz := int64(-1); dz <= 1; dz++ {
				es := l.cells[[3]int64{k[0] + dx, k[1] + dy, k[2] + dz}]
				for i := range es {
					d := scenecore3.Sub3(es[i].pos, p)
					if scenecore3.Dot3(d, d) > l.tol*l.tol {
						continue
					}
					score := -scenecore3.Dot3(d, d)
					if hasNrm {
						score = scenecore3.Dot3(es[i].nrm, n)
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
		wp = append(wp, scenesculpt.Scale3(scenecore1.Add3(wp[a], wp[b]), 0.5))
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
			out.Colors = append(out.Colors, scenemesh.PackLinearColor(lerp4(scenemesh.UnpackLinearColor(out.Colors[a]), scenemesh.UnpackLinearColor(out.Colors[b]))))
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
				d := scenecore3.Sub3(wp[a], wp[b])
				if scenecore3.Dot3(d, d) <= limit2 {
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
