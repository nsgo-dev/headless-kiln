package sceneclothproxy

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// ClothPreset identifies a built-in procedural cloth sheet preset.
type ClothPreset string

const (
	ClothPresetFlag    ClothPreset = "flag"
	ClothPresetBanner  ClothPreset = "banner"
	ClothPresetDrape   ClothPreset = "drape"
	ClothPresetCurtain ClothPreset = "curtain"
)

// ClothPinMode controls which cloth vertices are pinned (zero inverse mass) during simulation.
type ClothPinMode string

const (
	ClothPinTop        ClothPinMode = "top"
	ClothPinLeft       ClothPinMode = "left"
	ClothPinRight      ClothPinMode = "right"
	ClothPinCorners    ClothPinMode = "corners"
	ClothPinTopCorners ClothPinMode = "top-corners"
	ClothPinNone       ClothPinMode = "none"
	ClothPinBottom     ClothPinMode = "bottom"
	// ClothPinVColor pins the input mesh's vertices whose COLOR_0 red is at most 0.01 and makes the others heavier the darker their red, as their inverse mass scales by it.
	ClothPinVColor ClothPinMode = "vcolor"
	// ClothPinAuto is ClothPinVColor when the input mesh paints a red below 0.5 on some vertex, otherwise the default pin.
	ClothPinAuto ClothPinMode = "auto"
)

const (
	DefaultClothPreset       = ClothPresetFlag
	DefaultClothResX         = 24
	DefaultClothResY         = 24
	MinClothRes              = 2
	MaxClothRes              = 256
	DefaultClothStiffness    = 0.9
	DefaultClothDamping      = 0.04
	MinClothDamping          = 0.01
	MaxClothDamping          = 0.5
	DefaultClothSubsteps     = 4
	MaxClothSubsteps         = 64
	DefaultClothGravity      = -9.81
	DefaultClothTurbulence   = 0.3
	DefaultClothThickness    = 0.01
	DefaultClothStaticFrames = 60
	DefaultClothAnimFrames   = 24
	DefaultClothFPS          = 24
	MaxClothFrames           = 600
	MaxClothFPS              = 120
	MaxClothWarmup           = 600

	clothSolverIterations = 6
	clothSurfaceFriction  = 0.5
	clothAeroDragCoeff    = 0.65
	clothAeroSkinDrag     = 0.08
)

var clothPresets = []ClothPreset{
	ClothPresetFlag,
	ClothPresetBanner,
	ClothPresetDrape,
	ClothPresetCurtain,
}

var clothPinModes = []ClothPinMode{
	ClothPinTop,
	ClothPinLeft,
	ClothPinRight,
	ClothPinCorners,
	ClothPinTopCorners,
	ClothPinNone,
	ClothPinBottom,
	ClothPinVColor,
	ClothPinAuto,
}

// ClothPresets returns the canonical ordered list of built-in cloth preset names.
func ClothPresets() []string {
	out := make([]string, len(clothPresets))
	for i, p := range clothPresets {
		out[i] = string(p)
	}
	return out
}

// ParseClothPreset validates and normalizes a cloth preset name.
func ParseClothPreset(name string) (ClothPreset, error) {
	p := ClothPreset(strings.ToLower(strings.TrimSpace(name)))
	if slices.Contains(clothPresets, p) {
		return p, nil
	}
	return "", fmt.Errorf("unknown cloth preset %q (valid: %s)", name, strings.Join(ClothPresets(), ", "))
}

// ClothPinModes returns the canonical ordered list of pin vertex mode names.
func ClothPinModes() []string {
	out := make([]string, len(clothPinModes))
	for i, m := range clothPinModes {
		out[i] = string(m)
	}
	return out
}

// ParseClothPinMode validates and normalizes a cloth pin mode name.
func ParseClothPinMode(name string) (ClothPinMode, error) {
	m := ClothPinMode(strings.ToLower(strings.TrimSpace(name)))
	if slices.Contains(clothPinModes, m) {
		return m, nil
	}
	return "", fmt.Errorf("unknown pin mode %q (valid: %s)", name, strings.Join(ClothPinModes(), ", "))
}

// DefaultClothPinFor returns the default pin mode for preset.
func DefaultClothPinFor(p ClothPreset) ClothPinMode {
	switch p {
	case ClothPresetFlag:
		return ClothPinLeft
	case ClothPresetBanner, ClothPresetCurtain:
		return ClothPinTop
	case ClothPresetDrape:
		return ClothPinNone
	default:
		return ClothPinTop
	}
}

type clothPresetSpec struct {
	width  float64
	height float64
	color  string
	pin    ClothPinMode
}

func clothPresetSpecFor(p ClothPreset) clothPresetSpec {
	switch p {
	case ClothPresetBanner:
		return clothPresetSpec{width: 0.8, height: 1.8, color: "#2b4c7e", pin: ClothPinTop}
	case ClothPresetDrape:
		return clothPresetSpec{width: 2.0, height: 2.0, color: "#d8cfc2", pin: ClothPinNone}
	case ClothPresetCurtain:
		return clothPresetSpec{width: 1.6, height: 2.2, color: "#c9b8a3", pin: ClothPinTop}
	default: // ClothPresetFlag
		return clothPresetSpec{width: 1.6, height: 1.0, color: "#b83227", pin: ClothPinLeft}
	}
}

// ClothSimOptions configures SimulateCloth.
type ClothSimOptions struct {
	// Name is the mesh and node name in the output GLB (default "cloth").
	Name string
	// InputScene optionally supplies an imported cloth mesh (.glb/.obj). When nil, a subdivided cloth sheet is generated from Preset.
	InputScene *sceneclothedit1.Scene
	// Preset selects the built-in cloth sheet layout when InputScene is nil (flag, banner, drape, curtain).
	Preset ClothPreset
	// SizeW and SizeH are the cloth sheet width and height (or depth for drape) in metres; <= 0 uses preset defaults.
	SizeW float64
	SizeH float64
	// ResX and ResY are the grid subdivision counts for built-in presets (default 24x24).
	ResX int
	ResY int
	// Color is an optional sRGB #rrggbb base color for the double-sided PBR material.
	Color string
	// Stiffness is the PBD constraint stiffness in [0, 1] (default 0.9 when nil).
	Stiffness *float64
	// Damping is the per-frame velocity damping in [0.01, 0.5] (default 0.04 when nil).
	Damping *float64
	// Substeps is the number of PBD substeps per frame (default 4).
	Substeps int
	// Gravity is the vertical acceleration in m/s^2 (default -9.81 when nil).
	Gravity *float64
	// Pin selects which cloth vertices are pinned; empty uses the preset default (or top for InputScene).
	Pin ClothPinMode
	// Wind is the base wind velocity vector in m/s.
	Wind [3]float64
	// Turbulence scales deterministic 3D Perlin wind turbulence relative to |Wind| (default 0.3 when nil).
	Turbulence *float64
	// Seed is the deterministic integer seed for wind Perlin turbulence.
	Seed int64
	// CollideScene is an optional obstacle scene whose visible triangles collide with the cloth via surfaceBVH.
	CollideScene *sceneclothedit1.Scene
	// HasFloorY enables a horizontal collision floor plane at y = FloorY.
	HasFloorY bool
	// FloorY is the Y coordinate of the collision floor plane when HasFloorY is true.
	FloorY float64
	// Thickness is the surface offset in metres for obstacle and floor collisions (default 0.01 when nil).
	Thickness *float64
	// Frames is the number of simulation frames (default 60 static, 24 animated).
	Frames int
	// FPS is the simulation and animation frame rate in frames per second (default 24).
	FPS int
	// Animate bakes frames as morph-target keyframe animation with a glTF weights channel instead of a static mesh.
	Animate bool
	// Loop blends the last 25% of animated frames smoothly back to frame 0 for a seamless loop (requires Animate).
	Loop bool
	// Pressure, when non-nil, applies Blender cloth's internal air pressure.
	Pressure *scenevertex.ClothPressure
	// InternalSprings, when non-nil, ties each vertex to the opposite side of a closed mesh, as Blender cloth's Internal Springs.
	InternalSprings *scenevertex.ClothInternalSprings
	// ShrinkMin is Blender cloth's Shrinking Factor: every spring rests at (1 - ShrinkMin) of its modelled length, in [-1, 1).
	ShrinkMin float64
	// Tear, when non-nil, breaks springs stretched past its threshold and splits the mesh along torn edges (incompatible with Loop).
	Tear *ClothTear
	// SelfCollision, when non-nil, keeps the cloth from passing through itself.
	SelfCollision *scenevertex.ClothSelfCollision
	// Warmup is the number of frames simulated before the first captured frame, so wind and gravity settle; with Body it moves the body from its rest pose to the clip's first frame.
	Warmup int
	// Body, when set, is a skinned body posed through a clip that the cloth follows (requires Animate): one frame is captured per Body.Times at Body.FPS, the free particles collide with the body's capsules, kept Thickness clear of them, and the pinned ones follow their joints.
	Body *ClothBody
	// BodyPinJoint names the joint every pinned particle follows; empty binds each to the heaviest joint of the body's nearest skin vertex.
	BodyPinJoint string
	// Hardware, when set, runs the frames on NSGo Game's gpuxpbd compute solver on this GPU in float32 instead of the CPU's float64 Gauss-Seidel PBD; SimulateCloth fails when ClothGPUGap names a feature it lacks.
	Hardware *gpu.HardwareRenderer
}

