package scenelighting

import (
	"fmt"
	"io/fs"
	"math"
	"path"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Calibrated game-genre camera preset names.
const (
	CameraPresetThirdPerson  = "third-person"
	CameraPresetFirstPerson  = "first-person"
	CameraPresetIsometric    = "isometric"
	CameraPresetTopDown      = "top-down"
	CameraPresetSideScroller = "side-scroller"
	CameraPresetDialogueOTS  = "dialogue-ots"
	CameraPresetBossArena    = "boss-arena"
	CameraPresetRacingChase  = "racing-chase"
)

// DefaultCameraAspect is the standard 16:9 widescreen viewport aspect ratio.
const DefaultCameraAspect = 16.0 / 9.0

// trueIsoPitchDeg is the classic true-isometric elevation angle: atan(1 / sqrt(2)) ≈ 35.2644°.
const trueIsoPitchDeg = 35.264389682754654

// CameraPreset describes a built-in calibrated game-genre camera preset.
type CameraPreset struct {
	Name            string  `json:"name"`
	Summary         string  `json:"summary"`
	DefaultFOVDeg   float64 `json:"defaultFovDeg"`
	HorizontalFOV   bool    `json:"horizontalFov,omitempty"`
	DefaultYawDeg   float64 `json:"defaultYawDeg"`
	DefaultPitchDeg float64 `json:"defaultPitchDeg"`
	PitchMinDeg     float64 `json:"pitchMinDeg"`
	PitchMaxDeg     float64 `json:"pitchMaxDeg"`
	SpeedFOVMinDeg  float64 `json:"speedFovMinDeg,omitempty"`
	SpeedFOVMaxDeg  float64 `json:"speedFovMaxDeg,omitempty"`
}

// CameraRigOptions configures ComputeCameraRig, ApplyCameraRig and BuildCameraScene.
type CameraRigOptions struct {
	// Preset selects the game-genre camera preset (empty defaults to CameraPresetThirdPerson).
	Preset string
	// Distance overrides the camera boom/framing distance in metres when HasDistance is true (or > 0).
	Distance    float64
	HasDistance bool
	// FOVDeg overrides the vertical field of view in degrees when HasFOV is true (or > 0).
	FOVDeg float64
	HasFOV bool
	// Aspect is the viewport width/height ratio (<= 0 defaults to 16/9).
	Aspect float64
	// YawDeg overrides the azimuth angle around +Y in degrees when HasYaw is true.
	YawDeg float64
	HasYaw bool
	// PitchDeg overrides the elevation angle in degrees (positive = above target looking down, negative = low-angle looking up) when HasPitch is true.
	PitchDeg float64
	HasPitch bool
	// Shoulder overrides the horizontal right-shoulder offset in metres when HasShoulder is true.
	Shoulder    float64
	HasShoulder bool
	// Bounds is the world-space target AABB used for auto-framing; nil uses the default 1.8 m humanoid box.
	Bounds *math3d.AABB
}

// DefaultCameraRigOptions returns neutral defaults for the third-person preset.
func DefaultCameraRigOptions() CameraRigOptions {
	return CameraRigOptions{
		Preset: CameraPresetThirdPerson,
		Aspect: DefaultCameraAspect,
	}
}

// CameraFrustum holds the 8 world-space corner points of a perspective camera view frustum.
type CameraFrustum struct {
	NearTopLeft     [3]float64    `json:"nearTopLeft"`
	NearTopRight    [3]float64    `json:"nearTopRight"`
	NearBottomRight [3]float64    `json:"nearBottomRight"`
	NearBottomLeft  [3]float64    `json:"nearBottomLeft"`
	FarTopLeft      [3]float64    `json:"farTopLeft"`
	FarTopRight     [3]float64    `json:"farTopRight"`
	FarBottomRight  [3]float64    `json:"farBottomRight"`
	FarBottomLeft   [3]float64    `json:"farBottomLeft"`
	Corners         [8][3]float64 `json:"corners"`
}

// CameraControllerSpec holds engine-ready spring-arm, clamp and damping constants.
type CameraControllerSpec struct {
	BoomLength           float64 `json:"boomLength"`
	ShoulderOffset       float64 `json:"shoulderOffset"`
	PitchMinDeg          float64 `json:"pitchMinDeg"`
	PitchMaxDeg          float64 `json:"pitchMaxDeg"`
	PositionDamping      float64 `json:"positionDamping"`
	RotationDamping      float64 `json:"rotationDamping"`
	CollisionProbeRadius float64 `json:"collisionProbeRadius"`
	SpeedFOVMinDeg       float64 `json:"speedFovMinDeg,omitempty"`
	SpeedFOVMaxDeg       float64 `json:"speedFovMaxDeg,omitempty"`
}

// CameraFramingMetrics reports how the target bounding box projects into the camera frustum.
type CameraFramingMetrics struct {
	TargetBoundsMin  [3]float64 `json:"targetBoundsMin"`
	TargetBoundsMax  [3]float64 `json:"targetBoundsMax"`
	TargetCenter     [3]float64 `json:"targetCenter"`
	TargetHeight     float64    `json:"targetHeight"`
	TargetRadius     float64    `json:"targetRadius"`
	ScreenFillWidth  float64    `json:"screenFillWidth"`
	ScreenFillHeight float64    `json:"screenFillHeight"`
	ScreenFillArea   float64    `json:"screenFillArea"`
	BoundsContained  bool       `json:"boundsContained"`
}

// CameraRigSpec is the engine-ready camera controller manifest emitted by kiln camera.
type CameraRigSpec struct {
	Preset           string               `json:"preset"`
	CameraID         string               `json:"cameraId"`
	Position         [3]float64           `json:"position"`
	Target           [3]float64           `json:"target"`
	Forward          [3]float64           `json:"forward"`
	Right            [3]float64           `json:"right"`
	Up               [3]float64           `json:"up"`
	RotationEulerRad [3]float64           `json:"rotationEulerRad"`
	YawDeg           float64              `json:"yawDeg"`
	PitchDeg         float64              `json:"pitchDeg"`
	FOVDeg           float64              `json:"fovDeg"`
	HorizontalFOVDeg float64              `json:"horizontalFovDeg"`
	Aspect           float64              `json:"aspect"`
	Near             float64              `json:"near"`
	Far              float64              `json:"far"`
	Controller       CameraControllerSpec `json:"controller"`
	Frustum          CameraFrustum        `json:"frustum"`
	Framing          CameraFramingMetrics `json:"framing"`
}

// CameraRigReport summarizes the camera rig applied to a SceneDoc.
type CameraRigReport struct {
	Spec            CameraRigSpec `json:"spec"`
	CamerasReplaced int           `json:"camerasReplaced"`
	TargetLayer     string        `json:"targetLayer"`
	VersionUpgraded bool          `json:"versionUpgraded,omitempty"`
}

type cameraPresetDef struct {
	meta                 CameraPreset
	eyeLevel             bool    // camera stands inside character at targetHeightRatio looking outward
	targetHeightRatio    float64 // fraction of AABB height from Min.Y
	shoulderRadiusFactor float64 // default shoulder offset as a multiple of target radius
	fillRatio            float64 // desired screen-space fill fraction for auto-framing
	fixedNear            float64 // > 0 forces an explicit near clip plane in metres
	positionDamping      float64
	rotationDamping      float64
	collisionProbeRadius float64
}

var cameraPresets = []cameraPresetDef{
	{
		meta: CameraPreset{
			Name:            CameraPresetThirdPerson,
			Summary:         "Over-the-back spring-arm boom camera with right-shoulder offset, 60 deg FOV and [-35, +65] deg pitch clamp",
			DefaultFOVDeg:   60,
			DefaultYawDeg:   0,
			DefaultPitchDeg: 15,
			PitchMinDeg:     -35,
			PitchMaxDeg:     65,
		},
		targetHeightRatio:    0.65,
		shoulderRadiusFactor: 0.30,
		fillRatio:            0.58,
		positionDamping:      8.0,
		rotationDamping:      12.0,
		collisionProbeRadius: 0.15,
	},
	{
		meta: CameraPreset{
			Name:            CameraPresetFirstPerson,
			Summary:         "Eye-level (0.90*height) first-person camera with 90 deg horizontal FOV and 0.05 m viewmodel near clip",
			DefaultFOVDeg:   90,
			HorizontalFOV:   true,
			DefaultYawDeg:   0,
			DefaultPitchDeg: 0,
			PitchMinDeg:     -85,
			PitchMaxDeg:     85,
		},
		eyeLevel:             true,
		targetHeightRatio:    0.90,
		fixedNear:            0.05,
		positionDamping:      0,
		rotationDamping:      0,
		collisionProbeRadius: 0,
	},
	{
		meta: CameraPreset{
			Name:            CameraPresetIsometric,
			Summary:         "True-isometric 35.264 deg pitch / 45 deg azimuth ARPG and strategy framing with narrow 28 deg telephoto FOV",
			DefaultFOVDeg:   28,
			DefaultYawDeg:   45,
			DefaultPitchDeg: roundRig4(trueIsoPitchDeg),
			PitchMinDeg:     30,
			PitchMaxDeg:     45,
		},
		targetHeightRatio:    0.50,
		fillRatio:            0.45,
		positionDamping:      6.0,
		rotationDamping:      0,
		collisionProbeRadius: 0,
	},
	{
		meta: CameraPreset{
			Name:            CameraPresetTopDown,
			Summary:         "Steep 70 deg overhead twin-stick shooter and MOBA camera framing",
			DefaultFOVDeg:   45,
			DefaultYawDeg:   0,
			DefaultPitchDeg: 70,
			PitchMinDeg:     65,
			PitchMaxDeg:     75,
		},
		targetHeightRatio:    0.50,
		fillRatio:            0.42,
		positionDamping:      7.0,
		rotationDamping:      0,
		collisionProbeRadius: 0,
	},
	{
		meta: CameraPreset{
			Name:            CameraPresetSideScroller,
			Summary:         "2.5D platformer and fighter lateral side camera along +Z looking at the X-Y plane with 35 deg FOV",
			DefaultFOVDeg:   35,
			DefaultYawDeg:   0,
			DefaultPitchDeg: 0,
			PitchMinDeg:     -10,
			PitchMaxDeg:     15,
		},
		targetHeightRatio:    0.52,
		fillRatio:            0.45,
		positionDamping:      6.5,
		rotationDamping:      0,
		collisionProbeRadius: 0,
	},
	{
		meta: CameraPreset{
			Name:            CameraPresetDialogueOTS,
			Summary:         "Over-the-shoulder RPG conversation framing with 40 deg portrait lens and rule-of-thirds horizontal offset",
			DefaultFOVDeg:   40,
			DefaultYawDeg:   22,
			DefaultPitchDeg: 5,
			PitchMinDeg:     -15,
			PitchMaxDeg:     20,
		},
		targetHeightRatio:    0.72,
		shoulderRadiusFactor: 0.38,
		fillRatio:            0.68,
		positionDamping:      4.0,
		rotationDamping:      6.0,
		collisionProbeRadius: 0.10,
	},
	{
		meta: CameraPreset{
			Name:            CameraPresetBossArena,
			Summary:         "Wide heroic low-angle 70 deg FOV framing both player foreground clearance and towering boss silhouette",
			DefaultFOVDeg:   70,
			DefaultYawDeg:   12,
			DefaultPitchDeg: -12,
			PitchMinDeg:     -30,
			PitchMaxDeg:     45,
		},
		targetHeightRatio:    0.55,
		fillRatio:            0.62,
		positionDamping:      5.5,
		rotationDamping:      8.0,
		collisionProbeRadius: 0.20,
	},
	{
		meta: CameraPreset{
			Name:            CameraPresetRacingChase,
			Summary:         "Low trailing vehicle chase camera with dynamic speed-FOV range (65-85 deg)",
			DefaultFOVDeg:   65,
			DefaultYawDeg:   0,
			DefaultPitchDeg: 12,
			PitchMinDeg:     -10,
			PitchMaxDeg:     30,
			SpeedFOVMinDeg:  65,
			SpeedFOVMaxDeg:  85,
		},
		targetHeightRatio:    0.48,
		fillRatio:            0.48,
		positionDamping:      5.0,
		rotationDamping:      4.5,
		collisionProbeRadius: 0.25,
	},
}

// CameraPresets returns metadata for all built-in game-genre camera presets in canonical order.
func CameraPresets() []CameraPreset {
	out := make([]CameraPreset, len(cameraPresets))
	for i, p := range cameraPresets {
		out[i] = p.meta
	}
	return out
}

// CameraPresetNames returns the canonical names of all built-in game-genre camera presets.
func CameraPresetNames() []string {
	names := make([]string, len(cameraPresets))
	for i, p := range cameraPresets {
		names[i] = p.meta.Name
	}
	return names
}

// LookupCameraPreset looks up a built-in game-genre camera preset by name (case-insensitive).
func LookupCameraPreset(name string) (CameraPreset, error) {
	def, err := lookupCameraPresetDef(name)
	if err != nil {
		return CameraPreset{}, err
	}
	return def.meta, nil
}

func lookupCameraPresetDef(name string) (cameraPresetDef, error) {
	norm := strings.ToLower(strings.TrimSpace(name))
	if norm == "" {
		norm = CameraPresetThirdPerson
	}
	for _, p := range cameraPresets {
		if p.meta.Name == norm {
			return p, nil
		}
	}
	return cameraPresetDef{}, fmt.Errorf("unknown camera preset %q (want one of: %s)", name, strings.Join(CameraPresetNames(), ", "))
}

// HorizontalToVerticalFOVDeg converts a horizontal field of view in degrees at the given aspect ratio
// into the equivalent vertical field of view in degrees.
func HorizontalToVerticalFOVDeg(hFOVDeg, aspect float64) float64 {
	if aspect <= 0 {
		aspect = DefaultCameraAspect
	}
	hRad := hFOVDeg * math.Pi / 180.0
	vRad := 2.0 * math.Atan(math.Tan(hRad*0.5)/aspect)
	return vRad * 180.0 / math.Pi
}

// VerticalToHorizontalFOVDeg converts a vertical field of view in degrees at the given aspect ratio
// into the equivalent horizontal field of view in degrees.
func VerticalToHorizontalFOVDeg(vFOVDeg, aspect float64) float64 {
	if aspect <= 0 {
		aspect = DefaultCameraAspect
	}
	vRad := vFOVDeg * math.Pi / 180.0
	hRad := 2.0 * math.Atan(math.Tan(vRad*0.5)*aspect)
	return hRad * 180.0 / math.Pi
}

// DefaultCharacterBounds returns a standard 1.8 m tall humanoid bounding box standing on Y=0.
func DefaultCharacterBounds() math3d.AABB {
	return math3d.AABB{
		Min: math3d.Vec3{X: -0.4, Y: 0, Z: -0.3},
		Max: math3d.Vec3{X: 0.4, Y: 1.8, Z: 0.3},
	}
}

// ComputeCameraRig computes the calibrated world-space camera transform, controller manifest,
// 8-corner view frustum, and target screen-fill metrics for opts.
func ComputeCameraRig(opts CameraRigOptions) (CameraRigSpec, error) {
	if err := validateCameraRigOptions(opts); err != nil {
		return CameraRigSpec{}, err
	}
	def, err := lookupCameraPresetDef(opts.Preset)
	if err != nil {
		return CameraRigSpec{}, err
	}

	aspect := opts.Aspect
	if aspect <= 0 {
		aspect = DefaultCameraAspect
	}

	bounds := DefaultCharacterBounds()
	if opts.Bounds != nil {
		b := *opts.Bounds
		sz := b.Size()
		if sz.X >= 0 && sz.Y >= 0 && sz.Z >= 0 {
			bounds = b
		}
	}

	centerVec := bounds.Center()
	sizeVec := bounds.Size()
	height := float64(sizeVec.Y)
	if height < scenecore4.MinFrameRadius {
		height = scenecore4.MinFrameRadius
	}
	radius := math.Max(float64(sizeVec.Len())*0.5, scenecore4.MinFrameRadius)

	// Resolve vertical FOV in degrees.
	var vFOVDeg float64
	if opts.HasFOV || opts.FOVDeg > 0 {
		vFOVDeg = opts.FOVDeg
	} else if def.meta.HorizontalFOV {
		vFOVDeg = HorizontalToVerticalFOVDeg(def.meta.DefaultFOVDeg, aspect)
	} else {
		vFOVDeg = def.meta.DefaultFOVDeg
	}
	hFOVDeg := VerticalToHorizontalFOVDeg(vFOVDeg, aspect)

	// Resolve yaw and pitch angles.
	yawDeg := def.meta.DefaultYawDeg
	if opts.HasYaw {
		yawDeg = opts.YawDeg
	}
	pitchDeg := def.meta.DefaultPitchDeg
	if opts.HasPitch {
		pitchDeg = opts.PitchDeg
	}
	pitchDeg = clampFloat64(pitchDeg, -89.0, 89.0)

	yawRad := yawDeg * math.Pi / 180.0
	pitchRad := pitchDeg * math.Pi / 180.0

	cosP := math.Cos(pitchRad)
	sinP := math.Sin(pitchRad)
	sinY := math.Sin(yawRad)
	cosY := math.Cos(yawRad)

	// Boom direction points from target toward camera; forward points from camera toward target.
	boomDir := [3]float64{cosP * sinY, sinP, cosP * cosY}
	fwd := [3]float64{-boomDir[0], -boomDir[1], -boomDir[2]}
	right := [3]float64{cosY, 0, -sinY}
	up := camCross3(right, fwd)
	up = camUnit3(up)

	pivotY := float64(bounds.Min.Y) + def.targetHeightRatio*float64(sizeVec.Y)
	pivot := [3]float64{float64(centerVec.X), pivotY, float64(centerVec.Z)}

	shoulder := def.shoulderRadiusFactor * radius
	if opts.HasShoulder {
		shoulder = opts.Shoulder
	}

	var pos, target [3]float64
	var boomLength float64
	var nearClip, farClip float64

	if def.eyeLevel {
		// First-person camera sits at eye height (0.90*height) and looks outward along fwd.
		pos = [3]float64{
			pivot[0] + right[0]*shoulder,
			pivot[1],
			pivot[2] + right[2]*shoulder,
		}
		lookDist := math.Max(radius*2.0, 2.0)
		if opts.HasDistance || opts.Distance > 0 {
			lookDist = opts.Distance
		}
		target = [3]float64{
			pos[0] + fwd[0]*lookDist,
			pos[1] + fwd[1]*lookDist,
			pos[2] + fwd[2]*lookDist,
		}
		boomLength = 0
		nearClip = def.fixedNear
		if nearClip <= 0 {
			nearClip = 0.05
		}
		farClip = math.Max(radius*50.0+100.0, 250.0)
	} else {
		target = [3]float64{
			pivot[0] + right[0]*shoulder,
			pivot[1] + right[1]*shoulder,
			pivot[2] + right[2]*shoulder,
		}

		dist := autoFrameBoxDistance(bounds, target, boomDir, right, up, vFOVDeg, aspect, def.fillRatio, radius)
		if opts.HasDistance || opts.Distance > 0 {
			dist = opts.Distance
		}
		boomLength = dist
		pos = [3]float64{
			target[0] + boomDir[0]*dist,
			target[1] + boomDir[1]*dist,
			target[2] + boomDir[2]*dist,
		}
		if def.fixedNear > 0 {
			nearClip = def.fixedNear
		} else {
			nearClip = calibrateNearPlane(dist, radius)
		}
		farClip = math.Max(dist+radius*8.0+100.0, dist*6.0+100.0)
	}

	// Euler angles matching NSGo Game's YXZ camera convention (local -Z forward, +Y up).
	rotX := -pitchRad
	rotY := yawRad
	rotZ := 0.0

	frustum := ComputeFrustum(pos, fwd, right, up, vFOVDeg, aspect, nearClip, farClip)
	framing := measureCameraFraming(bounds, pos, fwd, right, up, vFOVDeg, aspect, nearClip, farClip)

	camID := "kiln_cam_" + strings.ReplaceAll(def.meta.Name, "-", "_")

	ctrl := CameraControllerSpec{
		BoomLength:           roundRig4(boomLength),
		ShoulderOffset:       roundRig4(shoulder),
		PitchMinDeg:          roundRig4(def.meta.PitchMinDeg),
		PitchMaxDeg:          roundRig4(def.meta.PitchMaxDeg),
		PositionDamping:      roundRig4(def.positionDamping),
		RotationDamping:      roundRig4(def.rotationDamping),
		CollisionProbeRadius: roundRig4(def.collisionProbeRadius),
		SpeedFOVMinDeg:       roundRig4(def.meta.SpeedFOVMinDeg),
		SpeedFOVMaxDeg:       roundRig4(def.meta.SpeedFOVMaxDeg),
	}

	spec := CameraRigSpec{
		Preset:           def.meta.Name,
		CameraID:         camID,
		Position:         camRoundVec3(pos),
		Target:           camRoundVec3(target),
		Forward:          camRoundVec3(fwd),
		Right:            camRoundVec3(right),
		Up:               camRoundVec3(up),
		RotationEulerRad: [3]float64{roundRig4(rotX), roundRig4(rotY), roundRig4(rotZ)},
		YawDeg:           roundRig4(yawDeg),
		PitchDeg:         roundRig4(pitchDeg),
		FOVDeg:           roundRig4(vFOVDeg),
		HorizontalFOVDeg: roundRig4(hFOVDeg),
		Aspect:           roundRig4(aspect),
		Near:             roundRig4(nearClip),
		Far:              roundRig4(farClip),
		Controller:       ctrl,
		Frustum:          frustum,
		Framing:          framing,
	}
	return spec, nil
}

// ComputeFrustum computes the 8 world-space corner points of a perspective camera frustum.
func ComputeFrustum(pos, fwd, right, up [3]float64, fovYDeg, aspect, near, far float64) CameraFrustum {
	tanHalfV := math.Tan((fovYDeg * math.Pi / 180.0) * 0.5)
	nh := near * tanHalfV
	nw := nh * aspect
	fh := far * tanHalfV
	fw := fh * aspect

	nc := camAdd3(pos, camScale3(fwd, near))
	fc := camAdd3(pos, camScale3(fwd, far))

	ntl := camRoundVec3(camAdd3(camSub3(nc, camScale3(right, nw)), camScale3(up, nh)))
	ntr := camRoundVec3(camAdd3(camAdd3(nc, camScale3(right, nw)), camScale3(up, nh)))
	nbr := camRoundVec3(camSub3(camAdd3(nc, camScale3(right, nw)), camScale3(up, nh)))
	nbl := camRoundVec3(camSub3(camSub3(nc, camScale3(right, nw)), camScale3(up, nh)))

	ftl := camRoundVec3(camAdd3(camSub3(fc, camScale3(right, fw)), camScale3(up, fh)))
	ftr := camRoundVec3(camAdd3(camAdd3(fc, camScale3(right, fw)), camScale3(up, fh)))
	fbr := camRoundVec3(camSub3(camAdd3(fc, camScale3(right, fw)), camScale3(up, fh)))
	fbl := camRoundVec3(camSub3(camSub3(fc, camScale3(right, fw)), camScale3(up, fh)))

	return CameraFrustum{
		NearTopLeft:     ntl,
		NearTopRight:    ntr,
		NearBottomRight: nbr,
		NearBottomLeft:  nbl,
		FarTopLeft:      ftl,
		FarTopRight:     ftr,
		FarBottomRight:  fbr,
		FarBottomLeft:   fbl,
		Corners:         [8][3]float64{ntl, ntr, nbr, nbl, ftl, ftr, fbr, fbl},
	}
}

// ContainsPoint reports whether world point p lies inside the camera's perspective view frustum.
func (s CameraRigSpec) ContainsPoint(p [3]float64) bool {
	d := camSub3(p, s.Position)
	z := camDot3(d, s.Forward)
	if z < s.Near-1e-6 || z > s.Far+1e-6 {
		return false
	}
	tanHalfV := math.Tan((s.FOVDeg * math.Pi / 180.0) * 0.5)
	halfH := z * tanHalfV
	halfW := halfH * s.Aspect
	x := math.Abs(camDot3(d, s.Right))
	y := math.Abs(camDot3(d, s.Up))
	return x <= halfW+1e-5 && y <= halfH+1e-5
}

// ContainsAABB reports whether all 8 corners of bounds lie inside the camera's perspective view frustum.
func (s CameraRigSpec) ContainsAABB(bounds math3d.AABB) bool {
	for _, c := range scenecore4.BoxCorners(bounds) {
		if !s.ContainsPoint([3]float64{float64(c.X), float64(c.Y), float64(c.Z)}) {
			return false
		}
	}
	return true
}

// ApplyCameraRig injects a calibrated game camera into doc while preserving all existing models,
// meshes, materials, lights, environment settings, and user-authored cameras.
func ApplyCameraRig(doc *sceneformat.SceneDoc, opts CameraRigOptions) (CameraRigReport, error) {
	if doc == nil {
		return CameraRigReport{}, fmt.Errorf("scene document is nil")
	}
	spec, err := ComputeCameraRig(opts)
	if err != nil {
		return CameraRigReport{}, err
	}

	report := CameraRigReport{
		Spec: spec,
	}

	if doc.Version < sceneformat.CurrentVersion {
		doc.Version = sceneformat.CurrentVersion
		report.VersionUpgraded = true
	}
	if len(doc.Layers) == 0 {
		doc.Layers = []sceneformat.LayerDoc{{Name: "main"}}
	}

	// Clear Current on all existing cameras so only the injected camera is active,
	// and remove any previously injected kiln_cam_* standalone cameras for idempotency.
	targetLayerIdx := 0
	foundCamLayer := false
	for li := range doc.Layers {
		kept := make([]sceneformat.ObjectDoc, 0, len(doc.Layers[li].Objects))
		for _, obj := range doc.Layers[li].Objects {
			if isReplaceableKilnCamera(obj) {
				if !foundCamLayer {
					targetLayerIdx = li
					foundCamLayer = true
				}
				report.CamerasReplaced++
				continue
			}
			kept = append(kept, obj)
		}
		doc.Layers[li].Objects = kept
	}

	scenefbx.WalkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		if o.Camera != nil {
			o.Camera.Current = false
		}
	})

	usedIDs := map[string]bool{}
	scenefbx.WalkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		usedIDs[o.ID] = true
	})

	camID := uniqueMoodID(spec.CameraID, usedIDs)
	spec.CameraID = camID
	report.Spec = spec

	camObj := buildCameraObjectDoc(spec)
	objs := doc.Layers[targetLayerIdx].Objects
	merged := make([]sceneformat.ObjectDoc, 0, len(objs)+1)
	merged = append(merged, camObj)
	merged = append(merged, objs...)
	doc.Layers[targetLayerIdx].Objects = merged
	report.TargetLayer = doc.Layers[targetLayerIdx].Name

	if err := sceneformat.Validate(doc); err != nil {
		return CameraRigReport{}, fmt.Errorf("validate camera scene: %w", err)
	}
	return report, nil
}

