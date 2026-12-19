package authormeshchest

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneoffice"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// HitboxManifestVersion is the schema version of hitboxes.json.
	HitboxManifestVersion = 1

	minHitboxExtent      = 1e-4
	weaponGripFraction   = 0.25
	propCapsuleAdvantage = 0.95
)

// HitboxPreset selects the combat volume generation mode.
type HitboxPreset string

const (
	HitboxPresetHumanoid HitboxPreset = "humanoid"
	HitboxPresetWeapon   HitboxPreset = "weapon"
	HitboxPresetProp     HitboxPreset = "prop"
)

// ParseHitboxPreset validates and normalizes a -preset flag value.
func ParseHitboxPreset(s string) (HitboxPreset, error) {
	switch HitboxPreset(strings.ToLower(strings.TrimSpace(s))) {
	case "", HitboxPresetHumanoid:
		return HitboxPresetHumanoid, nil
	case HitboxPresetWeapon:
		return HitboxPresetWeapon, nil
	case HitboxPresetProp:
		return HitboxPresetProp, nil
	default:
		return "", fmt.Errorf("unknown preset %q (want humanoid, weapon or prop)", s)
	}
}

// HitboxShapeType is the geometric primitive of a combat volume.
type HitboxShapeType string

const (
	HitboxShapeCapsule HitboxShapeType = "capsule"
	HitboxShapeSphere  HitboxShapeType = "sphere"
	HitboxShapeOBB     HitboxShapeType = "obb"
)

// HitboxRole distinguishes defensive hurtboxes from offensive hitboxes.
type HitboxRole string

const (
	HitboxRoleHurtbox HitboxRole = "hurtbox"
	HitboxRoleHitbox  HitboxRole = "hitbox"
)

// HitboxZone tags the combat damage region of a volume.
type HitboxZone string

const (
	HitboxZoneHead   HitboxZone = "head"
	HitboxZoneTorso  HitboxZone = "torso"
	HitboxZoneLimb   HitboxZone = "limb"
	HitboxZoneWeapon HitboxZone = "weapon"
	HitboxZoneProp   HitboxZone = "prop"
)

// HitboxAABB is a world-space axis-aligned bounding box.
type HitboxAABB struct {
	Min [3]float64 `json:"min"`
	Max [3]float64 `json:"max"`
}

// HitboxVolume is one combat hurtbox or hitbox volume attached to a bone (or root).
type HitboxVolume struct {
	Name             string          `json:"name"`
	Type             HitboxShapeType `json:"type"`
	Role             HitboxRole      `json:"role"`
	Zone             HitboxZone      `json:"zone"`
	ParentBone       string          `json:"parentBone"`
	DamageMultiplier float64         `json:"damageMultiplier"`
	LocalCenter      [3]float64      `json:"localCenter"`
	LocalOrientation [4]float64      `json:"localOrientation"`
	Axis             [3]float64      `json:"axis,omitempty"`
	Radius           float64         `json:"radius,omitempty"`
	HalfHeight       float64         `json:"halfHeight,omitempty"`
	Extents          *[3]float64     `json:"extents,omitempty"`
	WorldAABB        HitboxAABB      `json:"worldAABB"`

	worldShape collision.Shape
}

// HitboxManifest is the versioned game-engine ready combat volume manifest (hitboxes.json).
type HitboxManifest struct {
	Version      int            `json:"version"`
	Preset       HitboxPreset   `json:"preset"`
	Rigged       bool           `json:"rigged"`
	Padding      float64        `json:"padding"`
	BoneCount    int            `json:"boneCount"`
	Volumes      []HitboxVolume `json:"volumes"`
	WorldAABB    HitboxAABB     `json:"worldAABB"`
	GripSafeZone *HitboxAABB    `json:"gripSafeZone,omitempty"`
}

// HitboxOptions configures GenerateHitboxes.
type HitboxOptions struct {
	Preset  HitboxPreset
	Padding float64
}

// GenerateHitboxes builds deterministic combat hurtbox/hitbox volumes for sc according to opts.
func GenerateHitboxes(sc *sceneclothedit1.Scene, opts HitboxOptions) (*HitboxManifest, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("hitbox: nil scene")
	}
	preset, err := ParseHitboxPreset(string(opts.Preset))
	if err != nil {
		return nil, err
	}
	if math.IsNaN(opts.Padding) || math.IsInf(opts.Padding, 0) {
		return nil, fmt.Errorf("hitbox: padding must be finite, got %v", opts.Padding)
	}

	pts := sceneWorldVertices(sc)
	if len(pts) == 0 {
		return nil, errors.New("hitbox: model has no visible mesh vertices")
	}

	var manifest *HitboxManifest
	switch preset {
	case HitboxPresetHumanoid:
		manifest, err = generateHumanoidHitboxes(sc, pts, opts.Padding)
	case HitboxPresetWeapon:
		manifest, err = generateWeaponHitboxes(sc, pts, opts.Padding)
	case HitboxPresetProp:
		manifest, err = generatePropHitboxes(sc, pts, opts.Padding)
	}
	if err != nil {
		return nil, err
	}
	manifest.Version = HitboxManifestVersion
	manifest.Preset = preset
	manifest.Padding = R6(opts.Padding)
	manifest.WorldAABB = combinedVolumeAABB(manifest.Volumes)
	return manifest, nil
}

