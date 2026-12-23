package authorbuild

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Mesh cache defaults follow Blender's Mesh Cache modifier, except the axes, which default to Kiln's own (-Z forward, Y up) so a cache Kiln wrote reads back unchanged; a cache in Blender's object space takes -forward-axis y -up-axis z.
const (
	DefaultMeshCacheFPS     = 30
	DefaultMeshCacheClip    = "meshcache"
	DefaultMeshCacheForward = "-z"
	DefaultMeshCacheUp      = "y"
	// MaxMeshCacheKeys bounds the scene frames a scene-mode clip keys.
	MaxMeshCacheKeys = 100000

	meshCacheTargetPrefix = "meshcache_"
	// meshCacheSnapEps is how far past a whole cache frame a linear read still takes that frame alone, as Blender's Mesh Cache modifier is seen to do (testdata/mesh_cache.json).
	meshCacheSnapEps = 0.0001
)

// ErrMeshCacheVertexCount reports a cache whose point count differs from the model's vertex count.
var ErrMeshCacheVertexCount = errors.New("mesh cache point count does not match the model")

// MeshCacheApplyOptions configures ApplyMeshCacheGLB, Kiln's version of Blender's Mesh Cache modifier in its Frame time mode.
type MeshCacheApplyOptions struct {
	// PlayMode is scene, which keys a clip whose scene frame f reads cache frame FrameScale*f - FrameStart, or custom, which bakes the one cache frame EvalFrame into the mesh.
	PlayMode   string
	FrameStart float64
	FrameScale float64
	EvalFrame  float64
	// Interpolation is none, which reads the nearest cache frame, or linear.
	Interpolation string
	ForwardAxis   string
	UpAxis        string
	// FlipAxis lists the Kiln axes (x, y, z) negated after the axis conversion.
	FlipAxis string
	// DeformMode is overwrite, which moves vertices to the cache, or integrate, which adds the cache's offset from its frame 0 to the mesh.
	DeformMode string
	// Factor blends from the mesh (0) to the cached result (1).
	Factor float64
	// Space is object, where each mesh's cache positions are in its node's space, or world, read against the rest-pose node transforms.
	Space string
	FPS   int
	Clip  string
}

// DefaultMeshCacheApplyOptions returns Blender's Mesh Cache modifier defaults.
func DefaultMeshCacheApplyOptions() MeshCacheApplyOptions {
	return MeshCacheApplyOptions{
		PlayMode:      "scene",
		FrameScale:    1,
		Interpolation: "linear",
		ForwardAxis:   DefaultMeshCacheForward,
		UpAxis:        DefaultMeshCacheUp,
		DeformMode:    "overwrite",
		Factor:        1,
		Space:         "object",
		FPS:           DefaultMeshCacheFPS,
		Clip:          DefaultMeshCacheClip,
	}
}

// NormalizeMeshCacheApplyOptions lowercases and checks o.
func NormalizeMeshCacheApplyOptions(o *MeshCacheApplyOptions) error {
	var err error
	if o.PlayMode, err = parseBuildModChoice("play mode", o.PlayMode, "scene", "custom"); err != nil {
		return err
	}
	if o.Interpolation, err = parseBuildModChoice("interpolation", o.Interpolation, "none", "linear"); err != nil {
		return err
	}
	if o.DeformMode, err = parseBuildModChoice("deform mode", o.DeformMode, "overwrite", "integrate"); err != nil {
		return err
	}
	if o.Space, err = parseBuildModChoice("space", o.Space, "object", "world"); err != nil {
		return err
	}
	if _, err := newMeshCacheAxes(o.ForwardAxis, o.UpAxis, o.FlipAxis); err != nil {
		return err
	}
	for name, v := range map[string]float64{"frame start": o.FrameStart, "frame scale": o.FrameScale, "eval frame": o.EvalFrame, "factor": o.Factor} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("%s must be finite", name)
		}
	}
	if o.FrameScale <= 0 {
		return fmt.Errorf("frame scale must be > 0, got %g", o.FrameScale)
	}
	if o.Factor < 0 || o.Factor > 1 {
		return fmt.Errorf("factor must be in [0, 1], got %g", o.Factor)
	}
	if o.FPS < 1 || o.FPS > 240 {
		return fmt.Errorf("fps must be between 1 and 240, got %d", o.FPS)
	}
	o.Clip = strings.TrimSpace(o.Clip)
	if o.Clip == "" {
		o.Clip = DefaultMeshCacheClip
	}
	return nil
}