// BuildCameraScene probes a standalone 3D asset (.glb, .gltf, .obj or .stl) in fsys,
// auto-frames its bounding box with the chosen game-genre camera preset, and creates a
// clean ready-to-render version-4 SceneDoc.
func BuildCameraScene(fsys fs.FS, modelPath, sceneModelRef string, opts CameraRigOptions) (*sceneformat.SceneDoc, CameraRigReport, []diag.Diagnostic, error) {
	if fsys == nil {
		return nil, CameraRigReport{}, nil, fmt.Errorf("scene: nil filesystem")
	}
	if err := validateCameraRigOptions(opts); err != nil {
		return nil, CameraRigReport{}, nil, err
	}
	if _, err := lookupCameraPresetDef(opts.Preset); err != nil {
		return nil, CameraRigReport{}, nil, err
	}

	clean := path.Clean(filepath.ToSlash(modelPath))
	if !fs.ValidPath(clean) || clean == "." {
		return nil, CameraRigReport{}, nil, fmt.Errorf("scene: invalid model path %q", modelPath)
	}
	ext := strings.ToLower(path.Ext(clean))
	switch ext {
	case ".glb", ".gltf", ".obj", ".stl":
	default:
		return nil, CameraRigReport{}, nil, fmt.Errorf("scene: asset %q must end with .glb, .gltf, .obj or .stl", modelPath)
	}
	if _, err := fs.Stat(fsys, clean); err != nil {
		return nil, CameraRigReport{}, nil, err
	}

	dir := path.Dir(clean)
	base := path.Base(clean)
	stem := strings.TrimSuffix(base, path.Ext(base))
	subFS := fsys
	if dir != "." {
		var err error
		subFS, err = fs.Sub(fsys, dir)
		if err != nil {
			return nil, CameraRigReport{}, nil, err
		}
	}

	probeYAML := scenecore8.WrapModelYAML("Probe", "asset", base)
	probePath := path.Join(dir, "_kiln_camera_probe.scene.yaml")
	sc, ds, err := sceneclothedit1.LoadBytes(probePath, []byte(probeYAML), scenecore2.LoadOptions{FS: subFS, SkipAutoLightmaps: true})
	ds = scenecore4.WrappedModelDiagnostics(probePath, clean, ds)
	if err != nil {
		return nil, CameraRigReport{}, ds, err
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return nil, CameraRigReport{}, ds, scenecore2.ErrNotBuilt
	}

	if bounds, ok, _ := scenecore8.TargetBounds(sc.Built, "asset"); ok {
		b := bounds
		opts.Bounds = &b
	}

	modelRef := strings.TrimSpace(sceneModelRef)
	if modelRef == "" {
		modelRef = base
	}
	assetID := scenecore2.SanitizeImportID(stem)

	keyInt := float32(2.8)
	fillInt := float32(0.95)
	ambInt := float32(0.28)
	iblInt := float32(0.5)
	expVal := float32(1.0)

	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    assetID,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    sceneformat.SkyGradient,
				Zenith:  "#232b38",
				Horizon: "#465266",
				Ground:  "#1e2228",
			},
			AmbientColor:     "#dce6f5",
			AmbientIntensity: &ambInt,
			IBLIntensity:     &iblInt,
			Tonemapping:      sceneformat.TonemapACES,
			Exposure:         &expVal,
		},
		Layers: []sceneformat.LayerDoc{
			{
				Name: "main",
				Objects: []sceneformat.ObjectDoc{
					{
						ID:   "preview_key",
						X:    4,
						Y:    6,
						PosZ: 4,
						RotX: -0.68,
						RotY: 0.7854,
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     "#fff4e4",
							Intensity: &keyInt,
							Shadows:   true,
						},
					},
					{
						ID:   "preview_fill",
						X:    -4,
						Y:    3,
						PosZ: 3,
						RotX: -0.35,
						RotY: -0.7854,
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     "#c4daf5",
							Intensity: &fillInt,
						},
					},
					{
						ID:    assetID,
						Model: modelRef,
					},
				},
			},
		},
	}

	report, err := ApplyCameraRig(doc, opts)
	if err != nil {
		return nil, CameraRigReport{}, ds, err
	}
	return doc, report, ds, nil
}