func sceneWorldVertices(sc *sceneclothedit1.Scene) []cadcore.Vec3 {
	var pts []cadcore.Vec3
	for _, m := range sceneclothedit3.WorldMeshes(sc) {
		for _, v := range m.Verts {
			pts = append(pts, cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]})
		}
	}
	return pts
}

type humanoidBoneSpec struct {
	baseName   string
	zone       HitboxZone
	multiplier float64
	shapeKind  collision.Kind
	sided      bool
}

func classifyHumanoidHitboxBone(role collision.BoneRole) humanoidBoneSpec {
	switch role {
	case collision.RoleHead:
		return humanoidBoneSpec{"head", HitboxZoneHead, 2.0, collision.Sphere, false}
	case collision.RoleNeck:
		return humanoidBoneSpec{"neck", HitboxZoneHead, 1.5, collision.Capsule, false}
	case collision.RoleChest:
		return humanoidBoneSpec{"chest", HitboxZoneTorso, 1.0, collision.Box, false}
	case collision.RoleSpine:
		return humanoidBoneSpec{"torso", HitboxZoneTorso, 1.0, collision.Box, false}
	case collision.RoleHips:
		return humanoidBoneSpec{"pelvis", HitboxZoneTorso, 0.9, collision.Box, false}
	case collision.RoleShoulder:
		return humanoidBoneSpec{"shoulder", HitboxZoneLimb, 0.75, collision.Capsule, true}
	case collision.RoleUpperArm:
		return humanoidBoneSpec{"upper_arm", HitboxZoneLimb, 0.75, collision.Capsule, true}
	case collision.RoleLowerArm:
		return humanoidBoneSpec{"forearm", HitboxZoneLimb, 0.75, collision.Capsule, true}
	case collision.RoleHand:
		return humanoidBoneSpec{"hand", HitboxZoneLimb, 0.75, collision.Capsule, true}
	case collision.RoleUpperLeg:
		return humanoidBoneSpec{"thigh", HitboxZoneLimb, 0.75, collision.Capsule, true}
	case collision.RoleLowerLeg:
		return humanoidBoneSpec{"shin", HitboxZoneLimb, 0.75, collision.Capsule, true}
	case collision.RoleFoot:
		return humanoidBoneSpec{"foot", HitboxZoneLimb, 0.75, collision.Box, true}
	case collision.RoleToe:
		return humanoidBoneSpec{"toe", HitboxZoneLimb, 0.75, collision.Box, true}
	default:
		return humanoidBoneSpec{"", HitboxZoneLimb, 0.75, collision.Capsule, false}
	}
}

func generateHumanoidHitboxes(sc *sceneclothedit1.Scene, pts []cadcore.Vec3, padding float64) (*HitboxManifest, error) {
	groups := sceneoffice.BoneVertexGroups(sc.Built)
	if len(groups) > 0 {
		m, ok := generateRiggedHumanoidHitboxes(groups, padding)
		if ok {
			return m, nil
		}
	}
	return generateAnatomicalHumanoidHitboxes(pts, padding)
}

func generateRiggedHumanoidHitboxes(groups []sceneoffice.BoneVertices, padding float64) (*HitboxManifest, bool) {
	var volumes []HitboxVolume
	usedNames := map[string]int{}
	uniqueBones := map[string]bool{}

	for i, g := range groups {
		boneName := g.Joint.Name
		if boneName == "" {
			boneName = fmt.Sprintf("bone%d", i)
		}
		bpts := make([]cadcore.Vec3, len(g.Points))
		for k, p := range g.Points {
			bpts[k] = cadcore.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
		}
		role := collision.ClassifyBoneRole(boneName)
		spec := classifyHumanoidHitboxBone(role)
		shape, err := collision.FitPoints(bpts, spec.shapeKind)
		if errors.Is(err, collision.ErrNoVolume) || err != nil {
			continue
		}
		shape = applyShapePadding(shape, padding)

		volName := spec.baseName
		if volName == "" {
			volName = sanitizeHitboxName(boneName)
		} else if spec.sided {
			if side := detectHitboxBoneSide(boneName); side != "" {
				volName += "_" + side
			}
		}
		if n := usedNames[volName]; n > 0 {
			volName = fmt.Sprintf("%s_%d", volName, n+1)
		}
		usedNames[volName]++
		uniqueBones[boneName] = true

		var boneInv *math3d.Mat4
		if inv, ok := g.Joint.WorldMatrix().Inverse(); ok {
			boneInv = &inv
		}
		vol := makeHitboxVolume(volName, HitboxRoleHurtbox, spec.zone, boneName, spec.multiplier, shape, boneInv)
		volumes = append(volumes, vol)
	}

	if len(volumes) == 0 {
		return nil, false
	}
	return &HitboxManifest{
		Rigged:    true,
		BoneCount: len(uniqueBones),
		Volumes:   volumes,
	}, true
}

type anatomicalSegment struct {
	name       string
	zone       HitboxZone
	multiplier float64
	shapeKind  collision.Kind
	yMinFrac   float64
	yMaxFrac   float64
	xMinFrac   float64 // relative to center X, in units of total width (-0.5..+0.5)
	xMaxFrac   float64
	fallback   func(cx, y0, cz, w, h, d float64) collision.Shape
}