// MeshCacheApplyReport summarizes an ApplyMeshCacheGLB run.
type MeshCacheApplyReport struct {
	Format        string   `json:"format"`
	Version       int      `json:"version,omitempty"`
	StartFrame    *float64 `json:"cacheStartFrame,omitempty"`
	SampleRate    *float64 `json:"cacheSampleRate,omitempty"`
	CacheFrames   int      `json:"cacheFrames"`
	Vertices      int      `json:"vertices"`
	PlayMode      string   `json:"playMode"`
	Interpolation string   `json:"interpolation"`
	DeformMode    string   `json:"deformMode"`
	Space         string   `json:"space"`
	Factor        float64  `json:"factor"`
	FrameStart    float64  `json:"frameStart,omitempty"`
	FrameScale    float64  `json:"frameScale,omitempty"`
	EvalFrame     *float64 `json:"evalFrame,omitempty"`
	Clip          string   `json:"clip,omitempty"`
	FPS           int      `json:"fps,omitempty"`
	Keys          int      `json:"keys,omitempty"`
	Duration      float64  `json:"duration,omitempty"`
	MorphTargets  int      `json:"morphTargets,omitempty"`
	// Unskinned lists the objects whose skins were removed, since the cache replaces their deformation.
	Unskinned []string `json:"unskinned,omitempty"`
}

// meshCachePart is one mesh part in the vertex order a cache follows: Built.Drawables order, then part order.
type meshCachePart struct {
	d    *scenemodel.Drawable
	pi   int
	base int
	n    int
}

func meshCacheParts(b *scenemodel.Built) ([]meshCachePart, int) {
	var parts []meshCachePart
	total := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		for pi := range d.Parts {
			n := len(d.Parts[pi].Mesh.Positions)
			if n == 0 {
				continue
			}
			parts = append(parts, meshCachePart{d: d, pi: pi, base: total, n: n})
			total += n
		}
	}
	return parts, total
}

// mat4Apply transforms p by the column-major m in float64.
func mat4Apply(m math3d.Mat4, p [3]float64) [3]float64 {
	var o [3]float64
	for r := range 3 {
		o[r] = float64(m[r])*p[0] + float64(m[4+r])*p[1] + float64(m[8+r])*p[2] + float64(m[12+r])
	}
	return o
}

// meshCachePosed returns pt's vertices as currently posed, in world space or in its node's space, and its posed normals when they are already in that space.
func meshCachePosed(pt meshCachePart, world bool) ([][3]float64, []math3d.Vec3) {
	posed, toWorld := pt.d.PosedMesh(pt.pi)
	nodeWorld := pt.d.Node.WorldMatrix()
	out := make([][3]float64, pt.n)
	inObject := toWorld == nodeWorld
	inv, invOK := nodeWorld.Inverse()
	for v := range pt.n {
		p := posed.Positions[v]
		q := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		switch {
		case world:
			q = mat4Apply(toWorld, q)
		case !inObject && invOK:
			q = mat4Apply(inv, mat4Apply(toWorld, q))
		}
		out[v] = q
	}
	var normals []math3d.Vec3
	if !world && inObject && len(posed.Normals) == pt.n {
		normals = posed.Normals
	}
	return out, normals
}

// meshCacheNormals recomputes smooth vertex normals of a part as it deforms, welding split vertices that share a rest position and authored normal so UV seams stay smooth and hard edges stay hard.
type meshCacheNormals struct {
	tris   []uint32
	group  []int
	groups int
}

func newMeshCacheNormals(m *render3d.Mesh, rest [][3]float64) *meshCacheNormals {
	type key struct{ px, py, pz, nx, ny, nz int64 }
	z := &meshCacheNormals{tris: authormorph.ClothBakeTriIndices(m), group: make([]int, len(rest))}
	seen := make(map[key]int, len(rest))
	for v, p := range rest {
		k := key{px: int64(math.Round(p[0] * 1e6)), py: int64(math.Round(p[1] * 1e6)), pz: int64(math.Round(p[2] * 1e6))}
		if len(m.Normals) == len(rest) {
			n := m.Normals[v]
			k.nx, k.ny, k.nz = int64(math.Round(float64(n.X)*1e3)), int64(math.Round(float64(n.Y)*1e3)), int64(math.Round(float64(n.Z)*1e3))
		}
		g, ok := seen[k]
		if !ok {
			g = z.groups
			seen[k] = g
			z.groups++
		}
		z.group[v] = g
	}
	return z
}