func buildCameraObjectDoc(spec CameraRigSpec) sceneformat.ObjectDoc {
	fov := float32(spec.FOVDeg)
	near := float32(spec.Near)
	far := float32(spec.Far)
	return sceneformat.ObjectDoc{
		ID:   spec.CameraID,
		X:    roundSignedFloat32(spec.Position[0]),
		Y:    roundSignedFloat32(spec.Position[1]),
		PosZ: roundSignedFloat32(spec.Position[2]),
		RotX: roundSignedFloat32(spec.RotationEulerRad[0]),
		RotY: roundSignedFloat32(spec.RotationEulerRad[1]),
		RotZ: roundSignedFloat32(spec.RotationEulerRad[2]),
		Camera: &sceneformat.Camera3DDoc{
			Projection: sceneformat.ProjectionPerspective,
			FOV:        &fov,
			Near:       &near,
			Far:        &far,
			Current:    true,
		},
	}
}

func isReplaceableKilnCamera(obj sceneformat.ObjectDoc) bool {
	if obj.Camera == nil {
		return false
	}
	if len(obj.Children) > 0 || obj.Mesh != "" || obj.Model != "" || obj.Light != nil || obj.CSG != nil || obj.GridMap != "" || obj.Terrain != "" {
		return false
	}
	return strings.HasPrefix(obj.ID, "kiln_cam_")
}