func generateAnatomicalHumanoidHitboxes(pts []cadcore.Vec3, padding float64) (*HitboxManifest, error) {
	bb := pointsBBox(pts)
	if bb.IsEmpty() {
		return nil, errors.New("hitbox: mesh bounds are empty")
	}
	ext := bb.Max.Sub(bb.Min)
	w, h, d := ext.X, ext.Y, ext.Z
	if h < minHitboxExtent {
		return nil, errors.New("hitbox: humanoid mesh has zero height")
	}
	cx := (bb.Min.X + bb.Max.X) * 0.5
	cz := (bb.Min.Z + bb.Max.Z) * 0.5
	y0 := bb.Min.Y

	stdAxes := identityAxes()
	bodyW := math.Min(w, 0.30*h)
	if bodyW < 0.10*h {
		bodyW = math.Max(w, 0.14*h)
	}
	bodyD := math.Min(d, 0.22*h)
	if bodyD < 0.08*h {
		bodyD = math.Max(d, 0.12*h)
	}
	armOffsetX := 0.5*bodyW + 0.05*h

	segments := []anatomicalSegment{
		{
			name: "head", zone: HitboxZoneHead, multiplier: 2.0, shapeKind: collision.Sphere,
			yMinFrac: 0.86, yMaxFrac: 1.00, xMinFrac: -0.22, xMaxFrac: 0.22,
			fallback: func(cx, y0, cz, w, h, d float64) collision.Shape {
				return collision.Shape{
					Kind:   collision.Sphere,
					Center: cadcore.Vec3{X: cx, Y: y0 + 0.93*h, Z: cz},
					Axes:   stdAxes,
					Radius: 0.075 * h,
				}
			},
		},
		{
			name: "chest", zone: HitboxZoneTorso, multiplier: 1.0, shapeKind: collision.Box,
			yMinFrac: 0.58, yMaxFrac: 0.86, xMinFrac: -0.22, xMaxFrac: 0.22,
			fallback: func(cx, y0, cz, w, h, d float64) collision.Shape {
				return collision.Shape{
					Kind:   collision.Box,
					Center: cadcore.Vec3{X: cx, Y: y0 + 0.72*h, Z: cz},
					Axes:   stdAxes,
					Half:   cadcore.Vec3{X: 0.5 * bodyW, Y: 0.13 * h, Z: 0.5 * bodyD},
				}
			},
		},
		{
			name: "pelvis", zone: HitboxZoneTorso, multiplier: 0.9, shapeKind: collision.Box,
			yMinFrac: 0.45, yMaxFrac: 0.58, xMinFrac: -0.22, xMaxFrac: 0.22,
			fallback: func(cx, y0, cz, w, h, d float64) collision.Shape {
				return collision.Shape{
					Kind:   collision.Box,
					Center: cadcore.Vec3{X: cx, Y: y0 + 0.52*h, Z: cz},
					Axes:   stdAxes,
					Half:   cadcore.Vec3{X: 0.46 * bodyW, Y: 0.065 * h, Z: 0.48 * bodyD},
				}
			},
		},
		{
			name: "upper_arm_l", zone: HitboxZoneLimb, multiplier: 0.75, shapeKind: collision.Capsule,
			yMinFrac: 0.66, yMaxFrac: 0.86, xMinFrac: 0.18, xMaxFrac: 0.36,
			fallback: func(cx, y0, cz, w, h, d float64) collision.Shape {
				return collision.Shape{
					Kind:       collision.Capsule,
					Center:     cadcore.Vec3{X: cx + armOffsetX, Y: y0 + 0.72*h, Z: cz},
					Axes:       stdAxes,
					Radius:     0.045 * h,
					HalfHeight: 0.075 * h,
				}
			},
		},
		{
			name: "forearm_l", zone: HitboxZoneLimb, multiplier: 0.75, shapeKind: collision.Capsule,
			yMinFrac: 0.48, yMaxFrac: 0.86, xMinFrac: 0.34, xMaxFrac: 0.51,
			fallback: func(cx, y0, cz, w, h, d float64) collision.Shape {
				return collision.Shape{
					Kind:       collision.Capsule,
					Center:     cadcore.Vec3{X: cx + armOffsetX, Y: y0 + 0.54*h, Z: cz},
					Axes:       stdAxes,
					Radius:     0.038 * h,
					HalfHeight: 0.075 * h,
				}
			},
		},
		{
			name: "upper_arm_r", zone: HitboxZoneLimb, multiplier: 0.75, shapeKind: collision.Capsule,
			yMinFrac: 0.66, yMaxFrac: 0.86, xMinFrac: -0.36, xMaxFrac: -0.18,
			fallback: func(cx, y0, cz, w, h, d float64) collision.Shape {
				return collision.Shape{
					Kind:       collision.Capsule,
					Center:     cadcore.Vec3{X: cx - armOffsetX, Y: y0 + 0.72*h, Z: cz},
					Axes:       stdAxes,
					Radius:     0.045 * h,
					HalfHeight: 0.075 * h,
				}
			},
		},
		{
			name: "forearm_r", zone: HitboxZoneLimb, multiplier: 0.75, shapeKind: collision.Capsule,
			yMinFrac: 0.48, yMaxFrac: 0.86, xMinFrac: -0.51, xMaxFrac: -0.34,
			fallback: func(cx, y0, cz, w, h, d float64) collision.Shape {
				return collision.Shape{
					Kind:       collision.Capsule,
					Center:     cadcore.Vec3{X: cx - armOffsetX, Y: y0 + 0.54*h, Z: cz},
					Axes:       stdAxes,
					Radius:     0.038 * h,
					HalfHeight: 0.075 * h,
				}
			},
		},
		{
			name: "thigh_l", zone: HitboxZoneLimb, multiplier: 0.75, shapeKind: collision.Capsule,
			yMinFrac: 0.25, yMaxFrac: 0.47, xMinFrac: 0.0, xMaxFrac: 0.25,
			fallback: func(cx, y0, cz, w, h, d float64) collision.Shape {
				return collision.Shape{
					Kind:       collision.Capsule,
					Center:     cadcore.Vec3{X: cx + 0.24*bodyW, Y: y0 + 0.35*h, Z: cz},
					Axes:       stdAxes,
					Radius:     0.062 * h,
					HalfHeight: 0.095 * h,
				}
			},
		},
		{
			name: "shin_l", zone: HitboxZoneLimb, multiplier: 0.75, shapeKind: collision.Capsule,
			yMinFrac: 0.00, yMaxFrac: 0.26, xMinFrac: 0.0, xMaxFrac: 0.25,
			fallback: func(cx, y0, cz, w, h, d float64) collision.Shape {
				return collision.Shape{
					Kind:       collision.Capsule,
					Center:     cadcore.Vec3{X: cx + 0.24*bodyW, Y: y0 + 0.13*h, Z: cz},
					Axes:       stdAxes,
					Radius:     0.048 * h,
					HalfHeight: 0.095 * h,
				}
			},
		},
		{
			name: "thigh_r", zone: HitboxZoneLimb, multiplier: 0.75, shapeKind: collision.Capsule,
			yMinFrac: 0.25, yMaxFrac: 0.47, xMinFrac: -0.25, xMaxFrac: 0.0,
			fallback: func(cx, y0, cz, w, h, d float64) collision.Shape {
				return collision.Shape{
					Kind:       collision.Capsule,
					Center:     cadcore.Vec3{X: cx - 0.24*bodyW, Y: y0 + 0.35*h, Z: cz},
					Axes:       stdAxes,
					Radius:     0.062 * h,
					HalfHeight: 0.095 * h,
				}
			},
		},
		{
			name: "shin_r", zone: HitboxZoneLimb, multiplier: 0.75, shapeKind: collision.Capsule,
			yMinFrac: 0.00, yMaxFrac: 0.26, xMinFrac: -0.25, xMaxFrac: 0.0,
			fallback: func(cx, y0, cz, w, h, d float64) collision.Shape {
				return collision.Shape{
					Kind:       collision.Capsule,
					Center:     cadcore.Vec3{X: cx - 0.24*bodyW, Y: y0 + 0.13*h, Z: cz},
					Axes:       stdAxes,
					Radius:     0.048 * h,
					HalfHeight: 0.095 * h,
				}
			},
		},
	}

	volumes := make([]HitboxVolume, 0, len(segments))
	for _, seg := range segments {
		yLo := y0 + seg.yMinFrac*h
		yHi := y0 + seg.yMaxFrac*h
		xLo := cx + seg.xMinFrac*w
		xHi := cx + seg.xMaxFrac*w

		var slicePts []cadcore.Vec3
		for _, p := range pts {
			if p.Y >= yLo-1e-6 && p.Y <= yHi+1e-6 && p.X >= xLo-1e-6 && p.X <= xHi+1e-6 {
				slicePts = append(slicePts, p)
			}
		}

		var shape collision.Shape
		fitted := false
		if len(slicePts) >= 8 {
			if s, err := collision.FitPoints(slicePts, seg.shapeKind); err == nil {
				shape = s
				fitted = true
			}
		}
		if !fitted {
			shape = seg.fallback(cx, y0, cz, w, h, d)
		}
		shape = applyShapePadding(shape, padding)
		vol := makeHitboxVolume(seg.name, HitboxRoleHurtbox, seg.zone, seg.name, seg.multiplier, shape, nil)
		volumes = append(volumes, vol)
	}

	return &HitboxManifest{
		Rigged:    false,
		BoneCount: len(volumes),
		Volumes:   volumes,
	}, nil
}

