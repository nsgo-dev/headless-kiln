package animbvh

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Camera track preset names supported by BuildCameraTrack and kiln camtrack.
const (
	CamPresetOrbit      = "orbit"
	CamPresetDolly      = "dolly"
	CamPresetCrane      = "crane"
	CamPresetFlythrough = "flythrough"
	CamPresetHandheld   = "handheld"
	CamPresetZoomReveal = "zoom-reveal"
)

// AllCamPresets lists every supported camera track preset in display order.
var AllCamPresets = []string{
	CamPresetOrbit,
	CamPresetDolly,
	CamPresetCrane,
	CamPresetFlythrough,
	CamPresetHandheld,
	CamPresetZoomReveal,
}

// Defaults for BuildCameraTrack.
const (
	DefaultCameraID     = "main_camera"
	DefaultCamDuration  = 4.0
	DefaultCamFPS       = 24
	DefaultCamEase      = "quad-in-out"
	DefaultCamFOV       = 45.0
	DefaultCamElevation = 18.0
	DefaultCamRadius    = 5.0
	DefaultCamAngleDeg  = 360.0
)

// ValidCamPreset reports whether name is a supported camera track preset.
func ValidCamPreset(name string) bool {
	return slices.Contains(AllCamPresets, name)
}

// CameraTrackOptions configures BuildCameraTrack, a Blender-style Follow-Path + Track-To
// cinematic camera cutscene generator.
type CameraTrackOptions struct {
	// Preset selects the camera rig: orbit, dolly, crane, flythrough, handheld, or zoom-reveal.
	// Empty defaults to orbit.
	Preset string
	// Scene is the optional slash-separated scene path written to the cutscene's scene field.
	Scene string
	// Camera is the camera track ID (empty defaults to "main_camera").
	Camera string
	// Duration is the cutscene length in seconds (<= 0 defaults to 4.0).
	Duration float64
	// FPS is the keyframe sampling rate in frames per second (<= 0 defaults to 24, max MaxFPS).
	FPS int
	// Ease is the Blender easing specification evaluated via EvalEase (empty defaults to "quad-in-out").
	Ease string
	// Target is the explicit 3D look-at point [x, y, z] when HasTarget is true.
	Target    [3]float64
	HasTarget bool
	// Radius is the camera distance from Target (<= 0 auto-frames from Bounds or defaults to 5.0).
	Radius float64
	// Bounds is the optional scene/model world-space AABB used to auto-frame Target and Radius.
	Bounds *math3d.AABB
	// ElevationDeg is the camera elevation angle in degrees (-85..85; default 18 when !HasElevation).
	ElevationDeg float64
	HasElevation bool
	// AngleDeg is the orbit sweep angle in degrees (default 360 when !HasAngle).
	AngleDeg float64
	HasAngle bool
	// StartAngleDeg is the starting azimuth angle in degrees around +Y (0 = +Z, 90 = +X).
	StartAngleDeg float64
	// FOV is the base vertical field of view in degrees (1..179; <= 0 defaults to 45).
	FOV float64
	// FocalMM, when positive, keys the lens as a focal length in millimetres on NSGo Game's default 36 × 24 mm sensor instead of FOV, which it replaces (a zoom-reveal scales it with the field of view it would key).
	FocalMM float64
	// Points are custom 3D Catmull-Rom control points for the flythrough preset.
	Points [][3]float64
	// Shake is the Perlin camera shake amplitude in world units (0 = none; handheld defaults to 0.04*radius).
	Shake float64
	// Seed seeds the deterministic Perlin noise for handheld breathing and camera shake.
	Seed int64
	// Loop makes the generated camera motion repeat seamlessly (pose at t=duration equals pose at t=0).
	Loop bool
}

// CameraTrackKeyframe is one sampled camera pose along the generated track.
type CameraTrackKeyframe struct {
	Time   float64    `json:"time"`
	Pos    [3]float64 `json:"pos"`
	LookAt [3]float64 `json:"lookAt"`
	FOV    float64    `json:"fov"`
}

