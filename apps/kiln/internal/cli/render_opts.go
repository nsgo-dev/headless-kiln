package cli

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"math"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/game/pkg/scene3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

const (
	rendererRaster    = "raster"
	rendererPathtrace = "pathtrace"
)

// outputFlags holds the render-output flags shared by kiln render and kiln frames (but not check or inspect).
type outputFlags struct {
	transparent   bool
	format        string
	shading       string
	renderer      string
	spp           int
	bounces       int
	seed          uint64
	probes        string
	motionBlur    int
	shutter       float64
	panorama      string
	motionPath    string
	motionPathIDs []string
}

func addOutputFlags(fs *flag.FlagSet) *outputFlags {
	o := &outputFlags{
		format:     render.FormatPNG,
		shading:    render.ShadingLit,
		renderer:   rendererRaster,
		spp:        64,
		bounces:    3,
		seed:       1,
		probes:     "auto",
		motionBlur: 1,
		shutter:    render.DefaultShutter,
	}
	fs.BoolVar(&o.transparent, "transparent", false, "write the background (sky and clear color) as alpha 0 in RGBA PNG; the sky still lights the scene through IBL")
	fs.StringVar(&o.format, "format", render.FormatPNG, "output PNG bit depth `format`: png (8-bit sRGB) or png16 (16-bit tone-mapped from linear RGBA16Float)")
	fs.StringVar(&o.shading, "shading", render.ShadingLit, "shading `mode`: lit, unlit, depth, normal or id")
	fs.StringVar(&o.renderer, "renderer", rendererRaster, "renderer `backend`: raster (software GPU) or pathtrace (offline CPU path tracer)")
	fs.IntVar(&o.spp, "spp", 64, fmt.Sprintf("path tracer samples per pixel `N` (1-%d; needs -renderer pathtrace)", lightbake.MaxCameraSamples))
	fs.IntVar(&o.bounces, "bounces", 3, fmt.Sprintf("path tracer indirect bounces `N` (0-%d; needs -renderer pathtrace)", lightbake.MaxCameraBounces))
	fs.Uint64Var(&o.seed, "seed", 1, "path tracer deterministic random `seed` (positive; needs -renderer pathtrace)")
	fs.StringVar(&o.probes, "probes", "auto", "unbaked reflectionProbe and lightProbeGrid `mode`: auto (bake at authored pose, cached by scene hash) or off")
	fs.IntVar(&o.motionBlur, "motion-blur", 1, fmt.Sprintf("sub-frame motion-blur samples `N` per frame (1-%d, 1 disables motion blur; needs -anim). Cost grows linearly with N", render.MaxMotionBlurSamples))
	fs.Float64Var(&o.shutter, "shutter", render.DefaultShutter, "shutter open fraction `F` of one frame interval (0 < F <= 1; needs -anim)")
	fs.StringVar(&o.panorama, "panorama", "", "panoramic projection `mode`: equirect renders a 360x180 equirectangular image from 6 cube faces of ceil(W/pi) px (needs 2:1 -size)")
	fs.StringVar(&o.motionPath, "motion-path", "", "comma-separated object `ids` whose animated world-space path is drawn over the rendered image (needs -anim)")
	return o
}

