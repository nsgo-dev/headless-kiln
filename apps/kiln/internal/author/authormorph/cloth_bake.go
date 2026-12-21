package authormorph

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ClothBakeFormat selects the output asset representation for BakeClothCache.
type ClothBakeFormat string

const (
	// ClothBakeFormatMorph bakes cloth frames as glTF morph targets plus a sequential weights animation track.
	ClothBakeFormatMorph ClothBakeFormat = "morph"
	// ClothBakeFormatVAT bakes position-delta and normal Vertex Animation Texture PNGs plus shader decode metadata.
	ClothBakeFormatVAT ClothBakeFormat = "vat"
)

// ClothBakePinMode selects how pinned (zero inverse mass) vertices are determined.
type ClothBakePinMode string

const (
	// ClothBakePinAuto uses COLOR_0.R vertex-color weights when painted pins exist, otherwise falls back to top edge pinning.
	ClothBakePinAuto ClothBakePinMode = "auto"
	// ClothBakePinVColor reads per-vertex pin weights from COLOR_0.R (0 = pinned, 1 = free).
	ClothBakePinVColor ClothBakePinMode = "vcolor"
	// ClothBakePinTop pins vertices along the maximum-Y edge.
	ClothBakePinTop ClothBakePinMode = "top"
	// ClothBakePinBottom pins vertices along the minimum-Y edge.
	ClothBakePinBottom ClothBakePinMode = "bottom"
	// ClothBakePinLeft pins vertices along the minimum-X (or minimum-Z when thin in X) edge.
	ClothBakePinLeft ClothBakePinMode = "left"
	// ClothBakePinRight pins vertices along the maximum-X (or maximum-Z when thin in X) edge.
	ClothBakePinRight ClothBakePinMode = "right"
	// ClothBakePinCorners pins the four extreme bounding-box corners of the cloth sheet.
	ClothBakePinCorners ClothBakePinMode = "corners"
)

const (
	DefaultClothBakeFrames      = 24
	DefaultClothBakeFPS         = 24
	DefaultClothBakeWarmup      = 24
	DefaultClothBakeStiffness   = 0.9
	DefaultClothBakeDamping     = 0.04
	DefaultClothBakeGravity     = -9.81
	DefaultClothBakeTurbulence  = 0.3
	DefaultClothBakeVATMaxWidth = 4096

	MinClothBakeFrames    = 2
	MaxClothBakeFrames    = 600
	MinClothBakeFPS       = 1
	MaxClothBakeFPS       = 120
	MaxClothBakeWarmup    = 600
	MinClothBakeDamping   = 0.0
	MaxClothBakeDamping   = 0.99
	clothBakeSubsteps     = 4
	clothBakeSolverIters  = 6
	clothBakeAeroDrag     = 0.65
	clothBakeSkinDrag     = 0.12
	clothBakeArealDensity = 0.25
	clothBakeWeldEps      = 1e-5
	clothBakePosTexName   = "vat_pos.png"
	clothBakeNormTexName  = "vat_norm.png"
)

// DefaultClothBakeWind is the default wind velocity vector in m/s.
var DefaultClothBakeWind = [3]float64{2.0, 0.0, 0.0}

var clothBakeFormats = []ClothBakeFormat{
	ClothBakeFormatMorph,
	ClothBakeFormatVAT,
}

var clothBakePinModes = []ClothBakePinMode{
	ClothBakePinAuto,
	ClothBakePinVColor,
	ClothBakePinTop,
	ClothBakePinBottom,
	ClothBakePinLeft,
	ClothBakePinRight,
	ClothBakePinCorners,
}

// ClothBakeFormats returns the supported output format names.
func ClothBakeFormats() []string {
	out := make([]string, len(clothBakeFormats))
	for i, f := range clothBakeFormats {
		out[i] = string(f)
	}
	return out
}

// ParseClothBakeFormat validates and normalizes a cloth bake format string.
func ParseClothBakeFormat(raw string) (ClothBakeFormat, error) {
	f := ClothBakeFormat(strings.ToLower(strings.TrimSpace(raw)))
	if f == "" {
		return ClothBakeFormatMorph, nil
	}
	if slices.Contains(clothBakeFormats, f) {
		return f, nil
	}
	return "", fmt.Errorf("unknown format %q (valid: %s)", raw, strings.Join(ClothBakeFormats(), ", "))
}

// ClothBakePinModes returns the supported pin mode names.
func ClothBakePinModes() []string {
	out := make([]string, len(clothBakePinModes))
	for i, m := range clothBakePinModes {
		out[i] = string(m)
	}
	return out
}

// ParseClothBakePinMode validates and normalizes a cloth pin mode string.
func ParseClothBakePinMode(raw string) (ClothBakePinMode, error) {
	m := ClothBakePinMode(strings.ToLower(strings.TrimSpace(raw)))
	if m == "" {
		return ClothBakePinAuto, nil
	}
	if slices.Contains(clothBakePinModes, m) {
		return m, nil
	}
	return "", fmt.Errorf("unknown pin mode %q (valid: %s)", raw, strings.Join(ClothBakePinModes(), ", "))
}

// ClothBakeOptions configures BakeClothCache.
type ClothBakeOptions struct {
	// Name is the base mesh/asset stem name (default "cloth").
	Name string
	// MeshFileName overrides the base GLB filename recorded in VAT metadata (default "<Name>.glb").
	MeshFileName string
	// Wind is the base wind velocity vector in m/s.
	Wind [3]float64
	// Turbulence scales deterministic 3D Perlin wind turbulence (default 0.3 when nil).
	Turbulence *float64
	// Stiffness is the PBD distance constraint stiffness in [0, 1] (default 0.9 when nil).
	Stiffness *float64
	// Damping is the per-frame velocity damping in [0, 0.99] (default 0.04 when nil).
	Damping *float64
	// Gravity is the vertical acceleration in m/s^2 (default -9.81 when nil).
	Gravity *float64
	// Pin selects vertex pinning mode (auto, vcolor, top, bottom, left, right, corners).
	Pin ClothBakePinMode
	// Frames is the number of captured animation frames (default 24).
	Frames int
	// FPS is the simulation and playback frame rate (default 24).
	FPS int
	// Warmup is the number of pre-capture simulation frames to settle into wind/gravity (default 24 when nil).
	Warmup *int
	// Loop cross-fades the tail frames smoothly back to frame 0 for a seamless cycle.
	Loop bool
	// Format selects morph (default) or vat output.
	Format ClothBakeFormat
	// Seed seeds deterministic Perlin wind turbulence.
	Seed int64
	// VATMaxWidth caps VAT PNG texture width before wrapping vertices across rows (default 4096).
	VATMaxWidth int
	// Body, when set, is a skinned body posed through a clip that the cloth follows: the bake captures one frame per Body.Times at Body.FPS, the free particles collide with the body's capsules and the pinned ones follow their joints.
	Body *sceneclothproxy.ClothBody
	// BodyPinJoint names the joint every pinned particle follows; empty binds each to the heaviest joint of the body's nearest skin vertex.
	BodyPinJoint string
	// Thickness is the clearance in metres the cloth keeps from the Body's capsules, DefaultClothBakeBodyThickness when nil.
	Thickness *float64
}

// ClothBakeVATMetadata is the shader decode sidecar JSON written for -format vat.
type ClothBakeVATMetadata struct {
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
	Frames       int        `json:"frames"`
	FPS          int        `json:"fps"`
	VertexCount  int        `json:"vertexCount"`
	Loop         bool       `json:"loop"`
	TexWidth     int        `json:"texWidth"`
	TexHeight    int        `json:"texHeight"`
	RowsPerFrame int        `json:"rowsPerFrame"`
	BitDepth     int        `json:"bitDepth"`
	PosTexture   string     `json:"posTexture"`
	NormTexture  string     `json:"normTexture"`
	MeshFile     string     `json:"meshFile"`
	// Times holds each frame's clip time in seconds when the bake follows a body: frame i plays at i/fps except the last, at the clip's end.
	Times []float64 `json:"times,omitempty"`
}

