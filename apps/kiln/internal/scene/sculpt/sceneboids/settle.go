package sceneboids

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultSettleCount is the default number of rigid-body prop instances spawned when Count == 0.
	DefaultSettleCount = 16
	// DefaultSettleSteps is the default maximum number of simulation steps when Steps == 0.
	DefaultSettleSteps = 120
	// DefaultSettleDropHeight is the default spawn height in metres above the ground surface.
	DefaultSettleDropHeight = 2.0
	// DefaultSettleSpread is the default horizontal spawn disk radius in metres.
	DefaultSettleSpread = 1.5
	// DefaultSettleGravity is the default downward gravitational acceleration in m/s^2.
	DefaultSettleGravity = 9.81
	// DefaultSettleFriction is the default Coulomb friction coefficient.
	DefaultSettleFriction = 0.6
	// DefaultSettleRestitution is the default coefficient of restitution (bounciness).
	DefaultSettleRestitution = 0.15
	// DefaultSettleSleepVel is the maximum linear/rotational velocity threshold (m/s) for early sleep.
	DefaultSettleSleepVel = 1e-3
)

// SettleOptions configures Blender-style rigid-body drop and pile-settling simulation.
type SettleOptions struct {
	// Count is the number of prop instances to spawn and settle (<= 0 defaults to DefaultSettleCount).
	Count int
	// DropHeight is the initial spawn clearance in metres above the ground surface (< 0 is an error; 0 with DropHeightSet=false defaults to DefaultSettleDropHeight).
	DropHeight    float64
	DropHeightSet bool
	// Spread is the horizontal spawn disk radius in metres around Center (< 0 is an error; 0 with SpreadSet=false defaults to DefaultSettleSpread).
	Spread    float64
	SpreadSet bool
	// Center is the optional XZ drop zone center in metres (defaults to ground XZ center, or (0,0) when no ground mesh is given).
	Center    [2]float64
	CenterSet bool
	// ScaleMin and ScaleMax bound uniform random scale per instance (0,0 defaults to 1,1).
	ScaleMin float64
	ScaleMax float64
	// Seed seeds the deterministic PCG PRNG.
	Seed int64
	// Steps is the maximum simulation steps to run (<= 0 defaults to DefaultSettleSteps).
	Steps int
	// Gravity is the downward gravitational acceleration in m/s^2 (<= 0 defaults to DefaultSettleGravity).
	Gravity float64
	// Friction is the Coulomb friction coefficient (>= 0; 0 with FrictionSet=false defaults to DefaultSettleFriction).
	Friction    float64
	FrictionSet bool
	// Restitution is the bounce coefficient in [0, 1] (0 with RestitutionSet=false defaults to DefaultSettleRestitution).
	Restitution    float64
	RestitutionSet bool
	// RandomRotation gives each spawned body a uniform random 3D orientation (defaults to true when RandomRotSet is false).
	RandomRotation bool
	RandomRotSet   bool
	// Weights optionally weights selection across multiple prop meshes (non-negative; empty means uniform).
	Weights []float64
}

// SettledProp is one rigid-body prop instance's final settled world transform.
type SettledProp struct {
	Pos       [3]float64 `json:"pos"`
	RotDeg    [3]float64 `json:"rotDeg"`
	Quat      [4]float64 `json:"-"`
	Scale     float64    `json:"scale"`
	PropIndex int        `json:"propIndex"`
	Settled   bool       `json:"settled"`
}

// SettleStats summarizes the rigid-body settling simulation run.
type SettleStats struct {
	Count        int     `json:"count"`
	SettledCount int     `json:"settledCount"`
	StepsRun     int     `json:"stepsRun"`
	MaxSteps     int     `json:"maxSteps"`
	EarlySleep   bool    `json:"earlySleep"`
	MaxVelocity  float64 `json:"maxVelocity"`
	GroundTris   int     `json:"groundTris"`
}

type propShape struct {
	localCenter [3]float64
	halfExtents [3]float64
	radius      float64
}

type settleBody struct {
	propIndex int
	scale     float64
	shape     propShape
	// halfExtents and radius are scaled by scale.
	halfExtents [3]float64
	radius      float64
	invMass     float64
	invILocal   [3]float64

	// pos is the world-space center of mass (COM).
	pos    [3]float64
	quat   [4]float64
	vel    [3]float64
	angVel [3]float64

	inContact bool
	sleepTime float64
	sleeping  bool
	settled   bool
}

type groundCollider struct {
	bvh        *scenecore7.SurfaceBVH
	triNormals [][3]float64
	lo, hi     [3]float64
}

