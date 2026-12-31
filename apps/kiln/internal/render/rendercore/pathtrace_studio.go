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
	"github.com/nsgo-dev/nsgo/gpu"
)

// studioFloorGlow is the share of its light a studio floor gives back to what stands on it, where it lies partly in shadow.
const studioFloorGlow = 0.6

// StudioGPUSamples is how many samples a pixel gets where the GPU traces a studio and the caller asks for no number. The GPU path tracer finds the small bright softboxes by chance alone, which takes about four times the samples of the CPU's for the same picture, and next to no time.
const StudioGPUSamples = 256

// StudioDeviceGap names what keeps b in a studio off opts' GPU path tracer, by tracing a single ray there, and is empty when the GPU can draw it.
func StudioDeviceGap(b *scenemodel.Built, cam *scene3d.Camera, opts lightbake.CameraRenderOptions) (string, error) {
	if opts.Caustics != nil {
		// The photon map would be built twice.
		return "caustics", nil
	}
	opts.Width, opts.Height, opts.Samples, opts.AdaptiveError = 1, 1, 1, 0
	img, err := lightbake.RenderCamera(b, cam, opts)
	if err != nil {
		return "", err
	}
	return img.FallbackReason, nil
}

// TraceStudio path-traces b in room, the surroundings whose baked light its environment holds, and returns its straight linear colour and coverage, without the room behind it. With paper, the linear colour of the floor b stands on, the lower half of the room is that floor, which shows through glass and lights b from below.
func TraceStudio(b *scenemodel.Built, cam *scene3d.Camera, opts lightbake.CameraRenderOptions, room *render3d.HDRCubemap, paper *math3d.Vec3) (*lightbake.CameraImage, *image.Alpha, error) {
	studio := *b
	env := &studio.Environment
	if paper != nil && env.IBLIntensity > 0 {
		room = floorRoom(room, paper.Scale(studioFloorGlow/env.IBLIntensity))
	}
	env.SkyKind, env.SkyCubemap = sceneformat.SkyHDR, room
	env.Doc.Sky = &sceneformat.SkyDoc{Kind: sceneformat.SkyHDR}
	if opts.Hardware == nil {
		// The softboxes are small and bright, so rays that find them by chance alone leave speckle. The GPU path tracer has none of these and would leave the scene to the CPU, slowly and full of speckle.
		opts.EnvironmentSampling = true
		opts.Sampler, opts.FilterGlossy = lightbake.CameraSamplerSobol, 1
	}
	img, err := lightbake.RenderCamera(&studio, cam, opts)
	if err != nil {
		return nil, nil, err
	}
	alpha, err := traceCoverage(&studio, cam, opts, img)
	if err != nil {
		return nil, nil, err
	}
	invVP, ok := cam.ViewProj().Inverse()
	for i, a := range alpha.Pix {
		if a == 0 {
			img.Pix[i] = math3d.Vec3{}
			continue
		}
		if a == math.MaxUint8 || !ok {
			continue
		}
		// Take the room behind the model out of the pixels it covers in part.
		f := float32(a) / math.MaxUint8
		x := (float32(i%img.Width)+0.5)/float32(img.Width)*2 - 1
		y := 1 - (float32(i/img.Width)+0.5)/float32(img.Height)*2
		dir := invVP.TransformPoint(math3d.Vec3{X: x, Y: y, Z: 1}).Sub(invVP.TransformPoint(math3d.Vec3{X: x, Y: y}))
		s := room.Sample(dir)
		behind := math3d.Vec3{X: s[0], Y: s[1], Z: s[2]}.Scale(env.IBLIntensity * (1 - f))
		c := img.Pix[i].Sub(behind)
		img.Pix[i] = math3d.Vec3{X: max(c.X, 0), Y: max(c.Y, 0), Z: max(c.Z, 0)}.Scale(1 / f)
	}
	return img, alpha, nil
}

// traceCoverage is the share of each pixel of img, which opts rendered of b through cam, that b covers: the same camera rays see a white sky around an unlit b, which costs a fraction of the picture itself.
func traceCoverage(b *scenemodel.Built, cam *scene3d.Camera, opts lightbake.CameraRenderOptions, img *lightbake.CameraImage) (*image.Alpha, error) {
	bare := *b
	bare.Lights = nil
	env := &bare.Environment
	env.Present, env.HasFog = true, false
	env.Ambient.Intensity, env.IBLIntensity = 0, 0
	env.Doc.Sky = &sceneformat.SkyDoc{Kind: sceneformat.SkyColor}
	env.SkyKind, env.SkyCubemap = sceneformat.SkyColor, nil
	env.SkyColor = math3d.Vec3One()
	opts.Bounces, opts.DirectOnly = 0, true
	opts.DiffuseBounces, opts.GlossyBounces, opts.TransmissionBounces = 0, 0, 0
	opts.Caustics, opts.RandomWalkSubsurface = nil, nil
	opts.TransmissiveShadows, opts.EnvironmentSampling = false, false
	opts.AdaptiveError, opts.SamplePlan = 0, img.SamplePlan
	white, err := lightbake.RenderCamera(&bare, cam, opts)
	if err != nil {
		return nil, err
	}
	seen := white.Pix
	if glows(b) {
		env.SkyColor = math3d.Vec3{}
		black, err := lightbake.RenderCamera(&bare, cam, opts)
		if err != nil {
			return nil, err
		}
		for i, c := range black.Pix {
			seen[i] = seen[i].Sub(c)
		}
	}
	alpha := image.NewAlpha(image.Rect(0, 0, img.Width, img.Height))
	for i, c := range seen {
		alpha.Pix[i] = uint8(math.MaxUint8*min(1, max(0, 1-(c.X+c.Y+c.Z)/3)) + 0.5)
	}
	return alpha, nil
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

// floorRoom is room with floor for everything below the horizon.
func floorRoom(room *render3d.HDRCubemap, floor math3d.Vec3) *render3d.HDRCubemap {
	out := *room
	out.Mips = nil
	n := room.Size
	for f := range room.Faces {
		out.Faces[f] = append(out.Faces[f][:0:0], room.Faces[f]...)
		for i := range out.Faces[f] {
			d := render3d.CubeFaceDirection(gpu.CubeFace(f), (float32(i%n)+0.5)/float32(n), (float32(i/n)+0.5)/float32(n))
			t := min(max(-d.Y/d.Len()*8, 0), 1)
			c := &out.Faces[f][i]
			for k, v := range [3]float32{floor.X, floor.Y, floor.Z} {
				c[k] += (v - c[k]) * t
			}
		}
	}
	return &out
}
