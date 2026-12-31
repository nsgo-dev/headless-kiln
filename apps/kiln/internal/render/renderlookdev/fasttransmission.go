package renderlookdev

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texsample"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func (p *FpPartInfo) TransmissionAt(t *FpTri, a, b, c float32) float32 {
	g := p.Glass
	if g.Mask == nil {
		return rendercore.Clamp01f32(g.Factor)
	}
	return rendercore.Clamp01f32(g.Factor * p.SampleLinearMap(g.Mask, p.MaskTransform, t, a, b, c).X)
}

func (p *FpPartInfo) SampleLinearMap(tex *texsample.Sampler, uv render3d.UVTransform, t *FpTri, a, b, c float32) math3d.Vec3 {
	sample := func(u, v float32) math3d.Vec3 {
		at := math3d.Vec2{X: u*uv.Scale[0] + uv.Offset[0], Y: v*uv.Scale[1] + uv.Offset[1]}
		if p.Projection == nil && uvTurned(uv) {
			at = uv.Apply(math3d.Vec2{X: u, Y: v})
		}
		s := tex.Sample(float64(at.X), float64(at.Y), false)
		return math3d.Vec3{X: float32(s[0]), Y: float32(s[1]), Z: float32(s[2])}
	}
	pos := t.LocalPosition(a, b, c)
	if p.Projection == nil {
		return sample(pos.X, pos.Y)
	}
	w := render3d.EvaluateTerrainTriplanarWeights(t.LocalNormal(a, b, c), render3d.DefaultTerrainTriplanarSharp)
	return sample(pos.Z, -pos.Y).Scale(w.X).Add(sample(pos.X, pos.Z).Scale(w.Y)).Add(sample(pos.X, -pos.Y).Scale(w.Z))
}

// Opaque color and depth stay immutable while glass ranks resolve across tile boundaries.
type TransmissionFrame struct {
	Scene       *GlassScene `json:"-" yaml:"-" xml:"-"`
	Environment *scenemodel.Environment
	ToWorld     math3d.Mat4 `json:"-" yaml:"-" xml:"-"`
	Background  *image.RGBA `json:"-" yaml:"-" xml:"-"`
	// Backdrop is the colour glass shows where Background is clear.
	Backdrop  color.RGBA
	Tiles     []GlassTile
	Columns   int `json:"-" yaml:"-" xml:"-"`
	rank      int32
	Depth     []float32
	Proj, inv math3d.Mat4 `json:"-" yaml:"-" xml:"-"`
	ortho     bool
}

func NewTransmissionFrame(cam *scene3d.Camera, w, h int) *TransmissionFrame {
	proj := cam.ProjMatrix()
	inv, ok := proj.Inverse()
	if !ok {
		return nil
	}
	f := &TransmissionFrame{Depth: make([]float32, w*h), Proj: proj, inv: inv, ortho: cam.Projection.Kind == scene3d.ProjectionOrthographic}
	for i := range f.Depth {
		f.Depth[i] = 2
	}
	return f
}

// A plane separation in mesh units scales by the length of the world normal pulled back into mesh space. Negative thickness selects the original single-interface approximation.
func (p *FpPartInfo) WorldThickness(t *FpTri, n math3d.Vec3, a, b, c float32) float32 {
	g := p.Glass
	if g.Volume == (scenemodel.MaterialVolume{}) {
		return -1
	}
	thickness := g.Volume.ThicknessFactor
	if g.Thickness != nil {
		thickness *= p.SampleLinearMap(g.Thickness, p.ThickTransform, t, a, b, c).Y
	}
	return thickness * g.WorldTranspose.TransformDir(n).Len()
}