// ClothSimStats summarizes a cloth simulation run for CLI and JSON reporting. CollisionHits counts the CPU's obstacle and floor projections, one per particle and substep, or on the GPU the free particles resting on the floor at the end of each frame.
type ClothSimStats struct {
	Preset           string                          `json:"preset,omitempty"`
	Pin              string                          `json:"pin"`
	Vertices         int                             `json:"vertices"`
	Particles        int                             `json:"particles"`
	PinnedParticles  int                             `json:"pinnedParticles"`
	Triangles        int                             `json:"triangles"`
	Constraints      int                             `json:"constraints"`
	Frames           int                             `json:"frames"`
	FPS              int                             `json:"fps"`
	Substeps         int                             `json:"substeps"`
	Stiffness        float64                         `json:"stiffness"`
	Damping          float64                         `json:"damping"`
	Gravity          float64                         `json:"gravity"`
	Wind             [3]float64                      `json:"wind"`
	Turbulence       float64                         `json:"turbulence"`
	Thickness        float64                         `json:"thickness"`
	Animated         bool                            `json:"animated"`
	Loop             bool                            `json:"loop"`
	MorphTargets     int                             `json:"morphTargets,omitempty"`
	CollideTriangles int                             `json:"collideTriangles,omitempty"`
	CollisionHits    int                             `json:"collisionHits"`
	MaxDisplacement  float64                         `json:"maxDisplacement"`
	BoundsMin        [3]float64                      `json:"boundsMin"`
	BoundsMax        [3]float64                      `json:"boundsMax"`
	HasTangents      bool                            `json:"hasTangents"`
	DoubleSided      bool                            `json:"doubleSided"`
	ShrinkMin        float64                         `json:"shrinkMin,omitempty"`
	InternalSprings  int                             `json:"internalSprings,omitempty"`
	Pressure         *scenevertex.ClothPressureStats `json:"pressure,omitempty"`

	// Tear is set when tearing was on.
	Tear *ClothTearStats `json:"tear,omitempty"`

	// SelfCollision is set when self collision was on.
	SelfCollision *scenevertex.ClothSelfCollisionStats `json:"selfCollision,omitempty"`

	// Warmup is the number of settle frames run before the first captured frame.
	Warmup int `json:"warmup,omitempty"`
	// Body is set when the cloth followed an animated body.
	Body *ClothBodyStats `json:"body,omitempty"`
}

// ClothSimResult holds the built scene, encoded GLB bytes, and simulation statistics.
type ClothSimResult struct {
	Scene *sceneclothedit1.Scene
	GLB   []byte
	Stats ClothSimStats
}

type clothConstraintKind uint8

const (
	clothConstraintStructural clothConstraintKind = iota
	clothConstraintShear
	clothConstraintBending
)

type clothConstraint struct {
	a, b       int
	restLength float64
	kind       clothConstraintKind
}

type clothCollider struct {
	bvh      *scenecore7.SurfaceBVH
	triNorms [][3]float64
	lo, hi   [3]float64
}

