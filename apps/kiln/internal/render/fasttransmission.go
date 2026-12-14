package render

import (
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/texsample"
	"image"
	"image/color"
	"math"
)

type previewGlass struct {
	shell          *glassShell
	volume         scenemodel.MaterialVolume
	worldTranspose math3d.Mat4
	thickness      *texsample.Sampler
	factor, ior    float32
	mask           *texsample.Sampler
	alphaBlend     bool
}

func transmits(m *scenemodel.Material) bool {
	return m.Transmission > 0 && !m.Unlit && m.Shader == nil && (m.Metallic < 1 || m.MetallicRoughnessTexture != nil)
}

func hasPreviewGlass(b *scenemodel.Built) bool {
	if b != nil {
		for _, d := range b.Drawables {
			if d == nil {
				continue
			}
			for i := range d.Parts {
				if transmits(&d.Parts[i].Material) {
					return true
				}
			}
		}
		for _, terrain := range b.TerrainList {
			if terrain == nil {
				continue
			}
			for _, layer := range terrain.Foliage {
				if layer == nil {
					continue
				}
				for i := range layer.Parts {
					if transmits(&layer.Parts[i].Material) {
						return true
					}
				}
			}
		}
	}
	return false
}

func (p *fpPartInfo) transmissionAt(t *fpTri, a, b, c float32) float32 {
	g := p.glass
	if g.mask == nil {
		return clamp01f32(g.factor)
	}
	return clamp01f32(g.factor * p.sampleLinearMap(g.mask, t, a, b, c).X)
}

func (p *fpPartInfo) sampleLinearMap(tex *texsample.Sampler, t *fpTri, a, b, c float32) math3d.Vec3 {
	sample := func(u, v float32) math3d.Vec3 {
		uv := p.uvTransform
		s := tex.Sample(float64(u*uv.Scale[0]+uv.Offset[0]), float64(v*uv.Scale[1]+uv.Offset[1]), false)
		return math3d.Vec3{X: float32(s[0]), Y: float32(s[1]), Z: float32(s[2])}
	}
	pos := t.localPosition(a, b, c)
	if p.projection == nil {
		return sample(pos.X, pos.Y)
	}
	w := render3d.EvaluateTerrainTriplanarWeights(t.localNormal(a, b, c), render3d.DefaultTerrainTriplanarSharp)
	return sample(pos.Z, -pos.Y).Scale(w.X).Add(sample(pos.X, pos.Z).Scale(w.Y)).Add(sample(pos.X, -pos.Y).Scale(w.Z))
}

// Opaque color and depth stay immutable while glass ranks resolve across tile boundaries.
type transmissionFrame struct {
	scene       *glassScene
	environment *scenemodel.Environment
	toWorld     math3d.Mat4
	background  *image.RGBA
	tiles       []glassTile
	columns     int
	rank        int32
	depth       []float32
	proj, inv   math3d.Mat4
	ortho       bool
}

func newTransmissionFrame(cam *scene3d.Camera, w, h int) *transmissionFrame {
	proj := cam.ProjMatrix()
	inv, ok := proj.Inverse()
	if !ok {
		return nil
	}
	f := &transmissionFrame{depth: make([]float32, w*h), proj: proj, inv: inv, ortho: cam.Projection.Kind == scene3d.ProjectionOrthographic}
	for i := range f.depth {
		f.depth[i] = 2
	}
	return f
}

// A plane separation in mesh units scales by the length of the world normal pulled back into mesh space. Negative thickness selects the original single-interface approximation.
func (p *fpPartInfo) worldThickness(t *fpTri, n math3d.Vec3, a, b, c float32) float32 {
	g := p.glass
	if g.volume == (scenemodel.MaterialVolume{}) {
		return -1
	}
	thickness := g.volume.ThicknessFactor
	if g.thickness != nil {
		thickness *= p.sampleLinearMap(g.thickness, t, a, b, c).Y
	}
	return thickness * g.worldTranspose.TransformDir(n).Len()
}

type glassRay struct {
	entry, exit         math3d.Vec3
	u, v, cos, path     float32
	reflected, outgoing math3d.Vec3
	sky                 bool
}