// ClothBakeStats summarizes a cloth cache bake run for CLI and JSON reporting.
type ClothBakeStats struct {
	Format          string     `json:"format"`
	Pin             string     `json:"pin"`
	Vertices        int        `json:"vertices"`
	Particles       int        `json:"particles"`
	PinnedParticles int        `json:"pinnedParticles"`
	Triangles       int        `json:"triangles"`
	Constraints     int        `json:"constraints"`
	Warmup          int        `json:"warmup"`
	Frames          int        `json:"frames"`
	FPS             int        `json:"fps"`
	Loop            bool       `json:"loop"`
	Wind            [3]float64 `json:"wind"`
	Turbulence      float64    `json:"turbulence"`
	Stiffness       float64    `json:"stiffness"`
	Damping         float64    `json:"damping"`
	Gravity         float64    `json:"gravity"`
	Seed            int64      `json:"seed"`
	MorphTargets    int        `json:"morphTargets,omitempty"`
	MaxDisplacement float64    `json:"maxDisplacement"`
	LoopEndError    float64    `json:"loopEndError"`
	BoundsMin       [3]float64 `json:"boundsMin"`
	BoundsMax       [3]float64 `json:"boundsMax"`
}

// ClothBakeResult holds the baked GLB bytes, optional VAT textures/metadata, and stats.
type ClothBakeResult struct {
	GLB           []byte
	PositionImage image.Image
	NormalImage   image.Image
	VATMetadata   *ClothBakeVATMetadata
	Stats         ClothBakeStats
	Body          *ClothBakeBodyStats
}

type clothBakeNormOpts struct {
	name         string
	meshFileName string
	wind         [3]float64
	turbulence   float64
	stiffness    float64
	damping      float64
	gravity      float64
	pin          ClothBakePinMode
	frames       int
	fps          int
	warmup       int
	loop         bool
	format       ClothBakeFormat
	seed         int64
	vatMaxWidth  int
}

func normalizeClothBakeOptions(opts ClothBakeOptions) (clothBakeNormOpts, error) {
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = "cloth"
	}
	meshFileName := strings.TrimSpace(opts.MeshFileName)
	if meshFileName == "" {
		meshFileName = name + ".glb"
	}

	format, err := ParseClothBakeFormat(string(opts.Format))
	if err != nil {
		return clothBakeNormOpts{}, fmt.Errorf("clothbake: %w", err)
	}
	pin, err := ParseClothBakePinMode(string(opts.Pin))
	if err != nil {
		return clothBakeNormOpts{}, fmt.Errorf("clothbake: %w", err)
	}

	frames := opts.Frames
	if frames == 0 {
		frames = DefaultClothBakeFrames
	}
	if frames < MinClothBakeFrames || frames > MaxClothBakeFrames {
		return clothBakeNormOpts{}, fmt.Errorf("clothbake: frames must be between %d and %d, got %d", MinClothBakeFrames, MaxClothBakeFrames, frames)
	}

	fps := opts.FPS
	if fps == 0 {
		fps = DefaultClothBakeFPS
	}
	if fps < MinClothBakeFPS || fps > MaxClothBakeFPS {
		return clothBakeNormOpts{}, fmt.Errorf("clothbake: fps must be between %d and %d, got %d", MinClothBakeFPS, MaxClothBakeFPS, fps)
	}

	warmup := DefaultClothBakeWarmup
	if opts.Warmup != nil {
		warmup = *opts.Warmup
	}
	if warmup < 0 || warmup > MaxClothBakeWarmup {
		return clothBakeNormOpts{}, fmt.Errorf("clothbake: warmup must be between 0 and %d, got %d", MaxClothBakeWarmup, warmup)
	}

	stiffness := DefaultClothBakeStiffness
	if opts.Stiffness != nil {
		stiffness = *opts.Stiffness
	}
	if math.IsNaN(stiffness) || math.IsInf(stiffness, 0) || stiffness < 0 || stiffness > 1 {
		return clothBakeNormOpts{}, fmt.Errorf("clothbake: stiffness must be in [0, 1], got %v", stiffness)
	}

	damping := DefaultClothBakeDamping
	if opts.Damping != nil {
		damping = *opts.Damping
	}
	if math.IsNaN(damping) || math.IsInf(damping, 0) || damping < MinClothBakeDamping || damping > MaxClothBakeDamping {
		return clothBakeNormOpts{}, fmt.Errorf("clothbake: damping must be in [%g, %g], got %v", MinClothBakeDamping, MaxClothBakeDamping, damping)
	}

	gravity := DefaultClothBakeGravity
	if opts.Gravity != nil {
		gravity = *opts.Gravity
	}
	if math.IsNaN(gravity) || math.IsInf(gravity, 0) {
		return clothBakeNormOpts{}, fmt.Errorf("clothbake: invalid gravity %v", gravity)
	}

	turbulence := DefaultClothBakeTurbulence
	if opts.Turbulence != nil {
		turbulence = *opts.Turbulence
	}
	if math.IsNaN(turbulence) || math.IsInf(turbulence, 0) || turbulence < 0 {
		return clothBakeNormOpts{}, fmt.Errorf("clothbake: turbulence must be >= 0, got %v", turbulence)
	}

	for i, w := range opts.Wind {
		if math.IsNaN(w) || math.IsInf(w, 0) {
			return clothBakeNormOpts{}, fmt.Errorf("clothbake: invalid wind component %d: %v", i, w)
		}
	}

	vatMaxWidth := opts.VATMaxWidth
	if vatMaxWidth == 0 {
		vatMaxWidth = DefaultClothBakeVATMaxWidth
	}
	if vatMaxWidth < 1 || vatMaxWidth > 16384 {
		return clothBakeNormOpts{}, fmt.Errorf("clothbake: vat max width must be between 1 and 16384, got %d", vatMaxWidth)
	}

	return clothBakeNormOpts{
		name:         name,
		meshFileName: meshFileName,
		wind:         opts.Wind,
		turbulence:   turbulence,
		stiffness:    stiffness,
		damping:      damping,
		gravity:      gravity,
		pin:          pin,
		frames:       frames,
		fps:          fps,
		warmup:       warmup,
		loop:         opts.Loop,
		format:       format,
		seed:         opts.Seed,
		vatMaxWidth:  vatMaxWidth,
	}, nil
}

type clothBakePartRef struct {
	drawable  *scenemodel.Drawable
	partIndex int
	baseVert  int
	vertCount int
	tris      []uint32 // the part's triangle-list indices, sequential when its mesh is unindexed
}

type clothBakeMesh struct {
	parts          []clothBakePartRef
	totalVerts     int
	restVerts      [][3]float64
	vertToParticle []int
	particleRest   [][3]float64
	particleVColor []float64 // average COLOR_0.R per particle when vertex colors exist
	hasVColor      bool
	particleTris   [][3]int
}

// clothBakeExport names the nodes, morph targets and clip of a baked asset and says whether its materials render both faces.
type clothBakeExport struct {
	label       string
	doubleSided bool
}

var clothExport = clothBakeExport{label: "cloth", doubleSided: true}

type clothBakeConstraint struct {
	a, b       int
	restLength float64
	isBending  bool
}

