package authormorph

import (
	"errors"
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// SoftBodyGroundMode selects the ground plane particles collide with.
type SoftBodyGroundMode string

const (
	// SoftBodyGroundAuto puts the plane at the lowest goal position over the bake, so the goal never sits below it.
	SoftBodyGroundAuto SoftBodyGroundMode = "auto"
	// SoftBodyGroundNone disables ground collision.
	SoftBodyGroundNone SoftBodyGroundMode = "none"
	// SoftBodyGroundFixed puts the plane at GroundY.
	SoftBodyGroundFixed SoftBodyGroundMode = "fixed"
)

const (
	DefaultSoftBodyFPS          = 24
	DefaultSoftBodyStaticFrames = 48
	DefaultSoftBodySubsteps     = 8
	MaxSoftBodySubsteps         = 64
	MaxSoftBodyFriction         = 50
	MaxSoftBodyMass             = 1e4

	// Spring constants in N/m that a stiffness of 1 maps to, and damping rates in 1/s that a damping of 1 maps to. Blender's soft body sliders are unitless 0..1 values too; these scales put a 0.5 setting on a 1 kg point in the 2-5 Hz wobble of game jelly.
	softBodyEdgeK        = 2000.0
	softBodyGoalK        = 1000.0
	softBodyEdgeDampRate = 40.0
	softBodyGoalDampRate = 40.0
	// softBodyPinnedGoal is the goal weight from which a point follows its goal exactly, as Blender does at goal 1.
	softBodyPinnedGoal = 1 - 1e-9
	// softBodyHeldGoal is the goal weight times stiffness, per mass, below which the goal does not hold a closed mesh up: at 0.01 a ball dropped from 1 m folds flat, at 0.05 it keeps 97% of its volume.
	softBodyHeldGoal = 0.05
	// softBodyFallShare is the largest share of its thickness that a body holding its own shape may fall from rest in one solver step. The ground takes about twice that off it each step, so one that falls further goes flat faster than its volume brings it back.
	softBodyFallShare = 1.0 / 48
)

// SoftBodyOptions configures BakeSoftBody. Start from DefaultSoftBodyOptions; every field is used as given.
type SoftBodyOptions struct {
	// Name is the base name of the baked asset.
	Name string
	// MeshFileName is the .glb file named in VAT metadata.
	MeshFileName string
	// Format is morph (glTF morph targets plus a weights clip) or vat (a bundle of position and normal textures with JSON metadata).
	Format ClothBakeFormat
	// Clip names the embedded clip the goal follows; empty takes the only clip, fails when there are several, and keeps a static goal when the input has none.
	Clip string
	// Frames is the captured frame count; 0 covers the clip, or DefaultSoftBodyStaticFrames for a static input.
	Frames int
	FPS    int
	// Substeps is the number of solver steps per frame. A closed mesh that holds its own shape takes more, up to MaxSoftBodySubsteps, when it is so thin that it would fall flat within one.
	Substeps int

	// Goal is the uniform goal weight when neither GoalVColor nor GoalGradient is set.
	Goal float64
	// GoalMin and GoalMax map painted or gradient weights from 0..1 into goal weights, like Blender's goal minimum and maximum.
	GoalMin, GoalMax float64
	// GoalStiffness and GoalDamping are the goal spring's strength and its damping toward the goal's velocity, in 0..1.
	GoalStiffness, GoalDamping float64
	// GoalVColor reads goal weights from one COLOR_0 channel: r, g, b or a.
	GoalVColor string
	// GoalGradient derives goal weights from height along an axis: x, y or z, with an optional sign; +y weighs the top 1 and the bottom 0, -y the reverse.
	GoalGradient string

	// Mass is each point's mass in kg.
	Mass float64
	// Friction is Blender's media friction: velocity drag in 1/s.
	Friction float64
	// Pull and Push are edge spring stiffness when stretched and when compressed, Bending the stiffness of springs across neighbouring triangles, all in 0..1.
	Pull, Push, Bending float64
	// Damping damps the relative velocity along edge springs, in 0..1.
	Damping float64
	// Gravity is the vertical acceleration in m/s^2 (negative is down).
	Gravity float64

	GroundMode SoftBodyGroundMode
	GroundY    float64
	// GroundFriction removes this fraction of a contact point's sliding per substep, in 0..1.
	GroundFriction float64

	// Drop lifts the goal by this many metres at frame 0 and lets it fall under Gravity until it reaches its original height.
	Drop float64
	// Impulse is an initial velocity in m/s given to every free point.
	Impulse [3]float64
	// Fields are force fields acting on every free point, divided by Mass.
	Fields []scenesculpt.ForceField

	VATMaxWidth int
}

// DefaultSoftBodyOptions returns Blender-like soft body settings for a 24 fps morph bake.
func DefaultSoftBodyOptions() SoftBodyOptions {
	return SoftBodyOptions{
		Format:         ClothBakeFormatMorph,
		FPS:            DefaultSoftBodyFPS,
		Substeps:       DefaultSoftBodySubsteps,
		Goal:           0.7,
		GoalMin:        0,
		GoalMax:        1,
		GoalStiffness:  0.5,
		GoalDamping:    0.2,
		Mass:           1,
		Friction:       0.5,
		Pull:           0.5,
		Push:           0.5,
		Bending:        0.5,
		Damping:        0.5,
		Gravity:        -9.81,
		GroundMode:     SoftBodyGroundAuto,
		GroundFriction: 0.5,
		VATMaxWidth:    DefaultClothBakeVATMaxWidth,
	}
}

// SoftBodyStats summarizes a soft body bake.
type SoftBodyStats struct {
	Format          string `json:"format"`
	Clip            string `json:"clip,omitempty"`
	Goal            string `json:"goal"`
	Vertices        int    `json:"vertices"`
	Particles       int    `json:"particles"`
	PinnedParticles int    `json:"pinnedParticles"`
	Triangles       int    `json:"triangles"`
	EdgeSprings     int    `json:"edgeSprings"`
	BendingSprings  int    `json:"bendingSprings"`
	// RestVolume and FinalVolume are what the closed pieces of the mesh enclose at rest and in the last frame, in cubic metres; both are 0 without one.
	RestVolume       float64    `json:"restVolume,omitempty"`
	FinalVolume      float64    `json:"finalVolume,omitempty"`
	Frames           int        `json:"frames"`
	FPS              int        `json:"fps"`
	Substeps         int        `json:"substeps"`
	GroundY          *float64   `json:"groundY,omitempty"`
	MorphTargets     int        `json:"morphTargets,omitempty"`
	MinGoalWeight    float64    `json:"minGoalWeight"`
	MaxGoalWeight    float64    `json:"maxGoalWeight"`
	MaxGoalDeviation float64    `json:"maxGoalDeviation"`
	MaxSpeed         float64    `json:"maxSpeed"`
	FinalSpeed       float64    `json:"finalSpeed"`
	BoundsMin        [3]float64 `json:"boundsMin"`
	BoundsMax        [3]float64 `json:"boundsMax"`
}

// SoftBodyResult holds a soft body bake: a morph GLB, or a VAT bundle.
type SoftBodyResult struct {
	GLB           []byte
	PositionImage image.Image
	NormalImage   image.Image
	VATMetadata   *ClothBakeVATMetadata
	Stats         SoftBodyStats
}

var softBodyExport = clothBakeExport{label: "softbody"}

// BakeSoftBody simulates the visible meshes in built as a Blender-style soft body: a mass-spring network on the mesh edges plus bending springs, each point pulled toward its goal (the input's pose, following its clip) by a goal spring, with media friction, gravity and ground contact. It reuses the cloth bake's mesh welding, constraint graph, constraint projection and morph and VAT export; what differs is the goal pinning, asymmetric pull and push, mass and spring damping that make a closed mesh jiggle around its shape instead of draping. A closed mesh without a goal, or with one too weak to hold it, is solid: it keeps its volume and pulls back to its shape, so jelly lands and bounces rather than folding up.
func BakeSoftBody(built *scenemodel.Built, opts SoftBodyOptions) (*SoftBodyResult, error) {
	if built == nil {
		return nil, errors.New("softbody: nil built scene")
	}
	if err := validateSoftBodyOptions(opts); err != nil {
		return nil, err
	}
	poser, err := sceneclothproxy.NewClipPoser(built, strings.TrimSpace(opts.Clip))
	if err != nil {
		return nil, fmt.Errorf("softbody: %w", err)
	}
	if poser != nil {
		defer poser.Restore()
		poser.Restore()
	}
	meshData, err := extractClothBakeMesh(built)
	if err != nil {
		return nil, err
	}

	fps := opts.FPS
	frames := opts.Frames
	if frames == 0 {
		frames = DefaultSoftBodyStaticFrames
		if poser != nil {
			frames = min(max(int(math.Round(poser.Duration*float64(fps)))+1, MinClothBakeFrames), MaxClothBakeFrames)
		}
	}

	weights, goalLabel, err := softBodyGoalWeights(meshData, opts)
	if err != nil {
		return nil, err
	}
	nP := len(meshData.particleRest)
	invMass := make([]float64, nP)
	pinned := 0
	minW, maxW := math.Inf(1), math.Inf(-1)
	for i, w := range weights {
		minW, maxW = min(minW, w), max(maxW, w)
		if w >= softBodyPinnedGoal {
			pinned++
			continue
		}
		invMass[i] = 1 / opts.Mass
	}

	goalFrame := softBodyGoalSampler(meshData, poser, fps, opts.Drop, opts.Gravity)

	groundOn := opts.GroundMode != SoftBodyGroundNone
	groundY := opts.GroundY
	if opts.GroundMode == SoftBodyGroundAuto {
		groundY = math.Inf(1)
		if poser == nil {
			for _, p := range meshData.particleRest {
				groundY = min(groundY, p[1])
			}
		} else {
			for fi := range frames {
				for _, p := range goalFrame(fi) {
					groundY = min(groundY, p[1])
				}
			}
		}
	}

	constraints := buildClothBakeConstraints(meshData.particleRest, meshData.particleTris)
	edgeCount := 0
	for _, c := range constraints {
		if !c.isBending {
			edgeCount++
		}
	}

	// Without a goal, or with too weak a one, nothing but springs along its skin would hold a closed mesh up, so its volume and shape are held too.
	volumes := softBodyVolumes(meshData.particleRest, meshData.particleTris)
	var held []*softBodyVolume
	var shapes []*softBodyShape
	for _, v := range volumes {
		goal := 0.0
		for _, i := range v.parts {
			goal = max(goal, weights[i])
		}
		if goal*opts.GoalStiffness < softBodyHeldGoal*opts.Mass {
			held = append(held, v)
			shapes = append(shapes, newSoftBodyShape(meshData.particleRest, v.parts, v.tris))
		}
	}

	pos := make([][3]float64, nP)
	prev := make([][3]float64, nP)
	vel := make([][3]float64, nP)
	goalNow := make([][3]float64, nP)
	goalVel := make([][3]float64, nP)

	g0 := goalFrame(0)
	g1 := g0
	if frames > 1 {
		g1 = goalFrame(1)
	}
	copy(pos, g0)
	for i := range nP {
		for c := range 3 {
			goalVel[i][c] = (g1[i][c] - g0[i][c]) * float64(fps)
		}
		vel[i] = goalVel[i]
		if invMass[i] > 0 {
			for c := range 3 {
				vel[i][c] += opts.Impulse[c]
			}
		}
	}

	substeps := opts.Substeps
	for _, v := range held {
		need := math.Sqrt(math.Abs(opts.Gravity)/(softBodyFallShare*v.thickness)) / float64(fps)
		substeps = max(substeps, int(math.Ceil(min(need, MaxSoftBodySubsteps))))
	}
	h := 1 / (float64(fps) * float64(substeps))
	drag := math.Exp(-opts.Friction * h)
	h2 := h * h
	edgeDamp := min(1, opts.Damping*softBodyEdgeDampRate*h)
	alphaFor := func(stiff float64) float64 {
		return 1 / (stiff * softBodyEdgeK * h2)
	}
	pullAlpha, pushAlpha, bendAlpha := alphaFor(opts.Pull), alphaFor(opts.Push), alphaFor(opts.Bending)
	// The inside of a solid resists being pressed together as its skin does, and more in one under 1 m, which would otherwise sink into a puddle under its own weight: springs of one strength give by the same length at any size.
	for i, s := range shapes {
		s.share = 1 / (1 + pushAlpha*opts.Mass*min(1, held[i].size))
	}

	substep := func(gA, gB [][3]float64, frac, t float64) {
		for i := range nP {
			if frac == 1 {
				goalNow[i] = gB[i]
			} else {
				for c := range 3 {
					goalNow[i][c] = gA[i][c] + (gB[i][c]-gA[i][c])*frac
				}
			}
			prev[i] = pos[i]
			if invMass[i] == 0 {
				pos[i] = goalNow[i]
				continue
			}
			vel[i][1] += opts.Gravity * h
			if len(opts.Fields) > 0 {
				f := scenesculpt.ForceFieldsAt(opts.Fields, pos[i], vel[i], t)
				for c := range 3 {
					vel[i][c] += f[c] / opts.Mass * h
				}
			}
			for c := range 3 {
				vel[i][c] *= drag
				pos[i][c] += vel[i][c] * h
			}
		}

		for _, c := range constraints {
			alpha := bendAlpha
			if !c.isBending {
				alpha = pushAlpha
				if dist3(pos[c.a], pos[c.b]) > c.restLength {
					alpha = pullAlpha
				}
			}
			if !math.IsInf(alpha, 1) {
				projectClothBakeConstraint(pos, invMass, c, 1, alpha)
			}
		}

		for _, s := range shapes {
			s.project(pos, invMass)
		}
		for _, v := range held {
			v.project(pos, invMass)
		}

		for i := range nP {
			w := invMass[i]
			k := opts.GoalStiffness * weights[i] * softBodyGoalK
			if w == 0 || k <= 0 {
				continue
			}
			f := w / (w + 1/(k*h2))
			for c := range 3 {
				pos[i][c] += (goalNow[i][c] - pos[i][c]) * f
			}
		}

		if groundOn {
			for i := range nP {
				if invMass[i] == 0 || pos[i][1] >= groundY {
					continue
				}
				pos[i][1] = groundY
				pos[i][0] -= (pos[i][0] - prev[i][0]) * opts.GroundFriction
				pos[i][2] -= (pos[i][2] - prev[i][2]) * opts.GroundFriction
			}
		}

		for i := range nP {
			if invMass[i] == 0 {
				vel[i] = goalVel[i]
				continue
			}
			for c := range 3 {
				vel[i][c] = (pos[i][c] - prev[i][c]) / h
			}
		}

		if edgeDamp > 0 {
			for _, c := range constraints {
				if c.isBending {
					continue
				}
				wa, wb := invMass[c.a], invMass[c.b]
				if wa+wb == 0 {
					continue
				}
				d := [3]float64{pos[c.b][0] - pos[c.a][0], pos[c.b][1] - pos[c.a][1], pos[c.b][2] - pos[c.a][2]}
				l := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
				if l <= 1e-12 {
					continue
				}
				dv := 0.0
				for k := range 3 {
					d[k] /= l
					dv += (vel[c.b][k] - vel[c.a][k]) * d[k]
				}
				corr := dv * edgeDamp / (wa + wb)
				for k := range 3 {
					vel[c.a][k] += d[k] * corr * wa
					vel[c.b][k] -= d[k] * corr * wb
				}
			}
		}

		if opts.GoalDamping > 0 {
			for i := range nP {
				if invMass[i] == 0 {
					continue
				}
				f := min(1, opts.GoalDamping*weights[i]*softBodyGoalDampRate*h)
				for c := range 3 {
					vel[i][c] += (goalVel[i][c] - vel[i][c]) * f
				}
			}
		}
	}

	captured := make([][][3]float64, frames)
	maxDev, maxSpeed := 0.0, 0.0
	record := func(fi int, goal [][3]float64) {
		snap := make([][3]float64, nP)
		copy(snap, pos)
		captured[fi] = snap
		for i := range nP {
			maxDev = max(maxDev, dist3(pos[i], goal[i]))
			maxSpeed = max(maxSpeed, math.Sqrt(vel[i][0]*vel[i][0]+vel[i][1]*vel[i][1]+vel[i][2]*vel[i][2]))
		}
	}
	record(0, g0)
	gA := g0
	for fi := 1; fi < frames; fi++ {
		gB := goalFrame(fi)
		for i := range nP {
			for c := range 3 {
				goalVel[i][c] = (gB[i][c] - gA[i][c]) * float64(fps)
			}
		}
		for s := range substeps {
			substep(gA, gB, float64(s+1)/float64(substeps), (float64(fi-1)+float64(s)/float64(substeps))/float64(fps))
		}
		record(fi, gB)
		gA = gB
	}
	finalSpeed := 0.0
	for i := range nP {
		finalSpeed = max(finalSpeed, math.Sqrt(vel[i][0]*vel[i][0]+vel[i][1]*vel[i][1]+vel[i][2]*vel[i][2]))
	}

	bmin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bmax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, fr := range captured {
		for _, p := range fr {
			if math.IsNaN(p[0]) || math.IsNaN(p[1]) || math.IsNaN(p[2]) {
				return nil, errors.New("softbody: simulation diverged")
			}
			for c := range 3 {
				bmin[c] = min(bmin[c], p[c])
				bmax[c] = max(bmax[c], p[c])
			}
		}
	}

	stats := SoftBodyStats{
		Format:           string(opts.Format),
		Goal:             goalLabel,
		Vertices:         meshData.totalVerts,
		Particles:        nP,
		PinnedParticles:  pinned,
		Triangles:        len(meshData.particleTris),
		EdgeSprings:      edgeCount,
		BendingSprings:   len(constraints) - edgeCount,
		Frames:           frames,
		FPS:              fps,
		Substeps:         substeps,
		MinGoalWeight:    roundCloth6(minW),
		MaxGoalWeight:    roundCloth6(maxW),
		MaxGoalDeviation: roundCloth6(maxDev),
		MaxSpeed:         roundCloth6(maxSpeed),
		FinalSpeed:       roundCloth6(finalSpeed),
		BoundsMin:        [3]float64{roundCloth6(bmin[0]), roundCloth6(bmin[1]), roundCloth6(bmin[2])},
		BoundsMax:        [3]float64{roundCloth6(bmax[0]), roundCloth6(bmax[1]), roundCloth6(bmax[2])},
	}
	if poser != nil {
		stats.Clip = poser.Name
	}
	for _, v := range volumes {
		stats.RestVolume += math.Abs(v.rest)
		stats.FinalVolume += v.volume(pos) * math.Copysign(1, v.rest)
	}
	if groundOn {
		y := roundCloth6(groundY)
		stats.GroundY = &y
	}

	restPos32, restNorm32, restNorm64 := expandClothBakeFrame(meshData, meshData.particleRest)
	framePos32 := make([][]math3d.Vec3, frames)
	frameNorm32 := make([][]math3d.Vec3, frames)
	frameVertPos := make([][][3]float64, frames)
	frameVertNorm := make([][][3]float64, frames)
	for fi, fp := range captured {
		p32, n32, n64 := expandClothBakeFrame(meshData, fp)
		framePos32[fi], frameNorm32[fi], frameVertNorm[fi] = p32, n32, n64
		vp := make([][3]float64, meshData.totalVerts)
		for v, pi := range meshData.vertToParticle {
			vp[v] = fp[pi]
		}
		frameVertPos[fi] = vp
	}

	if opts.Format == ClothBakeFormatVAT {
		name := strings.TrimSpace(opts.Name)
		if name == "" {
			name = "softbody"
		}
		meshFile := strings.TrimSpace(opts.MeshFileName)
		if meshFile == "" {
			meshFile = name + ".glb"
		}
		posImg, normImg, meta, glb, err := buildClothBakeVAT(meshData, restPos32, restNorm32, restNorm64, frameVertPos, frameVertNorm,
			clothBakeNormOpts{frames: frames, fps: fps, vatMaxWidth: opts.VATMaxWidth, meshFileName: meshFile}, softBodyExport)
		if err != nil {
			return nil, fmt.Errorf("softbody: export vat: %w", err)
		}
		return &SoftBodyResult{GLB: glb, PositionImage: posImg, NormalImage: normImg, VATMetadata: meta, Stats: stats}, nil
	}
	glb, err := buildClothBakeMorphGLB(meshData, restPos32, restNorm32, framePos32, frameNorm32, fps, nil, softBodyExport)
	if err != nil {
		return nil, fmt.Errorf("softbody: export morph glb: %w", err)
	}
	stats.MorphTargets = frames
	return &SoftBodyResult{GLB: glb, Stats: stats}, nil
}

func validateSoftBodyOptions(o SoftBodyOptions) error {
	if _, err := ParseClothBakeFormat(string(o.Format)); err != nil || o.Format == "" {
		return fmt.Errorf("softbody: format must be one of %s, got %q", strings.Join(ClothBakeFormats(), ", "), o.Format)
	}
	if o.Frames != 0 && (o.Frames < MinClothBakeFrames || o.Frames > MaxClothBakeFrames) {
		return fmt.Errorf("softbody: frames must be 0 or between %d and %d, got %d", MinClothBakeFrames, MaxClothBakeFrames, o.Frames)
	}
	if o.FPS < MinClothBakeFPS || o.FPS > MaxClothBakeFPS {
		return fmt.Errorf("softbody: fps must be between %d and %d, got %d", MinClothBakeFPS, MaxClothBakeFPS, o.FPS)
	}
	if o.Substeps < 1 || o.Substeps > MaxSoftBodySubsteps {
		return fmt.Errorf("softbody: substeps must be between 1 and %d, got %d", MaxSoftBodySubsteps, o.Substeps)
	}
	unit := []struct {
		name string
		v    float64
	}{
		{"goal", o.Goal}, {"goal-min", o.GoalMin}, {"goal-max", o.GoalMax},
		{"goal-stiffness", o.GoalStiffness}, {"goal-damping", o.GoalDamping},
		{"pull", o.Pull}, {"push", o.Push}, {"bending", o.Bending}, {"damping", o.Damping},
		{"ground-friction", o.GroundFriction},
	}
	for _, u := range unit {
		if math.IsNaN(u.v) || u.v < 0 || u.v > 1 {
			return fmt.Errorf("softbody: %s must be in [0, 1], got %v", u.name, u.v)
		}
	}
	if o.GoalMin > o.GoalMax {
		return fmt.Errorf("softbody: goal-min %v is above goal-max %v", o.GoalMin, o.GoalMax)
	}
	if o.GoalVColor != "" && o.GoalGradient != "" {
		return errors.New("softbody: goal weights come from a vertex-color channel or a gradient, not both")
	}
	if math.IsNaN(o.Mass) || o.Mass <= 0 || o.Mass > MaxSoftBodyMass {
		return fmt.Errorf("softbody: mass must be in (0, %g] kg, got %v", float64(MaxSoftBodyMass), o.Mass)
	}
	if math.IsNaN(o.Friction) || o.Friction < 0 || o.Friction > MaxSoftBodyFriction {
		return fmt.Errorf("softbody: friction must be in [0, %d], got %v", MaxSoftBodyFriction, o.Friction)
	}
	if math.IsNaN(o.Gravity) || math.IsInf(o.Gravity, 0) {
		return fmt.Errorf("softbody: invalid gravity %v", o.Gravity)
	}
	if math.IsNaN(o.Drop) || math.IsInf(o.Drop, 0) || o.Drop < 0 {
		return fmt.Errorf("softbody: drop must be finite and >= 0, got %v", o.Drop)
	}
	if o.Drop > 0 && o.Gravity >= 0 {
		return errors.New("softbody: drop needs a negative (downward) gravity")
	}
	for i, v := range o.Impulse {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("softbody: invalid impulse component %d: %v", i, v)
		}
	}
	switch o.GroundMode {
	case SoftBodyGroundAuto, SoftBodyGroundNone:
	case SoftBodyGroundFixed:
		if math.IsNaN(o.GroundY) || math.IsInf(o.GroundY, 0) {
			return fmt.Errorf("softbody: invalid ground height %v", o.GroundY)
		}
	default:
		return fmt.Errorf("softbody: unknown ground mode %q", o.GroundMode)
	}
	if err := scenesculpt.ValidateForceFields(o.Fields); err != nil {
		return fmt.Errorf("softbody: %w", err)
	}
	if o.VATMaxWidth < 1 || o.VATMaxWidth > 16384 {
		return fmt.Errorf("softbody: vat max width must be between 1 and 16384, got %d", o.VATMaxWidth)
	}
	return nil
}