func (o *outputFlags) validate(fs *flag.FlagSet, c *common) error {
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

	o.format = strings.ToLower(strings.TrimSpace(o.format))
	if o.format != render.FormatPNG && o.format != render.FormatPNG16 {
		return usagef("-format must be %q or %q, got %q", render.FormatPNG, render.FormatPNG16, o.format)
	}
	o.shading = strings.ToLower(strings.TrimSpace(o.shading))
	if _, err := render.ParseShading(o.shading); err != nil {
		return usagef("-shading must be lit, unlit, depth, normal or id, got %q", o.shading)
	}
	o.renderer = strings.ToLower(strings.TrimSpace(o.renderer))
	switch o.renderer {
	case rendererRaster:
		for _, name := range []string{"spp", "bounces", "seed"} {
			if set[name] {
				return usagef("-%s needs -renderer pathtrace", name)
			}
		}
	case rendererPathtrace:
		for _, name := range []string{"msaa", "ss", "fxaa", "shading", "fog-shadow-samples", "transparent", "panorama", "probes"} {
			if set[name] {
				return usagef("-%s does not apply to -renderer pathtrace", name)
			}
		}
		if o.format != render.FormatPNG {
			return usagef("-format %s does not apply to -renderer pathtrace", o.format)
		}
		if o.spp < 1 || o.spp > lightbake.MaxCameraSamples {
			return usagef("-spp must be between 1 and %d, got %d", lightbake.MaxCameraSamples, o.spp)
		}
		if o.bounces < 0 || o.bounces > lightbake.MaxCameraBounces {
			return usagef("-bounces must be between 0 and %d, got %d", lightbake.MaxCameraBounces, o.bounces)
		}
		if o.seed == 0 {
			return usagef("-seed must be positive")
		}
		if c.size.W > lightbake.MaxCameraImageSize || c.size.H > lightbake.MaxCameraImageSize {
			return usagef("-size must be at most %dx%d with -renderer pathtrace, got %s", lightbake.MaxCameraImageSize, lightbake.MaxCameraImageSize, c.size.String())
		}
	default:
		return usagef("-renderer must be %q or %q, got %q", rendererRaster, rendererPathtrace, o.renderer)
	}
	o.probes = strings.ToLower(strings.TrimSpace(o.probes))
	if o.probes != "auto" && o.probes != "off" {
		return usagef("-probes must be auto or off, got %q", o.probes)
	}
	o.panorama = strings.ToLower(strings.TrimSpace(o.panorama))
	if o.panorama != "" && o.panorama != render.PanoramaEquirect {
		return usagef("-panorama must be %q, got %q", render.PanoramaEquirect, o.panorama)
	}
	if o.panorama == render.PanoramaEquirect {
		if c.size.W != 2*c.size.H {
			return usagef("-panorama equirect requires a 2:1 -size (W == 2*H), got %dx%d (for example %dx%d)", c.size.W, c.size.H, 2*c.size.H, c.size.H)
		}
		face := render.PanoramaFaceSize(c.size.W)
		if face*c.ss > maxEdge {
			return usagef("-panorama equirect with -size %s and -ss %d needs %dx%d faces, larger than %dx%d", c.size.String(), c.ss, face*c.ss, face*c.ss, maxEdge, maxEdge)
		}
	}
	if o.motionBlur < 1 || o.motionBlur > render.MaxMotionBlurSamples {
		return usagef("-motion-blur must be between 1 and %d, got %d", render.MaxMotionBlurSamples, o.motionBlur)
	}
	if math.IsNaN(o.shutter) || math.IsInf(o.shutter, 0) || o.shutter <= 0 || o.shutter > 1 {
		return usagef("-shutter must be in (0, 1], got %v", o.shutter)
	}
	if c.anim == "" {
		var bad []string
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "motion-blur" || f.Name == "shutter" {
				bad = append(bad, "-"+f.Name)
			}
		})
		if len(bad) == 1 {
			return usagef("%s needs -anim, the cutscene it blurs", bad[0])
		}
		if len(bad) == 2 {
			return usagef("%s need -anim, the cutscene they blur", strings.Join(bad, " and "))
		}
	}
	ids, err := parseIDs(o.motionPath)
	if err != nil {
		return err
	}
	if len(ids) > 0 && c.anim == "" {
		return usagef("-motion-path needs -anim, whose frames it samples")
	}
	if len(ids) > 0 && o.panorama != "" {
		return usagef("-motion-path cannot be used with -panorama")
	}
	o.motionPathIDs = ids
	return nil
}

// prepareMotionPaths validates ids against the scene and sweeps the animation once to collect world-space trajectories (restoring the rest pose).
func prepareMotionPaths(sc *scene.Scene, clip *anim.Clip, ids []string) (map[string][][3]float32, error) {
	if len(ids) == 0 || clip == nil {
		return nil, nil
	}
	for _, id := range ids {
		if sc.Built.Objects[id] == nil {
			return nil, usagef("-motion-path: unknown object id %q", id)
		}
	}
	analysis, _ := anim.Sweep(clip, ids)
	return analysis.Tracks, nil
}

// projectMotionPaths projects swept world positions through cam into w x h screen coordinates.
func projectMotionPaths(cam *scene3d.Camera, w, h int, ids []string, tracks map[string][][3]float32) []media.MotionPath {
	if cam == nil || len(ids) == 0 || len(tracks) == 0 {
		return nil
	}
	view := cam.ViewMatrix()
	fw, fh := float32(w), float32(h)
	out := make([]media.MotionPath, 0, len(ids))
	for _, id := range ids {
		worldPts := tracks[id]
		pts := make([]media.MotionPathPoint, len(worldPts))
		for i, wp := range worldPts {
			p := math3d.Vec3{X: wp[0], Y: wp[1], Z: wp[2]}
			inFront := view.TransformPoint(p).Z < -1e-6
			if inFront {
				sc, _, _ := cam.WorldToScreen(p, fw, fh)
				pts[i] = media.MotionPathPoint{
					X:       int(math.Round(float64(sc.X))),
					Y:       int(math.Round(float64(sc.Y))),
					InFront: true,
				}
			}
		}
		out = append(out, media.MotionPath{ID: id, Points: pts})
	}
	return out
}