// CameraTrackReport summarizes a generated camera cutscene.
type CameraTrackReport struct {
	Preset    string     `json:"preset"`
	Camera    string     `json:"camera"`
	Duration  float64    `json:"duration"`
	FPS       int        `json:"fps"`
	Ease      string     `json:"ease"`
	Keyframes int        `json:"keyframes"`
	Target    [3]float64 `json:"target"`
	Radius    float64    `json:"radius"`
	Loop      bool       `json:"loop,omitempty"`
	Shake     float64    `json:"shake,omitempty"`
	// FocalLength is the base focal length in millimetres the track keys instead of a field of view.
	FocalLength float64 `json:"focalLength,omitempty"`
}

// CameraTrackResult holds the validated cutscene, its canonical YAML bytes, sampled keyframes, and report.
type CameraTrackResult struct {
	Cutscene  cutscene.Cutscene
	YAML      []byte
	Keyframes []CameraTrackKeyframe
	Report    CameraTrackReport
}

// BuildCameraTrack generates a deterministic, validated NSGo Game v2 timeline cutscene
// containing a Follow-Path + Track-To 3D camera track.
func BuildCameraTrack(opts CameraTrackOptions) (*CameraTrackResult, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = CamPresetOrbit
	}
	if !ValidCamPreset(preset) {
		return nil, fmt.Errorf("camtrack: unknown preset %q (want %s)", opts.Preset, strings.Join(AllCamPresets, ", "))
	}

	cameraID := strings.TrimSpace(opts.Camera)
	if cameraID == "" {
		cameraID = DefaultCameraID
	}

	dur := opts.Duration
	if dur == 0 {
		dur = DefaultCamDuration
	}
	if math.IsNaN(dur) || math.IsInf(dur, 0) || dur <= 0 || dur > 3600 {
		return nil, fmt.Errorf("camtrack: duration must be in (0, 3600], got %g", dur)
	}

	fps := opts.FPS
	if fps == 0 {
		fps = DefaultCamFPS
	}
	if fps < 1 || fps > animcore.MaxFPS {
		return nil, fmt.Errorf("camtrack: fps must be between 1 and %d, got %d", animcore.MaxFPS, fps)
	}

	easeSpec := strings.TrimSpace(opts.Ease)
	if easeSpec == "" {
		easeSpec = DefaultCamEase
	}
	curve, dir, err := ParseEase(easeSpec)
	if err != nil {
		return nil, fmt.Errorf("camtrack: %w", err)
	}

	fov := opts.FOV
	if fov == 0 {
		fov = DefaultCamFOV
	}
	if opts.FocalMM != 0 {
		if math.IsNaN(opts.FocalMM) || math.IsInf(opts.FocalMM, 0) || opts.FocalMM < 0 {
			return nil, fmt.Errorf("camtrack: focal length must be positive, got %g", opts.FocalMM)
		}
		// The vertical field of view the lens gives at the 16:9 frame kiln renders cutscenes at, which frames the subject.
		fov = 2 * math.Atan(36/(2*opts.FocalMM*16/9)) * 180 / math.Pi
	}
	if math.IsNaN(fov) || math.IsInf(fov, 0) || fov <= 1 || fov >= 179 {
		return nil, fmt.Errorf("camtrack: fov must be in (1, 179), got %g", fov)
	}

	if math.IsNaN(opts.Shake) || math.IsInf(opts.Shake, 0) || opts.Shake < 0 {
		return nil, fmt.Errorf("camtrack: shake must be finite and >= 0, got %g", opts.Shake)
	}
	if math.IsNaN(opts.Radius) || math.IsInf(opts.Radius, 0) || opts.Radius < 0 {
		return nil, fmt.Errorf("camtrack: radius must be finite and >= 0, got %g", opts.Radius)
	}
	if math.IsNaN(opts.StartAngleDeg) || math.IsInf(opts.StartAngleDeg, 0) {
		return nil, fmt.Errorf("camtrack: start angle must be finite, got %g", opts.StartAngleDeg)
	}

	elevDeg := DefaultCamElevation
	if opts.HasElevation {
		if math.IsNaN(opts.ElevationDeg) || math.IsInf(opts.ElevationDeg, 0) || opts.ElevationDeg < -85 || opts.ElevationDeg > 85 {
			return nil, fmt.Errorf("camtrack: elevation must be in [-85, 85], got %g", opts.ElevationDeg)
		}
		elevDeg = opts.ElevationDeg
	}

	angleDeg := DefaultCamAngleDeg
	if opts.HasAngle {
		if math.IsNaN(opts.AngleDeg) || math.IsInf(opts.AngleDeg, 0) {
			return nil, fmt.Errorf("camtrack: angle-deg must be finite, got %g", opts.AngleDeg)
		}
		angleDeg = opts.AngleDeg
	}

	if opts.HasTarget {
		if err := validateFiniteVec3("target", opts.Target); err != nil {
			return nil, err
		}
	}
	if len(opts.Points) == 1 {
		return nil, errors.New("camtrack: flythrough requires at least 2 control points")
	}
	for i, pt := range opts.Points {
		if err := validateFiniteVec3(fmt.Sprintf("points[%d]", i), pt); err != nil {
			return nil, err
		}
	}

	// Resolve framing target and radius from explicit values or scene/model bounds.
	target := opts.Target
	radius := opts.Radius
	if opts.Bounds != nil {
		bMin := [3]float64{float64(opts.Bounds.Min.X), float64(opts.Bounds.Min.Y), float64(opts.Bounds.Min.Z)}
		bMax := [3]float64{float64(opts.Bounds.Max.X), float64(opts.Bounds.Max.Y), float64(opts.Bounds.Max.Z)}
		center := [3]float64{
			0.5 * (bMin[0] + bMax[0]),
			0.5 * (bMin[1] + bMax[1]),
			0.5 * (bMin[2] + bMax[2]),
		}
		dx, dy, dz := bMax[0]-bMin[0], bMax[1]-bMin[1], bMax[2]-bMin[2]
		bRadius := 0.5 * math.Sqrt(dx*dx+dy*dy+dz*dz)
		if bRadius < 0.25 {
			bRadius = 0.25
		}
		if !opts.HasTarget {
			target = center
		}
		if radius <= 0 {
			halfFOV := (fov * math.Pi / 180.0) * 0.5
			radius = (bRadius / math.Sin(halfFOV)) * 1.35
			if radius < 0.5 {
				radius = 0.5
			}
		}
	}
	if radius <= 0 {
		radius = DefaultCamRadius
	}

	// Prepare flythrough control points when needed.
	var splinePts [][3]float64
	if preset == CamPresetFlythrough {
		if len(opts.Points) >= 2 {
			splinePts = make([][3]float64, len(opts.Points))
			copy(splinePts, opts.Points)
		} else {
			splinePts = defaultFlythroughPoints(target, radius, opts.StartAngleDeg, elevDeg)
		}
	}

	// Compute exact frame count and timeline duration.
	steps := int(math.Round(dur * float64(fps)))
	if steps < 1 {
		steps = 1
	}
	totalDur := time.Duration(math.Round(dur * float64(time.Second)))
	if opts.Loop {
		// Keep length an exact whole number of frames for kiln's loop-seam check.
		totalDur = time.Duration(steps) * time.Second / time.Duration(fps)
		dur = totalDur.Seconds()
	}
	if totalDur <= 0 {
		totalDur = time.Millisecond
		dur = totalDur.Seconds()
	}

	times := make([]time.Duration, steps+1)
	for i := 0; i <= steps; i++ {
		if i == steps {
			times[i] = totalDur
		} else {
			times[i] = time.Duration(math.Round(float64(i) * float64(totalDur) / float64(steps)))
		}
	}

	// Determine effective Perlin shake amplitude.
	effectiveShake := opts.Shake
	if preset == CamPresetHandheld && effectiveShake == 0 {
		effectiveShake = 0.04 * max(radius, 1.0)
	}

	keyframes := make([]CameraTrackKeyframe, steps+1)
	for i := 0; i <= steps; i++ {
		tNorm := float64(i) / float64(steps)
		tSec := times[i].Seconds()

		var pos, look [3]float64
		kfFOV := fov

		switch preset {
		case CamPresetOrbit:
			u := evalCamEase(curve, dir, tNorm, opts.Loop && math.Mod(math.Abs(angleDeg), 360.0) > 1e-4)
			azDeg := opts.StartAngleDeg + angleDeg*u
			pos = sphericalOffset(target, radius, azDeg, elevDeg)
			look = target

		case CamPresetDolly:
			u := evalCamEase(curve, dir, tNorm, opts.Loop)
			startPos := sphericalOffset(target, radius*1.35, opts.StartAngleDeg-22.0, min(elevDeg, 8.0))
			endPos := sphericalOffset(target, radius*0.72, opts.StartAngleDeg+22.0, max(elevDeg*0.65, 10.0))
			pos = lerpVec3(startPos, endPos, u)
			// Add a subtle outward lateral arc so the tracking path feels cinematic.
			arc := math.Sin(math.Pi*u) * radius * 0.12
			dirOut := normVec3(SubVec3(pos, target))
			pos = addVec3(pos, scaleVec3(dirOut, arc))
			look = target

		case CamPresetCrane:
			u := evalCamEase(curve, dir, tNorm, opts.Loop)
			azDeg := opts.StartAngleDeg - 15.0 + 30.0*u
			elStart := max(-15.0, elevDeg-20.0)
			elEnd := min(65.0, elevDeg+32.0)
			el := elStart + (elEnd-elStart)*u
			r := radius * (0.85 + 0.30*u)
			pos = sphericalOffset(target, r, azDeg, el)
			// Tilt up from slightly below center onto the subject during the crane rise.
			look = [3]float64{target[0], target[1] - radius*0.08*(1.0-u), target[2]}

		case CamPresetFlythrough:
			u := evalCamEase(curve, dir, tNorm, false)
			pos = EvalCatmullRom(splinePts, u, opts.Loop)
			if opts.HasTarget || len(opts.Points) == 0 {
				look = target
			} else {
				tan := EvalCatmullRomTangent(splinePts, u, opts.Loop)
				look = addVec3(pos, scaleVec3(tan, max(radius*0.5, 1.0)))
			}

		case CamPresetHandheld:
			pos = sphericalOffset(target, radius, opts.StartAngleDeg, elevDeg)
			look = target

		case CamPresetZoomReveal:
			u := evalCamEase(curve, dir, tNorm, opts.Loop)
			r := radius * (1.15 + 0.50*u)
			azDeg := opts.StartAngleDeg - 8.0 + 16.0*u
			el := clampFloat(elevDeg-4.0+8.0*u, -80.0, 80.0)
			pos = sphericalOffset(target, r, azDeg, el)
			look = target
			fovStart := max(28.0, fov*0.80)
			fovEnd := min(85.0, fov*1.25)
			kfFOV = fovStart + (fovEnd-fovStart)*u
		}

		if effectiveShake > 0 {
			posOff, lookOff := evalPerlinShake(tSec, tNorm, dur, effectiveShake, opts.Seed, opts.Loop)
			pos = addVec3(pos, posOff)
			look = addVec3(look, lookOff)
		}

		// Guard against degenerate pos == lookAt.
		if Vec3Len(SubVec3(look, pos)) < 1e-4 {
			look = addVec3(pos, [3]float64{0, 0, -1})
		}

		kfFOV = clampFloat(kfFOV, 2.0, 178.0)
		keyframes[i] = CameraTrackKeyframe{
			Time:   camRound6(tSec),
			Pos:    roundVec3(pos),
			LookAt: roundVec3(look),
			FOV:    camRound6(kfFOV),
		}
	}

	// Snap exact loop seam so t=length matches t=0 bit-for-bit.
	if opts.Loop && len(keyframes) > 1 {
		keyframes[len(keyframes)-1].Pos = keyframes[0].Pos
		keyframes[len(keyframes)-1].LookAt = keyframes[0].LookAt
		keyframes[len(keyframes)-1].FOV = keyframes[0].FOV
	}

	// focalAt is the focal length keying a keyframe of field of view kfFOV: FocalMM at the base field of view, longer as a zoom narrows it.
	baseFOV := camRound6(clampFloat(fov, 2.0, 178.0))
	focalAt := func(kfFOV float64) float64 {
		if kfFOV == baseFOV {
			return opts.FocalMM
		}
		return camRound6(opts.FocalMM * math.Tan(baseFOV*math.Pi/360) / math.Tan(kfFOV*math.Pi/360))
	}

	// Build consecutive ActionMove clips covering [0, totalDur].
	clips := make([]cutscene.Clip, 0, steps)
	for i := 0; i < steps; i++ {
		clipDur := times[i+1] - times[i]
		if clipDur <= 0 {
			continue
		}
		a := keyframes[i]
		b := keyframes[i+1]
		fromPos := toFloat32Vec3(a.Pos)
		toPos := toFloat32Vec3(b.Pos)
		fromLook := toFloat32Vec3(a.LookAt)
		toLook := toFloat32Vec3(b.LookAt)
		fromFOV := float32(a.FOV)
		toFOV := float32(b.FOV)

		cl := cutscene.Clip{
			Start:      cutscene.Duration(times[i]),
			Duration:   cutscene.Duration(clipDur),
			Easing:     cutscene.EaseLinear,
			Action:     cutscene.ActionMove,
			FromPos:    &fromPos,
			ToPos:      &toPos,
			FromLookAt: &fromLook,
			ToLookAt:   &toLook,
			FromFOV:    &fromFOV,
			FOV:        &toFOV,
		}
		if opts.FocalMM > 0 {
			fromF, toF := float32(focalAt(a.FOV)), float32(focalAt(b.FOV))
			cl.FromFOV, cl.FOV = nil, nil
			cl.FromFocalLength, cl.FocalLength = &fromF, &toF
		}
		clips = append(clips, cl)
	}

	cs := cutscene.Cutscene{
		Version: 2,
		Kind:    cutscene.KindTimeline,
		Scene:   opts.Scene,
		Length:  cutscene.Duration(totalDur),
		Tracks: []cutscene.Track{
			{
				ID:    cameraID,
				Kind:  cutscene.TrackCamera,
				Clips: clips,
			},
		},
	}

	raw, err := cutscene.Encode(cs)
	if err != nil {
		return nil, fmt.Errorf("camtrack: encode cutscene: %w", err)
	}

	report := CameraTrackReport{
		Preset:      preset,
		Camera:      cameraID,
		Duration:    camRound6(dur),
		FPS:         fps,
		Ease:        easeSpec,
		Keyframes:   len(keyframes),
		Target:      roundVec3(target),
		Radius:      camRound6(radius),
		Loop:        opts.Loop,
		Shake:       camRound6(effectiveShake),
		FocalLength: opts.FocalMM,
	}

	return &CameraTrackResult{
		Cutscene:  cs,
		YAML:      raw,
		Keyframes: keyframes,
		Report:    report,
	}, nil
}