// BakeClothCache runs a deterministic PBD cloth simulation on the visible meshes in built
// and bakes the captured sequence as either a morph-target animated GLB or a VAT bundle.
func BakeClothCache(built *scenemodel.Built, opts ClothBakeOptions) (*ClothBakeResult, error) {
	if built == nil {
		return nil, errors.New("clothbake: nil built scene")
	}
	if opts.Body != nil {
		if opts.FPS != 0 && opts.FPS != opts.Body.FPS {
			return nil, fmt.Errorf("clothbake: fps %d differs from the body's %d", opts.FPS, opts.Body.FPS)
		}
		if n := len(opts.Body.Times); n < MinClothBakeFrames || n > MaxClothBakeFrames {
			return nil, fmt.Errorf("clothbake: clip %q (%gs) at %d fps needs %d frames, outside %d-%d: change -fps", opts.Body.Clip, opts.Body.Duration, opts.Body.FPS, n, MinClothBakeFrames, MaxClothBakeFrames)
		}
		opts.FPS, opts.Frames = opts.Body.FPS, len(opts.Body.Times)
	}
	norm, err := normalizeClothBakeOptions(opts)
	if err != nil {
		return nil, err
	}

	meshData, err := extractClothBakeMesh(built)
	if err != nil {
		return nil, err
	}

	invMass, resolvedPin, pinnedCount, err := resolveClothBakePins(meshData, norm.pin)
	if err != nil {
		return nil, err
	}

	constraints := buildClothBakeConstraints(meshData.particleRest, meshData.particleTris)
	nParticles := len(meshData.particleRest)

	// pinPos is where the pinned particles sit: their rest positions, or their joints' targets when a body drives them.
	pinPos := meshData.particleRest
	var drv *clothBodyDriver
	bodyThickness := DefaultClothBakeBodyThickness
	if opts.Body != nil {
		if opts.Thickness != nil {
			bodyThickness = *opts.Thickness
		}
		if math.IsNaN(bodyThickness) || math.IsInf(bodyThickness, 0) || bodyThickness < 0 {
			return nil, fmt.Errorf("clothbake: body thickness must be >= 0, got %v", bodyThickness)
		}
		if drv, err = newClothBodyDriver(opts.Body, meshData.particleRest, invMass, opts.BodyPinJoint, bodyThickness); err != nil {
			return nil, err
		}
		pinPos = drv.pins
	}

	pos := make([][3]float64, nParticles)
	prev := make([][3]float64, nParticles)
	copy(pos, meshData.particleRest)
	copy(prev, meshData.particleRest)

	dt := 1.0 / float64(norm.fps)
	subDt := dt / float64(clothBakeSubsteps)
	subDamp := math.Pow(1.0-norm.damping, 1.0/float64(clothBakeSubsteps))

	forces := make([][3]float64, nParticles)
	vel := make([][3]float64, nParticles)

	// lastSub is the length of the previous substep, which scales the velocity Verlet integration carries into a substep of another length.
	lastSub := subDt
	// simStep advances one frame of length h seconds; with a body it poses the body from u0 to u1 of the way from frame from to frame to over the frame's substeps.
	simStep := func(simTime, h float64, from, to int, u0, u1 float64) {
		subDt := subDt
		if h != dt {
			subDt = h / float64(clothBakeSubsteps)
		}
		for s := range clothBakeSubsteps {
			t := simTime + float64(s)*subDt
			prevSub := lastSub
			ratio := subDt / prevSub
			lastSub = subDt
			if drv != nil {
				u := u0 + (u1-u0)*float64(s+1)/float64(clothBakeSubsteps)
				if s == clothBakeSubsteps-1 {
					u = u1
				}
				drv.at(from, to, u)
			}
			for i := range nParticles {
				if invMass[i] == 0 {
					vel[i] = [3]float64{}
				} else {
					vel[i] = [3]float64{
						(pos[i][0] - prev[i][0]) / prevSub,
						(pos[i][1] - prev[i][1]) / prevSub,
						(pos[i][2] - prev[i][2]) / prevSub,
					}
				}
				forces[i] = [3]float64{0, norm.gravity, 0}
			}

			accumulateClothBakeWind(forces, pos, vel, meshData.particleTris, norm.wind, norm.turbulence, t, norm.seed)

			dt2 := subDt * subDt
			for i := range nParticles {
				if invMass[i] == 0 {
					pos[i] = pinPos[i]
					prev[i] = pinPos[i]
					continue
				}
				cur := pos[i]
				// Weight acceleration slightly by invMass so partially-pinned vertices resist motion smoothly.
				w := invMass[i]
				vx := (cur[0] - prev[i][0]) * subDamp
				vy := (cur[1] - prev[i][1]) * subDamp
				vz := (cur[2] - prev[i][2]) * subDamp
				if ratio != 1 {
					vx, vy, vz = vx*ratio, vy*ratio, vz*ratio
				}
				prev[i] = cur
				pos[i] = [3]float64{
					cur[0] + vx + forces[i][0]*w*dt2,
					cur[1] + vy + forces[i][1]*w*dt2,
					cur[2] + vz + forces[i][2]*w*dt2,
				}
			}

			for range clothBakeSolverIters {
				for _, c := range constraints {
					stiff := norm.stiffness
					if c.isBending {
						stiff *= 0.35
					}
					projectClothBakeConstraint(pos, invMass, c, stiff, 0)
				}
				if drv != nil {
					drv.collide(pos, invMass)
				}
			}

			for i := range nParticles {
				if invMass[i] == 0 {
					pos[i] = pinPos[i]
					prev[i] = pinPos[i]
				}
			}
		}
	}

	// Run warm-up frames so wind and gravity settle before capturing.
	// With a body, warm-up moves it from its rest pose to the clip's first frame.
	for w := range norm.warmup {
		simStep(float64(w)*dt, dt, -1, 0, float64(w)/float64(norm.warmup), float64(w+1)/float64(norm.warmup))
	}

	// Capture frames; with a body, frame fi moves it from clip frame fi-1 to fi, and frame 0 from the rest pose when there is no warm-up. The body's last frame sits at the clip's end, which can be nearer or farther than 1/fps from the frame before, so that step lasts as long as the body takes.
	captured := make([][][3]float64, norm.frames)
	for fi := range norm.frames {
		from := fi - 1
		if fi == 0 && norm.warmup > 0 {
			from = 0
		}
		h := dt
		if opts.Body != nil && fi > 0 && fi == norm.frames-1 {
			if last := opts.Body.Times[fi] - opts.Body.Times[fi-1]; math.Abs(last-dt) > 1e-9 {
				h = last
			}
		}
		simStep(float64(norm.warmup+fi)*dt, h, from, fi, 0, 1)
		snap := make([][3]float64, nParticles)
		copy(snap, pos)
		captured[fi] = snap
	}
	// Optional seamless loop cross-fade: smoothly blend tail frames into frame 0.
	if norm.loop {
		// A body's pinned particles keep following their joints: only the free ones cross-fade.
		var pinned [][][3]float64
		if drv != nil {
			for _, fr := range captured {
				pinned = append(pinned, slices.Clone(fr))
			}
		}
		blendClothBakeLoop(captured)
		for fi := range pinned {
			for i := range nParticles {
				if invMass[i] == 0 {
					captured[fi][i] = pinned[fi][i]
				}
			}
		}
	}

	// With a body, measure each captured frame against the body posed at it; the loop cross-fade can blend free particles into the body, so it collides them again first.
	maxPen := 0.0
	if drv != nil {
		for fi, fr := range captured {
			drv.at(fi, fi, 1)
			if norm.loop {
				drv.collide(fr, invMass)
			}
			maxPen = math.Max(maxPen, drv.penetration(fr, invMass))
		}
	}
	var bodyStats *ClothBakeBodyStats
	if drv != nil {
		bodyStats = &ClothBakeBodyStats{
			Clip:           opts.Body.Clip,
			Duration:       roundCloth6(opts.Body.Duration),
			Joints:         len(opts.Body.Joints),
			Capsules:       len(opts.Body.Capsules),
			PinJoints:      drv.pinJointNames(),
			Thickness:      roundCloth6(bodyThickness),
			MaxPenetration: roundCloth6(maxPen),
			SkinOutside:    roundCloth6(opts.Body.SkinOutside),
		}
	}

	// Compute loop continuity error and displacement / bounds stats.
	loopEndErr := 0.0
	if len(captured) >= 2 {
		first := captured[0]
		last := captured[len(captured)-1]
		for i := range nParticles {
			dx := last[i][0] - first[i][0]
			dy := last[i][1] - first[i][1]
			dz := last[i][2] - first[i][2]
			d := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if d > loopEndErr {
				loopEndErr = d
			}
		}
	}

	maxDisp := 0.0
	bmin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bmax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, fr := range captured {
		for i, p := range fr {
			r := meshData.particleRest[i]
			dx, dy, dz := p[0]-r[0], p[1]-r[1], p[2]-r[2]
			d := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if d > maxDisp {
				maxDisp = d
			}
			for c := range 3 {
				if p[c] < bmin[c] {
					bmin[c] = p[c]
				}
				if p[c] > bmax[c] {
					bmax[c] = p[c]
				}
			}
		}
	}

	// Expand particle positions/normals back to full mesh vertex arrays for rest + each frame.
	restPos32, restNorm32, restNorm64 := expandClothBakeFrame(meshData, meshData.particleRest)
	frameVertPos := make([][][3]float64, norm.frames)
	frameVertNorm := make([][][3]float64, norm.frames)
	framePos32 := make([][]math3d.Vec3, norm.frames)
	frameNorm32 := make([][]math3d.Vec3, norm.frames)
	for fi, fp := range captured {
		p32, n32, n64 := expandClothBakeFrame(meshData, fp)
		framePos32[fi] = p32
		frameNorm32[fi] = n32
		vp := make([][3]float64, meshData.totalVerts)
		for v, pi := range meshData.vertToParticle {
			vp[v] = fp[pi]
		}
		frameVertPos[fi] = vp
		frameVertNorm[fi] = n64
	}

	stats := ClothBakeStats{
		Format:          string(norm.format),
		Pin:             string(resolvedPin),
		Vertices:        meshData.totalVerts,
		Particles:       nParticles,
		PinnedParticles: pinnedCount,
		Triangles:       len(meshData.particleTris),
		Constraints:     len(constraints),
		Warmup:          norm.warmup,
		Frames:          norm.frames,
		FPS:             norm.fps,
		Loop:            norm.loop,
		Wind:            [3]float64{roundCloth6(norm.wind[0]), roundCloth6(norm.wind[1]), roundCloth6(norm.wind[2])},
		Turbulence:      roundCloth6(norm.turbulence),
		Stiffness:       roundCloth6(norm.stiffness),
		Damping:         roundCloth6(norm.damping),
		Gravity:         roundCloth6(norm.gravity),
		Seed:            norm.seed,
		MaxDisplacement: roundCloth6(maxDisp),
		LoopEndError:    roundCloth6(loopEndErr),
		BoundsMin:       [3]float64{roundCloth6(bmin[0]), roundCloth6(bmin[1]), roundCloth6(bmin[2])},
		BoundsMax:       [3]float64{roundCloth6(bmax[0]), roundCloth6(bmax[1]), roundCloth6(bmax[2])},
	}

	// With a body the bake keys its frames at the body's clip times, so its clip ends exactly where the body's does.
	var keyTimes []float64
	if opts.Body != nil {
		keyTimes = opts.Body.Times
	}

	switch norm.format {
	case ClothBakeFormatMorph:
		glbBytes, err := buildClothBakeMorphGLB(meshData, restPos32, restNorm32, framePos32, frameNorm32, norm.fps, keyTimes, clothExport)
		if err != nil {
			return nil, fmt.Errorf("clothbake: export morph glb: %w", err)
		}
		stats.MorphTargets = norm.frames
		return &ClothBakeResult{
			GLB:   glbBytes,
			Stats: stats,
			Body:  bodyStats,
		}, nil

	case ClothBakeFormatVAT:
		posImg, normImg, meta, glbBytes, err := buildClothBakeVAT(
			meshData,
			restPos32,
			restNorm32,
			restNorm64,
			frameVertPos,
			frameVertNorm,
			norm,
			clothExport,
		)
		if err != nil {
			return nil, fmt.Errorf("clothbake: export vat: %w", err)
		}
		for _, t := range keyTimes {
			meta.Times = append(meta.Times, roundCloth6(t))
		}
		return &ClothBakeResult{
			GLB:           glbBytes,
			PositionImage: posImg,
			NormalImage:   normImg,
			VATMetadata:   meta,
			Stats:         stats,
			Body:          bodyStats,
		}, nil

	default:
		return nil, fmt.Errorf("clothbake: unsupported format %q", norm.format)
	}
}