// SimulateCloth runs a deterministic Position-Based Dynamics (PBD) cloth simulation on either an imported mesh or a built-in cloth preset, with structural/shear/bending constraints, long-range tethers to the pins, wind + Perlin turbulence, optional BVH obstacle and floor collisions, and exports either a static draped GLB or a morph-target animated GLB with a glTF weights animation channel.
func SimulateCloth(opts ClothSimOptions) (*ClothSimResult, error) {
	norm, err := normalizeClothSimOptions(opts)
	if err != nil {
		return nil, err
	}

	var collider *clothCollider
	if norm.collideScene != nil {
		collider, err = buildClothCollider(norm.collideScene, norm.thickness)
		if err != nil {
			return nil, err
		}
	}

	var meshData *scenecore1.ClothMeshData
	if norm.inputScene != nil {
		var vgroup *scenevertex.VwChannel
		if norm.pressure != nil {
			vgroup = norm.pressure.Channel
		}
		meshData, err = extractClothInputMesh(norm.inputScene, norm.color, vgroup)
		if err != nil {
			return nil, err
		}
	} else {
		meshData, err = buildClothPresetMesh(norm.preset, norm.sizeW, norm.sizeH, norm.resX, norm.resY, norm.color, collider, norm.hasFloorY, norm.floorY, norm.thickness)
		if err != nil {
			return nil, err
		}
	}

	nParticles := len(meshData.Particles)
	if nParticles < 3 || len(meshData.ParticleTris) == 0 {
		return nil, errors.New("clothsim: cloth mesh has no valid triangles")
	}

	pinMode, pinWeights, err := resolveClothVColorPins(norm, meshData)
	if err != nil {
		return nil, err
	}
	var pinned []bool
	if pinWeights != nil {
		pinned = make([]bool, nParticles)
		for i, w := range pinWeights {
			pinned[i] = w <= 0.01
		}
	} else {
		pinned = resolveClothPins(meshData, pinMode)
	}
	pinnedCount := 0
	for _, p := range pinned {
		if p {
			pinnedCount++
		}
	}

	constraints := buildClothConstraints(meshData)
	internalSprings := 0
	if norm.internal != nil {
		internal := buildClothInternalSprings(meshData, constraints, norm.internal)
		internalSprings = len(internal)
		constraints = append(constraints, internal...)
	}
	if norm.shrinkMin != 0 {
		for i := range constraints {
			constraints[i].restLength *= 1 - norm.shrinkMin
		}
	}
	// Tethers keep pinned cloth from stretching away from its pins however fine its grid; a tearing one may stretch as far as its threshold, so it can still tear.
	tetherSlack := clothTetherSlack
	if norm.tear != nil {
		tetherSlack = max(tetherSlack, norm.tear.threshold-1)
	}
	var flat [][3]float64
	if meshData.IsGrid {
		flat = meshData.Particles
	}
	tethers := buildClothTethers(flat, 1-norm.shrinkMin, tetherSlack, constraints, pinned)
	var pressure *scenevertex.InternalClothPressure
	if norm.pressure != nil {
		pressure = scenevertex.NewClothPressure(norm.pressure, meshData)
	}
	invMass := computeClothInvMasses(meshData.Particles, meshData.ParticleTris, pinned)
	if pinWeights != nil {
		// A red between the pinned 0 and the free 1 makes a particle heavier, scaling its inverse mass.
		for i, w := range pinWeights {
			if !pinned[i] {
				invMass[i] *= min(w, 1)
			}
		}
	}
	// drv poses the body the cloth follows, if any: the capsules the free particles collide with and the joints the pinned ones follow.
	var drv *clothBodyDriver
	if norm.body != nil {
		if drv, err = newClothBodyDriver(norm.body, meshData.Particles, invMass, norm.bodyPinJoint, norm.thickness); err != nil {
			return nil, err
		}
	}
	var tear *clothTear
	if norm.tear != nil {
		tear = newClothTear(norm.tear, meshData, constraints)
	}
	var self *scenevertex.ClothSelfCollider
	if norm.self != nil {
		if self, err = newClothSelfCollider(norm.self, meshData, norm.inputScene, norm.color, norm.hasFloorY, norm.floorY+norm.thickness); err != nil {
			return nil, err
		}
	}

	pos := make([][3]float64, nParticles)
	prev := make([][3]float64, nParticles)
	vel := make([][3]float64, nParticles)
	rest := make([][3]float64, nParticles)
	copy(pos, meshData.Particles)
	copy(prev, meshData.Particles)
	copy(rest, meshData.Particles)

	// Per-iteration PBD stiffness scaling: k' = 1 - (1 - k)^(1/iters).
	iterStiff := func(k float64) float64 {
		k = scenesculpt.ClampF64(k, 0, 1)
		if k >= 1 {
			return 1
		}
		if k <= 0 {
			return 0
		}
		return 1 - math.Pow(1-k, 1.0/float64(clothSolverIterations))
	}
	kStruct := iterStiff(norm.stiffness)
	kShear := iterStiff(norm.stiffness * 0.75)
	kBend := iterStiff(norm.stiffness * 0.35)

	dtFrame := 1.0 / float64(norm.fps)
	dt := dtFrame / float64(norm.substeps)
	substepDamp := math.Pow(1.0-norm.damping, 1.0/float64(norm.substeps))

	simTime := 0.0
	collisionHits := 0

	var cg *clothGPU
	var gpuErr error
	if opts.Hardware != nil {
		if gap := ClothGPUGap(opts); gap != "" {
			return nil, fmt.Errorf("clothsim: the GPU solver has no %s", gap)
		}
		stiff := [clothConstraintInternal + 1]float64{norm.stiffness, norm.stiffness * 0.75, norm.stiffness * 0.35, norm.stiffness}
		if cg, err = newClothGPU(opts.Hardware, pos, invMass, constraints, tethers, stiff, norm, dtFrame); err != nil {
			return nil, err
		}
		defer cg.close()
	}

	// stepOneFrame advances one frame of h seconds; with a body it poses the body from u0 to u1 of the way from frame from to frame to over the frame's substeps, frame -1 being its rest pose.
	stepOneFrame := func(from, to int, u0, u1, h float64) {
		if cg != nil {
			// Without a body every frame lasts dtFrame.
			if gpuErr == nil {
				var hits int
				hits, gpuErr = cg.step(pos)
				collisionHits += hits
			}
			return
		}
		if tear != nil {
			tear.beginFrame()
		}
		dt := dt
		if h != dtFrame {
			dt = h / float64(norm.substeps)
		}
		for s := range norm.substeps {
			if drv != nil {
				u := u0 + (u1-u0)*float64(s+1)/float64(norm.substeps)
				if s == norm.substeps-1 {
					u = u1
				}
				drv.at(from, to, u)
			}
			simTime += dt
			// 1. Accumulate external forces: gravity + triangle-based aerodynamic wind with Perlin turbulence.
			forces := make([][3]float64, nParticles)
			for i := range nParticles {
				if invMass[i] > 0 {
					forces[i][1] += norm.gravity / invMass[i]
				}
			}
			applyClothWindForces(forces, pos, vel, meshData.ParticleTris, norm.wind, norm.turbulence, norm.seed, simTime)

			// 2. Explicit symplectic prediction with velocity damping.
			for i := range nParticles {
				prev[i] = pos[i]
				if invMass[i] == 0 {
					vel[i] = [3]float64{}
					continue
				}
				vel[i][0] = (vel[i][0] + forces[i][0]*invMass[i]*dt) * substepDamp
				vel[i][1] = (vel[i][1] + forces[i][1]*invMass[i]*dt) * substepDamp
				vel[i][2] = (vel[i][2] + forces[i][2]*invMass[i]*dt) * substepDamp
				pos[i][0] += vel[i][0] * dt
				pos[i][1] += vel[i][1] * dt
				pos[i][2] += vel[i][2] * dt
			}
			if drv != nil {
				for i := range nParticles {
					if invMass[i] == 0 {
						pos[i] = drv.pins[i]
					}
				}
			}

			// 3. Gauss-Seidel PBD distance constraint projection.
			for range clothSolverIterations {
				for _, c := range constraints {
					wa, wb := invMass[c.a], invMass[c.b]
					wSum := wa + wb
					if wSum == 0 {
						continue
					}
					d := scenecore3.Sub3(pos[c.b], pos[c.a])
					dist := math.Sqrt(scenecore3.Dot3(d, d))
					if dist <= 1e-12 {
						continue
					}
					var k float64
					switch c.kind {
					case clothConstraintStructural:
						k = kStruct
					case clothConstraintShear:
						k = kShear
					case clothConstraintInternal:
						k = kStruct
					default:
						k = kBend
					}
					corr := k * (dist - c.restLength) / (dist * wSum)
					if wa > 0 {
						pos[c.a][0] += d[0] * corr * wa
						pos[c.a][1] += d[1] * corr * wa
						pos[c.a][2] += d[2] * corr * wa
					}
					if wb > 0 {
						pos[c.b][0] -= d[0] * corr * wb
						pos[c.b][1] -= d[1] * corr * wb
						pos[c.b][2] -= d[2] * corr * wb
					}
				}
				projectClothTethers(pos, tethers)
				if pressure != nil {
					pressure.Project(pos, invMass, norm.gravity)
				}
				if drv != nil {
					drv.collide(pos, invMass)
				}
			}

			// Self collision runs before obstacles so the obstacle and floor keep the last word.
			if self != nil {
				self.Resolve(pos, prev, invMass, meshData.ParticleTris, dt)
			}

			// 4. Obstacle BVH and floor plane collision projection with friction.
			if collider != nil || norm.hasFloorY {
				collisionHits += resolveClothCollisions(pos, prev, invMass, collider, norm.hasFloorY, norm.floorY, norm.thickness)
			}

			// 5. Derive PBD velocities from corrected positions.
			invDt := 1.0 / dt
			for i := range nParticles {
				if invMass[i] == 0 {
					vel[i] = [3]float64{}
					continue
				}
				vel[i][0] = (pos[i][0] - prev[i][0]) * invDt
				vel[i][1] = (pos[i][1] - prev[i][1]) * invDt
				vel[i][2] = (pos[i][2] - prev[i][2]) * invDt
			}

			// 6. Tearing: break overstretched springs and split the mesh along torn edges.
			if tear != nil && tear.Step(&pos, &prev, &vel, &invMass) {
				constraints = tear.active
				nParticles = len(pos)
				// A tear reroutes the tethers round the rip, and a piece torn off every pin loses its own.
				pinnedNow := make([]bool, nParticles)
				for i, w := range invMass {
					pinnedNow[i] = w == 0
				}
				if flat != nil {
					flat = tear.pad(slices.Clone(meshData.Particles), nParticles)
				}
				tethers = buildClothTethers(flat, 1-norm.shrinkMin, tetherSlack, constraints, pinnedNow)
			}
		}
	}

	// Warm-up frames let wind and gravity settle before the first captured frame; with a body they move it from its rest pose to the clip's first frame.
	for w := range norm.warmup {
		stepOneFrame(-1, 0, float64(w)/float64(norm.warmup), float64(w+1)/float64(norm.warmup), dtFrame)
	}

	var recordedFrames [][][3]float64
	maxPen := 0.0
	if norm.animate {
		// For looping animations, warm up for one full cycle so wind-driven cloth starts in steady state; a body's clip has no cycle before its first frame, so it starts from the warm-up.
		if norm.loop && drv == nil {
			for range norm.frames {
				stepOneFrame(-1, -1, 0, 1, dtFrame)
			}
		}
		recordedFrames = make([][][3]float64, norm.frames)
		for fi := range norm.frames {
			switch {
			case drv != nil:
				// Frame fi moves the body from clip frame fi-1 to fi, and frame 0 from the rest pose when there is no warm-up. The body's last frame sits at the clip's end, which can be nearer or farther than 1/fps from the frame before, so that step lasts as long as the body takes.
				from, h := fi-1, dtFrame
				if fi == 0 && norm.warmup > 0 {
					from = 0
				}
				if fi > 0 && fi == norm.frames-1 {
					if last := norm.body.Times[fi] - norm.body.Times[fi-1]; math.Abs(last-dtFrame) > 1e-9 {
						h = last
					}
				}
				stepOneFrame(from, fi, 0, 1, h)
			case fi > 0 || !norm.loop:
				stepOneFrame(-1, -1, 0, 1, dtFrame)
			}
			snap := make([][3]float64, nParticles)
			copy(snap, pos)
			recordedFrames[fi] = snap
		}
		if norm.loop && norm.frames >= 2 {
			// A body's pinned particles keep following their joints: only the free ones cross-fade.
			var held [][][3]float64
			if drv != nil {
				for _, fr := range recordedFrames {
					held = append(held, slices.Clone(fr))
				}
			}
			blendClothLoopSeam(recordedFrames)
			for fi := range held {
				for i := range nParticles {
					if invMass[i] == 0 {
						recordedFrames[fi][i] = held[fi][i]
					}
				}
			}
		}
		// With a body, measure each captured frame against the body posed at it; the loop cross-fade can blend free particles into the body, so it collides them again first.
		if drv != nil {
			for fi, fr := range recordedFrames {
				drv.at(fi, fi, 1)
				if norm.loop {
					drv.collide(fr, invMass)
				}
				maxPen = math.Max(maxPen, drv.penetration(fr, invMass))
			}
		}
	} else {
		for range norm.frames {
			stepOneFrame(-1, -1, 0, 1, dtFrame)
		}
	}

	if gpuErr != nil {
		return nil, gpuErr
	}

	if tear != nil {
		// Particles split off mid-run start every earlier frame on the particle they came from.
		for fi := range recordedFrames {
			recordedFrames[fi] = tear.pad(recordedFrames[fi], nParticles)
		}
		rest = tear.pad(rest, nParticles)
	}

	// Compute displacement and bounding box stats.
	finalPos := pos
	if norm.animate && len(recordedFrames) > 0 {
		finalPos = recordedFrames[len(recordedFrames)-1]
	}
	maxDisp := 0.0
	bmin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bmax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := range nParticles {
		d := scenecore3.Sub3(finalPos[i], rest[i])
		if l := math.Sqrt(scenecore3.Dot3(d, d)); l > maxDisp {
			maxDisp = l
		}
		for a := range 3 {
			bmin[a] = math.Min(bmin[a], finalPos[i][a])
			bmax[a] = math.Max(bmax[a], finalPos[i][a])
		}
	}

	// Build final render3d.Mesh (frame 0 for animated mode, final frame for static mode).
	baseParticles := finalPos
	if norm.animate {
		baseParticles = recordedFrames[0]
	}
	basePos32, baseNorm32 := expandClothFrame(meshData, baseParticles)
	mesh := render3d.Mesh{
		Positions: basePos32,
		Normals:   baseNorm32,
		UVs:       meshData.Uvs,
		Indices:   meshData.Indices,
	}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return nil, fmt.Errorf("clothsim: tangents: %w", err)
	}

	nodeName := norm.name
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, err
	}
	drawable := &scenemodel.Drawable{
		Node:   meshNode,
		Object: nodeName,
		Parts: []scenemodel.Part{{
			Mesh:       mesh,
			MeshID:     1,
			MaterialID: 1,
			Material:   meshData.Material,
		}},
	}

	morphCount := 0
	if norm.animate {
		targets := make([]scenemodel.MorphTarget, len(recordedFrames))
		for fi, frameP := range recordedFrames {
			fPos, fNorm := expandClothFrame(meshData, frameP)
			dp := make([]math3d.Vec3, len(basePos32))
			dn := make([]math3d.Vec3, len(baseNorm32))
			for v := range basePos32 {
				dp[v] = fPos[v].Sub(basePos32[v])
				dn[v] = fNorm[v].Sub(baseNorm32[v])
			}
			targets[fi] = scenemodel.MorphTarget{
				Name:      fmt.Sprintf("frame_%03d", fi),
				Positions: dp,
				Normals:   dn,
			}
		}
		if err := drawable.SetMorphTargets(0, targets); err != nil {
			return nil, fmt.Errorf("clothsim: morph targets: %w", err)
		}
		weights := make([]float32, len(targets))
		weights[0] = 1
		if err := drawable.SetMorphWeights(weights); err != nil {
			return nil, fmt.Errorf("clothsim: morph weights: %w", err)
		}
		morphCount = len(targets)
	}

	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{drawable},
		Meshes:    1,
		Materials: 1,
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return nil, fmt.Errorf("clothsim: export glb: %w", err)
	}

	if norm.animate {
		meshNodeIdx, err := findFirstGLBMeshNode(glbBytes)
		if err != nil {
			return nil, fmt.Errorf("clothsim: %w", err)
		}
		nFrames := len(recordedFrames)
		times := make([]float32, nFrames)
		values := make([]float32, nFrames*nFrames)
		for fi := range nFrames {
			times[fi] = float32(float64(fi) / float64(norm.fps))
			if norm.body != nil {
				// With a body the clip keys its frames at the body's clip times, so it ends exactly where the body's does.
				times[fi] = float32(norm.body.Times[fi])
			}
			values[fi*nFrames+fi] = 1.0
		}
		glbBytes, _, err = scenecore6.AppendGLBAnimations(glbBytes, []scenecore4.GLBNodeAnimation{{
			Name:  "cloth_sim",
			Times: times,
			Channels: []scenecore2.GLBNodeChannel{{
				Node:          meshNodeIdx,
				Path:          "weights",
				Values:        values,
				Interpolation: "LINEAR",
			}},
		}})
		if err != nil {
			return nil, fmt.Errorf("clothsim: append animation: %w", err)
		}
	}

	presetName := ""
	if norm.inputScene == nil {
		presetName = string(norm.preset)
	}
	collideTris := 0
	if collider != nil {
		collideTris = len(collider.bvh.Tris)
	}

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".cloth.glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: nodeName + "_mat"},
	}
	stats := ClothSimStats{
		Preset:           presetName,
		Pin:              string(pinMode),
		Vertices:         len(mesh.Positions),
		Particles:        nParticles,
		PinnedParticles:  pinnedCount,
		Triangles:        len(mesh.Indices) / 3,
		Constraints:      len(constraints),
		Frames:           norm.frames,
		FPS:              norm.fps,
		Substeps:         norm.substeps,
		Stiffness:        scenescatter.Round6(norm.stiffness),
		Damping:          scenescatter.Round6(norm.damping),
		Gravity:          scenescatter.Round6(norm.gravity),
		Wind:             [3]float64{scenescatter.Round6(norm.wind[0]), scenescatter.Round6(norm.wind[1]), scenescatter.Round6(norm.wind[2])},
		Turbulence:       scenescatter.Round6(norm.turbulence),
		Thickness:        scenescatter.Round6(norm.thickness),
		Animated:         norm.animate,
		Loop:             norm.loop,
		MorphTargets:     morphCount,
		CollideTriangles: collideTris,
		CollisionHits:    collisionHits,
		MaxDisplacement:  scenescatter.Round6(maxDisp),
		BoundsMin:        [3]float64{scenescatter.Round6(bmin[0]), scenescatter.Round6(bmin[1]), scenescatter.Round6(bmin[2])},
		BoundsMax:        [3]float64{scenescatter.Round6(bmax[0]), scenescatter.Round6(bmax[1]), scenescatter.Round6(bmax[2])},
		HasTangents:      len(mesh.Tangents) == len(mesh.Positions),
		DoubleSided:      meshData.Material.DoubleSided,
		ShrinkMin:        scenescatter.Round6(norm.shrinkMin),
		InternalSprings:  internalSprings,
		Warmup:           norm.warmup,
	}
	if drv != nil {
		stats.Body = &ClothBodyStats{
			Clip:           norm.body.Clip,
			Duration:       scenescatter.Round6(norm.body.Duration),
			Joints:         len(norm.body.Joints),
			Capsules:       len(norm.body.Capsules),
			PinJoints:      drv.pinJointNames(),
			Thickness:      scenescatter.Round6(norm.thickness),
			MaxPenetration: scenescatter.Round6(maxPen),
			SkinOutside:    scenescatter.Round6(norm.body.SkinOutside),
		}
	}
	if pressure != nil {
		stats.Pressure = &scenevertex.ClothPressureStats{
			Uniform:      scenescatter.Round6(norm.pressure.Uniform),
			Scale:        scenescatter.Round6(norm.pressure.Scale),
			FluidDensity: scenescatter.Round6(norm.pressure.FluidDensity),
			VGroup:       norm.pressure.Vgroup,
			Closed:       pressure.Closed,
			RestVolume:   scenescatter.Round6(pressure.RestVol),
			TargetVolume: scenescatter.Round6(pressure.InitVol),
			FinalVolume:  scenescatter.Round6(pressure.Orient * pressure.Volume(finalPos, true)),
		}
	}
	if tear != nil {
		stats.Tear = tear.Stats()
	}
	if self != nil {
		stats.SelfCollision = self.Stats()
	}
	return &ClothSimResult{
		Scene: sc,
		GLB:   glbBytes,
		Stats: stats,
	}, nil
}