// Both screen and scene rays use the same entry angle, exit direction and optical distance. The intermediate direction also lets the screen pass clip a slab against known depth.
func glassInterface(pos, ray, n math3d.Vec3, ior, thickness float32, shell *glassShell) (glassRay, math3d.Vec3, bool) {
	cos := -n.Dot(ray)
	if cos < 0 {
		n = n.Scale(-1)
		cos = -cos
	}
	cos = clamp01f32(cos)
	result := glassRay{entry: pos, exit: pos, cos: cos, outgoing: ray, reflected: ray.Add(n.Scale(2 * cos))}

	if (shell == nil && thickness == 0) || (thickness < 0 && ior == 1) {
		return result, math3d.Vec3{}, false
	}
	eta := 1 / ior
	k := 1 - eta*eta*(1-cos*cos)
	if k <= 0 {
		result.cos = 0
		return result, math3d.Vec3{}, false
	}
	cosT := float32(math.Sqrt(float64(k)))
	dir := ray.Scale(eta).Add(n.Scale(eta*cos - cosT))
	path := max(0, thickness) / cosT
	traced := false
	if shell != nil {
		exit, out, length, ok := shell.trace(pos, dir, ior)
		if ok {
			if out.LenSq() == 0 {
				result.cos, result.path = 0, length
				return result, math3d.Vec3{}, false
			}
			pos, dir, path = exit, out, length
			traced = true
		}
	}
	result.path = path
	if traced || thickness < 0 {
		result.exit = pos
		result.outgoing = dir
	} else {
		result.exit = pos.Add(dir.Scale(path))
	}
	return result, dir, traced
}

// Trace closed glass to its exit. Open surfaces and missed intersections use the authored parallel slab.
func (f *transmissionFrame) refract(x, y int, z float32, n math3d.Vec3, ior, thickness float32, shell *glassShell) glassRay {
	w, h := f.background.Rect.Dx(), f.background.Rect.Dy()
	px, py := float32(x), float32(y)
	ndc := math3d.Vec3{X: 2*(px+.5)/float32(w) - 1, Y: 1 - 2*(py+.5)/float32(h), Z: z}
	pos := f.inv.TransformPoint(ndc)
	ray := math3d.Vec3{Z: -1}
	if !f.ortho {
		ray = pos.Norm()
	}
	result, dir, traced := glassInterface(pos, ray, n, ior, thickness, shell)
	result.u, result.v = px, py
	_, bg := f.behind(x, y, z, -1)
	result.sky = bg > 1
	if dir.LenSq() == 0 {
		return result
	}
	if traced {
		pos = result.exit
	}
	path := result.path
	hasDepth := bg <= 1 && bg > z
	ndc.Z = bg
	depth := float32(0)
	if hasDepth {
		depth = f.inv.TransformPoint(ndc).Z
	}
	if !hasDepth || dir.Z >= -1e-5 {
		result.sky = true
		return result
	}
	travel := (depth - pos.Z) / dir.Z
	if travel < 0 {
		return result
	}
	if !traced && thickness >= 0 {
		path = min(path, travel)
		result.path = path
		pos = pos.Add(dir.Scale(path))
		result.exit = pos
		dir = ray
		travel = (depth - pos.Z) / dir.Z
	}
	if ior == 1 {
		return result
	}
	// Correct the target plane at the displaced pixel. If two depth discontinuities alternate, keep the closer intersection.
	previous := float32(-1)
	for step := 0; ; step++ {
		hit := f.proj.TransformPoint(pos.Add(dir.Scale(travel)))
		if !(hit.X >= -1 && hit.X <= 1 && hit.Y >= -1 && hit.Y <= 1) {
			result.u, result.v = px, py
			result.sky = true
			return result
		}
		u, v := (hit.X+1)*.5*float32(w)-.5, (1-hit.Y)*.5*float32(h)-.5
		result.u, result.v = u, v
		if !traced && f.environment == nil && f.scene == nil {
			return result
		}
		_, next := f.behind(min(w-1, int(u+.5)), min(h-1, int(v+.5)), z, -1)
		result.sky = next > 1
		if !traced || step == 3 || next <= z || next > 1 || abs32(next-bg) < 1e-6 || abs32(next-previous) < 1e-6 && next > bg {
			return result
		}
		hit.Z = next
		t := (f.inv.TransformPoint(hit).Z - pos.Z) / dir.Z
		if t < 0 {
			return result
		}
		previous, bg, travel = bg, next, t
	}
}