func generateWeaponHitboxes(sc *sceneclothedit1.Scene, pts []cadcore.Vec3, padding float64) (*HitboxManifest, error) {
	obb, err := collision.FitPoints(pts, collision.Box)
	if err != nil {
		return nil, fmt.Errorf("hitbox weapon: %w", err)
	}

	// Pick the primary (longest) axis of the weapon OBB.
	ext := [3]float64{obb.Half.X, obb.Half.Y, obb.Half.Z}
	longIdx := 0
	if ext[1] > ext[longIdx] {
		longIdx = 1
	}
	if ext[2] > ext[longIdx] {
		longIdx = 2
	}
	dir := obb.Axes[longIdx].Norm()
	u := obb.Axes[(longIdx+1)%3].Norm()
	v := dir.Cross(u).Norm()
	u = v.Cross(dir).Norm()

	// Project points along dir to find grip end vs blade/head tip.
	tMin, tMax := math.Inf(1), math.Inf(-1)
	for _, p := range pts {
		t := p.Dot(dir)
		if t < tMin {
			tMin = t
		}
		if t > tMax {
			tMax = t
		}
	}
	length := tMax - tMin
	if length < minHitboxExtent {
		return nil, errors.New("hitbox weapon: mesh spans no length along primary axis")
	}

	// Orient dir from grip end (tMin) toward blade/head tip (tMax).
	centerT := obb.Center.Dot(dir)
	endMin := obb.Center.Add(dir.Scale(tMin - centerT))
	endMax := obb.Center.Add(dir.Scale(tMax - centerT))
	flip := false
	dMin, dMax := endMin.Len(), endMax.Len()
	if math.Abs(dMin-dMax) > 0.1*length {
		// Standard game weapon models place the grip near the origin.
		flip = dMax < dMin
	} else {
		// Fall back to cross-section radius comparison: grip is typically narrower than blade/head.
		rMin := meanCrossRadius(pts, dir, obb.Center, tMin, tMin+weaponGripFraction*length)
		rMax := meanCrossRadius(pts, dir, obb.Center, tMax-weaponGripFraction*length, tMax)
		if math.Abs(rMin-rMax) > 1e-4 {
			flip = rMax < rMin
		} else {
			// Deterministic tie-breaker: grip at lower Y (or -Z / -X).
			if dir.Y < -1e-6 || (math.Abs(dir.Y) <= 1e-6 && dir.Z < -1e-6) || (math.Abs(dir.Y) <= 1e-6 && math.Abs(dir.Z) <= 1e-6 && dir.X < 0) {
				flip = true
			}
		}
	}
	if flip {
		dir = dir.Scale(-1)
		v = dir.Cross(u).Norm()
		u = v.Cross(dir).Norm()
		tMin, tMax = -tMax, -tMin
	}

	gripCutoff := tMin + weaponGripFraction*length

	var gripPts, strikePts []cadcore.Vec3
	for _, p := range pts {
		if p.Dot(dir) <= gripCutoff {
			gripPts = append(gripPts, p)
		} else {
			strikePts = append(strikePts, p)
		}
	}
	if len(strikePts) < 4 {
		strikePts = pts
	}

	// Compute bounds of striking region in the right-handed weapon frame [u, dir, v].
	uMin, uMax := math.Inf(1), math.Inf(-1)
	vMin, vMax := math.Inf(1), math.Inf(-1)
	sMin, sMax := gripCutoff, tMax
	for _, p := range strikePts {
		pu := p.Dot(u)
		pv := p.Dot(v)
		if pu < uMin {
			uMin = pu
		}
		if pu > uMax {
			uMax = pu
		}
		if pv < vMin {
			vMin = pv
		}
		if pv > vMax {
			vMax = pv
		}
	}

	strikeHalfU := math.Max((uMax-uMin)*0.5, minHitboxExtent)
	strikeHalfV := math.Max((vMax-vMin)*0.5, minHitboxExtent)
	strikeHalfT := math.Max((sMax-sMin)*0.5, minHitboxExtent)
	strikeCenterU := (uMin + uMax) * 0.5
	strikeCenterV := (vMin + vMax) * 0.5
	strikeCenterT := (sMin + sMax) * 0.5
	strikeCenter := u.Scale(strikeCenterU).Add(dir.Scale(strikeCenterT)).Add(v.Scale(strikeCenterV))

	// Right-handed orthonormal frame with Axes[1] == dir (capsule axis).
	frame := [3]cadcore.Vec3{v, dir, u}
	if frame[0].Cross(frame[1]).Dot(frame[2]) < 0 {
		frame[2] = frame[2].Scale(-1)
	}

	// Sweep capsule spanning [gripCutoff, tMax] along dir with cross-section radius.
	crossR := 0.0
	for _, p := range strikePts {
		du := p.Dot(u) - strikeCenterU
		dv := p.Dot(v) - strikeCenterV
		if r := math.Hypot(du, dv); r > crossR {
			crossR = r
		}
	}
	crossR = math.Max(crossR, minHitboxExtent)
	if crossR > strikeHalfT {
		crossR = strikeHalfT
	}
	sweepHalfH := math.Max(0, strikeHalfT-crossR)

	sweepShape := applyShapePadding(collision.Shape{
		Kind:       collision.Capsule,
		Center:     strikeCenter,
		Axes:       frame,
		Radius:     crossR,
		HalfHeight: sweepHalfH,
	}, padding)

	impactShape := applyShapePadding(collision.Shape{
		Kind:   collision.Box,
		Center: strikeCenter,
		Axes:   frame,
		Half:   cadcore.Vec3{X: strikeHalfV, Y: strikeHalfT, Z: strikeHalfU},
	}, padding)

	parentBone, boneInv, rigged := rootBoneAttachment(sc)

	volumes := []HitboxVolume{
		makeHitboxVolume("weapon_sweep", HitboxRoleHitbox, HitboxZoneWeapon, parentBone, 1.0, sweepShape, boneInv),
		makeHitboxVolume("weapon_impact", HitboxRoleHitbox, HitboxZoneWeapon, parentBone, 1.0, impactShape, boneInv),
	}

	var gripAABB *HitboxAABB
	if len(gripPts) > 0 {
		gbb := pointsBBox(gripPts)
		aabb := bboxToHitboxAABB(gbb)
		gripAABB = &aabb
	} else {
		gripCenter := obb.Center.Add(dir.Scale((tMin+gripCutoff)*0.5 - obb.Center.Dot(dir)))
		gripBox := collision.Shape{
			Kind:   collision.Box,
			Center: gripCenter,
			Axes:   frame,
			Half:   cadcore.Vec3{X: strikeHalfV, Y: (gripCutoff - tMin) * 0.5, Z: strikeHalfU},
		}
		aabb := bboxToHitboxAABB(gripBox.Bounds())
		gripAABB = &aabb
	}

	boneCount := 0
	if rigged {
		boneCount = 1
	}
	return &HitboxManifest{
		Rigged:       rigged,
		BoneCount:    boneCount,
		Volumes:      volumes,
		GripSafeZone: gripAABB,
	}, nil
}