// softBodyGoalWeights returns each particle's goal weight and a label for the source it came from.
func softBodyGoalWeights(m *clothBakeMesh, o SoftBodyOptions) ([]float64, string, error) {
	n := len(m.particleRest)
	raw := make([]float64, n)
	var label string
	switch {
	case o.GoalVColor != "":
		ch := strings.Index("rgba", strings.ToLower(o.GoalVColor))
		if len(o.GoalVColor) != 1 || ch < 0 {
			return nil, "", fmt.Errorf("softbody: goal vertex-color channel must be r, g, b or a, got %q", o.GoalVColor)
		}
		vals, ok := clothBakeParticleChannel(m, ch)
		if !ok {
			return nil, "", errors.New("softbody: goal weights from vertex colors need COLOR_0 on every mesh")
		}
		copy(raw, vals)
		label = "vcolor:" + strings.ToLower(o.GoalVColor)
	case o.GoalGradient != "":
		spec := strings.ToLower(strings.TrimSpace(o.GoalGradient))
		sign := 1.0
		switch {
		case strings.HasPrefix(spec, "-"):
			sign, spec = -1, spec[1:]
		case strings.HasPrefix(spec, "+"):
			spec = spec[1:]
		}
		axis := strings.Index("xyz", spec)
		if len(spec) != 1 || axis < 0 {
			return nil, "", fmt.Errorf("softbody: goal gradient must be x, y or z with an optional sign, got %q", o.GoalGradient)
		}
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, p := range m.particleRest {
			lo, hi = min(lo, p[axis]), max(hi, p[axis])
		}
		for i, p := range m.particleRest {
			t := 1.0
			if hi-lo > 1e-9 {
				t = (p[axis] - lo) / (hi - lo)
			}
			if sign < 0 {
				t = 1 - t
			}
			raw[i] = t
		}
		label = "gradient:+" + spec
		if sign < 0 {
			label = "gradient:-" + spec
		}
	default:
		w := make([]float64, n)
		for i := range w {
			w[i] = o.Goal
		}
		return w, "uniform", nil
	}
	w := make([]float64, n)
	for i, r := range raw {
		w[i] = o.GoalMin + Clamp01(r)*(o.GoalMax-o.GoalMin)
	}
	return w, label, nil
}