type normalizedClothSimOptions struct {
	name         string
	inputScene   *sceneclothedit1.Scene
	preset       ClothPreset
	sizeW        float64
	sizeH        float64
	resX         int
	resY         int
	color        string
	stiffness    float64
	damping      float64
	substeps     int
	gravity      float64
	pin          ClothPinMode
	wind         [3]float64
	turbulence   float64
	seed         int64
	collideScene *sceneclothedit1.Scene
	hasFloorY    bool
	floorY       float64
	thickness    float64
	frames       int
	fps          int
	animate      bool
	loop         bool
	pressure     *scenevertex.ClothPressureNorm
	internal     *scenevertex.ClothInternalNorm
	shrinkMin    float64
	tear         *clothTearNorm
	self         *scenevertex.ClothSelfNorm
	warmup       int
	body         *ClothBody
	bodyPinJoint string
}

func normalizeClothSimOptions(opts ClothSimOptions) (normalizedClothSimOptions, error) {
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = "cloth"
	}

	preset := opts.Preset
	if opts.InputScene == nil {
		if preset == "" {
			preset = DefaultClothPreset
		} else {
			var err error
			preset, err = ParseClothPreset(string(preset))
			if err != nil {
				return normalizedClothSimOptions{}, fmt.Errorf("clothsim: %w", err)
			}
		}
	}

	spec := clothPresetSpecFor(preset)
	sizeW, sizeH := opts.SizeW, opts.SizeH
	if sizeW == 0 {
		sizeW = spec.width
	}
	if sizeH == 0 {
		sizeH = spec.height
	}
	if sizeW <= 0 || math.IsNaN(sizeW) || math.IsInf(sizeW, 0) {
		return normalizedClothSimOptions{}, fmt.Errorf("clothsim: width must be > 0, got %v", sizeW)
	}
	if sizeH <= 0 || math.IsNaN(sizeH) || math.IsInf(sizeH, 0) {
		return normalizedClothSimOptions{}, fmt.Errorf("clothsim: height must be > 0, got %v", sizeH)
	}

	resX, resY := opts.ResX, opts.ResY
	if resX == 0 {
		resX = DefaultClothResX
	}
	if resY == 0 {
		resY = DefaultClothResY
	}
	if resX < MinClothRes || resX > MaxClothRes {
		return normalizedClothSimOptions{}, fmt.Errorf("clothsim: res X must be between %d and %d, got %d", MinClothRes, MaxClothRes, resX)
	}
	if resY < MinClothRes || resY > MaxClothRes {
		return normalizedClothSimOptions{}, fmt.Errorf("clothsim: res Y must be between %d and %d, got %d", MinClothRes, MaxClothRes, resY)
	}

	stiffness := DefaultClothStiffness
	if opts.Stiffness != nil {
		stiffness = *opts.Stiffness
	}
	if stiffness < 0 || stiffness > 1 || math.IsNaN(stiffness) || math.IsInf(stiffness, 0) {
		return normalizedClothSimOptions{}, fmt.Errorf("clothsim: stiffness must be between 0 and 1, got %v", stiffness)
	}

	damping := DefaultClothDamping
	if opts.Damping != nil {
		damping = *opts.Damping
	}
	if damping < MinClothDamping || damping > MaxClothDamping || math.IsNaN(damping) || math.IsInf(damping, 0) {
		return normalizedClothSimOptions{}, fmt.Errorf("clothsim: damping must be between %v and %v, got %v", MinClothDamping, MaxClothDamping, damping)
	}

	substeps := opts.Substeps
	if substeps == 0 {
		substeps = DefaultClothSubsteps
	}
	if substeps < 1 || substeps > MaxClothSubsteps {
		return normalizedClothSimOptions{}, fmt.Errorf("clothsim: substeps must be between 1 and %d, got %d", MaxClothSubsteps, substeps)
	}

	gravity := DefaultClothGravity
	if opts.Gravity != nil {
		gravity = *opts.Gravity
	}
	if math.IsNaN(gravity) || math.IsInf(gravity, 0) {
		return normalizedClothSimOptions{}, fmt.Errorf("clothsim: gravity must be finite, got %v", gravity)
	}

	pin := opts.Pin
	if pin == "" {
		if opts.InputScene != nil {
			pin = ClothPinTop
		} else {
			pin = DefaultClothPinFor(preset)
		}
	} else {
		var err error
		pin, err = ParseClothPinMode(string(pin))
		if err != nil {
			return normalizedClothSimOptions{}, fmt.Errorf("clothsim: %w", err)
		}
	}

	for a := range 3 {
		if math.IsNaN(opts.Wind[a]) || math.IsInf(opts.Wind[a], 0) {
			return normalizedClothSimOptions{}, fmt.Errorf("clothsim: wind components must be finite")
		}
	}

	turbulence := DefaultClothTurbulence
	if opts.Turbulence != nil {
		turbulence = *opts.Turbulence
	}
	if turbulence < 0 || math.IsNaN(turbulence) || math.IsInf(turbulence, 0) {
		return normalizedClothSimOptions{}, fmt.Errorf("clothsim: turbulence must be >= 0, got %v", turbulence)
	}

	if opts.HasFloorY && (math.IsNaN(opts.FloorY) || math.IsInf(opts.FloorY, 0)) {
		return normalizedClothSimOptions{}, fmt.Errorf("clothsim: floor-y must be finite")
	}

	thickness := DefaultClothThickness
	if opts.Thickness != nil {
		thickness = *opts.Thickness
	}
	if thickness < 0 || math.IsNaN(thickness) || math.IsInf(thickness, 0) {
		return normalizedClothSimOptions{}, fmt.Errorf("clothsim: thickness must be >= 0, got %v", thickness)
	}

	if opts.Loop && !opts.Animate {
		return normalizedClothSimOptions{}, errors.New("clothsim: loop requires animate")
	}
	if opts.Warmup < 0 || opts.Warmup > MaxClothWarmup {
		return normalizedClothSimOptions{}, fmt.Errorf("clothsim: warmup must be between 0 and %d, got %d", MaxClothWarmup, opts.Warmup)
	}
	if opts.Body != nil {
		switch {
		case !opts.Animate:
			return normalizedClothSimOptions{}, errors.New("clothsim: a body needs animate")
		case opts.Tear != nil:
			return normalizedClothSimOptions{}, errors.New("clothsim: a body cannot be combined with tearing")
		case opts.FPS != 0 && opts.FPS != opts.Body.FPS:
			return normalizedClothSimOptions{}, fmt.Errorf("clothsim: fps %d differs from the body's %d", opts.FPS, opts.Body.FPS)
		case opts.Frames != 0 && opts.Frames != len(opts.Body.Times):
			return normalizedClothSimOptions{}, fmt.Errorf("clothsim: a body sets the frames to its clip's %d", len(opts.Body.Times))
		}
		if n := len(opts.Body.Times); n < 2 || n > MaxClothFrames {
			return normalizedClothSimOptions{}, fmt.Errorf("clothsim: clip %q (%gs) at %d fps needs %d frames, outside 2-%d: change -fps", opts.Body.Clip, opts.Body.Duration, opts.Body.FPS, n, MaxClothFrames)
		}
		opts.FPS, opts.Frames = opts.Body.FPS, len(opts.Body.Times)
	}

	frames := opts.Frames
	if frames == 0 {
		if opts.Animate {
			frames = DefaultClothAnimFrames
		} else {
			frames = DefaultClothStaticFrames
		}
	}
	if frames < 1 || frames > MaxClothFrames {
		return normalizedClothSimOptions{}, fmt.Errorf("clothsim: frames must be between 1 and %d, got %d", MaxClothFrames, frames)
	}

	fps := opts.FPS
	if fps == 0 {
		fps = DefaultClothFPS
	}
	if fps < 1 || fps > MaxClothFPS {
		return normalizedClothSimOptions{}, fmt.Errorf("clothsim: fps must be between 1 and %d, got %d", MaxClothFPS, fps)
	}

	tear, err := normalizeClothTear(opts.Tear, opts.Loop, opts.Pressure != nil)
	if err != nil {
		return normalizedClothSimOptions{}, err
	}

	colorHex := strings.TrimSpace(opts.Color)
	if colorHex == "" && opts.InputScene == nil {
		colorHex = spec.color
	}
	if colorHex != "" {
		if _, _, _, _, _, err := scenelod.ParseHexColorRGBA(colorHex); err != nil {
			return normalizedClothSimOptions{}, diag.Usagef("-color: %v", err)
		}
	}

	pressure, err := scenevertex.NormalizeClothPressure(opts.Pressure, opts.InputScene != nil)
	if err != nil {
		return normalizedClothSimOptions{}, err
	}
	internal, err := scenevertex.NormalizeClothInternal(opts.InternalSprings)
	if err != nil {
		return normalizedClothSimOptions{}, err
	}
	self, err := scenevertex.NormalizeClothSelf(opts.SelfCollision, opts.InputScene != nil)
	if err != nil {
		return normalizedClothSimOptions{}, err
	}
	if !(opts.ShrinkMin >= scenevertex.MinClothShrink && opts.ShrinkMin < scenevertex.MaxClothShrink) {
		return normalizedClothSimOptions{}, fmt.Errorf("clothsim: shrink-min must be in [%g, %g), got %v", scenevertex.MinClothShrink, scenevertex.MaxClothShrink, opts.ShrinkMin)
	}

	return normalizedClothSimOptions{
		name:         name,
		inputScene:   opts.InputScene,
		preset:       preset,
		sizeW:        sizeW,
		sizeH:        sizeH,
		resX:         resX,
		resY:         resY,
		color:        colorHex,
		stiffness:    stiffness,
		damping:      damping,
		substeps:     substeps,
		gravity:      gravity,
		pin:          pin,
		wind:         opts.Wind,
		turbulence:   turbulence,
		seed:         opts.Seed,
		collideScene: opts.CollideScene,
		hasFloorY:    opts.HasFloorY,
		floorY:       opts.FloorY,
		thickness:    thickness,
		frames:       frames,
		fps:          fps,
		animate:      opts.Animate,
		loop:         opts.Loop,
		pressure:     pressure,
		internal:     internal,
		shrinkMin:    opts.ShrinkMin,
		tear:         tear,
		self:         self,
		warmup:       opts.Warmup,
		body:         opts.Body,
		bodyPinJoint: strings.TrimSpace(opts.BodyPinJoint),
	}, nil
}