// poseFrameIndex returns the 1-based frame index for kiln render's current pose (-frame if set, else nearest frame to t).
func poseFrameIndex(c *common, clip *anim.Clip, t time.Duration) int {
	if clip == nil || clip.Frames <= 0 {
		return 0
	}
	if c.frame > 0 {
		return c.frame
	}
	n := int(math.Round(t.Seconds()*float64(clip.FPS))) + 1
	if n < 1 {
		return 1
	}
	if n > clip.Frames {
		return clip.Frames
	}
	return n
}

// applyMotionPathOverlay draws projected motion paths onto img (and preview when distinct) at the output resolution.
func applyMotionPathOverlay(img image.Image, preview *image.RGBA, cam *scene3d.Camera, ids []string, tracks map[string][][3]float32, fps int, loop bool, currentFrame int) (image.Image, *image.RGBA) {
	if len(ids) == 0 || cam == nil || img == nil {
		return img, preview
	}
	b := img.Bounds()
	paths := projectMotionPaths(cam, b.Dx(), b.Dy(), ids, tracks)
	opts := media.MotionPathOptions{FPS: fps, Loop: loop, CurrentFrame: currentFrame}
	switch im := img.(type) {
	case *image.RGBA:
		cp := image.NewRGBA(im.Bounds())
		copy(cp.Pix, im.Pix)
		media.DrawMotionPaths(cp, paths, opts)
		return cp, cp
	case *image.RGBA64:
		cp := image.NewRGBA64(im.Bounds())
		copy(cp.Pix, im.Pix)
		media.DrawMotionPaths(cp, paths, opts)
		prev := preview
		if preview != nil {
			prev = image.NewRGBA(preview.Bounds())
			copy(prev.Pix, preview.Pix)
			media.DrawMotionPaths(prev, paths, opts)
		}
		return cp, prev
	default:
		return img, preview
	}
}

func (o *outputFlags) sessionOptions(c *common) render.Options {
	opts := c.renderOptions()
	opts.Transparent = o.transparent
	opts.Format = o.format
	opts.Shading = o.shading
	if o.panorama == render.PanoramaEquirect {
		f := render.PanoramaFaceSize(c.size.W)
		opts.W, opts.H = f, f
	}
	return opts
}

// panoramaCameraCheck validates the camera for -panorama equirect, returning an optional warning (explicit FOV ignored) or error (orthographic camera).
func panoramaCameraCheck(sc *scene.Scene, cam *scene3d.Camera, track string, warnedFOV *bool) (diag.Diagnostic, bool, bool) {
	if cam.Projection.Kind == scene3d.ProjectionOrthographic {
		d := diag.Diagnostic{
			Severity: diag.Error,
			Code:     diag.CodePanoramaOrtho,
			Stage:    diag.StageScene,
			File:     sc.Path,
			Message:  "-panorama equirect cannot render through an orthographic camera: a panorama needs a single perspective eye point",
			Fix:      "set projection: perspective on the camera, or omit -panorama",
		}
		if track == "" {
			if cObj, ok := sc.Built.ActiveCameraObject(); ok {
				d.Object = cObj.Object
				d.Field, d.Line, d.Column = sc.Locate(cObj.Object, "camera.projection")
			}
		}
		return d, true, true
	}
	if !*warnedFOV && track == "" {
		if cObj, ok := sc.Built.ActiveCameraObject(); ok && cObj.Doc.FOV != nil {
			*warnedFOV = true
			d := diag.Diagnostic{
				Severity: diag.Warning,
				Code:     diag.CodePanoramaFOVIgnored,
				Stage:    diag.StageScene,
				File:     sc.Path,
				Object:   cObj.Object,
				Message:  fmt.Sprintf("camera %q sets fov, which -panorama equirect ignores (each cube face uses 90 degrees)", cObj.Object),
				Fix:      "remove fov on the camera, or expect it to have no effect in panoramic renders",
			}
			d.Field, d.Line, d.Column = sc.Locate(cObj.Object, "camera.fov")
			return d, true, false
		}
	}
	return diag.Diagnostic{}, false, false
}