func (f *transmissionFrame) transmit(x, y int, z float32, n, base math3d.Vec3, src color.RGBA, glass *previewGlass, paint animeSurface, amount, thickness float32, part int32, ray *sceneSample) color.RGBA {
	if amount <= 0 {
		return src
	}
	ior := max(1, glass.ior)
	var hit glassRay
	var bg math3d.Vec3
	roughness := clamp01f32(paint.roughness)
	if ray == nil {
		hit = f.refract(x, y, z, n, ior, thickness, glass.shell)
		bg = f.glassBackground(hit, x, y, z, roughness, part, glass.shell != nil)
	} else {
		hit, _, _ = glassInterface(ray.point, ray.direction, n, ior, thickness, glass.shell)
		bg = ray.fallback
		if f.environment != nil {
			bg = f.skyLight(hit.outgoing, roughness)
		}
	}
	cos, path := hit.cos, hit.path
	metal := clamp01f32(paint.metallic)
	r := (ior - 1) / (ior + 1)
	m := 1 - cos
	if ior == 1 && cos > 0 {
		m = 0
	}
	through := amount * (1 - metal) * (1 - m*m*m*m*m)

	// Partition visits using dielectric Fresnel reflectance. Keep tint and absorption in the per-channel evaluation below.
	fresnel := r*r + (1-r*r)*m*m*m*m*m
	reflected := 0
	if ray != nil {
		reflected = int(float32(ray.remaining)*fresnel + .5)
		if through > 0 {
			bg, _ = f.scene.trace(hit.exit, hit.outgoing, bg, part, ray.remaining-reflected)
		}
	}
	var reflection math3d.Vec3
	reflectedScene := false
	if fresnel > 0 || metal > 0 {
		if f.environment != nil {
			reflection = f.skyLight(hit.reflected, roughness)
		} else {
			reflection = math3d.Vec3{X: float32(previewLinear[src.R]), Y: float32(previewLinear[src.G]), Z: float32(previewLinear[src.B])}
		}
		if ray == nil {
			reflection, reflectedScene = f.scene.sample(hit.entry, hit.reflected, reflection, roughness, part)
		} else {
			reflection, reflectedScene = f.scene.trace(hit.entry, hit.reflected, reflection, part, reflected)
		}
	}
	// Beer-Lambert attenuation applies only to light that traverses the medium.
	if volume := glass.volume; path > 0 && volume.AttenuationDistance > 0 && !math.IsInf(float64(volume.AttenuationDistance), 1) {
		exponent := float64(path) / float64(volume.AttenuationDistance)
		filter := func(c float32) float32 { return float32(math.Pow(float64(clamp01f32(c)), exponent)) }
		bg.X *= filter(volume.AttenuationColor.X)
		bg.Y *= filter(volume.AttenuationColor.Y)
		bg.Z *= filter(volume.AttenuationColor.Z)
	}
	channel := func(c uint8, tint, behind, reflected float32) uint8 {
		f0 := r*r*(1-metal) + tint*metal
		weight := through * (1 - clamp01f32(f0))
		reflectWeight := float32(0)
		if f.environment != nil || reflectedScene {
			// The ray replaces only the reflected fraction of the transmissive dielectric.
			reflectWeight = amount*(1-metal) - weight
		}
		return previewChannel(float32(previewLinear[c])*(1-weight-reflectWeight) + reflectWeight*reflected + weight*tint*behind)
	}
	return color.RGBA{R: channel(src.R, base.X, bg.X, reflection.X), G: channel(src.G, base.Y, bg.Y, reflection.Y), B: channel(src.B, base.Z, bg.Z, reflection.Z), A: 255}
}

func (f *transmissionFrame) sample(u, v, z float32, x, y int, roughness float32, part int32) math3d.Vec3 {
	w, h := f.background.Rect.Dx(), f.background.Rect.Dy()
	read := func(i, j int) math3d.Vec3 {
		i, j = min(w-1, max(0, i)), min(h-1, max(0, j))
		// Do not pull a foreground object through the glass.
		if f.depth[j*w+i] <= z {
			i, j = x, y
		}
		exclude := part
		if i == x && j == y {
			exclude = -1
		}
		c, _ := f.behind(i, j, z, exclude)
		return math3d.Vec3{X: float32(previewLinear[c.R]), Y: float32(previewLinear[c.G]), Z: float32(previewLinear[c.B])}
	}
	tap := func(a, b float32) math3d.Vec3 {
		i, j := int(math.Floor(float64(a))), int(math.Floor(float64(b)))
		tx, ty := a-float32(i), b-float32(j)
		upper := read(i, j).Scale(1 - tx).Add(read(i+1, j).Scale(tx))
		lower := read(i, j+1).Scale(1 - tx).Add(read(i+1, j+1).Scale(tx))
		return upper.Scale(1 - ty).Add(lower.Scale(ty))
	}
	center := tap(u, v)
	if roughness <= .08 {
		return center
	}
	d := roughness * roughness * 3
	return center.Scale(2).Add(tap(u+d, v)).Add(tap(u-d, v)).Add(tap(u, v+d)).Add(tap(u, v-d)).Scale(1. / 6)
}