func clothMaterialFromHex(hex string) (scenemodel.Material, error) {
	r, g, b, a, hasAlpha, err := scenelod.ParseHexColorRGBA(hex)
	if err != nil {
		return scenemodel.Material{}, err
	}
	if !hasAlpha {
		a = 1
	}
	return scenemodel.Material{
		Name: "cloth_mat",
		BaseColor: math3d.Vec4{
			X: float32(scenecore1.SrgbToLinear(r)),
			Y: float32(scenecore1.SrgbToLinear(g)),
			Z: float32(scenecore1.SrgbToLinear(b)),
			W: float32(a),
		},
		Roughness:   0.85,
		Metallic:    0,
		DoubleSided: true,
	}, nil
}

func buildClothPresetMesh(preset ClothPreset, w, h float64, resX, resY int, colorHex string, collider *clothCollider, hasFloorY bool, floorY, thickness float64) (*scenecore1.ClothMeshData, error) {
	mat, err := clothMaterialFromHex(colorHex)
	if err != nil {
		return nil, err
	}
	nx := resX + 1
	ny := resY + 1
	nVerts := nx * ny
	positions := make([][3]float64, nVerts)
	uvs := make([]math3d.Vec2, nVerts)
	vertToParticle := make([]int, nVerts)

	drapeCX, drapeCZ, drapeY := 0.0, 0.0, 1.0
	if preset == ClothPresetDrape {
		if collider != nil {
			drapeCX = 0.5 * (collider.lo[0] + collider.hi[0])
			drapeCZ = 0.5 * (collider.lo[2] + collider.hi[2])
			drapeY = collider.hi[1] + thickness + 0.05
		} else if hasFloorY && floorY+1.0 > drapeY {
			drapeY = floorY + 1.0
		}
	}

	for iy := range ny {
		v := float64(iy) / float64(resY)
		for ix := range nx {
			u := float64(ix) / float64(resX)
			idx := iy*nx + ix
			vertToParticle[idx] = idx
			uvs[idx] = math3d.Vec2{X: float32(u), Y: float32(1 - v)}
			switch preset {
			case ClothPresetFlag:
				positions[idx] = [3]float64{u * w, v * h, 0}
			case ClothPresetBanner:
				positions[idx] = [3]float64{(u - 0.5) * w, v * h, 0}
			case ClothPresetCurtain:
				// Subtle deterministic vertical pleat gives curtains natural folds under gravity.
				pleat := 0.025 * math.Sin(u*math.Pi*6.0)
				positions[idx] = [3]float64{(u - 0.5) * w, v * h, pleat}
			case ClothPresetDrape:
				positions[idx] = [3]float64{drapeCX + (u-0.5)*w, drapeY, drapeCZ + (v-0.5)*h}
			}
		}
	}

	nTris := resX * resY * 2
	indices := make([]uint32, 0, nTris*3)
	particleTris := make([][3]int, 0, nTris)
	for iy := range resY {
		row0 := iy * nx
		row1 := (iy + 1) * nx
		for ix := range resX {
			v00 := row0 + ix
			v10 := v00 + 1
			v01 := row1 + ix
			v11 := v01 + 1
			// Alternate diagonal orientation across quads to eliminate directional bias.
			if (ix+iy)%2 == 0 {
				indices = append(indices, uint32(v00), uint32(v10), uint32(v11), uint32(v00), uint32(v11), uint32(v01))
				particleTris = append(particleTris, [3]int{v00, v10, v11}, [3]int{v00, v11, v01})
			} else {
				indices = append(indices, uint32(v00), uint32(v10), uint32(v01), uint32(v10), uint32(v11), uint32(v01))
				particleTris = append(particleTris, [3]int{v00, v10, v01}, [3]int{v10, v11, v01})
			}
		}
	}

	particles := make([][3]float64, nVerts)
	copy(particles, positions)

	return &scenecore1.ClothMeshData{
		Positions:      positions,
		Uvs:            uvs,
		Indices:        indices,
		Material:       mat,
		IsGrid:         true,
		ResX:           resX,
		ResY:           resY,
		VertToParticle: vertToParticle,
		Particles:      particles,
		ParticleTris:   particleTris,
	}, nil
}

