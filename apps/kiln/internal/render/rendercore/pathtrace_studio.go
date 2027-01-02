package rendercore

import (
	"image"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// FinishFunc works on a traced picture while it still holds its surroundings, as a denoiser must.
type FinishFunc func(*lightbake.CameraImage) (*lightbake.CameraImage, error)

// Caustics is why a picture with caustics is not traced on the GPU.
var Caustics = lightbake.CameraFallback{Reason: "caustics", Feature: "caustics"}

// StudioDeviceGap names what keeps b in a studio off opts' GPU path tracer, by tracing a single ray of its picture there, and is zero when the GPU can draw it. The ray runs the picture's own pipeline, which a driver may take seconds to compile the first time.
func StudioDeviceGap(t *Tracer, b *scenemodel.Built, cam *scene3d.Camera, opts lightbake.CameraRenderOptions, in Studio) (lightbake.CameraFallback, error) {
	if opts.Caustics != nil {
		// The photon map would be built twice.
		return Caustics, nil
	}
	studio, opts := studioPicture(b, opts, in)
	opts.Width, opts.Height, opts.Samples, opts.OnHost = 1, 1, 1, nil
	// The driver compiles the coverage's pipeline beside the picture's.
	var plan *lightbake.CameraSamplePlan
	if opts.AdaptiveError > 0 {
		plan = &lightbake.CameraSamplePlan{Width: 1, Height: 1, Counts: []uint32{1}}
	}
	bare, bareOpts := behindPicture(studio, opts, plan, nil)
	if err := t.Prepare(bare, cam, bareOpts); err != nil {
		return lightbake.CameraFallback{}, err
	}
	img, err := t.Render(studio, cam, opts)
	if err != nil {
		return lightbake.CameraFallback{}, err
	}
	return img.Fallback, nil
}

// Studio is the room a model is path-traced in, and the softboxes that hang in it on their own, or nil Lamps when none do. The model sees and reflects them; the camera does not see them past it.
type Studio struct {
	Room, Lamps *render3d.HDRCubemap
}

// studioPicture is b in the surroundings of in, and opts as its picture is traced there.
func studioPicture(b *scenemodel.Built, opts lightbake.CameraRenderOptions, in Studio) (*scenemodel.Built, lightbake.CameraRenderOptions) {
	studio := *b
	env := &studio.Environment
	env.SkyKind, env.SkyCubemap = sceneformat.SkyHDR, in.Room
	env.Doc.Sky = &sceneformat.SkyDoc{Kind: sceneformat.SkyHDR}
	// The softboxes are small and bright, so rays that find them by chance alone leave speckle.
	opts.EnvironmentSampling = true
	opts.Sampler, opts.FilterGlossy = lightbake.CameraSamplerSobol, 1
	return &studio, opts
}

// TraceStudio path-traces b, in the surroundings whose baked light its environment holds, and returns its straight linear colour and coverage, without the room behind it. finish, when it is not nil, replaces the traced picture before the room behind b is taken out of it.
func TraceStudio(t *Tracer, b *scenemodel.Built, cam *scene3d.Camera, opts lightbake.CameraRenderOptions, in Studio, finish FinishFunc) (*lightbake.CameraImage, *image.Alpha, error) {
	studio, opts := studioPicture(b, opts, in)
	env := &studio.Environment
	img, err := t.Render(studio, cam, opts)
	if err != nil {
		return nil, nil, err
	}
	covered, err := traceCoverage(t, studio, cam, opts, img)
	if err != nil {
		return nil, nil, err
	}
	behind := newBackView(cam, img.Width, img.Height, env.IBLIntensity)
	if behind.sees(in.Lamps, covered) {
		// A lamp behind the edge of b is far brighter than b, so what a denoiser or the rounding of the coverage leaves of it would show as a jagged white line.
		lamps, err := traceBehind(t, studio, cam, opts, img, in.Lamps)
		if err != nil {
			return nil, nil, err
		}
		for i, c := range lamps {
			img.Pix[i] = above0(img.Pix[i].Sub(c.Scale(env.IBLIntensity)))
		}
	}
	if finish != nil {
		if img, err = finish(img); err != nil {
			return nil, nil, err
		}
	}
	alpha := image.NewAlpha(image.Rect(0, 0, img.Width, img.Height))
	for i, f := range covered {
		a := uint8(math.MaxUint8*f + 0.5)
		alpha.Pix[i] = a
		if a == 0 {
			img.Pix[i] = math3d.Vec3{}
			continue
		}
		if a == math.MaxUint8 {
			continue
		}
		// Take the room behind the model out of the pixels it covers in part.
		f = float32(a) / math.MaxUint8
		img.Pix[i] = above0(img.Pix[i].Sub(behind.at(in.Room, i).Sub(behind.at(in.Lamps, i)).Scale(1 - f))).Scale(1 / f)
	}
	return img, alpha, nil
}

// above0 is c without its negative channels.
func above0(c math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: max(c.X, 0), Y: max(c.Y, 0), Z: max(c.Z, 0)}
}