// clothBakeTriIndices returns m's triangle-list indices, numbering the positions in order when m is unindexed: render3d.Mesh allows that, and scenemodel builds a glTF primitive without NORMAL that way when it flat-shades it.
func ClothBakeTriIndices(m *render3d.Mesh) []uint32 {
	if len(m.Indices) > 0 {
		return m.Indices
	}
	idx := make([]uint32, len(m.Positions)/3*3)
	for i := range idx {
		idx[i] = uint32(i)
	}
	return idx
}

func extractClothBakeMesh(built *scenemodel.Built) (*clothBakeMesh, error) {
	var parts []clothBakePartRef
	totalVerts := 0
	for _, d := range built.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			n := len(m.Positions)
			tris := ClothBakeTriIndices(m)
			if n == 0 || len(tris) < 3 {
				continue
			}
			parts = append(parts, clothBakePartRef{
				drawable:  d,
				partIndex: pi,
				baseVert:  totalVerts,
				vertCount: n,
				tris:      tris,
			})
			totalVerts += n
		}
	}
	if totalVerts == 0 {
		return nil, errors.New("clothbake: input has no triangle mesh vertices")
	}

	restVerts := make([][3]float64, totalVerts)
	vertR := make([]float64, totalVerts)
	hasAnyVColor := false
	for _, ref := range parts {
		world := ref.drawable.Node.WorldMatrix()
		p := &ref.drawable.Parts[ref.partIndex]
		m := &p.Mesh
		n := ref.vertCount
		partHasVC := len(p.VertexColors) == n || len(m.LinearColors) == n || len(m.Colors) == n
		if partHasVC {
			hasAnyVColor = true
		}
		for v := range n {
			wp := world.TransformPoint(m.Positions[v])
			vi := ref.baseVert + v
			restVerts[vi] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			switch {
			case len(p.VertexColors) == n:
				vertR[vi] = Clamp01(float64(p.VertexColors[v].X))
			case len(m.LinearColors) == n:
				vertR[vi] = Clamp01(float64(m.LinearColors[v].X))
			case len(m.Colors) == n:
				mc := uint32(m.Colors[v])
				vertR[vi] = Clamp01(float64(uint8(mc>>24)) / 255.0)
			default:
				vertR[vi] = 1.0
			}
		}
	}

	// Weld spatially coincident vertices into shared simulation particles.
	type weldKey struct {
		X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
	}
	weldMap := make(map[weldKey]int, totalVerts)
	vertToParticle := make([]int, totalVerts)
	particleRest := make([][3]float64, 0, totalVerts)
	particleRSum := make([]float64, 0, totalVerts)
	particleRCount := make([]int, 0, totalVerts)

	invEps := 1.0 / clothBakeWeldEps
	for v, p := range restVerts {
		k := weldKey{
			X: int64(math.Round(p[0] * invEps)),
			Y: int64(math.Round(p[1] * invEps)),
			Z: int64(math.Round(p[2] * invEps)),
		}
		pi, ok := weldMap[k]
		if !ok {
			pi = len(particleRest)
			weldMap[k] = pi
			particleRest = append(particleRest, p)
			particleRSum = append(particleRSum, vertR[v])
			particleRCount = append(particleRCount, 1)
		} else {
			particleRSum[pi] += vertR[v]
			particleRCount[pi]++
		}
		vertToParticle[v] = pi
	}

	particleVColor := make([]float64, len(particleRest))
	for i := range particleRest {
		particleVColor[i] = particleRSum[i] / float64(particleRCount[i])
	}

	// Collect non-degenerate particle triangles in deterministic order.
	var particleTris [][3]int
	for _, ref := range parts {
		idx := ref.tris
		for t := 0; t+2 < len(idx); t += 3 {
			a := vertToParticle[ref.baseVert+int(idx[t])]
			b := vertToParticle[ref.baseVert+int(idx[t+1])]
			c := vertToParticle[ref.baseVert+int(idx[t+2])]
			if a == b || b == c || c == a {
				continue
			}
			particleTris = append(particleTris, [3]int{a, b, c})
		}
	}
	if len(particleTris) == 0 {
		return nil, errors.New("clothbake: input has no non-degenerate triangles")
	}

	return &clothBakeMesh{
		parts:          parts,
		totalVerts:     totalVerts,
		restVerts:      restVerts,
		vertToParticle: vertToParticle,
		particleRest:   particleRest,
		particleVColor: particleVColor,
		hasVColor:      hasAnyVColor,
		particleTris:   particleTris,
	}, nil
}