func generatePropHitboxes(sc *sceneclothedit1.Scene, pts []cadcore.Vec3, padding float64) (*HitboxManifest, error) {
	boxShape, err := collision.FitPoints(pts, collision.Box)
	if err != nil {
		return nil, fmt.Errorf("hitbox prop: %w", err)
	}
	chosen := boxShape
	if capShape, err := collision.FitPoints(pts, collision.Capsule); err == nil {
		if capShape.Volume() < boxShape.Volume()*propCapsuleAdvantage {
			chosen = capShape
		}
	}
	chosen = applyShapePadding(chosen, padding)

	parentBone, boneInv, rigged := rootBoneAttachment(sc)
	vol := makeHitboxVolume("prop_body", HitboxRoleHurtbox, HitboxZoneProp, parentBone, 1.0, chosen, boneInv)
	boneCount := 0
	if rigged {
		boneCount = 1
	}
	return &HitboxManifest{
		Rigged:    rigged,
		BoneCount: boneCount,
		Volumes:   []HitboxVolume{vol},
	}, nil
}

func rootBoneAttachment(sc *sceneclothedit1.Scene) (string, *math3d.Mat4, bool) {
	groups := sceneoffice.BoneVertexGroups(sc.Built)
	if len(groups) == 0 {
		return "root", nil, false
	}
	j := groups[0].Joint
	name := j.Name
	if name == "" {
		name = "root"
	}
	if inv, ok := j.WorldMatrix().Inverse(); ok {
		return name, &inv, true
	}
	return name, nil, true
}