// SettleProps simulates dropping opts.Count rigid-body instances of props onto ground
// (or an infinite flat Y=0 floor when ground is nil) with gravity, velocity damping,
// surfaceBVH ground collision with Coulomb friction and slope-aligning torque, and
// prop-vs-prop bounding-sphere broadphase + OBB SAT separation.
func SettleProps(ground *sceneclothedit1.Scene, props []*sceneclothedit1.Scene, opts SettleOptions) ([]SettledProp, SettleStats, error) {
	if len(props) == 0 {
		return nil, SettleStats{}, errors.New("scene: settle requires at least one prop mesh")
	}
	if err := validateSettleOptions(&opts, len(props)); err != nil {
		return nil, SettleStats{}, err
	}

	shapes := make([]propShape, len(props))
	for i, p := range props {
		if p == nil || p.Built == nil {
			return nil, SettleStats{}, fmt.Errorf("scene: prop %d has no built scene", i)
		}
		sh, err := fitPropShape(p)
		if err != nil {
			return nil, SettleStats{}, fmt.Errorf("scene: prop %d: %w", i, err)
		}
		shapes[i] = sh
	}

	var gc *groundCollider
	if ground != nil {
		if ground.Built == nil {
			return nil, SettleStats{}, errors.New("scene: ground has no built scene")
		}
		var err error
		gc, err = buildGroundCollider(ground)
		if err != nil {
			return nil, SettleStats{}, err
		}
	}

	count := opts.Count
	if count == 0 {
		count = DefaultSettleCount
	}
	steps := opts.Steps
	if steps == 0 {
		steps = DefaultSettleSteps
	}
	dropHeight := opts.DropHeight
	if !opts.DropHeightSet && dropHeight == 0 {
		dropHeight = DefaultSettleDropHeight
	}
	spread := opts.Spread
	if !opts.SpreadSet && spread == 0 {
		spread = DefaultSettleSpread
	}
	gravity := opts.Gravity
	if gravity == 0 {
		gravity = DefaultSettleGravity
	}
	friction := opts.Friction
	if !opts.FrictionSet && friction == 0 {
		friction = DefaultSettleFriction
	}
	restitution := opts.Restitution
	if !opts.RestitutionSet && restitution == 0 {
		restitution = DefaultSettleRestitution
	}
	randomRot := opts.RandomRotation
	if !opts.RandomRotSet {
		randomRot = true
	}
	scaleMin, scaleMax := opts.ScaleMin, opts.ScaleMax
	if scaleMin == 0 && scaleMax == 0 {
		scaleMin, scaleMax = 1, 1
	}

	centerXZ := opts.Center
	if !opts.CenterSet && gc != nil {
		centerXZ = [2]float64{
			0.5 * (gc.lo[0] + gc.hi[0]),
			0.5 * (gc.lo[2] + gc.hi[2]),
		}
	}

	var weightCDF []float64
	if len(opts.Weights) > 0 {
		weightCDF = make([]float64, len(opts.Weights))
		var sum float64
		for i, w := range opts.Weights {
			sum += w
			weightCDF[i] = sum
		}
		for i := range weightCDF {
			weightCDF[i] /= sum
		}
	}

	rng := rand.New(rand.NewPCG(uint64(opts.Seed), uint64(opts.Seed)^0x9e3779b97f4a7c15))

	bodies := make([]settleBody, count)
	for i := range count {
		propIdx := 0
		if len(shapes) > 1 {
			if len(weightCDF) > 0 {
				propIdx = sort.SearchFloat64s(weightCDF, rng.Float64())
				if propIdx >= len(shapes) {
					propIdx = len(shapes) - 1
				}
			} else {
				propIdx = rng.IntN(len(shapes))
			}
		}
		sc := scaleMin
		if scaleMax > scaleMin {
			sc = scaleMin + rng.Float64()*(scaleMax-scaleMin)
		}
		sh := shapes[propIdx]
		he := scenesculpt.Scale3(sh.halfExtents, sc)
		rad := sh.radius * sc
		mass := math.Max(8*he[0]*he[1]*he[2], 1e-4)
		invMass := 1.0 / mass
		ix := math.Max(mass*(he[1]*he[1]+he[2]*he[2])/3.0, 1e-6)
		iy := math.Max(mass*(he[0]*he[0]+he[2]*he[2])/3.0, 1e-6)
		iz := math.Max(mass*(he[0]*he[0]+he[1]*he[1])/3.0, 1e-6)

		var x, z float64
		if spread > 0 {
			r := spread * math.Sqrt(rng.Float64())
			theta := rng.Float64() * 2 * math.Pi
			x = centerXZ[0] + r*math.Cos(theta)
			z = centerXZ[1] + r*math.Sin(theta)
		} else {
			x, z = centerXZ[0], centerXZ[1]
		}

		groundY := 0.0
		if gc != nil {
			groundY = gc.sampleHeight(x, z)
		}
		y := groundY + dropHeight + rad

		// Stagger vertically above any previously spawned body that overlaps horizontally.
		for j := 0; j < i; j++ {
			dx := x - bodies[j].pos[0]
			dz := z - bodies[j].pos[2]
			rSum := rad + bodies[j].radius + 0.02
			if dx*dx+dz*dz < rSum*rSum {
				minY := bodies[j].pos[1] + bodies[j].radius + rad + 0.02
				if y < minY {
					y = minY
				}
			}
		}

		q := [4]float64{0, 0, 0, 1}
		if randomRot {
			q = randomUnitQuat(rng)
		}

		bodies[i] = settleBody{
			propIndex:   propIdx,
			scale:       sc,
			shape:       sh,
			halfExtents: he,
			radius:      rad,
			invMass:     invMass,
			invILocal:   [3]float64{1 / ix, 1 / iy, 1 / iz},
			pos:         [3]float64{x, y, z},
			quat:        q,
		}
	}

	const (
		stepDt         = 1.0 / 30.0
		substeps       = 4
		solverIters    = 6
		dt             = stepDt / substeps
		linearDamping  = 0.4
		angularDamping = 1.6
		contactSkin    = 2e-3
		sleepVelThresh = 0.08
		sleepTimeGoal  = 0.12
	)
	linDampFactor := math.Exp(-linearDamping * dt)
	angDampFactor := math.Exp(-angularDamping * dt)
	contactDampFactor := math.Exp(-6.0 * dt)

	stats := SettleStats{
		Count:    count,
		MaxSteps: steps,
	}
	if gc != nil {
		stats.GroundTris = len(gc.bvh.Tris)
	}

	var maxVel float64
	for step := 0; step < steps; step++ {
		stats.StepsRun = step + 1
		for sub := 0; sub < substeps; sub++ {
			for i := range bodies {
				b := &bodies[i]
				b.inContact = false
				if b.sleeping {
					continue
				}
				b.vel[1] -= gravity * dt
				b.vel = scenesculpt.Scale3(b.vel, linDampFactor)
				b.angVel = scenesculpt.Scale3(b.angVel, angDampFactor)

				b.pos = scenecore1.Add3(b.pos, scenesculpt.Scale3(b.vel, dt))
				b.quat = integrateQuat(b.quat, b.angVel, dt)
			}

			// Collect ground contacts (8 OBB corners per body) and prop-vs-prop OBB contacts.
			var gContacts []groundContact
			for i := range bodies {
				if bodies[i].sleeping {
					bodies[i].inContact = true
					continue
				}
				gContacts = collectGroundContacts(i, &bodies[i], gc, contactSkin, gContacts)
			}

			var pContacts []pairContact
			for i := 0; i < len(bodies); i++ {
				for j := i + 1; j < len(bodies); j++ {
					if bodies[i].sleeping && bodies[j].sleeping {
						continue
					}
					pContacts = collectPairContact(i, j, &bodies[i], &bodies[j], contactSkin, pContacts)
				}
			}

			// Sequential-impulse velocity solver (Erin Catto / Bullet style) with accumulated impulse clamping.
			for iter := 0; iter < solverIters; iter++ {
				for ci := range gContacts {
					solveGroundContact(&gContacts[ci], &bodies[gContacts[ci].bodyIdx], friction, restitution, iter == 0)
				}
				for ci := range pContacts {
					pc := &pContacts[ci]
					solvePairContact(pc, &bodies[pc.idxA], &bodies[pc.idxB], friction, restitution, iter == 0)
				}
			}

			// Positional projection to resolve residual penetration.
			applyGroundPositions(gContacts, bodies)
			for ci := range pContacts {
				pc := &pContacts[ci]
				if pc.depth <= 1e-4 {
					continue
				}
				a, b := &bodies[pc.idxA], &bodies[pc.idxB]
				invSum := a.invMass + b.invMass
				if invSum <= 1e-12 {
					continue
				}
				corr := (pc.depth - 1e-4) * 0.65 / invSum
				a.pos = scenecore3.Sub3(a.pos, scenesculpt.Scale3(pc.n, corr*a.invMass))
				b.pos = scenecore1.Add3(b.pos, scenesculpt.Scale3(pc.n, corr*b.invMass))
			}

			// Resting damping and per-body sleep transition.
			for i := range bodies {
				b := &bodies[i]
				if b.sleeping {
					continue
				}
				if b.inContact {
					sp := bodySpeed(b)
					if sp < 0.2 {
						b.vel = scenesculpt.Scale3(b.vel, contactDampFactor)
						b.angVel = scenesculpt.Scale3(b.angVel, contactDampFactor)
					}
					if bodySpeed(b) < sleepVelThresh {
						b.sleepTime += dt
						if b.sleepTime >= sleepTimeGoal {
							b.sleeping = true
							b.vel = [3]float64{}
							b.angVel = [3]float64{}
						}
					} else {
						b.sleepTime = 0
					}
				} else {
					b.sleepTime = 0
				}
			}
		}

		maxVel = 0
		for i := range bodies {
			sp := bodySpeed(&bodies[i])
			if sp > maxVel {
				maxVel = sp
			}
		}
		if step >= 2 && maxVel < DefaultSettleSleepVel {
			stats.EarlySleep = true
			break
		}
	}

	stats.MaxVelocity = scenescatter.Round6(maxVel)
	out := make([]SettledProp, count)
	for i := range bodies {
		b := &bodies[i]
		sp := bodySpeed(b)
		b.settled = b.sleeping || sp < DefaultSettleSleepVel || (b.inContact && sp < 0.05)
		if b.settled {
			stats.SettledCount++
		}
		// Convert COM world position back to glTF node origin.
		offset := scenescatter.QuatRotateVec(b.quat, scenesculpt.Scale3(b.shape.localCenter, b.scale))
		nodePos := scenecore3.Sub3(b.pos, offset)
		rotDeg := scenescatter.QuatToEulerYXZDeg(b.quat)
		out[i] = SettledProp{
			Pos:       [3]float64{scenescatter.Round6(nodePos[0]), scenescatter.Round6(nodePos[1]), scenescatter.Round6(nodePos[2])},
			RotDeg:    [3]float64{scenescatter.Round4(rotDeg[0]), scenescatter.Round4(rotDeg[1]), scenescatter.Round4(rotDeg[2])},
			Quat:      b.quat,
			Scale:     scenescatter.Round6(b.scale),
			PropIndex: b.propIndex,
			Settled:   b.settled,
		}
	}

	return out, stats, nil
}