// Trace closed glass to its exit. Open surfaces and missed intersections use the authored parallel slab.
func (f *TransmissionFrame) Refract(x, y int, z float32, n math3d.Vec3, ior, thickness float32, shell *rendercore.GlassShell) rendercore.GlassRay {
	w, h := f.Background.Rect.Dx(), f.Background.Rect.Dy()
	px, py := float32(x), float32(y)
	ndc := math3d.Vec3{X: 2*(px+.5)/float32(w) - 1, Y: 1 - 2*(py+.5)/float32(h), Z: z}
	pos := f.inv.TransformPoint(ndc)
	ray := math3d.Vec3{Z: -1}
	if !f.ortho {
		ray = pos.Norm()
	}
	result, dir, traced := rendercore.GlassInterface(pos, ray, n, ior, thickness, shell)
	result.U, result.V = px, py
	_, bg := f.behind(x, y, z, -1)
	result.Sky = bg > 1
	if dir.LenSq() == 0 {
		return result
	}
	if traced {
		pos = result.Exit
	}
	path := result.Path
	hasDepth := bg <= 1 && bg > z
	ndc.Z = bg
	depth := float32(0)
	if hasDepth {
		depth = f.inv.TransformPoint(ndc).Z
	}
	if !hasDepth || dir.Z >= -1e-5 {
		result.Sky = true
		return result
	}
	travel := (depth - pos.Z) / dir.Z
	if travel < 0 {
		return result
	}
	if !traced && thickness >= 0 {
		path = min(path, travel)
		result.Path = path
		pos = pos.Add(dir.Scale(path))
		result.Exit = pos
		dir = ray
		travel = (depth - pos.Z) / dir.Z
	}
	if ior == 1 {
		return result
	}
	// Correct the target plane at the displaced pixel. If two depth discontinuities alternate, keep the closer intersection.
	previous := float32(-1)
	for step := 0; ; step++ {
		hit := f.Proj.TransformPoint(pos.Add(dir.Scale(travel)))
		if !(hit.X >= -1 && hit.X <= 1 && hit.Y >= -1 && hit.Y <= 1) {
			result.U, result.V = px, py
			result.Sky = true
			return result
		}
		u, v := (hit.X+1)*.5*float32(w)-.5, (1-hit.Y)*.5*float32(h)-.5
		result.U, result.V = u, v
		if !traced && f.Environment == nil && f.Scene == nil {
			return result
		}
		_, next := f.behind(min(w-1, int(u+.5)), min(h-1, int(v+.5)), z, -1)
		result.Sky = next > 1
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

func (f *TransmissionFrame) Transmit(x, y int, z float32, n, base math3d.Vec3, src color.RGBA, glass *rendercore.PreviewGlass, paint rendercore.AnimeSurface, amount, thickness float32, part int32, ray *SceneSample) color.RGBA {
	if amount <= 0 {
		return src
	}
	ior := max(1, glass.Ior)
	var hit rendercore.GlassRay
	var bg math3d.Vec3
	roughness := rendercore.Clamp01f32(paint.Roughness)
	if ray == nil {
		hit = f.Refract(x, y, z, n, ior, thickness, glass.Shell)
		bg = f.GlassBackground(hit, x, y, z, roughness, part, glass.Shell != nil)
	} else {
		hit, _, _ = rendercore.GlassInterface(ray.Point, ray.Direction, n, ior, thickness, glass.Shell)
		bg = ray.fallback
		if f.Environment != nil {
			bg = f.SkyLight(hit.Outgoing, roughness)
		}
	}
	cos, path := hit.Cos, hit.Path
	metal := rendercore.Clamp01f32(paint.Metallic)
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
			bg, _ = f.Scene.Trace(hit.Exit, hit.Outgoing, bg, part, ray.remaining-reflected)
		}
	}
	var reflection math3d.Vec3
	reflectedScene := false
	if fresnel > 0 || metal > 0 {
		if f.Environment != nil {
			reflection = f.SkyLight(hit.Reflected, roughness)
		} else {
			reflection = math3d.Vec3{X: float32(PreviewLinear[src.R]), Y: float32(PreviewLinear[src.G]), Z: float32(PreviewLinear[src.B])}
		}
		if ray == nil {
			reflection, reflectedScene = f.Scene.Sample(hit.Entry, hit.Reflected, reflection, roughness, part)
		} else {
			reflection, reflectedScene = f.Scene.Trace(hit.Entry, hit.Reflected, reflection, part, reflected)
		}
	}
	// Beer-Lambert attenuation applies only to light that traverses the medium.
	if volume := glass.Volume; path > 0 && volume.AttenuationDistance > 0 && !math.IsInf(float64(volume.AttenuationDistance), 1) {
		exponent := float64(path) / float64(volume.AttenuationDistance)
		filter := func(c float32) float32 { return float32(math.Pow(float64(rendercore.Clamp01f32(c)), exponent)) }
		bg.X *= filter(volume.AttenuationColor.X)
		bg.Y *= filter(volume.AttenuationColor.Y)
		bg.Z *= filter(volume.AttenuationColor.Z)
	}
	channel := func(c uint8, tint, behind, reflected float32) uint8 {
		f0 := r*r*(1-metal) + tint*metal
		weight := through * (1 - rendercore.Clamp01f32(f0))
		reflectWeight := float32(0)
		if f.Environment != nil || reflectedScene {
			// The ray replaces only the reflected fraction of the transmissive dielectric.
			reflectWeight = amount*(1-metal) - weight
		}
		return previewChannel(float32(PreviewLinear[c])*(1-weight-reflectWeight) + reflectWeight*reflected + weight*tint*behind)
	}
	return color.RGBA{R: channel(src.R, base.X, bg.X, reflection.X), G: channel(src.G, base.Y, bg.Y, reflection.Y), B: channel(src.B, base.Z, bg.Z, reflection.Z), A: 255}
}

func (f *TransmissionFrame) Sample(u, v, z float32, x, y int, roughness float32, part int32) math3d.Vec3 {
	w, h := f.Background.Rect.Dx(), f.Background.Rect.Dy()
	read := func(i, j int) math3d.Vec3 {
		i, j = min(w-1, max(0, i)), min(h-1, max(0, j))
		// Do not pull a foreground object through the glass.
		if f.Depth[j*w+i] <= z {
			i, j = x, y
		}
		exclude := part
		if i == x && j == y {
			exclude = -1
		}
		c, _ := f.behind(i, j, z, exclude)
		if c.A == 0 {
			c = f.Backdrop
		}
		return math3d.Vec3{X: float32(PreviewLinear[c.R]), Y: float32(PreviewLinear[c.G]), Z: float32(PreviewLinear[c.B])}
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