// backView looks past a model at the room around it.
type backView struct {
	invVP         math3d.Mat4
	width, height int
	intensity     float32
	ok            bool
}

func newBackView(cam *scene3d.Camera, width, height int, intensity float32) backView {
	invVP, ok := cam.ViewProj().Inverse()
	return backView{invVP: invVP, width: width, height: height, intensity: intensity, ok: ok}
}

// at is the light of room, which may be nil, that reaches the camera at the middle of pixel i.
func (v backView) at(room *render3d.HDRCubemap, i int) math3d.Vec3 {
	if !v.ok || room == nil {
		return math3d.Vec3{}
	}
	x := (float32(i%v.width)+0.5)/float32(v.width)*2 - 1
	y := 1 - (float32(i/v.width)+0.5)/float32(v.height)*2
	s := room.Sample(v.invVP.TransformPoint(math3d.Vec3{X: x, Y: y, Z: 1}).Sub(v.invVP.TransformPoint(math3d.Vec3{X: x, Y: y})))
	return math3d.Vec3{X: s[0], Y: s[1], Z: s[2]}.Scale(v.intensity)
}

// sees reports whether the camera sees lamps past a model that covers each pixel by covered.
func (v backView) sees(lamps *render3d.HDRCubemap, covered []float32) bool {
	if lamps == nil {
		return false
	}
	for i, f := range covered {
		if f < 1 && v.at(lamps, i) != (math3d.Vec3{}) {
			return true
		}
	}
	return false
}

// traceCoverage is the share, 0 to 1, of each pixel of img, which opts rendered of b through cam, that b covers: the same camera rays see a white sky around an unlit b, which costs a fraction of the picture itself.
func traceCoverage(t *Tracer, b *scenemodel.Built, cam *scene3d.Camera, opts lightbake.CameraRenderOptions, img *lightbake.CameraImage) ([]float32, error) {
	seen, err := traceBehind(t, b, cam, opts, img, nil)
	if err != nil {
		return nil, err
	}
	covered := make([]float32, len(seen))
	for i, c := range seen {
		covered[i] = min(1, max(0, 1-(c.X+c.Y+c.Z)/3))
	}
	return covered, nil
}

// behindPicture is b without any light, in front of sky or of a white sky when it is nil, and opts as the camera rays of a picture with opts and the sample counts of plan look past b there.
func behindPicture(b *scenemodel.Built, opts lightbake.CameraRenderOptions, plan *lightbake.CameraSamplePlan, sky *render3d.HDRCubemap) (*scenemodel.Built, lightbake.CameraRenderOptions) {
	bare := *b
	bare.Lights = nil
	env := &bare.Environment
	env.Present, env.HasFog = true, false
	env.Ambient.Intensity, env.IBLIntensity = 0, 0
	if sky != nil {
		showSky(&bare, sceneformat.SkyHDR, sky, math3d.Vec3{})
	} else {
		showSky(&bare, sceneformat.SkyColor, nil, math3d.Vec3One())
	}
	opts.Bounces, opts.DirectOnly = 0, true
	opts.DiffuseBounces, opts.GlossyBounces, opts.TransmissionBounces = 0, 0, 0
	opts.Caustics, opts.RandomWalkSubsurface = nil, nil
	opts.TransmissiveShadows, opts.EnvironmentSampling = false, false
	opts.AdaptiveError, opts.SamplePlan = 0, plan
	return &bare, opts
}

// showSky puts b in front of a sky of kind.
func showSky(b *scenemodel.Built, kind sceneformat.SkyKind, sky *render3d.HDRCubemap, color math3d.Vec3) {
	env := &b.Environment
	env.Doc.Sky = &sceneformat.SkyDoc{Kind: kind}
	env.SkyKind, env.SkyCubemap, env.SkyColor = kind, sky, color
}

// traceBehind is what the camera rays of img, which opts rendered of b through cam, see of sky past b, or of a white sky when it is nil.
func traceBehind(t *Tracer, b *scenemodel.Built, cam *scene3d.Camera, opts lightbake.CameraRenderOptions, img *lightbake.CameraImage, sky *render3d.HDRCubemap) ([]math3d.Vec3, error) {
	bare, opts := behindPicture(b, opts, img.SamplePlan, sky)
	lit, err := t.Render(bare, cam, opts)
	if err != nil {
		return nil, err
	}
	seen := lit.Pix
	if glows(b) {
		showSky(bare, sceneformat.SkyColor, nil, math3d.Vec3{})
		black, err := t.Render(bare, cam, opts)
		if err != nil {
			return nil, err
		}
		for i, c := range black.Pix {
			seen[i] = seen[i].Sub(c)
		}
	}
	return seen, nil
}

// glows reports whether some surface of b can be seen without a light on it.
func glows(b *scenemodel.Built) bool {
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			if m := &d.Parts[i].Material; m.Unlit || m.Emissive != (math3d.Vec3{}) || m.ShaderGraph != nil {
				return true
			}
		}
	}
	return false
}