// BuildSettledScene realizes SettledProps as instanced glTF nodes sharing each prop's
// MeshIDs and MaterialIDs (so ExportGLB writes each prop mesh once and instances it across nodes),
// optionally including the ground scene.
func BuildSettledScene(name string, ground *sceneclothedit1.Scene, props []*sceneclothedit1.Scene, settled []SettledProp, includeGround bool) (*sceneclothedit1.Scene, error) {
	return buildInstanceScene(name, "settle", ground, props, settled, includeGround)
}

// buildInstanceScene is BuildSettledScene with the instance nodes named prefix_NNNN and the scene path name.prefix.glb.
func buildInstanceScene(name, prefix string, ground *sceneclothedit1.Scene, props []*sceneclothedit1.Scene, settled []SettledProp, includeGround bool) (*sceneclothedit1.Scene, error) {
	if name == "" {
		name = prefix
	}
	if len(settled) > 0 && len(props) == 0 {
		return nil, errors.New("scene: settle requires at least one prop mesh")
	}
	for i, p := range props {
		if p == nil || p.Built == nil {
			return nil, fmt.Errorf("scene: prop %d has no built scene", i)
		}
	}

	root := scene3d.NewNode("main")
	merged := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: make(map[string]*scene3d.Node),
	}

	var nextMeshID uint32 = 1
	var nextMatID uint32 = 1
	matIDs := map[scenemodel.Material]uint32{}
	matNames := map[uint32]string{}

	assignPartIDs := func(src *sceneclothedit1.Scene, d *scenemodel.Drawable) []scenemodel.Part {
		parts := make([]scenemodel.Part, len(d.Parts))
		for pi := range d.Parts {
			p := d.Parts[pi]
			p.MeshID = nextMeshID
			nextMeshID++
			id, ok := matIDs[p.Material]
			if !ok {
				id = nextMatID
				nextMatID++
				matIDs[p.Material] = id
			}
			if src != nil {
				if nm, named := src.MaterialNames[p.MaterialID]; named && matNames[id] == "" {
					matNames[id] = nm
				}
			}
			p.MaterialID = id
			parts[pi] = p
		}
		return parts
	}

	if includeGround && ground != nil && ground.Built != nil {
		groundWrapper := scene3d.NewNode("ground")
		if err := root.AddChild(groundWrapper); err != nil {
			return nil, err
		}
		merged.Objects["ground"] = groundWrapper
		nodeMap := map[*scene3d.Node]*scene3d.Node{}
		scenescatter.CloneSceneLayersInto(ground.Built, groundWrapper, nodeMap)
		for _, d := range ground.Built.Drawables {
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			cloned := nodeMap[d.Node]
			if cloned == nil {
				continue
			}
			merged.Drawables = append(merged.Drawables, &scenemodel.Drawable{
				Node:            cloned,
				Object:          "ground",
				Parts:           assignPartIDs(ground, d),
				Shadow:          d.Shadow,
				VisibilityRange: d.VisibilityRange,
				ExtraCullMargin: d.ExtraCullMargin,
				SkipOcclusion:   d.SkipOcclusion,
			})
		}
	}

	type propTemplate struct {
		sc        *sceneclothedit1.Scene
		drawables []*scenemodel.Drawable
		parts     [][]scenemodel.Part
	}
	templates := make([]propTemplate, len(props))
	for i, prop := range props {
		tpl := propTemplate{sc: prop}
		for _, d := range prop.Built.Drawables {
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			tpl.drawables = append(tpl.drawables, d)
			tpl.parts = append(tpl.parts, assignPartIDs(prop, d))
		}
		if len(tpl.drawables) == 0 {
			return nil, fmt.Errorf("scene: prop %d has no visible geometry", i)
		}
		templates[i] = tpl
	}

	for pi, sp := range settled {
		if sp.PropIndex < 0 || sp.PropIndex >= len(templates) {
			return nil, fmt.Errorf("scene: settled prop %d has invalid prop index %d", pi, sp.PropIndex)
		}
		tpl := templates[sp.PropIndex]
		nodeName := fmt.Sprintf("%s_%04d", prefix, pi)
		instNode := scene3d.NewNode(nodeName)
		instNode.SetPosition(math3d.Vec3{
			X: float32(sp.Pos[0]),
			Y: float32(sp.Pos[1]),
			Z: float32(sp.Pos[2]),
		})
		q := sp.Quat
		if q == ([4]float64{}) {
			q = [4]float64{0, 0, 0, 1}
		}
		instNode.SetRotation(math3d.Quat{
			X: float32(q[0]),
			Y: float32(q[1]),
			Z: float32(q[2]),
			W: float32(q[3]),
		})
		s := float32(sp.Scale)
		if s == 0 {
			s = 1
		}
		instNode.SetScale(math3d.Vec3{X: s, Y: s, Z: s})
		if err := root.AddChild(instNode); err != nil {
			return nil, err
		}
		merged.Objects[nodeName] = instNode

		nodeMap := map[*scene3d.Node]*scene3d.Node{}
		scenescatter.CloneSceneLayersInto(tpl.sc.Built, instNode, nodeMap)
		for di, d := range tpl.drawables {
			cloned := nodeMap[d.Node]
			if cloned == nil {
				continue
			}
			merged.Drawables = append(merged.Drawables, &scenemodel.Drawable{
				Node:            cloned,
				Object:          nodeName,
				Parts:           tpl.parts[di],
				Shadow:          d.Shadow,
				VisibilityRange: d.VisibilityRange,
				ExtraCullMargin: d.ExtraCullMargin,
				SkipOcclusion:   d.SkipOcclusion,
			})
		}
	}

	merged.Meshes = int(nextMeshID - 1)
	merged.Materials = int(nextMatID - 1)
	if len(merged.Drawables) == 0 {
		return nil, fmt.Errorf("scene: %s produced no drawable geometry", prefix)
	}
	return &sceneclothedit1.Scene{Path: name + "." + prefix + ".glb", Built: merged, MaterialNames: matNames}, nil
}