// ParseVec3 parses a comma-separated 3D vector "x,y,z".
func ParseVec3(s string) ([3]float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 3 {
		return [3]float64{}, fmt.Errorf("expected x,y,z vector, got %q", s)
	}
	var out [3]float64
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, fmt.Errorf("invalid vector component %q in %q", p, s)
		}
		out[i] = v
	}
	return out, nil
}

// ParsePoints parses semicolon-separated 3D points "x,y,z;x,y,z;...".
func ParsePoints(s string) ([][3]float64, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, nil
	}
	rawPts := strings.Split(trimmed, ";")
	pts := make([][3]float64, 0, len(rawPts))
	for i, raw := range rawPts {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		v, err := ParseVec3(raw)
		if err != nil {
			return nil, fmt.Errorf("point %d: %w", i, err)
		}
		pts = append(pts, v)
	}
	if len(pts) < 2 {
		return nil, fmt.Errorf("points requires at least 2 semicolon-separated x,y,z points, got %d", len(pts))
	}
	return pts, nil
}

func validateFiniteVec3(name string, v [3]float64) error {
	for i, c := range v {
		if math.IsNaN(c) || math.IsInf(c, 0) {
			return fmt.Errorf("camtrack: %s[%d] must be finite", name, i)
		}
	}
	return nil
}