func resolveClothBakePins(m *clothBakeMesh, requested ClothBakePinMode) ([]float64, ClothBakePinMode, int, error) {
	n := len(m.particleRest)
	invMass := make([]float64, n)
	for i := range invMass {
		invMass[i] = 1.0
	}

	mode := requested
	if mode == "" || mode == ClothBakePinAuto {
		if m.hasVColor {
			hasPaintedPin := false
			for _, r := range m.particleVColor {
				if r < 0.5 {
					hasPaintedPin = true
					break
				}
			}
			if hasPaintedPin {
				mode = ClothBakePinVColor
			} else {
				mode = ClothBakePinTop
			}
		} else {
			mode = ClothBakePinTop
		}
	}

	if mode == ClothBakePinVColor {
		if !m.hasVColor {
			return nil, mode, 0, errors.New("clothbake: -pin vcolor requested, but input mesh has no COLOR_0 vertex colors")
		}
		pinned := 0
		for i, r := range m.particleVColor {
			if r <= 0.01 {
				invMass[i] = 0.0
				pinned++
			} else {
				invMass[i] = Clamp01(r)
			}
		}
		return invMass, mode, pinned, nil
	}

	bmin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bmax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range m.particleRest {
		for c := range 3 {
			if p[c] < bmin[c] {
				bmin[c] = p[c]
			}
			if p[c] > bmax[c] {
				bmax[c] = p[c]
			}
		}
	}
	span := [3]float64{bmax[0] - bmin[0], bmax[1] - bmin[1], bmax[2] - bmin[2]}

	pinned := 0
	switch mode {
	case ClothBakePinTop:
		eps := span[1]*1e-3 + 1e-4
		for i, p := range m.particleRest {
			if bmax[1]-p[1] <= eps {
				invMass[i] = 0
				pinned++
			}
		}
	case ClothBakePinBottom:
		eps := span[1]*1e-3 + 1e-4
		for i, p := range m.particleRest {
			if p[1]-bmin[1] <= eps {
				invMass[i] = 0
				pinned++
			}
		}
	case ClothBakePinLeft:
		axis := 0
		if span[0] < 1e-4 && span[2] > 1e-4 {
			axis = 2
		}
		eps := span[axis]*1e-3 + 1e-4
		for i, p := range m.particleRest {
			if p[axis]-bmin[axis] <= eps {
				invMass[i] = 0
				pinned++
			}
		}
	case ClothBakePinRight:
		axis := 0
		if span[0] < 1e-4 && span[2] > 1e-4 {
			axis = 2
		}
		eps := span[axis]*1e-3 + 1e-4
		for i, p := range m.particleRest {
			if bmax[axis]-p[axis] <= eps {
				invMass[i] = 0
				pinned++
			}
		}
	case ClothBakePinCorners:
		// Pick the two dominant axes of the cloth sheet and pin the 4 closest particles to the 4 sheet corners.
		a1, a2 := 0, 1
		if span[1] < span[0] && span[1] < span[2] {
			a1, a2 = 0, 2
		} else if span[0] < span[1] && span[0] < span[2] {
			a1, a2 = 1, 2
		}
		targets := [4][2]float64{
			{bmin[a1], bmin[a2]},
			{bmax[a1], bmin[a2]},
			{bmin[a1], bmax[a2]},
			{bmax[a1], bmax[a2]},
		}
		for _, tgt := range targets {
			best := -1
			bestD2 := math.Inf(1)
			for i, p := range m.particleRest {
				d1 := p[a1] - tgt[0]
				d2 := p[a2] - tgt[1]
				d2Sum := d1*d1 + d2*d2
				if d2Sum < bestD2 {
					bestD2 = d2Sum
					best = i
				}
			}
			if best >= 0 && invMass[best] != 0 {
				invMass[best] = 0
				pinned++
			}
		}
	default:
		return nil, mode, 0, fmt.Errorf("clothbake: unsupported pin mode %q", mode)
	}

	return invMass, mode, pinned, nil
}

func buildClothBakeConstraints(rest [][3]float64, tris [][3]int) []clothBakeConstraint {
	type edgeKey struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}
	edgeOpp := make(map[edgeKey][]int, len(tris)*2)
	var structuralEdges []edgeKey
	seenEdge := make(map[edgeKey]bool, len(tris)*2)

	addEdge := func(u, v, opp int) {
		if u > v {
			u, v = v, u
		}
		k := edgeKey{A: u, B: v}
		if !seenEdge[k] {
			seenEdge[k] = true
			structuralEdges = append(structuralEdges, k)
		}
		edgeOpp[k] = append(edgeOpp[k], opp)
	}

	for _, t := range tris {
		addEdge(t[0], t[1], t[2])
		addEdge(t[1], t[2], t[0])
		addEdge(t[2], t[0], t[1])
	}

	// Sort structural edges deterministically.
	slices.SortFunc(structuralEdges, func(x, y edgeKey) int {
		if x.A != y.A {
			return x.A - y.A
		}
		return x.B - y.B
	})

	constraints := make([]clothBakeConstraint, 0, len(structuralEdges)*2)
	for _, e := range structuralEdges {
		d := dist3(rest[e.A], rest[e.B])
		if d > 1e-12 {
			constraints = append(constraints, clothBakeConstraint{
				a:          e.A,
				b:          e.B,
				restLength: d,
				isBending:  false,
			})
		}
	}

	// Add bending constraints between opposite vertices of triangles sharing an edge.
	seenBend := make(map[edgeKey]bool, len(structuralEdges))
	for _, e := range structuralEdges {
		opps := edgeOpp[e]
		if len(opps) != 2 {
			continue
		}
		u, v := opps[0], opps[1]
		if u == v {
			continue
		}
		if u > v {
			u, v = v, u
		}
		bk := edgeKey{A: u, B: v}
		if seenEdge[bk] || seenBend[bk] {
			continue
		}
		seenBend[bk] = true
		d := dist3(rest[u], rest[v])
		if d > 1e-12 {
			constraints = append(constraints, clothBakeConstraint{
				a:          u,
				b:          v,
				restLength: d,
				isBending:  true,
			})
		}
	}
	return constraints
}