func (z *meshCacheNormals) of(pos [][3]float64) [][3]float64 {
	acc := make([][3]float64, z.groups)
	for t := 0; t+2 < len(z.tris); t += 3 {
		a, b, c := pos[z.tris[t]], pos[z.tris[t+1]], pos[z.tris[t+2]]
		n := cross3([3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}, [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]})
		for _, vi := range z.tris[t : t+3] {
			g := z.group[vi]
			acc[g][0] += n[0]
			acc[g][1] += n[1]
			acc[g][2] += n[2]
		}
	}
	out := make([][3]float64, len(pos))
	for v := range pos {
		out[v] = normalize3(acc[z.group[v]])
	}
	return out
}

func normalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-20 {
		return [3]float64{}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

// meshCacheShapedPart is a part's rest shape and the shape every cache frame gives it, in its node's space.
type meshCacheShapedPart struct {
	meshCachePart
	rest    [][3]float64
	normals *meshCacheNormals
	nBase   [][3]float64
	shapes  [][][3]float64
}

// ApplyMeshCacheGLB applies cache c to b in place, as Blender's Mesh Cache modifier, and returns b as a GLB with its model clips kept. In scene play mode each cache frame a scene frame reads becomes a morph target and a weights clip blends them per scene frame; in custom play mode the evaluated frame replaces the mesh. Vertices follow Built.Drawables then part order, and a skinned part loses its skin, posed at rest into its new base shape, since the cache replaces its deformation.
func ApplyMeshCacheGLB(b *scenemodel.Built, c *MeshCache, o MeshCacheApplyOptions) ([]byte, MeshCacheApplyReport, error) {
	if b == nil || c == nil || len(c.Frames) == 0 {
		return nil, MeshCacheApplyReport{}, errors.New("meshcache: nil scene or empty cache")
	}
	if err := NormalizeMeshCacheApplyOptions(&o); err != nil {
		return nil, MeshCacheApplyReport{}, fmt.Errorf("meshcache: %w", err)
	}
	axes, _ := newMeshCacheAxes(o.ForwardAxis, o.UpAxis, o.FlipAxis)
	parts, total := meshCacheParts(b)
	if total == 0 {
		return nil, MeshCacheApplyReport{}, errors.New("meshcache: model has no mesh vertices")
	}
	if c.Points != total {
		return nil, MeshCacheApplyReport{}, fmt.Errorf("%w: the cache has %d points, the model %d vertices", ErrMeshCacheVertexCount, c.Points, total)
	}
	for _, pt := range parts {
		if len(pt.d.MorphTargetNames()) > 0 {
			return nil, MeshCacheApplyReport{}, fmt.Errorf("meshcache: object %q already has morph targets; apply the cache to a model without them", pt.d.Object)
		}
	}

	rep := MeshCacheApplyReport{
		Format: c.Format, CacheFrames: len(c.Frames), Vertices: total,
		PlayMode: o.PlayMode, Interpolation: o.Interpolation, DeformMode: o.DeformMode, Space: o.Space, Factor: o.Factor,
	}
	if c.Format == MeshCachePC2 {
		start, rate := c.StartFrame, c.SampleRate
		rep.Version, rep.StartFrame, rep.SampleRate = c.Version, &start, &rate
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(b, o.FPS)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	// Rest shapes in object space, captured before any skin is removed.
	shaped := make([]meshCacheShapedPart, len(parts))
	for i, pt := range parts {
		base, posedNormals := meshCachePosed(pt, false)
		sp := meshCacheShapedPart{meshCachePart: pt, rest: base}
		p := &pt.d.Parts[pt.pi]
		if p.Skin != nil || pt.d.Skin != nil {
			p.Mesh.Positions = make([]math3d.Vec3, pt.n)
			for v, q := range base {
				p.Mesh.Positions[v] = math3d.Vec3{X: float32(q[0]), Y: float32(q[1]), Z: float32(q[2])}
			}
			if posedNormals != nil {
				p.Mesh.Normals = slices.Clone(posedNormals)
			}
		}
		sp.normals = newMeshCacheNormals(&p.Mesh, base)
		sp.nBase = sp.normals.of(base)
		shaped[i] = sp
	}
	unskinned := map[string]bool{}
	for _, pt := range parts {
		if pt.d.Skin != nil {
			unskinned[pt.d.Object] = true
			pt.d.Skin = nil
		}
		if p := &pt.d.Parts[pt.pi]; p.Skin != nil {
			unskinned[pt.d.Object] = true
			p.Skin = nil
		}
	}
	if len(unskinned) > 0 {
		used := map[*scenemodel.Skin]bool{}
		for _, d := range b.Drawables {
			if d != nil && d.Skin != nil {
				used[d.Skin] = true
			}
		}
		b.Skins = slices.DeleteFunc(b.Skins, func(s *scenemodel.Skin) bool { return !used[s] })
		for name := range unskinned {
			rep.Unskinned = append(rep.Unskinned, name)
		}
		slices.Sort(rep.Unskinned)
	}

	// The cache frames each part takes, converted to Kiln axes and the part's node space.
	for i := range shaped {
		sp := &shaped[i]
		var inv math3d.Mat4
		invOK := false
		if o.Space == "world" {
			inv, invOK = sp.d.Node.WorldMatrix().Inverse()
		}
		frame0 := make([][3]float64, sp.n)
		sp.shapes = make([][][3]float64, len(c.Frames))
		for fi, fr := range c.Frames {
			s := make([][3]float64, sp.n)
			for v := range sp.n {
				q := axes.toKiln(fr[sp.base+v])
				if invOK {
					q = mat4Apply(inv, q)
				}
				s[v] = q
			}
			if fi == 0 {
				copy(frame0, s)
			}
			if o.DeformMode == "integrate" {
				for v := range s {
					s[v] = [3]float64{sp.rest[v][0] + s[v][0] - frame0[v][0], sp.rest[v][1] + s[v][1] - frame0[v][1], sp.rest[v][2] + s[v][2] - frame0[v][2]}
				}
			}
			sp.shapes[fi] = s
		}
	}
	linear := o.Interpolation == "linear"
	n := len(c.Frames)

	if o.PlayMode == "custom" {
		ev := o.EvalFrame
		rep.EvalFrame = &ev
		i0, i1, a := meshCacheRange(o.EvalFrame, linear, n)
		for _, sp := range shaped {
			p := &sp.d.Parts[sp.pi]
			pos := make([][3]float64, sp.n)
			for v := range sp.n {
				for k := range 3 {
					s := sp.shapes[i0][v][k]*(1-a) + sp.shapes[i1][v][k]*a
					pos[v][k] = sp.rest[v][k] + o.Factor*(s-sp.rest[v][k])
				}
			}
			newPos := make([]math3d.Vec3, sp.n)
			for v, q := range pos {
				newPos[v] = math3d.Vec3{X: float32(q[0]), Y: float32(q[1]), Z: float32(q[2])}
			}
			if len(p.Mesh.Normals) == sp.n {
				nn := sp.normals.of(pos)
				normals := make([]math3d.Vec3, sp.n)
				for v, an := range p.Mesh.Normals {
					d := normalize3([3]float64{float64(an.X) + nn[v][0] - sp.nBase[v][0], float64(an.Y) + nn[v][1] - sp.nBase[v][1], float64(an.Z) + nn[v][2] - sp.nBase[v][2]})
					normals[v] = math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])}
				}
				p.Mesh.Normals = normals
			}
			p.Mesh.Positions = newPos
		}
		glb, _, err := sceneexportglb.ExportGLB(b, modelAnims)
		if err != nil {
			return nil, MeshCacheApplyReport{}, fmt.Errorf("meshcache: export glb: %w", err)
		}
		return glb, rep, nil
	}

	// Scene play mode: scene frame f reads cache frame FrameScale*f - FrameStart.
	last := max(0, int(math.Ceil((float64(n-1)+o.FrameStart)/o.FrameScale-1e-9)))
	if last+1 > MaxMeshCacheKeys {
		return nil, MeshCacheApplyReport{}, fmt.Errorf("meshcache: the clip would key %d scene frames, more than %d; raise the frame scale or lower the frame start", last+1, MaxMeshCacheKeys)
	}
	type blend struct {
		i0, i1 int
		a      float64
	}
	keys := make([]blend, last+1)
	slot := map[int]int{}
	var used []int
	for f := range keys {
		i0, i1, a := meshCacheRange(o.FrameScale*float64(f)-o.FrameStart, linear, n)
		keys[f] = blend{i0, i1, a}
		for _, i := range []int{i0, i1} {
			if _, ok := slot[i]; !ok {
				slot[i] = -1
				used = append(used, i)
			}
		}
	}
	slices.Sort(used)
	names := make([]string, len(used))
	for k, i := range used {
		slot[i] = k
		names[k] = fmt.Sprintf("%s%04d", meshCacheTargetPrefix, i)
	}
	for _, sp := range shaped {
		p := &sp.d.Parts[sp.pi]
		withNormals := len(p.Mesh.Normals) == sp.n
		targets := make([]scenemodel.MorphTarget, len(used))
		for k, i := range used {
			dp := make([]math3d.Vec3, sp.n)
			for v := range sp.n {
				s, r := sp.shapes[i][v], sp.rest[v]
				dp[v] = math3d.Vec3{X: float32(s[0] - r[0]), Y: float32(s[1] - r[1]), Z: float32(s[2] - r[2])}
			}
			targets[k] = scenemodel.MorphTarget{Name: names[k], Positions: dp}
			if withNormals {
				nn := sp.normals.of(sp.shapes[i])
				dn := make([]math3d.Vec3, sp.n)
				for v := range sp.n {
					dn[v] = math3d.Vec3{X: float32(nn[v][0] - sp.nBase[v][0]), Y: float32(nn[v][1] - sp.nBase[v][1]), Z: float32(nn[v][2] - sp.nBase[v][2])}
				}
				targets[k].Normals = dn
			}
		}
		if err := sp.d.SetMorphTargets(sp.pi, targets); err != nil {
			return nil, MeshCacheApplyReport{}, fmt.Errorf("meshcache: %w", err)
		}
	}
	weights := make([][]float32, len(keys))
	for f, k := range keys {
		w := make([]float32, len(used))
		w[slot[k.i0]] += float32(o.Factor * (1 - k.a))
		w[slot[k.i1]] += float32(o.Factor * k.a)
		weights[f] = w
	}
	glb, _, err := sceneexportglb.ExportGLB(b, modelAnims)
	if err != nil {
		return nil, MeshCacheApplyReport{}, fmt.Errorf("meshcache: export glb: %w", err)
	}
	channels, err := meshCacheWeightChannels(glb, names, weights, linear)
	if err != nil {
		return nil, MeshCacheApplyReport{}, fmt.Errorf("meshcache: %w", err)
	}
	times := make([]float32, len(keys))
	for f := range times {
		times[f] = float32(float64(f) / float64(o.FPS))
	}
	if glb, _, err = scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{{Name: o.Clip, Times: times, Channels: channels}}); err != nil {
		return nil, MeshCacheApplyReport{}, fmt.Errorf("meshcache: append clip: %w", err)
	}
	rep.FrameStart, rep.FrameScale = o.FrameStart, o.FrameScale
	rep.Clip, rep.FPS, rep.Keys, rep.MorphTargets = o.Clip, o.FPS, len(keys), len(used)
	rep.Duration = float64(last) / float64(o.FPS)
	return glb, rep, nil
}