func evalCamEase(curve, dir string, t float64, pingPong bool) float64 {
	if pingPong {
		if t <= 0.5 {
			t = t * 2.0
		} else {
			t = (1.0 - t) * 2.0
		}
	}
	u, err := EvalEaseCurve(curve, dir, t)
	if err != nil {
		return t
	}
	return u
}

func sphericalOffset(target [3]float64, radius, azDeg, elevDeg float64) [3]float64 {
	az := azDeg * math.Pi / 180.0
	el := elevDeg * math.Pi / 180.0
	cosEl := math.Cos(el)
	return [3]float64{
		target[0] + radius*cosEl*math.Sin(az),
		target[1] + radius*math.Sin(el),
		target[2] + radius*cosEl*math.Cos(az),
	}
}

func defaultFlythroughPoints(target [3]float64, radius, startAzDeg, elevDeg float64) [][3]float64 {
	offsets := []struct {
		dAz float64
		dEl float64
		rM  float64
	}{
		{-55, -6, 1.35},
		{-25, 4, 1.05},
		{5, 10, 0.85},
		{35, 2, 1.00},
		{65, 14, 1.30},
	}
	pts := make([][3]float64, len(offsets))
	for i, o := range offsets {
		el := clampFloat(elevDeg+o.dEl, -75.0, 75.0)
		pts[i] = sphericalOffset(target, radius*o.rM, startAzDeg+o.dAz, el)
	}
	return pts
}