// renderSampledFrame renders one output frame at time t, handling both -panorama equirect and -motion-blur N.
// It returns the output image, its 8-bit preview, the camera at frame time t, the cameraTrack at frame time t, stats, any extra diagnostics (such as panorama-ortho / panorama-fov-ignored), a flag indicating missing camera, and an error (which may be render.ErrEmptyRender).
func renderSampledFrame(
	sc *scene.Scene,
	clip *anim.Clip,
	sess *render.Session,
	c *common,
	o *outputFlags,
	t time.Duration,
	warnedFOV *bool,
) (img image.Image, preview *image.RGBA, frameCam *scene3d.Camera, track string, st render.Stats, extra []diag.Diagnostic, noCam bool, err error) {
	renderOne := func(cam *scene3d.Camera) (image.Image, *image.RGBA, render.Stats, error) {
		if o.renderer == rendererPathtrace {
			t0 := time.Now()
			ptImg, err := lightbake.RenderCameraImage(sc.Built, cam, lightbake.CameraRenderOptions{
				Width:      c.size.W,
				Height:     c.size.H,
				Samples:    o.spp,
				Bounces:    o.bounces,
				DirectOnly: o.bounces == 0,
				Seed:       o.seed,
			})
			if err != nil {
				return nil, nil, render.Stats{}, err
			}
			return ptImg, ptImg, render.Stats{
				Width: c.size.W, Height: c.size.H, SS: 1, MSAA: 1,
				Elapsed: time.Since(t0),
			}, nil
		}
		if o.panorama == render.PanoramaEquirect {
			return sess.PanoramaFrame(cam, c.size.W, c.size.H)
		}
		return sess.FrameImage(cam)
	}
	pickCam := func(at time.Duration) (*scene3d.Camera, string, bool) {
		if sess != nil {
			return frameCamera(clip, at, sess)
		}
		if clip != nil {
			if cam, ok := clip.Camera(at); ok {
				return cam, clip.CameraTrack(at), true
			}
		}
		cam, ok := sc.Built.ActiveCamera(float32(c.size.W) / float32(c.size.H))
		return cam, "", ok
	}

	if o.motionBlur <= 1 || clip == nil {
		if clip != nil {
			clip.Pose(t)
		}
		cam, trk, ok := pickCam(t)
		if !ok {
			return nil, nil, nil, "", render.Stats{}, nil, true, nil
		}
		if o.panorama == render.PanoramaEquirect {
			if d, has, isErr := panoramaCameraCheck(sc, cam, trk, warnedFOV); has {
				extra = append(extra, d)
				if isErr {
					return nil, nil, cam, trk, render.Stats{}, extra, false, nil
				}
			}
		}
		img, preview, st, err = renderOne(cam)
		return img, preview, cam, trk, st, extra, false, err
	}

	// Motion blur: evaluate frame-time cameraTrack and frameCam first (for manifest & motion-path overlay), then accumulate N sub-frame samples.
	clip.Pose(t)
	fc, trk, ok := pickCam(t)
	if !ok {
		return nil, nil, nil, "", render.Stats{}, nil, true, nil
	}
	fcCopy := *fc
	times := render.SubFrameTimes(t, clip.Length(), clip.FPS, o.motionBlur, o.shutter, clip.Loop)
	acc := render.NewAccumulator(c.size.W, c.size.H, o.format == render.FormatPNG16)
	start := time.Now()
	emptySamples := 0
	var lastSt render.Stats
	for _, tk := range times {
		clip.Pose(tk)
		cam, sampleTrk, ok := pickCam(tk)
		if !ok {
			return nil, nil, nil, "", render.Stats{}, nil, true, nil
		}
		if o.panorama == render.PanoramaEquirect {
			if d, has, isErr := panoramaCameraCheck(sc, cam, sampleTrk, warnedFOV); has {
				extra = append(extra, d)
				if isErr {
					return nil, nil, &fcCopy, trk, render.Stats{}, extra, false, nil
				}
			}
		}
		sImg, sPrev, sst, serr := renderOne(cam)
		if errors.Is(serr, render.ErrEmptyRender) {
			emptySamples++
		} else if serr != nil {
			return nil, nil, &fcCopy, trk, render.Stats{}, extra, false, serr
		}
		lastSt = sst
		acc.Add(sImg, sPrev)
	}
	img, preview = acc.Resolve()
	lastSt.Elapsed = time.Since(start)
	if emptySamples == len(times) {
		return img, preview, &fcCopy, trk, lastSt, extra, false, render.ErrEmptyRender
	}
	return img, preview, &fcCopy, trk, lastSt, extra, false, nil
}