func meanCrossRadius(pts []cadcore.Vec3, dir, center cadcore.Vec3, tLo, tHi float64) float64 {
	var sum float64
	var count int
	for _, p := range pts {
		t := p.Dot(dir)
		if t < tLo || t > tHi {
			continue
		}
		d := p.Sub(center)
		perp := d.Sub(dir.Scale(d.Dot(dir)))
		sum += perp.Len()
		count++
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func applyShapePadding(s collision.Shape, padding float64) collision.Shape {
	if padding == 0 {
		return s
	}
	switch s.Kind {
	case collision.Sphere:
		s.Radius = math.Max(minHitboxExtent, s.Radius+padding)
	case collision.Capsule:
		s.Radius = math.Max(minHitboxExtent, s.Radius+padding)
	case collision.Box:
		s.Half = cadcore.Vec3{
			X: math.Max(minHitboxExtent, s.Half.X+padding),
			Y: math.Max(minHitboxExtent, s.Half.Y+padding),
			Z: math.Max(minHitboxExtent, s.Half.Z+padding),
		}
	}
	return s
}

func makeHitboxVolume(name string, role HitboxRole, zone HitboxZone, parentBone string, mult float64, worldShape collision.Shape, boneInv *math3d.Mat4) HitboxVolume {
	localCenter := worldShape.Center
	localAxes := worldShape.Axes
	if boneInv != nil {
		localCenter = mat4TransformPoint64(*boneInv, worldShape.Center)
		localAxes = transformOrthonormalAxes(*boneInv, worldShape.Axes)
	}
	q := axesToQuat(localAxes)

	var shapeType HitboxShapeType
	switch worldShape.Kind {
	case collision.Sphere:
		shapeType = HitboxShapeSphere
	case collision.Capsule:
		shapeType = HitboxShapeCapsule
	default:
		shapeType = HitboxShapeOBB
	}

	vol := HitboxVolume{
		Name:             name,
		Type:             shapeType,
		Role:             role,
		Zone:             zone,
		ParentBone:       parentBone,
		DamageMultiplier: R6(mult),
		LocalCenter:      vec3r6(localCenter),
		LocalOrientation: quat4r6(q),
		WorldAABB:        bboxToHitboxAABB(worldShape.Bounds()),
		worldShape:       worldShape,
	}

	switch shapeType {
	case HitboxShapeSphere:
		vol.Radius = R6(worldShape.Radius)
	case HitboxShapeCapsule:
		vol.Axis = vec3r6(localAxes[1])
		vol.Radius = R6(worldShape.Radius)
		vol.HalfHeight = R6(worldShape.HalfHeight)
	case HitboxShapeOBB:
		vol.Axis = vec3r6(localAxes[1])
		ext := vec3r6(worldShape.Half)
		vol.Extents = &ext
	}
	return vol
}

// EncodeHitboxDebugGLB builds a translucent color-coded visualization GLB for manifest:
// red = critical (head / multiplier >= 1.5) or offensive hitbox, green = torso / prop, yellow = limbs.
func EncodeHitboxDebugGLB(manifest *HitboxManifest) ([]byte, error) {
	if manifest == nil || len(manifest.Volumes) == 0 {
		return nil, errors.New("hitbox debug glb: manifest has no volumes")
	}

	root := scene3d.NewNode("main")
	objects := make(map[string]*scene3d.Node, len(manifest.Volumes))
	drawables := make([]*scenemodel.Drawable, 0, len(manifest.Volumes))

	for i, vol := range manifest.Volumes {
		verts, tris := vol.worldShape.Mesh()
		if len(verts) == 0 || len(tris) == 0 {
			continue
		}
		positions, normals, indices := buildDebugTriMesh(verts, tris, vol.Type == HitboxShapeOBB)
		nodeName := "hitbox_" + vol.Name
		node := scene3d.NewNode(nodeName)
		if err := root.AddChild(node); err != nil {
			return nil, err
		}
		objects[nodeName] = node

		matID := uint32(i + 1)
		col := hitboxDebugColor(vol)
		drawables = append(drawables, &scenemodel.Drawable{
			Node:   node,
			Object: nodeName,
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					Indices:   indices,
				},
				MeshID:     matID,
				MaterialID: matID,
				Material: scenemodel.Material{
					Name:        "mat_" + nodeName,
					BaseColor:   col,
					Roughness:   0.6,
					AlphaMode:   render3d.AlphaBlend,
					DoubleSided: true,
				},
			}},
		})
	}
	if len(drawables) == 0 {
		return nil, errors.New("hitbox debug glb: no volume geometry generated")
	}

	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    len(drawables),
		Materials: len(drawables),
	}
	return sceneexportglb.EncodeGLBFull(built, nil)
}