// evalCatmullRom evaluates a uniform Catmull-Rom 3D spline at normalized parameter u in [0, 1].
func EvalCatmullRom(pts [][3]float64, u float64, closed bool) [3]float64 {
	n := len(pts)
	if n == 0 {
		return [3]float64{}
	}
	if n == 1 {
		return pts[0]
	}
	u = clampFloat(u, 0, 1)

	var segCount int
	if closed {
		segCount = n
	} else {
		segCount = n - 1
	}
	scaled := u * float64(segCount)
	seg := int(math.Floor(scaled))
	if seg >= segCount {
		seg = segCount - 1
		scaled = float64(segCount)
	}
	localT := scaled - float64(seg)

	at := func(idx int) [3]float64 {
		if closed {
			idx %= n
			if idx < 0 {
				idx += n
			}
			return pts[idx]
		}
		if idx < 0 {
			return pts[0]
		}
		if idx >= n {
			return pts[n-1]
		}
		return pts[idx]
	}

	p0 := at(seg - 1)
	p1 := at(seg)
	p2 := at(seg + 1)
	p3 := at(seg + 2)
	return catmullRomPoint(p0, p1, p2, p3, localT)
}

func EvalCatmullRomTangent(pts [][3]float64, u float64, closed bool) [3]float64 {
	const eps = 1e-3
	u0 := clampFloat(u-eps, 0, 1)
	u1 := clampFloat(u+eps, 0, 1)
	if closed {
		u0 = math.Mod(u-eps+1.0, 1.0)
		u1 = math.Mod(u+eps, 1.0)
	}
	p0 := EvalCatmullRom(pts, u0, closed)
	p1 := EvalCatmullRom(pts, u1, closed)
	d := SubVec3(p1, p0)
	if Vec3Len(d) < 1e-7 {
		return [3]float64{0, 0, -1}
	}
	return normVec3(d)
}