// clothBakeParticleChannel averages one COLOR_0 channel over the vertices welded into each particle; ok is false when a part has no vertex colors.
func clothBakeParticleChannel(m *clothBakeMesh, ch int) ([]float64, bool) {
	sum := make([]float64, len(m.particleRest))
	cnt := make([]int, len(m.particleRest))
	for _, ref := range m.parts {
		p := &ref.drawable.Parts[ref.partIndex]
		mesh := &p.Mesh
		n := ref.vertCount
		for v := range n {
			var c float64
			switch {
			case len(p.VertexColors) == n:
				c = float64([4]float32{p.VertexColors[v].X, p.VertexColors[v].Y, p.VertexColors[v].Z, p.VertexColors[v].W}[ch])
			case len(mesh.LinearColors) == n:
				c = float64([4]float32{mesh.LinearColors[v].X, mesh.LinearColors[v].Y, mesh.LinearColors[v].Z, mesh.LinearColors[v].W}[ch])
			case len(mesh.Colors) == n:
				c = float64(uint8(uint32(mesh.Colors[v])>>(24-8*ch))) / 255
			default:
				return nil, false
			}
			pi := m.vertToParticle[ref.baseVert+v]
			sum[pi] += Clamp01(c)
			cnt[pi]++
		}
	}
	for i := range sum {
		if cnt[i] > 0 {
			sum[i] /= float64(cnt[i])
		}
	}
	return sum, true
}