func validateSettleOptions(opts *SettleOptions, propCount int) error {
	if opts.Count < 0 {
		return fmt.Errorf("scene: settle count must be >= 0, got %d", opts.Count)
	}
	if opts.Steps < 0 {
		return fmt.Errorf("scene: settle steps must be >= 0, got %d", opts.Steps)
	}
	if math.IsNaN(opts.DropHeight) || math.IsInf(opts.DropHeight, 0) || opts.DropHeight < 0 {
		return fmt.Errorf("scene: settle drop-height must be finite and >= 0, got %v", opts.DropHeight)
	}
	if math.IsNaN(opts.Spread) || math.IsInf(opts.Spread, 0) || opts.Spread < 0 {
		return fmt.Errorf("scene: settle spread must be finite and >= 0, got %v", opts.Spread)
	}
	if opts.ScaleMin != 0 || opts.ScaleMax != 0 {
		if math.IsNaN(opts.ScaleMin) || math.IsInf(opts.ScaleMin, 0) ||
			math.IsNaN(opts.ScaleMax) || math.IsInf(opts.ScaleMax, 0) ||
			opts.ScaleMin <= 0 || opts.ScaleMin > opts.ScaleMax {
			return fmt.Errorf("scene: settle scale range must satisfy 0 < min <= max, got [%v, %v]", opts.ScaleMin, opts.ScaleMax)
		}
	}
	if math.IsNaN(opts.Gravity) || math.IsInf(opts.Gravity, 0) || opts.Gravity < 0 {
		return fmt.Errorf("scene: settle gravity must be finite and >= 0, got %v", opts.Gravity)
	}
	if math.IsNaN(opts.Friction) || math.IsInf(opts.Friction, 0) || opts.Friction < 0 {
		return fmt.Errorf("scene: settle friction must be finite and >= 0, got %v", opts.Friction)
	}
	if math.IsNaN(opts.Restitution) || math.IsInf(opts.Restitution, 0) || opts.Restitution < 0 || opts.Restitution > 1 {
		return fmt.Errorf("scene: settle restitution must be in [0, 1], got %v", opts.Restitution)
	}
	if len(opts.Weights) > 0 {
		if len(opts.Weights) != propCount {
			return fmt.Errorf("scene: settle weights length (%d) must match prop count (%d)", len(opts.Weights), propCount)
		}
		var sum float64
		for i, w := range opts.Weights {
			if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 {
				return fmt.Errorf("scene: settle weight[%d] must be finite and >= 0, got %v", i, w)
			}
			sum += w
		}
		if sum <= 0 {
			return errors.New("scene: settle weights must have positive sum")
		}
	}
	return nil
}