// projectClothBakeConstraint moves the two ends of c toward its rest length, weighted by inverse mass. With alpha 0 it is the plain PBD projection scaled by stiff, which clothbake uses; softbody passes stiff 1 and an XPBD compliance alpha (already divided by the squared substep), so the same constraint becomes a spring whose strength holds across substep counts.
func projectClothBakeConstraint(pos [][3]float64, invMass []float64, c clothBakeConstraint, stiff, alpha float64) {
	wa := invMass[c.a]
	wb := invMass[c.b]
	wSum := wa + wb
	if wSum == 0 {
		return
	}
	pa := pos[c.a]
	pb := pos[c.b]
	dx := pb[0] - pa[0]
	dy := pb[1] - pa[1]
	dz := pb[2] - pa[2]
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist <= 1e-12 {
		return
	}
	corr := ((dist - c.restLength) / dist) * (stiff / (wSum + alpha))
	if wa > 0 {
		pos[c.a][0] += dx * corr * wa
		pos[c.a][1] += dy * corr * wa
		pos[c.a][2] += dz * corr * wa
	}
	if wb > 0 {
		pos[c.b][0] -= dx * corr * wb
		pos[c.b][1] -= dy * corr * wb
		pos[c.b][2] -= dz * corr * wb
	}
}

func accumulateClothBakeWind(
	forces, pos, vel [][3]float64,
	tris [][3]int,
	wind [3]float64,
	turbulence, simTime float64,
	seed int64,
) {
	windSpeed := math.Sqrt(wind[0]*wind[0] + wind[1]*wind[1] + wind[2]*wind[2])
	if windSpeed <= 1e-12 && turbulence <= 1e-12 {
		return
	}
	turbScale := turbulence * windSpeed
	if windSpeed <= 1e-12 {
		turbScale = turbulence
	}
	uSeed := uint64(seed)

	windForce := make([][3]float64, len(forces))
	vertArea := make([]float64, len(forces))

	for _, t := range tris {
		p0, p1, p2 := pos[t[0]], pos[t[1]], pos[t[2]]
		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
		cr := [3]float64{
			e1[1]*e2[2] - e1[2]*e2[1],
			e1[2]*e2[0] - e1[0]*e2[2],
			e1[0]*e2[1] - e1[1]*e2[0],
		}
		crLen := math.Sqrt(cr[0]*cr[0] + cr[1]*cr[1] + cr[2]*cr[2])
		if crLen <= 1e-12 {
			continue
		}
		area := 0.5 * crLen
		n := [3]float64{cr[0] / crLen, cr[1] / crLen, cr[2] / crLen}

		wLocal := wind
		if turbScale > 1e-12 {
			cx := (p0[0] + p1[0] + p2[0]) / 3.0
			cy := (p0[1] + p1[1] + p2[1]) / 3.0
			cz := (p0[2] + p1[2] + p2[2]) / 3.0
			sx := cx*1.7 + simTime*1.3
			sy := cy*1.7 + simTime*0.9
			sz := cz*1.7 - simTime*1.1
			wLocal[0] += turbScale * clothBakePerlin3D(sx, sy, sz, uSeed^0x9e3779b97f4a7c15)
			wLocal[1] += turbScale * clothBakePerlin3D(sx+17.3, sy-9.1, sz+5.7, uSeed^0xbf58476d1ce4e5b9)
			wLocal[2] += turbScale * clothBakePerlin3D(sx-11.7, sy+23.4, sz-13.9, uSeed^0x94d049bb133111eb)
		}

		vTri := [3]float64{
			(vel[t[0]][0] + vel[t[1]][0] + vel[t[2]][0]) / 3.0,
			(vel[t[0]][1] + vel[t[1]][1] + vel[t[2]][1]) / 3.0,
			(vel[t[0]][2] + vel[t[1]][2] + vel[t[2]][2]) / 3.0,
		}
		vRel := [3]float64{wLocal[0] - vTri[0], wLocal[1] - vTri[1], wLocal[2] - vTri[2]}
		relSpeed := math.Sqrt(vRel[0]*vRel[0] + vRel[1]*vRel[1] + vRel[2]*vRel[2])
		if relSpeed <= 1e-12 {
			continue
		}
		relDir := [3]float64{vRel[0] / relSpeed, vRel[1] / relSpeed, vRel[2] / relSpeed}
		dotNW := n[0]*relDir[0] + n[1]*relDir[1] + n[2]*relDir[2]
		absDot := math.Abs(dotNW)

		pressureScale := clothBakeAeroDrag * area * absDot * relSpeed
		skinScale := clothBakeSkinDrag * area * relSpeed
		fx := (n[0]*dotNW*pressureScale + relDir[0]*skinScale) / 3.0
		fy := (n[1]*dotNW*pressureScale + relDir[1]*skinScale) / 3.0
		fz := (n[2]*dotNW*pressureScale + relDir[2]*skinScale) / 3.0
		aShare := area / 3.0

		for _, vi := range t {
			windForce[vi][0] += fx
			windForce[vi][1] += fy
			windForce[vi][2] += fz
			vertArea[vi] += aShare
		}
	}

	for i := range forces {
		m := vertArea[i] * clothBakeArealDensity
		if m <= 1e-12 {
			continue
		}
		forces[i][0] += windForce[i][0] / m
		forces[i][1] += windForce[i][1] / m
		forces[i][2] += windForce[i][2] / m
	}
}

// blendClothBakeLoop smoothly cross-fades the last 25% of frames into frame 0 so frame[N-1] == frame[0].
func blendClothBakeLoop(frames [][][3]float64) {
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
		s := u * u * (3.0 - 2.0*u)
		cur := frames[k]
		for v := range cur {
			cur[v][0] = cur[v][0]*(1.0-s) + first[v][0]*s
			cur[v][1] = cur[v][1]*(1.0-s) + first[v][1]*s
			cur[v][2] = cur[v][2]*(1.0-s) + first[v][2]*s
		}
	}
}

func expandClothBakeFrame(m *clothBakeMesh, particles [][3]float64) ([]math3d.Vec3, []math3d.Vec3, [][3]float64) {
	nParticles := len(particles)
	pNorm := make([][3]float64, nParticles)
	for _, t := range m.particleTris {
		p0, p1, p2 := particles[t[0]], particles[t[1]], particles[t[2]]
		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
		cr := [3]float64{
			e1[1]*e2[2] - e1[2]*e2[1],
			e1[2]*e2[0] - e1[0]*e2[2],
			e1[0]*e2[1] - e1[1]*e2[0],
		}
		for _, vi := range t {
			pNorm[vi][0] += cr[0]
			pNorm[vi][1] += cr[1]
			pNorm[vi][2] += cr[2]
		}
	}
	for i := range pNorm {
		l := math.Sqrt(pNorm[i][0]*pNorm[i][0] + pNorm[i][1]*pNorm[i][1] + pNorm[i][2]*pNorm[i][2])
		if l > 1e-12 {
			pNorm[i][0] /= l
			pNorm[i][1] /= l
			pNorm[i][2] /= l
		} else {
			pNorm[i] = [3]float64{0, 0, 1}
		}
	}

	nVerts := m.totalVerts
	pos32 := make([]math3d.Vec3, nVerts)
	nrm32 := make([]math3d.Vec3, nVerts)
	nrm64 := make([][3]float64, nVerts)
	for v, pi := range m.vertToParticle {
		p := particles[pi]
		n := pNorm[pi]
		pos32[v] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
		nrm32[v] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
		nrm64[v] = n
	}
	return pos32, nrm32, nrm64
}