func hitboxDebugColor(vol HitboxVolume) math3d.Vec4 {
	switch {
	case vol.Role == HitboxRoleHitbox || vol.Zone == HitboxZoneHead || vol.DamageMultiplier >= 1.5:
		// Red: critical hurtbox or offensive hitbox
		return math3d.Vec4{X: 0.85, Y: 0.04, Z: 0.04, W: 0.42}
	case vol.Zone == HitboxZoneTorso || vol.Zone == HitboxZoneProp:
		// Green: torso or destructible prop hurtbox
		return math3d.Vec4{X: 0.04, Y: 0.72, Z: 0.10, W: 0.35}
	default:
		// Yellow: limb hurtboxes
		return math3d.Vec4{X: 0.90, Y: 0.65, Z: 0.03, W: 0.35}
	}
}

func buildDebugTriMesh(verts []cadcore.Vec3, tris [][3]int, flat bool) ([]math3d.Vec3, []math3d.Vec3, []uint32) {
	if flat {
		positions := make([]math3d.Vec3, 0, len(tris)*3)
		normals := make([]math3d.Vec3, 0, len(tris)*3)
		indices := make([]uint32, 0, len(tris)*3)
		for _, t := range tris {
			a, b, c := verts[t[0]], verts[t[1]], verts[t[2]]
			n := b.Sub(a).Cross(c.Sub(a)).Norm()
			nf := math3d.Vec3{X: float32(n.X), Y: float32(n.Y), Z: float32(n.Z)}
			base := uint32(len(positions))
			for _, v := range [3]cadcore.Vec3{a, b, c} {
				positions = append(positions, math3d.Vec3{X: float32(v.X), Y: float32(v.Y), Z: float32(v.Z)})
				normals = append(normals, nf)
			}
			indices = append(indices, base, base+1, base+2)
		}
		return positions, normals, indices
	}

	positions := make([]math3d.Vec3, len(verts))
	accum := make([]cadcore.Vec3, len(verts))
	indices := make([]uint32, 0, len(tris)*3)
	for i, v := range verts {
		positions[i] = math3d.Vec3{X: float32(v.X), Y: float32(v.Y), Z: float32(v.Z)}
	}
	for _, t := range tris {
		a, b, c := verts[t[0]], verts[t[1]], verts[t[2]]
		n := b.Sub(a).Cross(c.Sub(a))
		accum[t[0]] = accum[t[0]].Add(n)
		accum[t[1]] = accum[t[1]].Add(n)
		accum[t[2]] = accum[t[2]].Add(n)
		indices = append(indices, uint32(t[0]), uint32(t[1]), uint32(t[2]))
	}
	normals := make([]math3d.Vec3, len(verts))
	for i, n := range accum {
		nn := n.Norm()
		if nn.LenSq() == 0 {
			nn = cadcore.Vec3{Y: 1}
		}
		normals[i] = math3d.Vec3{X: float32(nn.X), Y: float32(nn.Y), Z: float32(nn.Z)}
	}
	return positions, normals, indices
}

func detectHitboxBoneSide(name string) string {
	s := strings.TrimSpace(name)
	low := strings.ToLower(s)
	for _, prefix := range []string{"mixamorig:", "mixamorig_", "bip01_", "bip01 ", "def-", "def_", "org-", "org_", "mch-", "mch_", "j_bip_", "bone_"} {
		if strings.HasPrefix(low, prefix) {
			s = s[len(prefix):]
			low = low[len(prefix):]
		}
	}

	// Tokenize on separators and camelCase boundaries.
	var tokens []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			tokens = append(tokens, strings.ToLower(cur.String()))
			cur.Reset()
		}
	}
	runes := []rune(s)
	for i, r := range runes {
		if r == '_' || r == '-' || r == '.' || r == ':' || r == ' ' {
			flush()
			continue
		}
		if i > 0 && unicode.IsUpper(r) && unicode.IsLower(runes[i-1]) {
			flush()
		}
		cur.WriteRune(r)
	}
	flush()

	for _, tok := range tokens {
		switch tok {
		case "left":
			return "l"
		case "right":
			return "r"
		}
	}
	if len(tokens) > 0 {
		last := tokens[len(tokens)-1]
		if last == "l" {
			return "l"
		}
		if last == "r" {
			return "r"
		}
		first := tokens[0]
		if first == "l" {
			return "l"
		}
		if first == "r" {
			return "r"
		}
	}
	return ""
}