func fitPropShape(sc *sceneclothedit1.Scene) (propShape, error) {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var verts [][3]float64
	for _, wm := range sceneclothedit3.WorldMeshes(sc) {
		for _, v := range wm.Verts {
			verts = append(verts, v)
			for a := range 3 {
				if v[a] < lo[a] {
					lo[a] = v[a]
				}
				if v[a] > hi[a] {
					hi[a] = v[a]
				}
			}
		}
	}
	if len(verts) == 0 {
		return propShape{}, errors.New("no visible geometry")
	}
	center := [3]float64{
		0.5 * (lo[0] + hi[0]),
		0.5 * (lo[1] + hi[1]),
		0.5 * (lo[2] + hi[2]),
	}
	he := [3]float64{
		math.Max(0.5*(hi[0]-lo[0]), 1e-4),
		math.Max(0.5*(hi[1]-lo[1]), 1e-4),
		math.Max(0.5*(hi[2]-lo[2]), 1e-4),
	}
	var maxR2 float64
	for _, v := range verts {
		d := scenecore3.Sub3(v, center)
		r2 := scenecore3.Dot3(d, d)
		if r2 > maxR2 {
			maxR2 = r2
		}
	}
	rad := math.Sqrt(maxR2)
	minRad := math.Max(he[0], math.Max(he[1], he[2]))
	if rad < minRad {
		rad = minRad
	}
	return propShape{
		localCenter: center,
		halfExtents: he,
		radius:      rad,
	}, nil
}

func buildGroundCollider(sc *sceneclothedit1.Scene) (*groundCollider, error) {
	var tris [][3][3]float64
	var normals [][3]float64
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, wm := range sceneclothedit3.WorldMeshes(sc) {
		for _, t := range wm.Tris {
			if int(t[0]) < 0 || int(t[0]) >= len(wm.Verts) ||
				int(t[1]) < 0 || int(t[1]) >= len(wm.Verts) ||
				int(t[2]) < 0 || int(t[2]) >= len(wm.Verts) {
				continue
			}
			a, b, c := wm.Verts[t[0]], wm.Verts[t[1]], wm.Verts[t[2]]
			cr := scenecore3.Cross3(scenecore3.Sub3(b, a), scenecore3.Sub3(c, a))
			l := scenesculpt.Norm3(cr)
			if l <= 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
				continue
			}
			tris = append(tris, [3][3]float64{a, b, c})
			normals = append(normals, scenesculpt.Scale3(cr, 1/l))
			for _, v := range [3][3]float64{a, b, c} {
				for ax := range 3 {
					if v[ax] < lo[ax] {
						lo[ax] = v[ax]
					}
					if v[ax] > hi[ax] {
						hi[ax] = v[ax]
					}
				}
			}
		}
	}
	if len(tris) == 0 {
		return nil, errors.New("scene: ground has no visible geometry")
	}
	return &groundCollider{
		bvh:        scenecore8.NewSurfaceBVH(tris),
		triNormals: normals,
		lo:         lo,
		hi:         hi,
	}, nil
}

// sampleHeight returns the highest ground Y at (x, z), falling back to lo[1] if outside the mesh footprint.
func (gc *groundCollider) sampleHeight(x, z float64) float64 {
	startY := gc.hi[1] + 10.0
	o := [3]float64{x, startY, z}
	d := [3]float64{0, -1, 0}
	bestT := math.Inf(1)
	gc.bvh.Walk(o, d, 0, math.Inf(1), func(ti int32) bool {
		if t, ok := scenecore6.RayTri(o, d, &gc.bvh.Tris[ti]); ok && t > 0 && t < bestT {
			bestT = t
		}
		return true
	})
	if math.IsInf(bestT, 1) {
		return gc.lo[1]
	}
	return startY - bestT
}

