package climesh

import (
	"flag"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// MaxLensShift bounds -shift, as Blender bounds a camera's shift.
const MaxLensShift = 10.0

// lensFlags holds the camera body and lens flags of kiln render and kiln frames: -sensor and -sensor-fit for -focal-length, -shift and -ortho-scale.
type lensFlags struct {
	sensorStr  string
	fit        string
	shiftStr   string
	orthoScale float64

	// sensorSet is true when -sensor or -sensor-fit is set, so -focal-length is measured against sensorW x sensorH with fit rather than the 24 mm frame height.
	sensorSet        bool
	sensorW, sensorH float32
	shiftSet         bool
	shiftX, shiftY   float32
	orthoScaleSet    bool
}

func (l *lensFlags) define(fs *flag.FlagSet) {
	fs.StringVar(&l.sensorStr, "sensor", "", "camera sensor size `WxH` in mm that -focal-length is measured against, fitted to the frame by -sensor-fit (default 36x24 when -sensor-fit is set; needs -focal-length)")
	fs.StringVar(&l.fit, "sensor-fit", "", "how -sensor fits the frame, by `fit`: auto (its width along the frame's longer side, as Blender), horizontal or vertical (default auto when -sensor is set; needs -focal-length)")
	fs.StringVar(&l.shiftStr, "shift", "", "lens shift `x,y` as fractions of the frame's longer side, as Blender's camera shift: positive x moves the frame right and the subject left, positive y moves it up; the image moves without changing perspective (each -10 to 10)")
	fs.Float64Var(&l.orthoScale, "ortho-scale", 0, "orthographic view width in `metres` across the frame's longer side, as Blender's orthographic scale, so one metre spans longer-side/S pixels exactly; a perspective camera becomes orthographic, looking the same way from the same place")
}

// validate parses the lens flags; o's -focal-length and -panorama must already be read.
func (l *lensFlags) validate(set map[string]bool, o *OutputFlags) error {
	l.sensorSet, l.shiftSet, l.orthoScaleSet = false, false, false
	l.sensorW, l.sensorH = 36, 24
	l.fit = strings.ToLower(strings.TrimSpace(l.fit))
	if s := strings.TrimSpace(l.sensorStr); s != "" {
		w, h, ok := strings.Cut(strings.ToLower(s), "x")
		sw, e1 := strconv.ParseFloat(strings.TrimSpace(w), 64)
		sh, e2 := strconv.ParseFloat(strings.TrimSpace(h), 64)
		if !ok || e1 != nil || e2 != nil || !(sw > 0) || !(sh > 0) || math.IsInf(sw, 0) || math.IsInf(sh, 0) {
			return clicore.Usagef("-sensor expects a positive WxH in mm, such as 36x24, got %q", l.sensorStr)
		}
		l.sensorSet, l.sensorW, l.sensorH = true, float32(sw), float32(sh)
	}
	if l.fit != "" {
		switch scene3d.SensorFit(l.fit) {
		case scene3d.SensorFitAuto, scene3d.SensorFitHorizontal, scene3d.SensorFitVertical:
		default:
			return clicore.Usagef("-sensor-fit must be auto, horizontal or vertical, got %q", l.fit)
		}
		l.sensorSet = true
	}
	if l.sensorSet && !set["focal-length"] {
		return clicore.Usagef("-sensor and -sensor-fit need -focal-length")
	}
	if s := strings.TrimSpace(l.shiftStr); s != "" {
		x, y, ok := strings.Cut(s, ",")
		sx, e1 := strconv.ParseFloat(strings.TrimSpace(x), 64)
		sy, e2 := strconv.ParseFloat(strings.TrimSpace(y), 64)
		if !ok || e1 != nil || e2 != nil || !(math.Abs(sx) <= MaxLensShift) || !(math.Abs(sy) <= MaxLensShift) {
			return clicore.Usagef("-shift expects x,y, each from -%g to %g, got %q", MaxLensShift, MaxLensShift, l.shiftStr)
		}
		l.shiftSet, l.shiftX, l.shiftY = true, float32(sx), float32(sy)
	}
	if set["ortho-scale"] {
		if math.IsNaN(l.orthoScale) || math.IsInf(l.orthoScale, 0) || l.orthoScale <= 0 {
			return clicore.Usagef("-ortho-scale must be positive metres, got %v", l.orthoScale)
		}
		if o.Panorama != "" {
			return clicore.Usagef("-ortho-scale cannot be used with -panorama, which needs a perspective camera")
		}
		l.orthoScaleSet = true
	}
	return nil
}

// fovDeg is the vertical field of view in degrees of -focal-length mm at aspect: on -sensor fitted by -sensor-fit when either is set, else on the 24 mm tall 35 mm frame.
func (l *lensFlags) fovDeg(mm float64, aspect float32) float32 {
	if !l.sensorSet {
		return scenecore4.FocalLengthToFOVDeg(mm)
	}
	return math3d.RadToDeg(scene3d.FOVYFromFocalLength(float32(mm), l.sensorW, l.sensorH, scene3d.SensorFit(l.fit), aspect))
}

// applyFocal gives a perspective cam the field of view of -focal-length mm.
func (l *lensFlags) applyFocal(cam *scene3d.Camera, mm float64, aspect float32) *scene3d.Camera {
	if !l.sensorSet {
		return scenecore5.ApplyFocalLength(cam, mm)
	}
	if cam == nil || mm <= 0 || cam.Projection.Kind != scene3d.ProjectionPerspective {
		return cam
	}
	cp := *cam
	cp.Projection.FOVY = math3d.DegToRad(l.fovDeg(mm, aspect))
	return &cp
}

// apply sets -ortho-scale and -shift on a copy of cam, the camera of a frame of aspect width / height; it returns cam itself when neither is set.
func (l *lensFlags) apply(cam *scene3d.Camera, aspect float32) *scene3d.Camera {
	if cam == nil || (!l.orthoScaleSet && !l.shiftSet) {
		return cam
	}
	cp := *cam
	if l.orthoScaleSet {
		cp.Projection.Kind = scene3d.ProjectionOrthographic
		cp.Projection.OrthoHeight = OrthoHeightForScale(float32(l.orthoScale), aspect)
	}
	if l.shiftSet {
		cp.Projection.ShiftX, cp.Projection.ShiftY = l.shiftX, l.shiftY
	}
	return &cp
}

// OrthoHeightForScale is the orthographic view height of a frame of aspect width / height whose longer side spans scale world units.
func OrthoHeightForScale(scale, aspect float32) float32 {
	if aspect > 1 {
		return scale / aspect
	}
	return scale
}