// meshCacheRange returns the two cache frames of n that cache frame f reads and the share a of the second. Without linear interpolation it reads the nearest frame, halves rounding up; with it, the frames on either side of f, a frame less than meshCacheSnapEps past a whole frame reading that frame alone. Frames before the first or after the last read the first or last.
func meshCacheRange(f float64, linear bool, n int) (int, int, float64) {
	last := n - 1
	if last <= 0 || f <= 0 {
		return 0, 0, 0
	}
	if f >= float64(last) {
		return last, last, 0
	}
	if !linear {
		i := min(int(math.Floor(f+0.5)), last)
		return i, i, 0
	}
	i := int(math.Floor(f))
	a := f - float64(i)
	if a < meshCacheSnapEps {
		return i, i, 0
	}
	return i, i + 1, a
}

// meshCacheWeightChannels keys the weights of every exported mesh node carrying cache targets, read back from mesh.extras.targetNames so the channels follow the exporter's node layout.
func meshCacheWeightChannels(glb []byte, names []string, weights [][]float32, linear bool) ([]scenecore2.GLBNodeChannel, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("exported GLB has no JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("truncated GLB JSON chunk")
	}
	var doc struct {
		Nodes []struct {
			Mesh *int `json:"mesh"`
		} `json:"nodes"`
		Meshes []struct {
			Extras struct {
				TargetNames []string `json:"targetNames"`
			} `json:"extras"`
		} `json:"meshes"`
	}
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, err
	}
	interp := "STEP"
	if linear {
		interp = "LINEAR"
	}
	var channels []scenecore2.GLBNodeChannel
	for ni, nd := range doc.Nodes {
		if nd.Mesh == nil || *nd.Mesh < 0 || *nd.Mesh >= len(doc.Meshes) {
			continue
		}
		tn := doc.Meshes[*nd.Mesh].Extras.TargetNames
		if len(tn) == 0 {
			continue
		}
		cols := make([]int, len(tn))
		for ti, name := range tn {
			cols[ti] = slices.Index(names, name)
		}
		values := make([]float32, 0, len(weights)*len(tn))
		for _, w := range weights {
			for _, col := range cols {
				if col >= 0 {
					values = append(values, w[col])
				} else {
					values = append(values, 0)
				}
			}
		}
		channels = append(channels, scenecore2.GLBNodeChannel{Node: ni, Path: "weights", Values: values, Interpolation: interp})
	}
	if len(channels) == 0 {
		return nil, errors.New("exported GLB has no mesh node with cache targets")
	}
	return channels, nil
}