// queryCorner tests a single world-space support corner against the ground surfaceBVH within skin clearance.
// Returns (contactPoint, outwardNormal, penetrationDepth, hit).
func (gc *groundCollider) queryCorner(corner [3]float64, bodyY, bodyRadius, skin float64) ([3]float64, [3]float64, float64, bool) {
	// 1. Vertical column raycast from above the body to catch thin-surface penetration cleanly.
	startY := math.Max(bodyY+bodyRadius*2.0, corner[1]+bodyRadius)
	o := [3]float64{corner[0], startY, corner[2]}
	d := [3]float64{0, -1, 0}
	maxT := startY - corner[1] + bodyRadius*2.0

	bestUpT := math.Inf(1)
	var bestUpTri int32 = -1
	bestAnyT := math.Inf(1)
	var bestAnyTri int32 = -1

	gc.bvh.Walk(o, d, 0, maxT, func(ti int32) bool {
		t, ok := scenecore6.RayTri(o, d, &gc.bvh.Tris[ti])
		if !ok || t < 0 || t > maxT {
			return true
		}
		ny := gc.triNormals[ti][1]
		if ny > 0.05 && t < bestUpT {
			bestUpT = t
			bestUpTri = ti
		}
		if math.Abs(ny) > 0.05 && t < bestAnyT {
			bestAnyT = t
			bestAnyTri = ti
		}
		return true
	})

	hitTri := bestUpTri
	hitT := bestUpT
	flip := false
	if hitTri < 0 && bestAnyTri >= 0 {
		hitTri = bestAnyTri
		hitT = bestAnyT
		flip = gc.triNormals[hitTri][1] < 0
	}

	if hitTri >= 0 {
		hitY := startY - hitT
		n := gc.triNormals[hitTri]
		if flip {
			n = scenesculpt.Scale3(n, -1)
		}
		depth := (hitY - corner[1]) * n[1]
		if depth > -skin && depth < bodyRadius*4.0 {
			pen := math.Max(0, depth)
			contactPt := scenecore1.Add3(corner, scenesculpt.Scale3(n, depth))
			return contactPt, n, pen, true
		}
	}

	// 2. Closest triangle query handles steep cliffs/walls where vertical rays miss.
	ti, dist := gc.bvh.Closest(corner, nil)
	if ti >= 0 && dist < bodyRadius*0.5 {
		tri := &gc.bvh.Tris[ti]
		q, _, _ := scenecore4.ClosestPointOnTri(corner, tri[0], tri[1], tri[2])
		n := gc.triNormals[ti]
		signed := scenecore3.Dot3(scenecore3.Sub3(corner, q), n)
		if signed < skin && -signed < bodyRadius*0.5 {
			return q, n, math.Max(0, -signed), true
		}
	}
	return [3]float64{}, [3]float64{}, 0, false
}

type groundContact struct {
	bodyIdx int
	pt      [3]float64
	n       [3]float64
	depth   float64
	accJ    float64
}

type pairContact struct {
	idxA, idxB int
	pt         [3]float64
	n          [3]float64
	depth      float64
	accJ       float64
}

func collectGroundContacts(bodyIdx int, b *settleBody, gc *groundCollider, skin float64, out []groundContact) []groundContact {
	he := b.halfExtents
	for sx := -1.0; sx <= 1.0; sx += 2.0 {
		for sy := -1.0; sy <= 1.0; sy += 2.0 {
			for sz := -1.0; sz <= 1.0; sz += 2.0 {
				local := [3]float64{sx * he[0], sy * he[1], sz * he[2]}
				c := scenecore1.Add3(b.pos, scenescatter.QuatRotateVec(b.quat, local))
				if gc == nil {
					if c[1] < skin {
						out = append(out, groundContact{
							bodyIdx: bodyIdx,
							pt:      [3]float64{c[0], 0, c[2]},
							n:       [3]float64{0, 1, 0},
							depth:   math.Max(0, -c[1]),
						})
						b.inContact = true
					}
				} else if pt, n, depth, hit := gc.queryCorner(c, b.pos[1], b.radius, skin); hit {
					out = append(out, groundContact{
						bodyIdx: bodyIdx,
						pt:      pt,
						n:       n,
						depth:   depth,
					})
					b.inContact = true
				}
			}
		}
	}
	return out
}

func solveGroundContact(ct *groundContact, b *settleBody, friction, restitution float64, applyRestitution bool) {
	r := scenecore3.Sub3(ct.pt, b.pos)
	vc := scenecore1.Add3(b.vel, scenecore3.Cross3(b.angVel, r))
	vn := scenecore3.Dot3(vc, ct.n)

	bias := 0.0
	if ct.depth > 1e-3 {
		bias = math.Min((ct.depth-1e-3)*6.0, 1.2)
	}
	e := 0.0
	if applyRestitution && vn < -0.5 {
		e = restitution
	}

	rn := scenecore3.Cross3(r, ct.n)
	kN := b.invMass + scenecore3.Dot3(scenecore3.Cross3(applyInvInertiaWorld(b, rn), r), ct.n)
	if kN <= 1e-12 {
		return
	}
	dj := (-(1+e)*vn + bias) / kN
	newJ := ct.accJ + dj
	if newJ < 0 {
		newJ = 0
	}
	dj = newJ - ct.accJ
	ct.accJ = newJ
	if dj != 0 {
		impN := scenesculpt.Scale3(ct.n, dj)
		b.vel = scenecore1.Add3(b.vel, scenesculpt.Scale3(impN, b.invMass))
		b.angVel = scenecore1.Add3(b.angVel, applyInvInertiaWorld(b, scenecore3.Cross3(r, impN)))
	}

	// Coulomb tangential friction.
	if friction > 0 && ct.accJ > 0 {
		vc = scenecore1.Add3(b.vel, scenecore3.Cross3(b.angVel, r))
		vt := scenecore3.Sub3(vc, scenesculpt.Scale3(ct.n, scenecore3.Dot3(vc, ct.n)))
		vtLen := scenesculpt.Norm3(vt)
		if vtLen > 1e-8 {
			tDir := scenesculpt.Scale3(vt, 1/vtLen)
			rt := scenecore3.Cross3(r, tDir)
			kT := b.invMass + scenecore3.Dot3(scenecore3.Cross3(applyInvInertiaWorld(b, rt), r), tDir)
			if kT > 1e-12 {
				jt := -vtLen / kT
				maxF := friction * ct.accJ
				if jt < -maxF {
					jt = -maxF
				} else if jt > maxF {
					jt = maxF
				}
				impT := scenesculpt.Scale3(tDir, jt)
				b.vel = scenecore1.Add3(b.vel, scenesculpt.Scale3(impT, b.invMass))
				b.angVel = scenecore1.Add3(b.angVel, applyInvInertiaWorld(b, scenecore3.Cross3(r, impT)))
			}
		}
	}
}