// buildClothBakeMorphGLB writes one morph target per frame and a clip that keys frame i at i/fps, or at keyTimes[i] when keyTimes is set.
func buildClothBakeMorphGLB(
	meshData *clothBakeMesh,
	restPos32 []math3d.Vec3,
	restNorm32 []math3d.Vec3,
	framePos32 [][]math3d.Vec3,
	frameNorm32 [][]math3d.Vec3,
	fps int,
	keyTimes []float64,
	ex clothBakeExport,
) ([]byte, error) {
	root := scene3d.NewNode("main")
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}

	drawableIdx := make(map[*scenemodel.Drawable]int)
	var groupedDrawables []*scenemodel.Drawable
	var groupedParts [][]clothBakePartRef
	for _, ref := range meshData.parts {
		idx, ok := drawableIdx[ref.drawable]
		if !ok {
			idx = len(groupedDrawables)
			drawableIdx[ref.drawable] = idx
			groupedDrawables = append(groupedDrawables, ref.drawable)
			groupedParts = append(groupedParts, nil)
		}
		groupedParts[idx] = append(groupedParts[idx], ref)
	}

	nFrames := len(framePos32)
	usedNames := map[string]int{}
	var meshID uint32 = 1
	var matID uint32 = 1

	for di, srcD := range groupedDrawables {
		baseName := srcD.Node.Name
		if baseName == "" {
			baseName = srcD.Object
		}
		if baseName == "" {
			baseName = fmt.Sprintf("%s_%d", ex.label, di)
		}
		nodeName := baseName
		if c := usedNames[baseName]; c > 0 {
			nodeName = fmt.Sprintf("%s_%d", baseName, c)
		}
		usedNames[baseName]++

		node := scene3d.NewNode(nodeName)
		if err := root.AddChild(node); err != nil {
			return nil, err
		}
		built.Objects[nodeName] = node

		parts := make([]scenemodel.Part, 0, len(groupedParts[di]))
		for _, ref := range groupedParts[di] {
			origPart := &srcD.Parts[ref.partIndex]
			origMesh := &origPart.Mesh
			n := ref.vertCount

			positions := slices.Clone(restPos32[ref.baseVert : ref.baseVert+n])
			normals := slices.Clone(restNorm32[ref.baseVert : ref.baseVert+n])
			mesh := render3d.Mesh{
				Positions: positions,
				Normals:   normals,
				Indices:   slices.Clone(origMesh.Indices),
			}
			if len(origMesh.UVs) == n {
				mesh.UVs = slices.Clone(origMesh.UVs)
			}
			if len(origMesh.UV2s) == n {
				mesh.UV2s = slices.Clone(origMesh.UV2s)
			}
			if len(origMesh.Tangents) == n {
				mesh.Tangents = slices.Clone(origMesh.Tangents)
			}
			if len(origMesh.Colors) == n {
				mesh.Colors = slices.Clone(origMesh.Colors)
			}
			if len(origMesh.LinearColors) == n {
				mesh.LinearColors = slices.Clone(origMesh.LinearColors)
			}

			mat := origPart.Material
			if ex.doubleSided {
				mat.DoubleSided = true
			}
			part := scenemodel.Part{
				Mesh:       mesh,
				MeshID:     meshID,
				MaterialID: matID,
				Material:   mat,
			}
			if len(origPart.VertexColors) == n {
				part.VertexColors = slices.Clone(origPart.VertexColors)
			}
			meshID++
			matID++
			parts = append(parts, part)
		}

		drawable := &scenemodel.Drawable{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		}

		for pi, ref := range groupedParts[di] {
			n := ref.vertCount
			targets := make([]scenemodel.MorphTarget, nFrames)
			for fi := range nFrames {
				dp := make([]math3d.Vec3, n)
				dn := make([]math3d.Vec3, n)
				for v := range n {
					gv := ref.baseVert + v
					dp[v] = framePos32[fi][gv].Sub(restPos32[gv])
					dn[v] = frameNorm32[fi][gv].Sub(restNorm32[gv])
				}
				targets[fi] = scenemodel.MorphTarget{
					Name:      fmt.Sprintf("%s_frame_%03d", ex.label, fi),
					Positions: dp,
					Normals:   dn,
				}
			}
			if err := drawable.SetMorphTargets(pi, targets); err != nil {
				return nil, err
			}
		}

		weights := make([]float32, nFrames)
		weights[0] = 1.0
		if err := drawable.SetMorphWeights(weights); err != nil {
			return nil, err
		}

		built.Drawables = append(built.Drawables, drawable)
	}
	built.Meshes = int(meshID - 1)
	built.Materials = int(matID - 1)

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return nil, err
	}

	meshNodes, err := findClothBakeGLBMeshNodes(glbBytes)
	if err != nil {
		return nil, err
	}

	times := make([]float32, nFrames)
	values := make([]float32, nFrames*nFrames)
	for fi := range nFrames {
		times[fi] = float32(float64(fi) / float64(fps))
		if keyTimes != nil {
			times[fi] = float32(keyTimes[fi])
		}
		values[fi*nFrames+fi] = 1.0
	}

	channels := make([]scenecore2.GLBNodeChannel, len(meshNodes))
	for i, nodeIdx := range meshNodes {
		channels[i] = scenecore2.GLBNodeChannel{
			Node:          nodeIdx,
			Path:          "weights",
			Values:        values,
			Interpolation: "LINEAR",
		}
	}

	glbBytes, _, err = scenecore6.AppendGLBAnimations(glbBytes, []scenecore4.GLBNodeAnimation{{
		Name:     ex.label + "_bake",
		Times:    times,
		Channels: channels,
	}})
	if err != nil {
		return nil, err
	}
	return glbBytes, nil
}