// MeshCacheExportOptions configures ExportMeshCache.
type MeshCacheExportOptions struct {
	Format string
	// Clip names the embedded clip to sample, the only one when empty (failing when there are several); a model without clips writes its rest pose as one frame.
	Clip string
	FPS  int
	// Space is object, each mesh in its node's space as Blender's exporters write by default, or world.
	Space       string
	ForwardAxis string
	UpAxis      string
	FlipAxis    string
}

// MeshCacheExportReport summarizes an ExportMeshCache run.
type MeshCacheExportReport struct {
	Format   string  `json:"format"`
	Clip     string  `json:"clip,omitempty"`
	Space    string  `json:"space"`
	Points   int     `json:"points"`
	Frames   int     `json:"frames"`
	FPS      int     `json:"fps"`
	Duration float64 `json:"duration"`
}

// ExportMeshCache samples b's clip, skins, morph weights and node transforms included, at every frame from 0 to its end at o.FPS into a cache of each vertex's position, as Blender's PC2 and MDD exporters do: a PC2 starting at frame 0 with one frame per sample, or an MDD timing frame f at f/fps seconds.
func ExportMeshCache(b *scenemodel.Built, o MeshCacheExportOptions) (*MeshCache, MeshCacheExportReport, error) {
	if b == nil {
		return nil, MeshCacheExportReport{}, errors.New("meshcache: nil built scene")
	}
	if o.Format != MeshCachePC2 && o.Format != MeshCacheMDD {
		return nil, MeshCacheExportReport{}, fmt.Errorf("meshcache: unknown cache format %q", o.Format)
	}
	if o.FPS < 1 || o.FPS > 240 {
		return nil, MeshCacheExportReport{}, fmt.Errorf("meshcache: fps must be between 1 and 240, got %d", o.FPS)
	}
	space, err := parseBuildModChoice("space", o.Space, "object", "world")
	if err != nil {
		return nil, MeshCacheExportReport{}, fmt.Errorf("meshcache: %w", err)
	}
	axes, err := newMeshCacheAxes(o.ForwardAxis, o.UpAxis, o.FlipAxis)
	if err != nil {
		return nil, MeshCacheExportReport{}, fmt.Errorf("meshcache: %w", err)
	}
	parts, total := meshCacheParts(b)
	if total == 0 {
		return nil, MeshCacheExportReport{}, errors.New("meshcache: model has no mesh vertices")
	}
	poser, err := sceneclothproxy.NewClipPoser(b, strings.TrimSpace(o.Clip))
	if err != nil {
		return nil, MeshCacheExportReport{}, fmt.Errorf("meshcache: %w", err)
	}
	rep := MeshCacheExportReport{Format: o.Format, Space: space, Points: total, FPS: o.FPS}
	frames := 1
	if poser != nil {
		defer poser.Restore()
		rep.Clip, rep.Duration = poser.Name, poser.Duration
		frames = int(math.Round(poser.Duration*float64(o.FPS))) + 1
	}
	c := &MeshCache{Format: o.Format, Points: total, Frames: make([][][3]float32, frames)}
	if o.Format == MeshCachePC2 {
		c.Version, c.SampleRate = 1, 1
	} else {
		c.Times = make([]float64, frames)
	}
	for f := range frames {
		t := float64(f) / float64(o.FPS)
		if poser != nil {
			poser.Pose(t)
		}
		fr := make([][3]float32, total)
		for _, pt := range parts {
			pos, _ := meshCachePosed(pt, space == "world")
			for v, q := range pos {
				fr[pt.base+v] = axes.toCache(q)
			}
		}
		c.Frames[f] = fr
		if c.Times != nil {
			c.Times[f] = t
		}
	}
	rep.Frames = frames
	return c, rep, nil
}