func applyGroundPositions(contacts []groundContact, bodies []settleBody) {
	if len(contacts) == 0 {
		return
	}
	type bodyPush struct {
		maxDepth float64
		sumN     [3]float64
	}
	pushes := make([]bodyPush, len(bodies))
	for _, ct := range contacts {
		if ct.depth <= 1e-4 {
			continue
		}
		bp := &pushes[ct.bodyIdx]
		if ct.depth > bp.maxDepth {
			bp.maxDepth = ct.depth
		}
		bp.sumN = scenecore1.Add3(bp.sumN, scenesculpt.Scale3(ct.n, ct.depth))
	}
	for i := range pushes {
		bp := &pushes[i]
		if bp.maxDepth <= 1e-4 {
			continue
		}
		l := scenesculpt.Norm3(bp.sumN)
		if l > 1e-9 {
			dir := scenesculpt.Scale3(bp.sumN, 1/l)
			bodies[i].pos = scenecore1.Add3(bodies[i].pos, scenesculpt.Scale3(dir, (bp.maxDepth-1e-4)*0.8))
		}
	}
}

func collectPairContact(idxA, idxB int, a, b *settleBody, skin float64, out []pairContact) []pairContact {
	d := scenecore3.Sub3(b.pos, a.pos)
	rSum := a.radius + b.radius + skin
	if scenecore3.Dot3(d, d) >= rSum*rSum {
		return out
	}

	n, depth, contactPt, hit := obbIntersect(a, b, skin)
	if !hit {
		return out
	}

	// Wake a sleeping body if the other body is moving significantly toward it.
	if a.sleeping && bodySpeed(b) > 0.1 {
		a.sleeping = false
		a.sleepTime = 0
	}
	if b.sleeping && bodySpeed(a) > 0.1 {
		b.sleeping = false
		b.sleepTime = 0
	}
	a.inContact = true
	b.inContact = true

	return append(out, pairContact{
		idxA:  idxA,
		idxB:  idxB,
		pt:    contactPt,
		n:     n,
		depth: math.Max(0, depth),
	})
}

func solvePairContact(pc *pairContact, a, b *settleBody, friction, restitution float64, applyRestitution bool) {
	invMassSum := a.invMass + b.invMass
	if invMassSum <= 1e-12 {
		return
	}

	rA := scenecore3.Sub3(pc.pt, a.pos)
	rB := scenecore3.Sub3(pc.pt, b.pos)
	vA := scenecore1.Add3(a.vel, scenecore3.Cross3(a.angVel, rA))
	vB := scenecore1.Add3(b.vel, scenecore3.Cross3(b.angVel, rB))
	vRel := scenecore3.Sub3(vB, vA)
	vn := scenecore3.Dot3(vRel, pc.n)

	e := 0.0
	if applyRestitution && vn < -0.5 {
		e = restitution
	}
	rnA := scenecore3.Cross3(rA, pc.n)
	rnB := scenecore3.Cross3(rB, pc.n)
	kN := invMassSum +
		scenecore3.Dot3(scenecore3.Cross3(applyInvInertiaWorld(a, rnA), rA), pc.n) +
		scenecore3.Dot3(scenecore3.Cross3(applyInvInertiaWorld(b, rnB), rB), pc.n)
	if kN <= 1e-12 {
		return
	}

	dj := -(1 + e) * vn / kN
	newJ := pc.accJ + dj
	if newJ < 0 {
		newJ = 0
	}
	dj = newJ - pc.accJ
	pc.accJ = newJ
	if dj != 0 {
		impN := scenesculpt.Scale3(pc.n, dj)
		a.vel = scenecore3.Sub3(a.vel, scenesculpt.Scale3(impN, a.invMass))
		a.angVel = scenecore3.Sub3(a.angVel, applyInvInertiaWorld(a, scenecore3.Cross3(rA, impN)))
		b.vel = scenecore1.Add3(b.vel, scenesculpt.Scale3(impN, b.invMass))
		b.angVel = scenecore1.Add3(b.angVel, applyInvInertiaWorld(b, scenecore3.Cross3(rB, impN)))
	}

	// Coulomb friction between bodies.
	if friction > 0 && pc.accJ > 0 {
		vA = scenecore1.Add3(a.vel, scenecore3.Cross3(a.angVel, rA))
		vB = scenecore1.Add3(b.vel, scenecore3.Cross3(b.angVel, rB))
		vRel = scenecore3.Sub3(vB, vA)
		vt := scenecore3.Sub3(vRel, scenesculpt.Scale3(pc.n, scenecore3.Dot3(vRel, pc.n)))
		vtLen := scenesculpt.Norm3(vt)
		if vtLen > 1e-8 {
			tDir := scenesculpt.Scale3(vt, 1/vtLen)
			rtA := scenecore3.Cross3(rA, tDir)
			rtB := scenecore3.Cross3(rB, tDir)
			kT := invMassSum +
				scenecore3.Dot3(scenecore3.Cross3(applyInvInertiaWorld(a, rtA), rA), tDir) +
				scenecore3.Dot3(scenecore3.Cross3(applyInvInertiaWorld(b, rtB), rB), tDir)
			if kT > 1e-12 {
				jt := -vtLen / kT
				maxF := friction * pc.accJ
				if jt < -maxF {
					jt = -maxF
				} else if jt > maxF {
					jt = maxF
				}
				impT := scenesculpt.Scale3(tDir, jt)
				a.vel = scenecore3.Sub3(a.vel, scenesculpt.Scale3(impT, a.invMass))
				a.angVel = scenecore3.Sub3(a.angVel, applyInvInertiaWorld(a, scenecore3.Cross3(rA, impT)))
				b.vel = scenecore1.Add3(b.vel, scenesculpt.Scale3(impT, b.invMass))
				b.angVel = scenecore1.Add3(b.angVel, applyInvInertiaWorld(b, scenecore3.Cross3(rB, impT)))
			}
		}
	}
}