func extractClothInputMesh(sc *sceneclothedit1.Scene, colorHex string, vgroup *scenevertex.VwChannel) (*scenecore1.ClothMeshData, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("clothsim: input scene is nil")
	}
	var (
		positions      [][3]float64
		uvs            []math3d.Vec2
		indices        []uint32
		vertToParticle []int
		particles      [][3]float64
		particleTris   [][3]int
		mat            scenemodel.Material
		hasMat         bool
		hasAllUVs      = true
		vertWeights    []float64
		vgroupFound    = vgroup == nil || vgroup.Kind != scenevertex.VwJoint
	)
	weldIndex := make(map[[3]int64]int)
	internParticle := func(p [3]float64) int {
		key := [3]int64{
			int64(math.Round(p[0] * 1e5)),
			int64(math.Round(p[1] * 1e5)),
			int64(math.Round(p[2] * 1e5)),
		}
		if idx, ok := weldIndex[key]; ok {
			return idx
		}
		idx := len(particles)
		weldIndex[key] = idx
		particles = append(particles, p)
		return idx
	}

	var jm []math3d.Mat4
	for _, d := range sc.Built.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			part := &d.Parts[pi]
			world := scenecore6.PartWorldPositions(d, pi, &jm)
			if len(world) == 0 {
				continue
			}
			if !hasMat {
				mat = part.Material
				mat.DoubleSided = true
				hasMat = true
			}
			baseVert := len(positions)
			partHasUV := len(part.Mesh.UVs) == len(world)
			if !partHasUV {
				hasAllUVs = false
			}
			for vi, wp := range world {
				p64 := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				positions = append(positions, p64)
				vertToParticle = append(vertToParticle, internParticle(p64))
				if partHasUV {
					uvs = append(uvs, part.Mesh.UVs[vi])
				} else {
					uvs = append(uvs, math3d.Vec2{})
				}
			}
			if vgroup != nil {
				vp := &vwPart{d: d, pi: pi}
				if scenecore2.PartSkinned(d, part) && scenecore2.SkinLengthsMatch(part) {
					vp.joint = scenevertex.VwJointIndex(d.Skin)
					if _, ok := vp.joint[vgroup.Name]; ok {
						vgroupFound = true
					}
				}
				vals, _, err := vp.Read(*vgroup, nil, math3d.AABB{})
				if err != nil {
					return nil, fmt.Errorf("clothsim: pressure vgroup: %w", err)
				}
				for vi := range world {
					w := 0.0
					if vi < len(vals) {
						w = vals[vi]
					}
					vertWeights = append(vertWeights, w)
				}
			}

			triCount := len(world) / 3
			indexed := len(part.Mesh.Indices) >= 3
			if indexed {
				triCount = len(part.Mesh.Indices) / 3
			}
			for t := range triCount {
				var i0, i1, i2 int
				if indexed {
					i0, i1, i2 = int(part.Mesh.Indices[3*t]), int(part.Mesh.Indices[3*t+1]), int(part.Mesh.Indices[3*t+2])
				} else {
					i0, i1, i2 = 3*t, 3*t+1, 3*t+2
				}
				if i0 >= len(world) || i1 >= len(world) || i2 >= len(world) {
					continue
				}
				g0, g1, g2 := baseVert+i0, baseVert+i1, baseVert+i2
				p0, p1, p2 := vertToParticle[g0], vertToParticle[g1], vertToParticle[g2]
				if p0 == p1 || p1 == p2 || p2 == p0 {
					continue
				}
				indices = append(indices, uint32(g0), uint32(g1), uint32(g2))
				particleTris = append(particleTris, [3]int{p0, p1, p2})
			}
		}
	}
	if len(indices) == 0 {
		return nil, errors.New("clothsim: input mesh has no visible triangles")
	}
	if !vgroupFound {
		return nil, fmt.Errorf("clothsim: pressure vgroup: no visible skin has a joint named %q", vgroup.Name)
	}

	if !hasAllUVs {
		// Generate clean planar [0,1]^2 UV0 from bounding box projection.
		lo, hi := positions[0], positions[0]
		for _, p := range positions {
			for a := range 3 {
				lo[a], hi[a] = math.Min(lo[a], p[a]), math.Max(hi[a], p[a])
			}
		}
		sx, sy, sz := hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2]
		for i, p := range positions {
			var u, v float64
			if sy >= sz {
				if sx > 1e-9 {
					u = (p[0] - lo[0]) / sx
				}
				if sy > 1e-9 {
					v = 1 - (p[1]-lo[1])/sy
				}
			} else {
				if sx > 1e-9 {
					u = (p[0] - lo[0]) / sx
				}
				if sz > 1e-9 {
					v = (p[2] - lo[2]) / sz
				}
			}
			uvs[i] = math3d.Vec2{X: float32(u), Y: float32(v)}
		}
	}

	if !hasMat {
		mat = scenemodel.Material{
			Name:        "cloth_mat",
			BaseColor:   math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
			Roughness:   0.85,
			Metallic:    0,
			DoubleSided: true,
		}
	}
	if colorHex != "" {
		var err error
		mat, err = clothMaterialFromHex(colorHex)
		if err != nil {
			return nil, err
		}
	}

	return &scenecore1.ClothMeshData{
		Positions:      positions,
		Uvs:            uvs,
		Indices:        indices,
		Material:       mat,
		VertToParticle: vertToParticle,
		Particles:      particles,
		ParticleTris:   particleTris,
		VertWeights:    vertWeights,
	}, nil
}

func buildClothCollider(sc *sceneclothedit1.Scene, thickness float64) (*clothCollider, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("clothsim: collision scene is nil")
	}
	meshes := sceneclothedit3.WorldMeshes(sc)
	var tris [][3][3]float64
	var norms [][3]float64
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, m := range meshes {
		for _, t := range m.Tris {
			p0, p1, p2 := m.Verts[t[0]], m.Verts[t[1]], m.Verts[t[2]]
			e1 := scenecore3.Sub3(p1, p0)
			e2 := scenecore3.Sub3(p2, p0)
			cr := scenecore3.Cross3(e1, e2)
			l := math.Sqrt(scenecore3.Dot3(cr, cr))
			if l <= 1e-12 {
				continue
			}
			tris = append(tris, [3][3]float64{p0, p1, p2})
			norms = append(norms, [3]float64{cr[0] / l, cr[1] / l, cr[2] / l})
			for _, v := range [3][3]float64{p0, p1, p2} {
				for a := range 3 {
					lo[a] = math.Min(lo[a], v[a])
					hi[a] = math.Max(hi[a], v[a])
				}
			}
		}
	}
	if len(tris) == 0 {
		return nil, errors.New("clothsim: collision mesh has no valid triangles")
	}
	_ = thickness
	return &clothCollider{
		bvh:      scenecore8.NewSurfaceBVH(tris),
		triNorms: norms,
		lo:       lo,
		hi:       hi,
	}, nil
}

// resolveClothVColorPins resolves -pin vcolor and auto, returning the pin mode to use and, for vcolor, the input mesh's COLOR_0 red averaged per particle; auto falls back to the default pin (top for an input mesh, the preset's otherwise) when no particle is darker than 0.5. Any other mode comes back as it is with no weights.
func resolveClothVColorPins(norm normalizedClothSimOptions, m *scenecore1.ClothMeshData) (ClothPinMode, []float64, error) {
	if norm.pin != ClothPinVColor && norm.pin != ClothPinAuto {
		return norm.pin, nil, nil
	}
	fallback := ClothPinTop
	if norm.inputScene == nil {
		if norm.pin == ClothPinVColor {
			return "", nil, errors.New("clothsim: -pin vcolor reads the input mesh's COLOR_0 red, but there is no input mesh")
		}
		return DefaultClothPinFor(norm.preset), nil, nil
	}
	ch, err := scenevertex.ParseVWeightChannel("color:r")
	if err != nil {
		return "", nil, err
	}
	wm, err := extractClothInputMesh(norm.inputScene, norm.color, &ch)
	if err != nil {
		return "", nil, errors.New(strings.Replace(err.Error(), "pressure vgroup", "pin vcolor", 1))
	}
	if len(wm.Particles) != len(m.Particles) {
		return "", nil, errors.New("clothsim: pin vcolor: mesh changed between reads")
	}
	w := scenevertex.ClothParticleWeights(wm)
	if !slices.ContainsFunc(w, func(v float64) bool { return v < 0.5 }) {
		if norm.pin == ClothPinAuto {
			return fallback, nil, nil
		}
		if !slices.ContainsFunc(w, func(v float64) bool { return v < 1 }) {
			return "", nil, errors.New("clothsim: -pin vcolor found no vertex of the input mesh with a COLOR_0 red below 1 to pin or weigh; kiln vcolor paints one, and kiln gen mesh armor -piece cape writes one with -wind-colors")
		}
	}
	return ClothPinVColor, w, nil
}