// softBodyGoalSampler returns the goal particle positions at a frame: the rest pose, or the clip posed at that frame's time, lifted by the falling drop offset.
func softBodyGoalSampler(m *clothBakeMesh, poser *sceneclothproxy.ClipPoser, fps int, drop, gravity float64) func(int) [][3]float64 {
	nP := len(m.particleRest)
	return func(fi int) [][3]float64 {
		t := float64(fi) / float64(fps)
		out := make([][3]float64, nP)
		if poser == nil {
			copy(out, m.particleRest)
		} else {
			poser.Pose(t)
			cnt := make([]int, nP)
			for _, ref := range m.parts {
				posed, world := ref.drawable.PosedMesh(ref.partIndex)
				for v, p := range posed.Positions[:min(len(posed.Positions), ref.vertCount)] {
					wp := world.TransformPoint(p)
					pi := m.vertToParticle[ref.baseVert+v]
					out[pi][0] += float64(wp.X)
					out[pi][1] += float64(wp.Y)
					out[pi][2] += float64(wp.Z)
					cnt[pi]++
				}
			}
			for i := range out {
				if cnt[i] > 0 {
					inv := 1 / float64(cnt[i])
					out[i] = [3]float64{out[i][0] * inv, out[i][1] * inv, out[i][2] * inv}
				}
			}
		}
		if drop > 0 {
			lift := max(0, drop+0.5*gravity*t*t)
			for i := range out {
				out[i][1] += lift
			}
		}
		return out
	}
}