func buildClothBakeVAT(
	meshData *clothBakeMesh,
	restPos32 []math3d.Vec3,
	restNorm32 []math3d.Vec3,
	_ [][3]float64,
	frameVertPos [][][3]float64,
	frameVertNorm [][][3]float64,
	norm clothBakeNormOpts,
	ex clothBakeExport,
) (image.Image, image.Image, *ClothBakeVATMetadata, []byte, error) {
	vertexCount := meshData.totalVerts
	frameCount := norm.frames

	texWidth := vertexCount
	rowsPerFrame := 1
	if vertexCount > norm.vatMaxWidth {
		texWidth = norm.vatMaxWidth
		rowsPerFrame = (vertexCount + norm.vatMaxWidth - 1) / norm.vatMaxWidth
	}
	texHeight := frameCount * rowsPerFrame

	// Compute position-delta bounds across all frames and vertices.
	boundsMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	boundsMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for fi := range frameCount {
		fp := frameVertPos[fi]
		for vi := range vertexCount {
			r := meshData.restVerts[vi]
			d := [3]float64{fp[vi][0] - r[0], fp[vi][1] - r[1], fp[vi][2] - r[2]}
			for c := range 3 {
				if d[c] < boundsMin[c] {
					boundsMin[c] = d[c]
				}
				if d[c] > boundsMax[c] {
					boundsMax[c] = d[c]
				}
			}
		}
	}

	// Encode 16-bit NRGBA64 position-delta and normal VAT textures.
	rect := image.Rect(0, 0, texWidth, texHeight)
	posImg := image.NewNRGBA64(rect)
	normImg := image.NewNRGBA64(rect)
	for y := range texHeight {
		for x := range texWidth {
			posImg.SetNRGBA64(x, y, color.NRGBA64{R: 0, G: 0, B: 0, A: 65535})
			normImg.SetNRGBA64(x, y, color.NRGBA64{R: 32768, G: 65535, B: 32768, A: 65535})
		}
	}
	for fi := range frameCount {
		fp := frameVertPos[fi]
		fn := frameVertNorm[fi]
		rowBase := fi * rowsPerFrame
		for vi := range vertexCount {
			r := meshData.restVerts[vi]
			d := [3]float64{fp[vi][0] - r[0], fp[vi][1] - r[1], fp[vi][2] - r[2]}
			pn := normalizeClothBounds(d, boundsMin, boundsMax)
			nn := fn[vi]
			x := vi % texWidth
			y := rowBase + vi/texWidth
			posImg.SetNRGBA64(x, y, color.NRGBA64{
				R: uint16(math.Round(pn[0] * 65535.0)),
				G: uint16(math.Round(pn[1] * 65535.0)),
				B: uint16(math.Round(pn[2] * 65535.0)),
				A: 65535,
			})
			normImg.SetNRGBA64(x, y, color.NRGBA64{
				R: uint16(math.Round(Clamp01(0.5*nn[0]+0.5) * 65535.0)),
				G: uint16(math.Round(Clamp01(0.5*nn[1]+0.5) * 65535.0)),
				B: uint16(math.Round(Clamp01(0.5*nn[2]+0.5) * 65535.0)),
				A: 65535,
			})
		}
	}

	// Build static rest-pose GLB with VAT lookup coordinates in UV2 (TEXCOORD_1).
	root := scene3d.NewNode("main")
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}

	drawableIdx := make(map[*scenemodel.Drawable]int)
	var groupedDrawables []*scenemodel.Drawable
	var groupedParts [][]clothBakePartRef
	for _, ref := range meshData.parts {
		idx, ok := drawableIdx[ref.drawable]
		if !ok {
			idx = len(groupedDrawables)
			drawableIdx[ref.drawable] = idx
			groupedDrawables = append(groupedDrawables, ref.drawable)
			groupedParts = append(groupedParts, nil)
		}
		groupedParts[idx] = append(groupedParts[idx], ref)
	}

	usedNames := map[string]int{}
	var meshID uint32 = 1
	var matID uint32 = 1
	for di, srcD := range groupedDrawables {
		baseName := srcD.Node.Name
		if baseName == "" {
			baseName = srcD.Object
		}
		if baseName == "" {
			baseName = fmt.Sprintf("%s_%d", ex.label, di)
		}
		nodeName := baseName
		if c := usedNames[baseName]; c > 0 {
			nodeName = fmt.Sprintf("%s_%d", baseName, c)
		}
		usedNames[baseName]++

		node := scene3d.NewNode(nodeName)
		if err := root.AddChild(node); err != nil {
			return nil, nil, nil, nil, err
		}
		built.Objects[nodeName] = node

		parts := make([]scenemodel.Part, 0, len(groupedParts[di]))
		for _, ref := range groupedParts[di] {
			origPart := &srcD.Parts[ref.partIndex]
			origMesh := &origPart.Mesh
			n := ref.vertCount

			positions := slices.Clone(restPos32[ref.baseVert : ref.baseVert+n])
			normals := slices.Clone(restNorm32[ref.baseVert : ref.baseVert+n])
			uv2s := make([]math3d.Vec2, n)
			for v := range n {
				vi := ref.baseVert + v
				col := vi % texWidth
				rowOffset := vi / texWidth
				uv2s[v] = math3d.Vec2{
					X: float32((float64(col) + 0.5) / float64(texWidth)),
					Y: float32((float64(rowOffset) + 0.5) / float64(texHeight)),
				}
			}

			var uvs []math3d.Vec2
			if len(origMesh.UVs) == n {
				uvs = slices.Clone(origMesh.UVs)
			} else {
				uvs = make([]math3d.Vec2, n)
			}

			mesh := render3d.Mesh{
				Positions: positions,
				Normals:   normals,
				UVs:       uvs,
				UV2s:      uv2s,
				Indices:   slices.Clone(origMesh.Indices),
			}
			if len(origMesh.Tangents) == n {
				mesh.Tangents = slices.Clone(origMesh.Tangents)
			}
			if len(origMesh.Colors) == n {
				mesh.Colors = slices.Clone(origMesh.Colors)
			}
			if len(origMesh.LinearColors) == n {
				mesh.LinearColors = slices.Clone(origMesh.LinearColors)
			}

			mat := origPart.Material
			if ex.doubleSided {
				mat.DoubleSided = true
			}
			part := scenemodel.Part{
				Mesh:       mesh,
				MeshID:     meshID,
				MaterialID: matID,
				Material:   mat,
			}
			if len(origPart.VertexColors) == n {
				part.VertexColors = slices.Clone(origPart.VertexColors)
			}
			meshID++
			matID++
			parts = append(parts, part)
		}

		built.Drawables = append(built.Drawables, &scenemodel.Drawable{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		})
	}
	built.Meshes = int(meshID - 1)
	built.Materials = int(matID - 1)

	glbBytes, err := sceneexportglb.EncodeGLBFull(built, nil)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	meta := &ClothBakeVATMetadata{
		BoundsMin:    [3]float64{roundCloth6(boundsMin[0]), roundCloth6(boundsMin[1]), roundCloth6(boundsMin[2])},
		BoundsMax:    [3]float64{roundCloth6(boundsMax[0]), roundCloth6(boundsMax[1]), roundCloth6(boundsMax[2])},
		Frames:       frameCount,
		FPS:          norm.fps,
		VertexCount:  vertexCount,
		Loop:         norm.loop,
		TexWidth:     texWidth,
		TexHeight:    texHeight,
		RowsPerFrame: rowsPerFrame,
		BitDepth:     16,
		PosTexture:   clothBakePosTexName,
		NormTexture:  clothBakeNormTexName,
		MeshFile:     norm.meshFileName,
	}
	return posImg, normImg, meta, glbBytes, nil
}

func findClothBakeGLBMeshNodes(glb []byte) ([]int, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("truncated GLB JSON chunk")
	}
	var doc struct {
		Nodes []struct {
			Mesh *int `json:"mesh"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, err
	}
	var out []int
	for i, n := range doc.Nodes {
		if n.Mesh != nil {
			out = append(out, i)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("exported GLB has no mesh node")
	}
	return out, nil
}

func normalizeClothBounds(v, bmin, bmax [3]float64) [3]float64 {
	var out [3]float64
	for c := range 3 {
		span := bmax[c] - bmin[c]
		if span <= 1e-12 {
			out[c] = 0.5
		} else {
			out[c] = Clamp01((v[c] - bmin[c]) / span)
		}
	}
	return out
}

func dist3(a, b [3]float64) float64 {
	dx := b[0] - a[0]
	dy := b[1] - a[1]
	dz := b[2] - a[2]
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func roundCloth6(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

// Deterministic 3D gradient Perlin noise in [-1, 1].
func clothBakePerlin3D(x, y, z float64, seed uint64) float64 {
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	z0 := int(math.Floor(z))
	fx := x - float64(x0)
	fy := y - float64(y0)
	fz := z - float64(z0)

	fade := func(t float64) float64 { return t * t * t * (t*(t*6-15) + 10) }
	u, v, w := fade(fx), fade(fy), fade(fz)
	lerp := func(a, b, t float64) float64 { return a + (b-a)*t }

	c000 := clothBakeGradDot3(x0, y0, z0, fx, fy, fz, seed)
	c100 := clothBakeGradDot3(x0+1, y0, z0, fx-1, fy, fz, seed)
	c010 := clothBakeGradDot3(x0, y0+1, z0, fx, fy-1, fz, seed)
	c110 := clothBakeGradDot3(x0+1, y0+1, z0, fx-1, fy-1, fz, seed)
	c001 := clothBakeGradDot3(x0, y0, z0+1, fx, fy, fz-1, seed)
	c101 := clothBakeGradDot3(x0+1, y0, z0+1, fx-1, fy, fz-1, seed)
	c011 := clothBakeGradDot3(x0, y0+1, z0+1, fx, fy-1, fz-1, seed)
	c111 := clothBakeGradDot3(x0+1, y0+1, z0+1, fx-1, fy-1, fz-1, seed)

	x00 := lerp(c000, c100, u)
	x10 := lerp(c010, c110, u)
	x01 := lerp(c001, c101, u)
	x11 := lerp(c011, c111, u)
	y0v := lerp(x00, x10, v)
	y1v := lerp(x01, x11, v)
	return lerp(y0v, y1v, w)
}

func clothBakeGradDot3(ix, iy, iz int, dx, dy, dz float64, seed uint64) float64 {
	h := seed ^ uint64(ix)*0x9e3779b185ebca87 ^ uint64(iy)*0xc2b2ae3d27d4eb4f ^ uint64(iz)*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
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