func resolveClothPins(m *scenecore1.ClothMeshData, mode ClothPinMode) []bool {
	n := len(m.Particles)
	pinned := make([]bool, n)
	if mode == ClothPinNone || n == 0 {
		return pinned
	}
	if m.IsGrid {
		nx := m.ResX + 1
		ny := m.ResY + 1
		switch mode {
		case ClothPinTop:
			for ix := range nx {
				pinned[(ny-1)*nx+ix] = true
			}
		case ClothPinBottom:
			for ix := range nx {
				pinned[ix] = true
			}
		case ClothPinLeft:
			for iy := range ny {
				pinned[iy*nx] = true
			}
		case ClothPinRight:
			for iy := range ny {
				pinned[iy*nx+(nx-1)] = true
			}
		case ClothPinCorners:
			pinned[0] = true
			pinned[nx-1] = true
			pinned[(ny-1)*nx] = true
			pinned[(ny-1)*nx+(nx-1)] = true
		case ClothPinTopCorners:
			pinned[(ny-1)*nx] = true
			pinned[(ny-1)*nx+(nx-1)] = true
		}
		return pinned
	}

	// General mesh: select by bounding box extremes.
	lo, hi := m.Particles[0], m.Particles[0]
	for _, p := range m.Particles {
		for a := range 3 {
			lo[a], hi[a] = math.Min(lo[a], p[a]), math.Max(hi[a], p[a])
		}
	}
	spanX := hi[0] - lo[0]
	spanY := hi[1] - lo[1]
	spanZ := hi[2] - lo[2]
	epsX := math.Max(1e-4, spanX*0.02)
	epsY := math.Max(1e-4, spanY*0.02)

	closestTo := func(target [3]float64) int {
		bestIdx := 0
		bestD2 := math.Inf(1)
		for i, p := range m.Particles {
			d := scenecore3.Sub3(p, target)
			d2 := scenecore3.Dot3(d, d)
			if d2 < bestD2 {
				bestD2 = d2
				bestIdx = i
			}
		}
		return bestIdx
	}

	switch mode {
	case ClothPinTop:
		for i, p := range m.Particles {
			if hi[1]-p[1] <= epsY {
				pinned[i] = true
			}
		}
	case ClothPinBottom:
		for i, p := range m.Particles {
			if p[1]-lo[1] <= epsY {
				pinned[i] = true
			}
		}
	case ClothPinLeft:
		for i, p := range m.Particles {
			if p[0]-lo[0] <= epsX {
				pinned[i] = true
			}
		}
	case ClothPinRight:
		for i, p := range m.Particles {
			if hi[0]-p[0] <= epsX {
				pinned[i] = true
			}
		}
	case ClothPinTopCorners:
		midZ := 0.5 * (lo[2] + hi[2])
		pinned[closestTo([3]float64{lo[0], hi[1], midZ})] = true
		pinned[closestTo([3]float64{hi[0], hi[1], midZ})] = true
	case ClothPinCorners:
		if spanY >= spanZ {
			midZ := 0.5 * (lo[2] + hi[2])
			pinned[closestTo([3]float64{lo[0], lo[1], midZ})] = true
			pinned[closestTo([3]float64{hi[0], lo[1], midZ})] = true
			pinned[closestTo([3]float64{lo[0], hi[1], midZ})] = true
			pinned[closestTo([3]float64{hi[0], hi[1], midZ})] = true
		} else {
			midY := 0.5 * (lo[1] + hi[1])
			pinned[closestTo([3]float64{lo[0], midY, lo[2]})] = true
			pinned[closestTo([3]float64{hi[0], midY, lo[2]})] = true
			pinned[closestTo([3]float64{lo[0], midY, hi[2]})] = true
			pinned[closestTo([3]float64{hi[0], midY, hi[2]})] = true
		}
	}
	return pinned
}

func buildClothConstraints(m *scenecore1.ClothMeshData) []clothConstraint {
	type edgeKey struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}
	seen := make(map[edgeKey]clothConstraintKind)
	addConstraint := func(a, b int, kind clothConstraintKind) {
		if a == b {
			return
		}
		if a > b {
			a, b = b, a
		}
		k := edgeKey{a, b}
		if prev, ok := seen[k]; ok {
			// Keep the stiffer constraint kind when an edge is added twice (structural < shear < bending).
			if kind < prev {
				seen[k] = kind
			}
			return
		}
		seen[k] = kind
	}

	if m.IsGrid {
		nx := m.ResX + 1
		ny := m.ResY + 1
		for iy := range ny {
			for ix := range nx {
				v := iy*nx + ix
				if ix+1 < nx {
					addConstraint(v, v+1, clothConstraintStructural)
				}
				if iy+1 < ny {
					addConstraint(v, v+nx, clothConstraintStructural)
				}
				if ix+1 < nx && iy+1 < ny {
					addConstraint(v, v+nx+1, clothConstraintShear)
					addConstraint(v+1, v+nx, clothConstraintShear)
				}
				if ix+2 < nx {
					addConstraint(v, v+2, clothConstraintBending)
				}
				if iy+2 < ny {
					addConstraint(v, v+2*nx, clothConstraintBending)
				}
			}
		}
	} else {
		// Arbitrary triangle mesh: structural edges + opposite-vertex bending constraints across interior edges.
		adjOpp := make(map[edgeKey][]int)
		for _, tri := range m.ParticleTris {
			pairs := [3][3]int{
				{tri[0], tri[1], tri[2]},
				{tri[1], tri[2], tri[0]},
				{tri[2], tri[0], tri[1]},
			}
			for _, p := range pairs {
				a, b, opp := p[0], p[1], p[2]
				addConstraint(a, b, clothConstraintStructural)
				if a > b {
					a, b = b, a
				}
				ek := edgeKey{a, b}
				adjOpp[ek] = append(adjOpp[ek], opp)
			}
		}
		for _, opps := range adjOpp {
			if len(opps) == 2 {
				addConstraint(opps[0], opps[1], clothConstraintBending)
			}
		}
	}

	out := make([]clothConstraint, 0, len(seen))
	for k, kind := range seen {
		d := scenecore3.Sub3(m.Particles[k.B], m.Particles[k.A])
		l := math.Sqrt(scenecore3.Dot3(d, d))
		if l <= 1e-12 {
			continue
		}
		out = append(out, clothConstraint{a: k.A, b: k.B, restLength: l, kind: kind})
	}
	// Canonical sort for 100% deterministic Gauss-Seidel constraint projection order.
	slices.SortFunc(out, func(x, y clothConstraint) int {
		if x.kind != y.kind {
			return int(x.kind) - int(y.kind)
		}
		if x.a != y.a {
			return x.a - y.a
		}
		return x.b - y.b
	})
	return out
}

func computeClothInvMasses(particles [][3]float64, tris [][3]int, pinned []bool) []float64 {
	n := len(particles)
	mass := make([]float64, n)
	for _, t := range tris {
		e1 := scenecore3.Sub3(particles[t[1]], particles[t[0]])
		e2 := scenecore3.Sub3(particles[t[2]], particles[t[0]])
		cr := scenecore3.Cross3(e1, e2)
		area := 0.5 * math.Sqrt(scenecore3.Dot3(cr, cr))
		share := area / 3.0
		mass[t[0]] += share
		mass[t[1]] += share
		mass[t[2]] += share
	}
	totalMass := 0.0
	activeCount := 0
	for i := range n {
		if !pinned[i] && mass[i] > 0 {
			totalMass += mass[i]
			activeCount++
		}
	}
	avgMass := 1.0
	if activeCount > 0 && totalMass > 0 {
		avgMass = totalMass / float64(activeCount)
	}
	invMass := make([]float64, n)
	for i := range n {
		if pinned[i] {
			invMass[i] = 0
			continue
		}
		m := mass[i] / avgMass
		if m < 1e-4 {
			m = 1.0
		}
		invMass[i] = 1.0 / m
	}
	return invMass
}

func applyClothWindForces(forces, pos, vel [][3]float64, tris [][3]int, wind [3]float64, turbulence float64, seed int64, simTime float64) {
	windMag := math.Sqrt(scenecore3.Dot3(wind, wind))
	if windMag <= 1e-12 {
		return
	}
	windDirBase := [3]float64{wind[0] / windMag, wind[1] / windMag, wind[2] / windMag}
	turbScale := turbulence * windMag
	uSeed := uint64(seed)

	for _, t := range tris {
		p0, p1, p2 := pos[t[0]], pos[t[1]], pos[t[2]]
		e1 := scenecore3.Sub3(p1, p0)
		e2 := scenecore3.Sub3(p2, p0)
		cr := scenecore3.Cross3(e1, e2)
		doubleArea := math.Sqrt(scenecore3.Dot3(cr, cr))
		if doubleArea <= 1e-12 {
			continue
		}
		area := 0.5 * doubleArea
		n := [3]float64{cr[0] / doubleArea, cr[1] / doubleArea, cr[2] / doubleArea}

		centroid := [3]float64{
			(p0[0] + p1[0] + p2[0]) / 3.0,
			(p0[1] + p1[1] + p2[1]) / 3.0,
			(p0[2] + p1[2] + p2[2]) / 3.0,
		}
		wLocal := wind
		if turbScale > 0 {
			// Advect 3D Perlin field along the base wind direction so gusts travel downstream.
			sx := centroid[0]*1.4 - windDirBase[0]*simTime*2.2
			sy := centroid[1]*1.4 - windDirBase[1]*simTime*2.2
			sz := centroid[2]*1.4 - windDirBase[2]*simTime*2.2 + simTime*0.7
			gx := clothPerlin3D(sx, sy, sz, uSeed^0x9e3779b97f4a7c15)
			gy := clothPerlin3D(sx+17.3, sy-9.1, sz+5.7, uSeed^0xbf58476d1ce4e5b9)
			gz := clothPerlin3D(sx-11.7, sy+23.4, sz-13.9, uSeed^0x94d049bb133111eb)
			wLocal[0] += turbScale * gx
			wLocal[1] += turbScale * gy
			wLocal[2] += turbScale * gz
		}

		vTri := [3]float64{
			(vel[t[0]][0] + vel[t[1]][0] + vel[t[2]][0]) / 3.0,
			(vel[t[0]][1] + vel[t[1]][1] + vel[t[2]][1]) / 3.0,
			(vel[t[0]][2] + vel[t[1]][2] + vel[t[2]][2]) / 3.0,
		}
		vRel := scenecore3.Sub3(wLocal, vTri)
		relSpeed := math.Sqrt(scenecore3.Dot3(vRel, vRel))
		if relSpeed <= 1e-12 {
			continue
		}
		relDir := [3]float64{vRel[0] / relSpeed, vRel[1] / relSpeed, vRel[2] / relSpeed}
		dotNW := scenecore3.Dot3(n, relDir)
		absDot := math.Abs(dotNW)

		// Pressure drag proportional to area * |dot(n, windDir)| plus tangential skin drag.
		pressureScale := clothAeroDragCoeff * area * absDot * relSpeed
		skinScale := clothAeroSkinDrag * area * relSpeed
		fx := (n[0]*dotNW*pressureScale + relDir[0]*skinScale) / 3.0
		fy := (n[1]*dotNW*pressureScale + relDir[1]*skinScale) / 3.0
		fz := (n[2]*dotNW*pressureScale + relDir[2]*skinScale) / 3.0

		for _, vi := range t {
			forces[vi][0] += fx
			forces[vi][1] += fy
			forces[vi][2] += fz
		}
	}
}