// obbIntersect runs the 15-axis Separating Axis Theorem on two OBBs (within skin clearance) and returns
// the minimum penetration normal (from a to b), depth, approximate contact point, and whether they touch/overlap.
func obbIntersect(a, b *settleBody, skin float64) (normal [3]float64, depth float64, contactPt [3]float64, hit bool) {
	axesA := obbAxes(a.quat)
	axesB := obbAxes(b.quat)
	d := scenecore3.Sub3(b.pos, a.pos)

	bestDepth := math.Inf(1)
	var bestAxis [3]float64

	testAxis := func(axis [3]float64, edgeBias float64) bool {
		l := scenesculpt.Norm3(axis)
		if l < 1e-7 {
			return true
		}
		u := scenesculpt.Scale3(axis, 1/l)
		rA := a.halfExtents[0]*math.Abs(scenecore3.Dot3(axesA[0], u)) +
			a.halfExtents[1]*math.Abs(scenecore3.Dot3(axesA[1], u)) +
			a.halfExtents[2]*math.Abs(scenecore3.Dot3(axesA[2], u))
		rB := b.halfExtents[0]*math.Abs(scenecore3.Dot3(axesB[0], u)) +
			b.halfExtents[1]*math.Abs(scenecore3.Dot3(axesB[1], u)) +
			b.halfExtents[2]*math.Abs(scenecore3.Dot3(axesB[2], u))
		dist := math.Abs(scenecore3.Dot3(d, u))
		overlap := rA + rB - dist
		if overlap <= -skin {
			return false
		}
		if overlap*edgeBias < bestDepth {
			bestDepth = overlap
			bestAxis = u
		}
		return true
	}

	// 6 face axes.
	for i := range 3 {
		if !testAxis(axesA[i], 1.0) {
			return [3]float64{}, 0, [3]float64{}, false
		}
	}
	for i := range 3 {
		if !testAxis(axesB[i], 1.0) {
			return [3]float64{}, 0, [3]float64{}, false
		}
	}
	// 9 edge-cross-edge axes (slight preference for face axes on ties).
	for i := range 3 {
		for j := range 3 {
			if !testAxis(scenecore3.Cross3(axesA[i], axesB[j]), 1.02) {
				return [3]float64{}, 0, [3]float64{}, false
			}
		}
	}

	if math.IsInf(bestDepth, 1) {
		return [3]float64{}, 0, [3]float64{}, false
	}
	if scenecore3.Dot3(d, bestAxis) < 0 {
		bestAxis = scenesculpt.Scale3(bestAxis, -1)
	}

	suppA := obbSupport(a.pos, axesA, a.halfExtents, bestAxis)
	suppB := obbSupport(b.pos, axesB, b.halfExtents, scenesculpt.Scale3(bestAxis, -1))
	contactPt = scenesculpt.Scale3(scenecore1.Add3(suppA, suppB), 0.5)
	return bestAxis, bestDepth, contactPt, true
}

func obbAxes(q [4]float64) [3][3]float64 {
	return [3][3]float64{
		scenescatter.QuatRotateVec(q, [3]float64{1, 0, 0}),
		scenescatter.QuatRotateVec(q, [3]float64{0, 1, 0}),
		scenescatter.QuatRotateVec(q, [3]float64{0, 0, 1}),
	}
}

func obbSupport(center [3]float64, axes [3][3]float64, halfExtents [3]float64, dir [3]float64) [3]float64 {
	p := center
	for i := range 3 {
		proj := scenecore3.Dot3(axes[i], dir)
		if proj > 1e-3 {
			p = scenecore1.Add3(p, scenesculpt.Scale3(axes[i], halfExtents[i]))
		} else if proj < -1e-3 {
			p = scenecore3.Sub3(p, scenesculpt.Scale3(axes[i], halfExtents[i]))
		}
	}
	return p
}

func applyInvInertiaWorld(b *settleBody, v [3]float64) [3]float64 {
	qConj := [4]float64{-b.quat[0], -b.quat[1], -b.quat[2], b.quat[3]}
	local := scenescatter.QuatRotateVec(qConj, v)
	scaled := [3]float64{
		local[0] * b.invILocal[0],
		local[1] * b.invILocal[1],
		local[2] * b.invILocal[2],
	}
	return scenescatter.QuatRotateVec(b.quat, scaled)
}

func integrateQuat(q [4]float64, angVel [3]float64, dt float64) [4]float64 {
	omega := [4]float64{angVel[0], angVel[1], angVel[2], 0}
	dq := scenecore3.QuatMul(omega, q)
	next := [4]float64{
		q[0] + 0.5*dt*dq[0],
		q[1] + 0.5*dt*dq[1],
		q[2] + 0.5*dt*dq[2],
		q[3] + 0.5*dt*dq[3],
	}
	return scenescatter.QuatNormalize(next)
}

func bodySpeed(b *settleBody) float64 {
	lin := scenesculpt.Norm3(b.vel)
	ang := scenesculpt.Norm3(b.angVel) * b.radius
	if ang > lin {
		return ang
	}
	return lin
}

// randomUnitQuat generates a uniform random SO(3) unit quaternion (Shoemake's method).
func randomUnitQuat(rng *rand.Rand) [4]float64 {
	u1 := rng.Float64()
	u2 := rng.Float64() * 2 * math.Pi
	u3 := rng.Float64() * 2 * math.Pi
	s1 := math.Sqrt(1 - u1)
	s2 := math.Sqrt(u1)
	return scenescatter.QuatNormalize([4]float64{
		s1 * math.Sin(u2),
		s1 * math.Cos(u2),
		s2 * math.Sin(u3),
		s2 * math.Cos(u3),
	})
}
