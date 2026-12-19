package rendercore

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DOF sets depth of field for whichever camera renders, where CameraDOF only finds a scene camera's dof when the render camera stands where that scene camera does, so a free camera (-orbit, -cam-pos, -view) renders without it. A zero field takes the scene's active camera's dof value, then render3d.DefaultDepthOfFieldConfig's. The blur stays a screen-space focus ramp: physical f-stop and focal length are nsgo-game#4042.
type DOF struct {
	// FocusObject, when set, focuses every frame on the view depth of that scene object's world origin and overrides FocusDistance.
	FocusObject string
	// FocusDistance is the view-space distance in metres that renders sharpest.
	FocusDistance float32
	// FocusRange is the depth in metres either side of the focus over which the blur ramps to MaxBlur.
	FocusRange float32
	// MaxBlur is the largest blur radius in output pixels.
	MaxBlur float32
}

// Validate checks the fields are finite and non-negative and FocusObject names an object of b.
func (d *DOF) Validate(b *scenemodel.Built) error {
	for _, f := range []struct {
		name string
		v    float32
	}{{"focus distance", d.FocusDistance}, {"focus range", d.FocusRange}, {"max blur", d.MaxBlur}} {
		if math.IsNaN(float64(f.v)) || math.IsInf(float64(f.v), 0) || f.v < 0 {
			return fmt.Errorf("render: dof %s %g must be finite and non-negative", f.name, f.v)
		}
	}
	if d.FocusObject != "" && b != nil && b.Objects[d.FocusObject] == nil {
		return fmt.Errorf("render: dof focus object %q is not in the scene", d.FocusObject)
	}
	return nil
}

// FrameDOF returns the depth of field to render cam with at its current pose: d's when d is non-nil, otherwise the matching scene camera's (CameraDOF). scale multiplies the output-pixel blur radius for a supersampled render.
func FrameDOF(b *scenemodel.Built, cam *scene3d.Camera, d *DOF, scale float32) (render3d.DepthOfFieldConfig, bool) {
	if d == nil {
		return CameraDOF(b, cam, scale)
	}
	if b == nil || cam == nil {
		return render3d.DepthOfFieldConfig{}, false
	}
	if scale <= 0 {
		scale = 1
	}
	cfg := render3d.DefaultDepthOfFieldConfig()
	if c, ok := b.ActiveCameraObject(); ok && c.Doc.DOF != nil {
		if c.Doc.DOF.FocusDistance > 0 {
			cfg.FocusDistance = c.Doc.DOF.FocusDistance
		}
		if c.Doc.DOF.FocusRange > 0 {
			cfg.FocusRange = c.Doc.DOF.FocusRange
		}
		if c.Doc.DOF.MaxBlur > 0 {
			cfg.MaxBlurRadius = c.Doc.DOF.MaxBlur
		}
	}
	if d.FocusDistance > 0 {
		cfg.FocusDistance = d.FocusDistance
	}
	if d.FocusRange > 0 {
		cfg.FocusRange = d.FocusRange
	}
	if d.MaxBlur > 0 {
		cfg.MaxBlurRadius = d.MaxBlur
	}
	fromCamera := render3d.DepthOfFieldConfigFromCamera(cam, cfg.FocusDistance, cfg.FocusRange, cfg.MaxBlurRadius*scale)
	if d.FocusObject != "" {
		n := b.Objects[d.FocusObject]
		if n == nil {
			return render3d.DepthOfFieldConfig{}, false
		}
		// The pass compares the focus with linear view depth, so the object's distance is measured along the view axis; an object behind the camera focuses on the near plane.
		depth := n.WorldTransform().Pos.Sub(cam.Pos).Dot(cam.Forward())
		fromCamera.FocusDistance = max(depth, fromCamera.Near)
	}
	return fromCamera, true
}

// StereoDOF returns the depth of field both eyes of a stereo pair around center render with: d when it is non-nil, else the authored dof of the scene camera center stands at, which CameraDOF cannot find from the eyes since they stand half the interocular distance to either side of it. It is nil when neither sets one.
func StereoDOF(b *scenemodel.Built, center *scene3d.Camera, d *DOF) *DOF {
	if d != nil {
		return d
	}
	cfg, ok := CameraDOF(b, center, 1)
	if !ok {
		return nil
	}
	return &DOF{FocusDistance: cfg.FocusDistance, FocusRange: cfg.FocusRange, MaxBlur: cfg.MaxBlurRadius}
}

// DOFDropped reports the scene camera object whose authored dof cam does not render with: the scene's active camera enables dof but cam stands where no scene camera does, as a free camera does. It is empty when cam is a scene camera's, which renders that camera's own dof, or the active camera has none.
func DOFDropped(b *scenemodel.Built, cam *scene3d.Camera) string {
	if b == nil || cam == nil {
		return ""
	}
	c, ok := b.ActiveCameraObject()
	if !ok || c.Doc.DOF == nil || c.Doc.DOF.MaxBlur <= 0 {
		return ""
	}
	for _, sc := range b.Cameras {
		if sc != nil && sc.Node != nil && sc.Node.WorldTransform().Pos == cam.Pos {
			return ""
		}
	}
	return c.Object
}