func resolveClothCollisions(pos, prev [][3]float64, invMass []float64, collider *clothCollider, hasFloorY bool, floorY, thickness float64) int {
	hits := 0
	// Irrational-ish ray direction avoids hitting obstacle edges/vertices during parity checks.
	rayDir := [3]float64{0.3713906763541037, 0.7427813527082074, 0.5570860145311556}
	margin := thickness + 0.05

	for i := range pos {
		if invMass[i] == 0 {
			continue
		}
		if collider != nil {
			p := pos[i]
			if p[0] >= collider.lo[0]-margin && p[0] <= collider.hi[0]+margin &&
				p[1] >= collider.lo[1]-margin && p[1] <= collider.hi[1]+margin &&
				p[2] >= collider.lo[2]-margin && p[2] <= collider.hi[2]+margin {
				ti, dist := collider.bvh.Closest(p, nil)
				if ti >= 0 {
					tri := &collider.bvh.Tris[ti]
					q, _, _ := scenecore4.ClosestPointOnTri(p, tri[0], tri[1], tri[2])
					n := collider.triNorms[ti]
					diff := scenecore3.Sub3(p, q)
					side := scenecore3.Dot3(diff, n)
					penetrating := dist < thickness
					if !penetrating && side < 0 {
						penetrating = collider.bvh.Crossings(p, rayDir)%2 == 1
					}
					if penetrating {
						pushN := n
						if side > 0 && dist > 1e-9 {
							pushN = [3]float64{diff[0] / dist, diff[1] / dist, diff[2] / dist}
						}
						projected := [3]float64{
							q[0] + pushN[0]*thickness,
							q[1] + pushN[1]*thickness,
							q[2] + pushN[2]*thickness,
						}
						// Apply tangential Coulomb-like friction by pulling prev toward projected along tangent plane.
						disp := scenecore3.Sub3(projected, prev[i])
						dn := scenecore3.Dot3(disp, pushN)
						tx := disp[0] - pushN[0]*dn
						ty := disp[1] - pushN[1]*dn
						tz := disp[2] - pushN[2]*dn
						keep := 1.0 - clothSurfaceFriction
						pos[i] = projected
						prev[i] = [3]float64{
							projected[0] - tx*keep,
							projected[1] - ty*keep,
							projected[2] - tz*keep,
						}
						hits++
					}
				}
			}
		}

		if hasFloorY {
			minY := floorY + thickness
			if pos[i][1] < minY {
				pos[i][1] = minY
				keep := 1.0 - clothSurfaceFriction
				dx := pos[i][0] - prev[i][0]
				dz := pos[i][2] - prev[i][2]
				prev[i][0] = pos[i][0] - dx*keep
				prev[i][1] = minY
				prev[i][2] = pos[i][2] - dz*keep
				hits++
			}
		}
	}
	return hits
}

// blendClothLoopSeam smoothly blends the last 25% of frames into frame 0 so frame[N-1] == frame[0].
func blendClothLoopSeam(frames [][][3]float64) {
	n := len(frames)
	if n < 2 {
		return
	}
	blendCount := max(2, (n+3)/4)
	if blendCount > n {
		blendCount = n
	}
	start := n - blendCount
	first := frames[0]
	for k := start; k < n; k++ {
		u := float64(k-start) / float64(blendCount-1)
		s := u * u * (3 - 2*u) // smoothstep
		cur := frames[k]
		for v := range cur {
			cur[v][0] = cur[v][0]*(1-s) + first[v][0]*s
			cur[v][1] = cur[v][1]*(1-s) + first[v][1]*s
			cur[v][2] = cur[v][2]*(1-s) + first[v][2]*s
		}
	}
}

func expandClothFrame(m *scenecore1.ClothMeshData, particles [][3]float64) ([]math3d.Vec3, []math3d.Vec3) {
	nParticles := len(particles)
	pNorm := make([][3]float64, nParticles)
	for _, t := range m.ParticleTris {
		p0, p1, p2 := particles[t[0]], particles[t[1]], particles[t[2]]
		e1 := scenecore3.Sub3(p1, p0)
		e2 := scenecore3.Sub3(p2, p0)
		cr := scenecore3.Cross3(e1, e2)
		for _, vi := range t {
			pNorm[vi][0] += cr[0]
			pNorm[vi][1] += cr[1]
			pNorm[vi][2] += cr[2]
		}
	}
	for i := range pNorm {
		l := math.Sqrt(scenecore3.Dot3(pNorm[i], pNorm[i]))
		if l > 1e-12 {
			pNorm[i][0] /= l
			pNorm[i][1] /= l
			pNorm[i][2] /= l
		} else {
			pNorm[i] = [3]float64{0, 0, 1}
		}
	}

	nVerts := len(m.VertToParticle)
	pos32 := make([]math3d.Vec3, nVerts)
	nrm32 := make([]math3d.Vec3, nVerts)
	for v, pi := range m.VertToParticle {
		p := particles[pi]
		n := pNorm[pi]
		pos32[v] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
		nrm32[v] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}
	return pos32, nrm32
}

// findFirstGLBMeshNode returns the node index of the first glTF node referencing a mesh.
func findFirstGLBMeshNode(glb []byte) (int, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return -1, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return -1, errors.New("truncated GLB JSON chunk")
	}
	var doc struct {
		Nodes []struct {
			Mesh *int `json:"mesh"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return -1, err
	}
	for i, n := range doc.Nodes {
		if n.Mesh != nil {
			return i, nil
		}
	}
	return -1, errors.New("exported GLB has no mesh node")
}

// Deterministic 3D gradient Perlin noise in [-1, 1].
func clothPerlin3D(x, y, z float64, seed uint64) float64 {
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	z0 := int(math.Floor(z))
	fx := x - float64(x0)
	fy := y - float64(y0)
	fz := z - float64(z0)

	fade := func(t float64) float64 { return t * t * t * (t*(t*6-15) + 10) }
	u, v, w := fade(fx), fade(fy), fade(fz)

	lerp := func(a, b, t float64) float64 { return a + (b-a)*t }

	c000 := clothGradDot3(x0, y0, z0, fx, fy, fz, seed)
	c100 := clothGradDot3(x0+1, y0, z0, fx-1, fy, fz, seed)
	c010 := clothGradDot3(x0, y0+1, z0, fx, fy-1, fz, seed)
	c110 := clothGradDot3(x0+1, y0+1, z0, fx-1, fy-1, fz, seed)
	c001 := clothGradDot3(x0, y0, z0+1, fx, fy, fz-1, seed)
	c101 := clothGradDot3(x0+1, y0, z0+1, fx-1, fy, fz-1, seed)
	c011 := clothGradDot3(x0, y0+1, z0+1, fx, fy-1, fz-1, seed)
	c111 := clothGradDot3(x0+1, y0+1, z0+1, fx-1, fy-1, fz-1, seed)

	x00 := lerp(c000, c100, u)
	x10 := lerp(c010, c110, u)
	x01 := lerp(c001, c101, u)
	x11 := lerp(c011, c111, u)
	y0v := lerp(x00, x10, v)
	y1v := lerp(x01, x11, v)
	return lerp(y0v, y1v, w)
}

func clothGradDot3(ix, iy, iz int, dx, dy, dz float64, seed uint64) float64 {
	h := seed ^ uint64(ix)*0x9e3779b185ebca87 ^ uint64(iy)*0xc2b2ae3d27d4eb4f ^ uint64(iz)*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	// 12 classic Perlin 3D cube-edge gradient directions.
	switch h % 12 {
	case 0:
		return dx + dy
	case 1:
		return -dx + dy
	case 2:
		return dx - dy
	case 3:
		return -dx - dy
	case 4:
		return dx + dz
	case 5:
		return -dx + dz
	case 6:
		return dx - dz
	case 7:
		return -dx - dz
	case 8:
		return dy + dz
	case 9:
		return -dy + dz
	case 10:
		return dy - dz
	default:
		return -dy - dz
	}
}