func validateCameraRigOptions(opts CameraRigOptions) error {
	if (opts.HasDistance || opts.Distance != 0) && (math.IsNaN(opts.Distance) || math.IsInf(opts.Distance, 0) || opts.Distance <= 0) {
		return fmt.Errorf("distance must be finite and > 0, got %v", opts.Distance)
	}
	if (opts.HasFOV || opts.FOVDeg != 0) && (math.IsNaN(opts.FOVDeg) || math.IsInf(opts.FOVDeg, 0) || opts.FOVDeg <= 0 || opts.FOVDeg >= 180) {
		return fmt.Errorf("fov must be finite and in (0, 180), got %v", opts.FOVDeg)
	}
	if opts.Aspect != 0 && (math.IsNaN(opts.Aspect) || math.IsInf(opts.Aspect, 0) || opts.Aspect <= 0) {
		return fmt.Errorf("aspect must be finite and > 0, got %v", opts.Aspect)
	}
	if math.IsNaN(opts.YawDeg) || math.IsInf(opts.YawDeg, 0) {
		return fmt.Errorf("yaw must be finite, got %v", opts.YawDeg)
	}
	if math.IsNaN(opts.PitchDeg) || math.IsInf(opts.PitchDeg, 0) {
		return fmt.Errorf("pitch must be finite, got %v", opts.PitchDeg)
	}
	if math.IsNaN(opts.Shoulder) || math.IsInf(opts.Shoulder, 0) {
		return fmt.Errorf("shoulder must be finite, got %v", opts.Shoulder)
	}
	return nil
}