func sanitizeHitboxName(s string) string {
	var b strings.Builder
	prevUnder := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevUnder = false
		} else if !prevUnder && b.Len() > 0 {
			b.WriteByte('_')
			prevUnder = true
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "volume"
	}
	return out
}

func identityAxes() [3]cadcore.Vec3 {
	return [3]cadcore.Vec3{{X: 1}, {Y: 1}, {Z: 1}}
}

func pointsBBox(pts []cadcore.Vec3) cadcore.BBox {
	bb := cadcore.EmptyBBox()
	for _, p := range pts {
		bb.Expand(p)
	}
	return bb
}

func bboxToHitboxAABB(bb cadcore.BBox) HitboxAABB {
	if bb.IsEmpty() {
		return HitboxAABB{}
	}
	return HitboxAABB{
		Min: vec3r6(bb.Min),
		Max: vec3r6(bb.Max),
	}
}

func combinedVolumeAABB(vols []HitboxVolume) HitboxAABB {
	bb := cadcore.EmptyBBox()
	for _, v := range vols {
		bb.Expand(cadcore.Vec3{X: v.WorldAABB.Min[0], Y: v.WorldAABB.Min[1], Z: v.WorldAABB.Min[2]})
		bb.Expand(cadcore.Vec3{X: v.WorldAABB.Max[0], Y: v.WorldAABB.Max[1], Z: v.WorldAABB.Max[2]})
	}
	return bboxToHitboxAABB(bb)
}

func mat4TransformPoint64(m math3d.Mat4, p cadcore.Vec3) cadcore.Vec3 {
	return cadcore.Vec3{
		X: float64(m[0])*p.X + float64(m[4])*p.Y + float64(m[8])*p.Z + float64(m[12]),
		Y: float64(m[1])*p.X + float64(m[5])*p.Y + float64(m[9])*p.Z + float64(m[13]),
		Z: float64(m[2])*p.X + float64(m[6])*p.Y + float64(m[10])*p.Z + float64(m[14]),
	}
}

func mat4TransformDir64(m math3d.Mat4, d cadcore.Vec3) cadcore.Vec3 {
	return cadcore.Vec3{
		X: float64(m[0])*d.X + float64(m[4])*d.Y + float64(m[8])*d.Z,
		Y: float64(m[1])*d.X + float64(m[5])*d.Y + float64(m[9])*d.Z,
		Z: float64(m[2])*d.X + float64(m[6])*d.Y + float64(m[10])*d.Z,
	}
}

func transformOrthonormalAxes(m math3d.Mat4, axes [3]cadcore.Vec3) [3]cadcore.Vec3 {
	y := mat4TransformDir64(m, axes[1]).Norm()
	if y.LenSq() == 0 {
		return identityAxes()
	}
	x := mat4TransformDir64(m, axes[0])
	x = x.Sub(y.Scale(x.Dot(y))).Norm()
	if x.LenSq() == 0 {
		ref := cadcore.Vec3{X: 1}
		if math.Abs(y.Dot(ref)) > 0.9 {
			ref = cadcore.Vec3{Z: 1}
		}
		x = ref.Sub(y.Scale(ref.Dot(y))).Norm()
	}
	z := x.Cross(y).Norm()
	return [3]cadcore.Vec3{x, y, z}
}

func axesToQuat(axes [3]cadcore.Vec3) [4]float64 {
	m00, m01, m02 := axes[0].X, axes[1].X, axes[2].X
	m10, m11, m12 := axes[0].Y, axes[1].Y, axes[2].Y
	m20, m21, m22 := axes[0].Z, axes[1].Z, axes[2].Z
	var q [4]float64
	switch tr := m00 + m11 + m22; {
	case tr > 0:
		s := math.Sqrt(tr+1) * 2
		q = [4]float64{(m21 - m12) / s, (m02 - m20) / s, (m10 - m01) / s, s / 4}
	case m00 > m11 && m00 > m22:
		s := math.Sqrt(1+m00-m11-m22) * 2
		q = [4]float64{s / 4, (m01 + m10) / s, (m02 + m20) / s, (m21 - m12) / s}
	case m11 > m22:
		s := math.Sqrt(1+m11-m00-m22) * 2
		q = [4]float64{(m01 + m10) / s, s / 4, (m12 + m21) / s, (m02 - m20) / s}
	default:
		s := math.Sqrt(1+m22-m00-m11) * 2
		q = [4]float64{(m02 + m20) / s, (m12 + m21) / s, s / 4, (m10 - m01) / s}
	}
	l := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if l == 0 {
		return [4]float64{0, 0, 0, 1}
	}
	q = [4]float64{q[0] / l, q[1] / l, q[2] / l, q[3] / l}
	if q[3] < 0 || (q[3] == 0 && (q[0] < 0 || (q[0] == 0 && (q[1] < 0 || (q[1] == 0 && q[2] < 0))))) {
		q = [4]float64{-q[0], -q[1], -q[2], -q[3]}
	}
	return q
}

func vec3r6(v cadcore.Vec3) [3]float64 {
	return [3]float64{R6(v.X), R6(v.Y), R6(v.Z)}
}

func quat4r6(q [4]float64) [4]float64 {
	return [4]float64{R6(q[0]), R6(q[1]), R6(q[2]), R6(q[3])}
}