func catmullRomPoint(p0, p1, p2, p3 [3]float64, t float64) [3]float64 {
	t2 := t * t
	t3 := t2 * t
	var out [3]float64
	for i := range 3 {
		out[i] = 0.5 * ((2.0 * p1[i]) +
			(-p0[i]+p2[i])*t +
			(2.0*p0[i]-5.0*p1[i]+4.0*p2[i]-p3[i])*t2 +
			(-p0[i]+3.0*p1[i]-3.0*p2[i]+p3[i])*t3)
	}
	return out
}

// evalPerlinShake returns deterministic multi-frequency organic Perlin camera breathing & shake
// offsets for position and look-at target. When loop is true, samples along a closed circle in 2D
// Perlin space so t=0 and t=duration match seamlessly.
func evalPerlinShake(tSec, tNorm, dur, amp float64, seed int64, loop bool) (posOff, lookOff [3]float64) {
	// 3 octaves: slow breathing, medium handheld drift, subtle micro-jitter.
	freqs := [3]float64{0.35, 1.15, 3.1}
	weights := [3]float64{0.62, 0.28, 0.10}

	sample := func(channel uint64) float64 {
		sum := 0.0
		for oct := range 3 {
			s := uint64(seed)*0x9e3779b97f4a7c15 ^ (channel+1)*0xbf58476d1ce4e5b9 ^ uint64(oct+1)*0x94d049bb133111eb
			var n float64
			if loop {
				// Periodic circle in 2D Perlin space: radius proportional to cycles in the loop.
				r := max(freqs[oct]*dur/(2.0*math.Pi), 0.25)
				theta := 2.0 * math.Pi * tNorm
				n = perlin2D(r*math.Cos(theta)+13.37, r*math.Sin(theta)+7.19, s)
			} else {
				n = perlin2D(tSec*freqs[oct]+13.37, float64(oct)*5.73+0.5, s)
			}
			sum += n * weights[oct]
		}
		return sum
	}

	posOff = [3]float64{
		sample(0) * amp,
		sample(1) * amp * 0.85,
		sample(2) * amp * 0.55,
	}
	lookOff = [3]float64{
		sample(3) * amp * 0.45,
		sample(4) * amp * 0.45,
		sample(5) * amp * 0.25,
	}
	return posOff, lookOff
}