func autoFrameBoxDistance(bounds math3d.AABB, target, boomDir, right, up [3]float64, fovYDeg, aspect, fillRatio, radius float64) float64 {
	if fillRatio <= 0 || fillRatio > 0.95 {
		fillRatio = 0.55
	}
	tanV := math.Tan((fovYDeg * math.Pi / 180.0) * 0.5)
	tanH := tanV * aspect

	dist := radius * 1.25
	for _, c := range scenecore4.BoxCorners(bounds) {
		v := [3]float64{
			float64(c.X) - target[0],
			float64(c.Y) - target[1],
			float64(c.Z) - target[2],
		}
		rx := math.Abs(camDot3(v, right))
		ry := math.Abs(camDot3(v, up))
		rz := camDot3(v, boomDir)

		dH := rx/(fillRatio*tanH) + rz
		dV := ry/(fillRatio*tanV) + rz
		if dH > dist {
			dist = dH
		}
		if dV > dist {
			dist = dV
		}
	}
	if dist < scenecore4.MinFrameRadius*4 {
		dist = scenecore4.MinFrameRadius * 4
	}
	return dist
}

func calibrateNearPlane(dist, radius float64) float64 {
	// Keep the near plane well in front of the closest subject corner while preserving depth precision.
	near := dist * 0.01
	if maxSafe := math.Max(dist-radius*1.1, 0.001) * 0.25; near > maxSafe {
		near = maxSafe
	}
	if near < 0.001 {
		near = 0.001
	}
	if near > 0.5 {
		near = 0.5
	}
	return near
}

func measureCameraFraming(bounds math3d.AABB, pos, fwd, right, up [3]float64, fovYDeg, aspect, near, far float64) CameraFramingMetrics {
	c := bounds.Center()
	sz := bounds.Size()
	radius := math.Max(float64(sz.Len())*0.5, scenecore4.MinFrameRadius)

	tanHalfV := math.Tan((fovYDeg * math.Pi / 180.0) * 0.5)
	tanHalfH := tanHalfV * aspect

	minNDCX, maxNDCX := math.Inf(1), math.Inf(-1)
	minNDCY, maxNDCY := math.Inf(1), math.Inf(-1)
	allContained := true
	anyInFront := false

	for _, corner := range scenecore4.BoxCorners(bounds) {
		d := [3]float64{
			float64(corner.X) - pos[0],
			float64(corner.Y) - pos[1],
			float64(corner.Z) - pos[2],
		}
		z := camDot3(d, fwd)
		if z < near-1e-6 || z > far+1e-6 {
			allContained = false
		}
		if z <= 1e-6 {
			continue
		}
		anyInFront = true
		ndcX := camDot3(d, right) / (z * tanHalfH)
		ndcY := camDot3(d, up) / (z * tanHalfV)
		if math.Abs(ndcX) > 1.0+1e-5 || math.Abs(ndcY) > 1.0+1e-5 {
			allContained = false
		}
		if ndcX < minNDCX {
			minNDCX = ndcX
		}
		if ndcX > maxNDCX {
			maxNDCX = ndcX
		}
		if ndcY < minNDCY {
			minNDCY = ndcY
		}
		if ndcY > maxNDCY {
			maxNDCY = ndcY
		}
	}

	var fillW, fillH float64
	if anyInFront {
		cMinX := clampFloat64(minNDCX, -1, 1)
		cMaxX := clampFloat64(maxNDCX, -1, 1)
		cMinY := clampFloat64(minNDCY, -1, 1)
		cMaxY := clampFloat64(maxNDCY, -1, 1)
		if cMaxX > cMinX {
			fillW = (cMaxX - cMinX) * 0.5
		}
		if cMaxY > cMinY {
			fillH = (cMaxY - cMinY) * 0.5
		}
	} else {
		allContained = false
	}

	return CameraFramingMetrics{
		TargetBoundsMin:  [3]float64{roundRig4(float64(bounds.Min.X)), roundRig4(float64(bounds.Min.Y)), roundRig4(float64(bounds.Min.Z))},
		TargetBoundsMax:  [3]float64{roundRig4(float64(bounds.Max.X)), roundRig4(float64(bounds.Max.Y)), roundRig4(float64(bounds.Max.Z))},
		TargetCenter:     [3]float64{roundRig4(float64(c.X)), roundRig4(float64(c.Y)), roundRig4(float64(c.Z))},
		TargetHeight:     roundRig4(float64(sz.Y)),
		TargetRadius:     roundRig4(radius),
		ScreenFillWidth:  roundRig4(fillW),
		ScreenFillHeight: roundRig4(fillH),
		ScreenFillArea:   roundRig4(fillW * fillH),
		BoundsContained:  allContained,
	}
}

func camDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func camCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func camAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func camSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func camScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func camUnit3(a [3]float64) [3]float64 {
	l := math.Sqrt(camDot3(a, a))
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return camScale3(a, 1.0/l)
}

func camRoundVec3(v [3]float64) [3]float64 {
	return [3]float64{roundRig4(v[0]), roundRig4(v[1]), roundRig4(v[2])}
}