// perlin2D evaluates deterministic 2D gradient Perlin noise in roughly [-1, 1].
func perlin2D(x, y float64, seed uint64) float64 {
	x0 := int64(math.Floor(x))
	y0 := int64(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)

	u := fade5(fx)
	v := fade5(fy)

	n00 := gradDot2D(x0, y0, fx, fy, seed)
	n10 := gradDot2D(x0+1, y0, fx-1, fy, seed)
	n01 := gradDot2D(x0, y0+1, fx, fy-1, seed)
	n11 := gradDot2D(x0+1, y0+1, fx-1, fy-1, seed)

	nx0 := n00 + u*(n10-n00)
	nx1 := n01 + u*(n11-n01)
	return nx0 + v*(nx1-nx0)
}

func fade5(t float64) float64 {
	return t * t * t * (t*(t*6-15) + 10)
}

func gradDot2D(ix, iy int64, dx, dy float64, seed uint64) float64 {
	h := splitMix64(uint64(ix)*0x517cc1b727220a95 ^ uint64(iy)*0x2545f4914f6cdd1d ^ seed)
	angle := float64(h&0xffff) * (2.0 * math.Pi / 65536.0)
	return math.Cos(angle)*dx + math.Sin(angle)*dy
}

func splitMix64(z uint64) uint64 {
	z += 0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func addVec3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func SubVec3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func scaleVec3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func lerpVec3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func Vec3Len(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func normVec3(a [3]float64) [3]float64 {
	l := Vec3Len(a)
	if l < 1e-12 {
		return [3]float64{0, 0, 1}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func camRound6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func roundVec3(v [3]float64) [3]float64 {
	return [3]float64{camRound6(v[0]), camRound6(v[1]), camRound6(v[2])}
}

func toFloat32Vec3(v [3]float64) [3]float32 {
	return [3]float32{float32(v[0]), float32(v[1]), float32(v[2])}
}
