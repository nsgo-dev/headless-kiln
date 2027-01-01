package authornormal

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// ArrayMode selects how copies are arranged by BuildMeshArray.
type ArrayMode string

const (
	ArrayModeLinear ArrayMode = "linear"
	ArrayModeRadial ArrayMode = "radial"
	ArrayModeGrid   ArrayMode = "grid"
	ArrayModeSpiral ArrayMode = "spiral"
)

// ArrayAxis selects the primary axis for radial and spiral arrays.
type ArrayAxis string

const (
	ArrayAxisX ArrayAxis = "x"
	ArrayAxisY ArrayAxis = "y"
	ArrayAxisZ ArrayAxis = "z"
)

const (
	// DefaultArrayCount is the default copy count for linear, radial and spiral arrays.
	DefaultArrayCount = 3
	// DefaultArraySweepDeg is the default total angular sweep in degrees for radial arrays.
	DefaultArraySweepDeg = 360.0
	// DefaultArrayTurns is the default number of full revolutions for spiral arrays.
	DefaultArrayTurns = 1.0
	// DefaultArrayHeight is the default axial height in metres for spiral arrays.
	DefaultArrayHeight = 1.0
	// DefaultArraySeed is the default deterministic PRNG seed for array jitter.
	DefaultArraySeed int64 = 1
)

// ParseArrayMode parses a -mode flag value into an ArrayMode. Empty defaults to linear.
func ParseArrayMode(s string) (ArrayMode, error) {
	switch ArrayMode(strings.ToLower(strings.TrimSpace(s))) {
	case "", ArrayModeLinear:
		return ArrayModeLinear, nil
	case ArrayModeRadial:
		return ArrayModeRadial, nil
	case ArrayModeGrid:
		return ArrayModeGrid, nil
	case ArrayModeSpiral:
		return ArrayModeSpiral, nil
	default:
		return "", fmt.Errorf("unknown array mode %q (want linear, radial, grid or spiral)", s)
	}
}

// ParseArrayAxis parses an -axis flag value into an ArrayAxis. Empty defaults to y.
func ParseArrayAxis(s string) (ArrayAxis, error) {
	switch ArrayAxis(strings.ToLower(strings.TrimSpace(s))) {
	case "", ArrayAxisY:
		return ArrayAxisY, nil
	case ArrayAxisX:
		return ArrayAxisX, nil
	case ArrayAxisZ:
		return ArrayAxisZ, nil
	default:
		return "", fmt.Errorf("unknown array axis %q (want x, y or z)", s)
	}
}

// ArrayBounds holds the world-space axis-aligned bounding box of an arrayed mesh.
type ArrayBounds struct {
	Min    [3]float64 `json:"min"`
	Max    [3]float64 `json:"max"`
	Size   [3]float64 `json:"size"`
	Center [3]float64 `json:"center"`
}

// MeshArrayOptions configures BuildMeshArray.
type MeshArrayOptions struct {
	Mode ArrayMode
	// Count is the number of copies for linear, radial and spiral modes (defaults to DefaultArrayCount when <= 0).
	Count int

	// Offset is the constant translation step in metres for linear and grid modes.
	Offset    [3]float64
	HasOffset bool
	// Relative is the bounding-box-relative translation step for linear and grid modes (e.g. [1,0,0]).
	Relative    [3]float64
	HasRelative bool

	// RotStep is the incremental Euler rotation per step in degrees [rx, ry, rz].
	RotStep [3]float64
	// ScaleStep is the incremental per-step scale multiplier [sx, sy, sz] (defaults to [1,1,1]).
	ScaleStep    [3]float64
	HasScaleStep bool
	// OffsetMode selects how linear steps combine; object composes each copy's transform with the step, like Blender's Object Offset (empty defaults to independent).
	OffsetMode ArrayOffsetMode
	// RotJitter is the seeded random per-copy Euler rotation amplitude in degrees [rx, ry, rz] (>= 0).
	RotJitter [3]float64
	// ScaleJitter is the seeded random per-copy uniform scale amplitude: each copy scales by a factor in [1-ScaleJitter, 1+ScaleJitter] (in [0, 1)).
	ScaleJitter float64

	// Axis selects the primary axis (x, y or z) for radial and spiral modes (defaults to y).
	Axis ArrayAxis
	// Radius is the radial distance from the axis in metres for radial and spiral modes.
	Radius float64
	// SweepDeg is the total angular sweep in degrees for radial mode (defaults to 360).
	SweepDeg float64
	HasSweep bool
	// Align rotates each copy around Axis to face outward/tangent in radial and spiral modes (nil defaults to true).
	Align *bool
	// FaceCenter turns each copy so its front, +Z, faces the axis in radial and spiral modes about y.
	FaceCenter bool

	// Grid holds [nx, ny, nz] lattice counts for grid mode (zero value defaults to [2,1,2]).
	Grid [3]int
	// Center puts the middle of the grid at the origin instead of its first copy.
	Center bool
	// Jitter is the seeded random per-copy translation amplitude in metres (>= 0); grid mode jitters only the axes it spans.
	Jitter float64
	// Seed is the deterministic PRNG seed for Jitter, RotJitter and ScaleJitter.
	Seed int64

	// Turns is the number of full 360-degree revolutions for spiral mode (defaults to 1 when !HasTurns && Turns == 0).
	Turns    float64
	HasTurns bool
	// Height is the total axial displacement in metres for spiral mode (defaults to 1 when !HasHeight && Height == 0).
	Height    float64
	HasHeight bool

	// UVOffset shifts TEXCOORD_0 UVs by (copyIndex*du, copyIndex*dv) per copy.
	UVOffset [2]float64
	// MergeEps welds touching seam vertices between adjacent copies within MergeEps metres (> 0, ignored with SeparateNodes).
	MergeEps float64
	// SeparateNodes exports each copy as a named glTF node (copy_000, copy_001, ...) instead of merging into one mesh.
	SeparateNodes bool

	// FitLength, when HasFitLength, replaces Count in linear mode with the most copies whose first-to-last origin distance fits within FitLength metres, as Blender's Fit Length: floor(FitLength/|step|)+1.
	FitLength    float64
	HasFitLength bool
	// StartCap and EndCap, when non-nil, are meshes placed one step before the first copy and one step after the last in linear mode, as Blender's start and end caps; they take no UV offset and weld to the neighbouring copy under MergeEps when their material matches.
	StartCap *scenemodel.Built
	EndCap   *scenemodel.Built
}

// MaxArrayFitCount bounds the copy count FitLength may derive, so a near-zero step cannot exhaust memory.
const MaxArrayFitCount = 65536

// MeshArrayReport summarizes the arrayed geometry produced by BuildMeshArray.
type MeshArrayReport struct {
	Mode           ArrayMode    `json:"mode"`
	Copies         int          `json:"copies"`
	Vertices       int          `json:"vertices"`
	Triangles      int          `json:"triangles"`
	MergedVertices int          `json:"mergedVertices"`
	Nodes          int          `json:"nodes"`
	Parts          int          `json:"parts"`
	SeparateNodes  bool         `json:"separateNodes,omitempty"`
	Caps           int          `json:"caps,omitempty"`
	Bounds         *ArrayBounds `json:"bounds,omitempty"`
}

func (o *MeshArrayOptions) Normalize() error {
	mode, err := ParseArrayMode(string(o.Mode))
	if err != nil {
		return fmt.Errorf("array: %w", err)
	}
	o.Mode = mode

	axis, err := ParseArrayAxis(string(o.Axis))
	if err != nil {
		return fmt.Errorf("array: %w", err)
	}
	o.Axis = axis

	if !isFiniteVec3(o.Offset) {
		return fmt.Errorf("array: offset must be finite, got %v", o.Offset)
	}
	if !isFiniteVec3(o.Relative) {
		return fmt.Errorf("array: relative offset must be finite, got %v", o.Relative)
	}
	if !isFiniteVec3(o.RotStep) {
		return fmt.Errorf("array: rot-step must be finite, got %v", o.RotStep)
	}
	if !o.HasScaleStep && o.ScaleStep == [3]float64{} {
		o.ScaleStep = [3]float64{1, 1, 1}
	}
	if !isFiniteVec3(o.ScaleStep) {
		return fmt.Errorf("array: scale-step must be finite, got %v", o.ScaleStep)
	}
	if err := o.normalizeObjectJitter(); err != nil {
		return err
	}
	if !isFiniteFloat(o.Radius) {
		return fmt.Errorf("array: radius must be finite, got %v", o.Radius)
	}
	if !isFiniteFloat(o.SweepDeg) {
		return fmt.Errorf("array: sweep must be finite, got %v", o.SweepDeg)
	}
	if !isFiniteFloat(o.Jitter) || o.Jitter < 0 {
		return fmt.Errorf("array: jitter must be finite and >= 0, got %v", o.Jitter)
	}
	if !isFiniteFloat(o.Turns) {
		return fmt.Errorf("array: turns must be finite, got %v", o.Turns)
	}
	if !isFiniteFloat(o.Height) {
		return fmt.Errorf("array: height must be finite, got %v", o.Height)
	}
	if !isFiniteFloat(o.UVOffset[0]) || !isFiniteFloat(o.UVOffset[1]) {
		return fmt.Errorf("array: uv-offset must be finite, got %v", o.UVOffset)
	}
	if !isFiniteFloat(o.MergeEps) || o.MergeEps < 0 {
		return fmt.Errorf("array: merge epsilon must be finite and >= 0, got %v", o.MergeEps)
	}
	if o.HasFitLength {
		if o.Mode != ArrayModeLinear {
			return fmt.Errorf("array: fit length needs linear mode, got %s", o.Mode)
		}
		if !isFiniteFloat(o.FitLength) || o.FitLength <= 0 {
			return fmt.Errorf("array: fit length must be finite and > 0, got %v", o.FitLength)
		}
	}
	if (o.StartCap != nil || o.EndCap != nil) && o.Mode != ArrayModeLinear {
		return fmt.Errorf("array: start and end caps need linear mode, got %s", o.Mode)
	}

	switch o.Mode {
	case ArrayModeLinear:
		if o.Count == 0 {
			o.Count = DefaultArrayCount
		}
		if o.Count < 1 {
			return fmt.Errorf("array: count must be >= 1, got %d", o.Count)
		}
		if !o.HasOffset && !o.HasRelative && o.Offset == [3]float64{} && o.Relative == [3]float64{} {
			o.Relative = [3]float64{1, 0, 0}
		}
	case ArrayModeRadial:
		if o.Count == 0 {
			o.Count = DefaultArrayCount
		}
		if o.Count < 1 {
			return fmt.Errorf("array: count must be >= 1, got %d", o.Count)
		}
		if !o.HasSweep && o.SweepDeg == 0 {
			o.SweepDeg = DefaultArraySweepDeg
		}
	case ArrayModeGrid:
		if o.Grid == [3]int{} {
			o.Grid = [3]int{2, 1, 2}
		}
		if o.Grid[0] < 1 || o.Grid[1] < 1 || o.Grid[2] < 1 {
			return fmt.Errorf("array: grid dimensions must all be >= 1, got %v", o.Grid)
		}
		if !o.HasOffset && !o.HasRelative && o.Offset == [3]float64{} && o.Relative == [3]float64{} {
			o.Relative = [3]float64{1, 1, 1}
		}
	case ArrayModeSpiral:
		if o.Count == 0 {
			o.Count = DefaultArrayCount
		}
		if o.Count < 1 {
			return fmt.Errorf("array: count must be >= 1, got %d", o.Count)
		}
		if !o.HasTurns && o.Turns == 0 {
			o.Turns = DefaultArrayTurns
		}
		if !o.HasHeight && o.Height == 0 {
			o.Height = DefaultArrayHeight
		}
	}
	return nil
}

func (o *MeshArrayOptions) alignEnabled() bool {
	if o.Align == nil {
		return true
	}
	return *o.Align
}

// arraySourcePart holds one source primitive baked into world space with its material preserved.
type arraySourcePart struct {
	mesh         render3d.Mesh
	vertexColors []math3d.Vec4
	material     scenemodel.Material
	materialKey  uint32
}

// BuildMeshArray duplicates the visible geometry of src according to opts (linear, radial, grid or spiral),
// preserving materials, UVs, transformed normals, tangents and vertex colors.
func BuildMeshArray(src *scenemodel.Built, opts MeshArrayOptions) (*scenemodel.Built, MeshArrayReport, error) {
	if src == nil {
		return nil, MeshArrayReport{}, errors.New("array: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return nil, MeshArrayReport{}, err
	}

	sources, srcMin, srcMax, err := extractArraySources(src)
	if err != nil {
		return nil, MeshArrayReport{}, err
	}
	bboxSize := [3]float64{
		srcMax[0] - srcMin[0],
		srcMax[1] - srcMin[1],
		srcMax[2] - srcMin[2],
	}

	if opts.HasFitLength {
		step := arrayLinearStep(opts, bboxSize)
		dist := math.Sqrt(step[0]*step[0] + step[1]*step[1] + step[2]*step[2])
		if dist < 1e-9 {
			return nil, MeshArrayReport{}, errors.New("array: fit length needs a non-zero step between copies")
		}
		// The epsilon matches Blender's, so a length that is an exact multiple of the step keeps its last copy.
		n := math.Floor((opts.FitLength+1e-6)/dist) + 1
		if n > MaxArrayFitCount {
			return nil, MeshArrayReport{}, fmt.Errorf("array: fit length %v over step %.6g gives %.0f copies, more than %d", opts.FitLength, dist, n, MaxArrayFitCount)
		}
		opts.Count = int(n)
	}

	transforms := computeArrayTransforms(opts, bboxSize)
	if len(transforms) == 0 {
		return nil, MeshArrayReport{}, errors.New("array: no copies generated")
	}

	var caps []arrayCap
	for _, c := range []struct {
		name  string
		built *scenemodel.Built
		index int
	}{{"start_cap", opts.StartCap, -1}, {"end_cap", opts.EndCap, len(transforms)}} {
		if c.built == nil {
			continue
		}
		parts, _, _, err := extractArraySources(c.built)
		if err != nil {
			return nil, MeshArrayReport{}, fmt.Errorf("%s: %w", c.name, err)
		}
		caps = append(caps, arrayCap{name: c.name, sources: parts, transform: arrayLinearTransform(opts, bboxSize, c.index)})
	}

	var outBuilt *scenemodel.Built
	var mergedVerts int
	if opts.SeparateNodes {
		outBuilt = buildSeparateArrayNodes(sources, transforms, opts.UVOffset, caps)
	} else {
		outBuilt, mergedVerts = buildMergedArrayMesh(sources, transforms, opts.UVOffset, opts.MergeEps, caps)
	}

	rep := measureArrayReport(outBuilt, opts, len(transforms), mergedVerts)
	rep.Caps = len(caps)
	return outBuilt, rep, nil
}

// arrayCap is a start or end cap: its own geometry placed at the linear step transform one index outside the copies.
type arrayCap struct {
	name      string
	sources   []arraySourcePart
	transform math3d.Transform
}

func arrayLinearStep(opts MeshArrayOptions, bboxSize [3]float64) [3]float64 {
	return [3]float64{
		opts.Offset[0] + opts.Relative[0]*bboxSize[0],
		opts.Offset[1] + opts.Relative[1]*bboxSize[1],
		opts.Offset[2] + opts.Relative[2]*bboxSize[2],
	}
}

// arrayLinearTransform is copy i of a linear array, extended to i = -1 and i = Count for the caps, as Blender places them at the inverse offset and at the offset after the last copy.
func arrayLinearTransform(opts MeshArrayOptions, bboxSize [3]float64, i int) math3d.Transform {
	step := arrayLinearStep(opts, bboxSize)
	f := float64(i)
	tr := math3d.Transform{
		Pos:   math3d.Vec3{X: float32(f * step[0]), Y: float32(f * step[1]), Z: float32(f * step[2])},
		Rot:   math3d.QuatIdentity(),
		Scale: math3d.Vec3{X: 1, Y: 1, Z: 1},
	}
	if i != 0 && opts.ScaleStep != [3]float64{1, 1, 1} {
		tr.Scale = math3d.Vec3{
			X: float32(math.Pow(opts.ScaleStep[0], f)),
			Y: float32(math.Pow(opts.ScaleStep[1], f)),
			Z: float32(math.Pow(opts.ScaleStep[2], f)),
		}
	}
	if i != 0 && opts.RotStep != [3]float64{} {
		q := eulerDegXYZToQuat(opts.RotStep[0], opts.RotStep[1], opts.RotStep[2])
		if i < 0 {
			q = q.Conj()
		}
		n := i
		if n < 0 {
			n = -n
		}
		for range n {
			tr.Rot = q.Mul(tr.Rot).Norm()
		}
	}
	return tr
}

func extractArraySources(src *scenemodel.Built) ([]arraySourcePart, [3]float64, [3]float64, error) {
	var parts []arraySourcePart
	minP := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxP := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasVerts := false

	for _, d := range src.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			baked, vc := transformMeshCopy(p.Mesh, p.VertexColors, wm, [2]float64{})
			for _, pos := range baked.Positions {
				hasVerts = true
				x, y, z := float64(pos.X), float64(pos.Y), float64(pos.Z)
				if x < minP[0] {
					minP[0] = x
				}
				if y < minP[1] {
					minP[1] = y
				}
				if z < minP[2] {
					minP[2] = z
				}
				if x > maxP[0] {
					maxP[0] = x
				}
				if y > maxP[1] {
					maxP[1] = y
				}
				if z > maxP[2] {
					maxP[2] = z
				}
			}
			parts = append(parts, arraySourcePart{
				mesh:         baked,
				vertexColors: vc,
				material:     p.Material,
				materialKey:  p.MaterialID,
			})
		}
	}
	if !hasVerts || len(parts) == 0 {
		return nil, [3]float64{}, [3]float64{}, errors.New("array: input scene has no visible mesh geometry")
	}
	return parts, minP, maxP, nil
}

func computeArrayLayoutTransforms(opts MeshArrayOptions, bboxSize [3]float64) []math3d.Transform {
	qStep := eulerDegXYZToQuat(opts.RotStep[0], opts.RotStep[1], opts.RotStep[2])
	hasRotStep := opts.RotStep != [3]float64{}

	scaleAt := func(step int) math3d.Vec3 {
		if step == 0 || opts.ScaleStep == [3]float64{1, 1, 1} {
			return math3d.Vec3{X: 1, Y: 1, Z: 1}
		}
		return math3d.Vec3{
			X: float32(math.Pow(opts.ScaleStep[0], float64(step))),
			Y: float32(math.Pow(opts.ScaleStep[1], float64(step))),
			Z: float32(math.Pow(opts.ScaleStep[2], float64(step))),
		}
	}

	rotStepAt := func(step int) math3d.Quat {
		q := math3d.QuatIdentity()
		if !hasRotStep || step == 0 {
			return q
		}
		for range step {
			q = qStep.Mul(q).Norm()
		}
		return q
	}

	axisVec, baseRadial := arrayAxisBasis(opts.Axis, opts.Radius)
	// The first copy stands at +X, so a quarter turn faces its front to the axis.
	inward := eulerDegXYZToQuat(0, -90, 0)

	switch opts.Mode {
	case ArrayModeLinear:
		stepX := opts.Offset[0] + opts.Relative[0]*bboxSize[0]
		stepY := opts.Offset[1] + opts.Relative[1]*bboxSize[1]
		stepZ := opts.Offset[2] + opts.Relative[2]*bboxSize[2]
		out := make([]math3d.Transform, opts.Count)
		for i := range opts.Count {
			f := float64(i)
			out[i] = math3d.Transform{
				Pos: math3d.Vec3{
					X: float32(f * stepX),
					Y: float32(f * stepY),
					Z: float32(f * stepZ),
				},
				Rot:   rotStepAt(i),
				Scale: scaleAt(i),
			}
		}
		return out

	case ArrayModeRadial:
		out := make([]math3d.Transform, opts.Count)
		align := opts.alignEnabled()
		fullCircle := math.Abs(opts.SweepDeg) >= 360.0-1e-6
		for i := range opts.Count {
			var deg float64
			if opts.Count > 1 {
				if fullCircle {
					deg = float64(i) * opts.SweepDeg / float64(opts.Count)
				} else {
					deg = float64(i) * opts.SweepDeg / float64(opts.Count-1)
				}
			}
			rad := deg * math.Pi / 180.0
			qAxis := math3d.QuatFromAxisAngle(axisVec, float32(rad))
			pos := qAxis.RotateVec3(baseRadial)
			rot := rotStepAt(i)
			if opts.FaceCenter {
				rot = rot.Mul(inward).Norm()
			}
			if align {
				rot = qAxis.Mul(rot).Norm()
			}
			out[i] = math3d.Transform{
				Pos:   pos,
				Rot:   rot,
				Scale: scaleAt(i),
			}
		}
		return out

	case ArrayModeGrid:
		nx, ny, nz := opts.Grid[0], opts.Grid[1], opts.Grid[2]
		stepX := opts.Offset[0] + opts.Relative[0]*bboxSize[0]
		stepY := opts.Offset[1] + opts.Relative[1]*bboxSize[1]
		stepZ := opts.Offset[2] + opts.Relative[2]*bboxSize[2]
		var first [3]float64 // the place in the grid that stands at the origin
		if opts.Center {
			first = [3]float64{float64(nx-1) / 2, float64(ny-1) / 2, float64(nz-1) / 2}
		}
		total := nx * ny * nz
		out := make([]math3d.Transform, 0, total)

		var rng *rand.Rand
		if opts.Jitter > 0 {
			s := uint64(opts.Seed)
			rng = rand.New(rand.NewPCG(s^0x9e3779b97f4a7c15, s*0xbf58476d1ce4e5b9+1))
		}
		allSingle := nx == 1 && ny == 1 && nz == 1
		jitX := opts.Jitter > 0 && (nx > 1 || allSingle)
		jitY := opts.Jitter > 0 && (ny > 1 || allSingle)
		jitZ := opts.Jitter > 0 && (nz > 1 || allSingle)

		idx := 0
		for iy := range ny {
			for iz := range nz {
				for ix := range nx {
					px := (float64(ix) - first[0]) * stepX
					py := (float64(iy) - first[1]) * stepY
					pz := (float64(iz) - first[2]) * stepZ
					if jitX {
						px += (rng.Float64()*2 - 1) * opts.Jitter
					}
					if jitY {
						py += (rng.Float64()*2 - 1) * opts.Jitter
					}
					if jitZ {
						pz += (rng.Float64()*2 - 1) * opts.Jitter
					}
					out = append(out, math3d.Transform{
						Pos:   math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)},
						Rot:   rotStepAt(idx),
						Scale: scaleAt(idx),
					})
					idx++
				}
			}
		}
		return out

	case ArrayModeSpiral:
		out := make([]math3d.Transform, opts.Count)
		align := opts.alignEnabled()
		for i := range opts.Count {
			t := 0.0
			if opts.Count > 1 {
				t = float64(i) / float64(opts.Count-1)
			}
			rad := t * opts.Turns * 2.0 * math.Pi
			h := t * opts.Height
			qAxis := math3d.QuatFromAxisAngle(axisVec, float32(rad))
			pos := qAxis.RotateVec3(baseRadial)
			pos = math3d.Vec3{
				X: pos.X + axisVec.X*float32(h),
				Y: pos.Y + axisVec.Y*float32(h),
				Z: pos.Z + axisVec.Z*float32(h),
			}
			rot := rotStepAt(i)
			if opts.FaceCenter {
				rot = rot.Mul(inward).Norm()
			}
			if align {
				rot = qAxis.Mul(rot).Norm()
			}
			out[i] = math3d.Transform{
				Pos:   pos,
				Rot:   rot,
				Scale: scaleAt(i),
			}
		}
		return out
	}
	return nil
}

func arrayAxisBasis(axis ArrayAxis, radius float64) (axisVec math3d.Vec3, baseRadial math3d.Vec3) {
	r := float32(radius)
	switch axis {
	case ArrayAxisX:
		return math3d.Vec3{X: 1}, math3d.Vec3{Y: r}
	case ArrayAxisZ:
		return math3d.Vec3{Z: 1}, math3d.Vec3{X: r}
	default:
		return math3d.Vec3{Y: 1}, math3d.Vec3{X: r}
	}
}

func eulerDegXYZToQuat(rxDeg, ryDeg, rzDeg float64) math3d.Quat {
	qx := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(rxDeg*math.Pi/180.0))
	qy := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(ryDeg*math.Pi/180.0))
	qz := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(rzDeg*math.Pi/180.0))
	return qz.Mul(qy).Mul(qx).Norm()
}

// arrayMaterialGroup groups source parts sharing the same material for merged output.
type arrayMaterialGroup struct {
	material   scenemodel.Material
	materialID uint32
	sources    []arraySourcePart
}

func groupArraySourcesByMaterial(sources []arraySourcePart) []arrayMaterialGroup {
	byKey := make(map[uint32]int, len(sources))
	var groups []arrayMaterialGroup
	for _, s := range sources {
		if idx, ok := byKey[s.materialKey]; ok {
			groups[idx].sources = append(groups[idx].sources, s)
			continue
		}
		id := uint32(len(groups))
		byKey[s.materialKey] = int(id)
		groups = append(groups, arrayMaterialGroup{
			material:   s.material,
			materialID: id,
			sources:    []arraySourcePart{s},
		})
	}
	return groups
}

// assignArrayCapGroups gives each cap part the group of the first source material it equals, so merged seams between a cap and its neighbouring copy can weld, or a new group; it returns the group of every part of every cap.
func assignArrayCapGroups(groups []arrayMaterialGroup, caps []arrayCap) ([]arrayMaterialGroup, [][]uint32) {
	ids := make([][]uint32, len(caps))
	for ci, c := range caps {
		ids[ci] = make([]uint32, len(c.sources))
		for pi, s := range c.sources {
			gi := -1
			for k := range groups {
				if reflect.DeepEqual(groups[k].material, s.material) {
					gi = k
					break
				}
			}
			if gi < 0 {
				gi = len(groups)
				groups = append(groups, arrayMaterialGroup{material: s.material, materialID: uint32(gi)})
			}
			ids[ci][pi] = uint32(gi)
		}
	}
	return groups, ids
}

// arrayMeshBuilder accumulates transformed copies of meshes for one material group while tracking per-vertex copy IDs.
type arrayMeshBuilder struct {
	positions    []math3d.Vec3
	normals      []math3d.Vec3
	uvs          []math3d.Vec2
	uv2s         []math3d.Vec2
	colors       []core.Color
	linearColors []math3d.Vec4
	tangents     []math3d.Vec4
	vertexColors []math3d.Vec4
	copyIDs      []int
	tris         [][3]uint32
	faces        []uint32

	hasNormals      bool
	hasUVs          bool
	hasUV2s         bool
	hasColors       bool
	hasLinearColors bool
	hasTangents     bool
	hasVertexColors bool
}

func newArrayMeshBuilder(sources []arraySourcePart) *arrayMeshBuilder {
	b := &arrayMeshBuilder{}
	for _, s := range sources {
		n := len(s.mesh.Positions)
		if n == 0 {
			continue
		}
		if len(s.mesh.Normals) == n {
			b.hasNormals = true
		}
		if len(s.mesh.UVs) == n {
			b.hasUVs = true
		}
		if len(s.mesh.UV2s) == n {
			b.hasUV2s = true
		}
		if len(s.mesh.Colors) == n {
			b.hasColors = true
		}
		if len(s.mesh.LinearColors) == n {
			b.hasLinearColors = true
		}
		if len(s.mesh.Tangents) == n {
			b.hasTangents = true
		}
		if len(s.vertexColors) == n {
			b.hasVertexColors = true
		}
	}
	return b
}

func (b *arrayMeshBuilder) appendCopy(m render3d.Mesh, vc []math3d.Vec4, copyIdx int) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	base := uint32(len(b.positions))
	b.positions = append(b.positions, m.Positions...)
	for range n {
		b.copyIDs = append(b.copyIDs, copyIdx)
	}

	if b.hasNormals {
		if len(m.Normals) == n {
			b.normals = append(b.normals, m.Normals...)
		} else {
			for range n {
				b.normals = append(b.normals, math3d.Vec3{Y: 1})
			}
		}
	}
	if b.hasUVs {
		if len(m.UVs) == n {
			b.uvs = append(b.uvs, m.UVs...)
		} else {
			for range n {
				b.uvs = append(b.uvs, math3d.Vec2{})
			}
		}
	}
	if b.hasUV2s {
		if len(m.UV2s) == n {
			b.uv2s = append(b.uv2s, m.UV2s...)
		} else {
			for range n {
				b.uv2s = append(b.uv2s, math3d.Vec2{})
			}
		}
	}
	if b.hasColors {
		if len(m.Colors) == n {
			b.colors = append(b.colors, m.Colors...)
		} else {
			for range n {
				b.colors = append(b.colors, core.Color(0xffffffff))
			}
		}
	}
	if b.hasLinearColors {
		if len(m.LinearColors) == n {
			b.linearColors = append(b.linearColors, m.LinearColors...)
		} else {
			for range n {
				b.linearColors = append(b.linearColors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
			}
		}
	}
	if b.hasTangents {
		if len(m.Tangents) == n {
			b.tangents = append(b.tangents, m.Tangents...)
		} else {
			for range n {
				b.tangents = append(b.tangents, math3d.Vec4{X: 1, W: 1})
			}
		}
	}
	if b.hasVertexColors {
		if len(vc) == n {
			b.vertexColors = append(b.vertexColors, vc...)
		} else {
			for range n {
				b.vertexColors = append(b.vertexColors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
			}
		}
	}

	b.faces = meshfaces.Append(b.faces, len(b.tris), m.Faces, meshfaces.Triangles(&m))
	if len(m.Indices) >= 3 {
		nt := len(m.Indices) / 3
		for i := range nt {
			b.tris = append(b.tris, [3]uint32{
				base + m.Indices[3*i],
				base + m.Indices[3*i+1],
				base + m.Indices[3*i+2],
			})
		}
	} else if n >= 3 {
		nt := n / 3
		for i := range nt {
			b.tris = append(b.tris, [3]uint32{
				base + uint32(3*i),
				base + uint32(3*i+1),
				base + uint32(3*i+2),
			})
		}
	}
}

// weldCrossCopySeams merges vertices from distinct array copies within eps metres using spatial hashing.
// When multiple vertices from another copy share the same position (e.g. hard-edge corners), a partner with
// a matching normal is preferred so sharp shading across copies stays intact.
func (b *arrayMeshBuilder) weldCrossCopySeams(eps float64) int {
	n := len(b.positions)
	if n == 0 || eps <= 0 {
		return 0
	}
	epsSq := eps * eps
	hasNormals := len(b.normals) == n

	cellOf := func(p math3d.Vec3) [3]int64 {
		return [3]int64{
			int64(math.Floor(float64(p.X) / eps)),
			int64(math.Floor(float64(p.Y) / eps)),
			int64(math.Floor(float64(p.Z) / eps)),
		}
	}

	grid := make(map[[3]int64][]uint32, n)
	remap := make([]uint32, n)
	keepOrder := make([]uint32, 0, n)
	welded := 0

	for i := range n {
		p := b.positions[i]
		c := cellOf(p)
		ci := b.copyIDs[i]

		bestNorm := -1
		bestAny := -1

		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, outIdx := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
						srcIdx := keepOrder[outIdx]
						if b.copyIDs[srcIdx] == ci {
							continue
						}
						if authormeshchair.Vec3DistSq64(b.positions[srcIdx], p) > epsSq {
							continue
						}
						if bestAny < 0 || int(outIdx) < bestAny {
							bestAny = int(outIdx)
						}
						if hasNormals {
							na := b.normals[srcIdx]
							nb := b.normals[i]
							dot := float64(na.X)*float64(nb.X) + float64(na.Y)*float64(nb.Y) + float64(na.Z)*float64(nb.Z)
							if dot >= 0.99 && (bestNorm < 0 || int(outIdx) < bestNorm) {
								bestNorm = int(outIdx)
							}
						}
					}
				}
			}
		}

		chosen := bestNorm
		if chosen < 0 {
			chosen = bestAny
		}
		if chosen >= 0 {
			remap[i] = uint32(chosen)
			welded++
			continue
		}

		outIdx := uint32(len(keepOrder))
		remap[i] = outIdx
		keepOrder = append(keepOrder, uint32(i))
		grid[c] = append(grid[c], outIdx)
	}

	if welded == 0 {
		return 0
	}

	sm := authormeshchair.SeamMesh{
		Positions:    b.positions,
		Normals:      b.normals,
		Uvs:          b.uvs,
		Uv2s:         b.uv2s,
		Colors:       b.colors,
		LinearColors: b.linearColors,
		Tangents:     b.tangents,
		VertexColors: b.vertexColors,
		Tris:         b.tris,
	}
	sm.RemapVertices(keepOrder)
	keptTris := make([][3]uint32, 0, len(sm.Tris))
	picked := make([]int, 0, len(sm.Tris))
	for ti, t := range sm.Tris {
		a, bv, c := remap[t[0]], remap[t[1]], remap[t[2]]
		if a == bv || bv == c || c == a {
			continue
		}
		keptTris = append(keptTris, [3]uint32{a, bv, c})
		picked = append(picked, ti)
	}
	b.positions = sm.Positions
	b.normals = sm.Normals
	b.uvs = sm.Uvs
	b.uv2s = sm.Uv2s
	b.colors = sm.Colors
	b.linearColors = sm.LinearColors
	b.tangents = sm.Tangents
	b.vertexColors = sm.VertexColors
	b.tris, b.faces = keptTris, meshfaces.Pick(b.faces, len(sm.Tris), picked)
	return welded
}

func (b *arrayMeshBuilder) ToMesh() (render3d.Mesh, []math3d.Vec4) {
	indices := make([]uint32, len(b.tris)*3)
	for i, t := range b.tris {
		indices[3*i] = t[0]
		indices[3*i+1] = t[1]
		indices[3*i+2] = t[2]
	}
	return render3d.Mesh{
		Positions:    b.positions,
		Normals:      b.normals,
		UVs:          b.uvs,
		UV2s:         b.uv2s,
		Colors:       b.colors,
		LinearColors: b.linearColors,
		Tangents:     b.tangents,
		Indices:      indices,
		Faces:        b.faces,
	}, b.vertexColors
}

func buildMergedArrayMesh(sources []arraySourcePart, transforms []math3d.Transform, uvOffset [2]float64, mergeEps float64, caps []arrayCap) (*scenemodel.Built, int) {
	groups, capGroups := assignArrayCapGroups(groupArraySourcesByMaterial(sources), caps)
	parts := make([]scenemodel.Part, 0, len(groups))
	totalMerged := 0
	bounds := math3d.AABBEmpty()

	for gi, g := range groups {
		members := slices.Clone(g.sources)
		for ci, c := range caps {
			for pi, s := range c.sources {
				if capGroups[ci][pi] == uint32(gi) {
					members = append(members, s)
				}
			}
		}
		builder := newArrayMeshBuilder(members)
		for ci, tr := range transforms {
			mat := tr.ToMat4()
			uvShift := [2]float64{float64(ci) * uvOffset[0], float64(ci) * uvOffset[1]}
			for _, srcPart := range g.sources {
				tm, vc := transformMeshCopy(srcPart.mesh, srcPart.vertexColors, mat, uvShift)
				builder.appendCopy(tm, vc, ci)
			}
		}
		for ci, c := range caps {
			mat := c.transform.ToMat4()
			for pi, s := range c.sources {
				if capGroups[ci][pi] != uint32(gi) {
					continue
				}
				tm, vc := transformMeshCopy(s.mesh, s.vertexColors, mat, [2]float64{})
				builder.appendCopy(tm, vc, len(transforms)+ci)
			}
		}
		if mergeEps > 0 {
			totalMerged += builder.weldCrossCopySeams(mergeEps)
		}
		mesh, vc := builder.ToMesh()
		for _, p := range mesh.Positions {
			bounds = bounds.ExpandPoint(p)
		}
		parts = append(parts, scenemodel.Part{
			Mesh:         mesh,
			VertexColors: vc,
			MeshID:       uint32(gi),
			Material:     g.material,
			MaterialID:   g.materialID,
		})
	}

	node := scene3d.NewNode("array")
	node.SetLocalBounds(bounds)
	built := &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{
			Objects: map[string]*scene3d.Node{"array": node},
		},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "array",
				Node:   node,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(groups),
	}
	return built, totalMerged
}

func buildSeparateArrayNodes(sources []arraySourcePart, transforms []math3d.Transform, uvOffset [2]float64, caps []arrayCap) *scenemodel.Built {
	groups, capGroups := assignArrayCapGroups(groupArraySourcesByMaterial(sources), caps)
	matIDByKey := make(map[uint32]uint32, len(groups))
	for _, g := range groups {
		for _, s := range g.sources {
			matIDByKey[s.materialKey] = g.materialID
		}
	}

	hasUVShift := uvOffset[0] != 0 || uvOffset[1] != 0
	root := scene3d.NewNode("array")
	objects := make(map[string]*scene3d.Node, len(transforms)+1)
	objects["array"] = root
	drawables := make([]*scenemodel.Drawable, 0, len(transforms))
	nextMeshID := uint32(0)

	for ci, tr := range transforms {
		name := fmt.Sprintf("copy_%03d", ci)
		node := scene3d.NewNode(name)
		node.SetLocal(tr)
		_ = root.AddChild(node)
		objects[name] = node

		uvShift := [2]float64{float64(ci) * uvOffset[0], float64(ci) * uvOffset[1]}
		parts := make([]scenemodel.Part, 0, len(sources))
		bounds := math3d.AABBEmpty()
		for si, s := range sources {
			m := cloneArrayMesh(s.mesh)
			if hasUVShift && len(m.UVs) > 0 {
				du, dv := float32(uvShift[0]), float32(uvShift[1])
				for vi := range m.UVs {
					m.UVs[vi].X += du
					m.UVs[vi].Y += dv
				}
			}
			for _, p := range m.Positions {
				bounds = bounds.ExpandPoint(p)
			}
			var meshID uint32
			if hasUVShift {
				meshID = nextMeshID
				nextMeshID++
			} else {
				meshID = uint32(si)
			}
			parts = append(parts, scenemodel.Part{
				Mesh:         m,
				VertexColors: slices.Clone(s.vertexColors),
				MeshID:       meshID,
				Material:     s.material,
				MaterialID:   matIDByKey[s.materialKey],
			})
		}
		node.SetLocalBounds(bounds)
		drawables = append(drawables, &scenemodel.Drawable{
			Object: name,
			Node:   node,
			Parts:  parts,
		})
	}

	meshCount := len(sources)
	if hasUVShift {
		meshCount = int(nextMeshID)
	}
	for ci, c := range caps {
		node := scene3d.NewNode(c.name)
		node.SetLocal(c.transform)
		_ = root.AddChild(node)
		objects[c.name] = node
		parts := make([]scenemodel.Part, 0, len(c.sources))
		bounds := math3d.AABBEmpty()
		for pi, s := range c.sources {
			m := cloneArrayMesh(s.mesh)
			for _, p := range m.Positions {
				bounds = bounds.ExpandPoint(p)
			}
			parts = append(parts, scenemodel.Part{
				Mesh:         m,
				VertexColors: slices.Clone(s.vertexColors),
				MeshID:       uint32(meshCount),
				Material:     s.material,
				MaterialID:   capGroups[ci][pi],
			})
			meshCount++
		}
		node.SetLocalBounds(bounds)
		drawables = append(drawables, &scenemodel.Drawable{Object: c.name, Node: node, Parts: parts})
	}
	return &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{
			Objects: objects,
		},
		Drawables: drawables,
		Meshes:    meshCount,
		Materials: len(groups),
	}
}

func cloneArrayMesh(m render3d.Mesh) render3d.Mesh {
	return render3d.Mesh{
		Positions:    slices.Clone(m.Positions),
		Normals:      slices.Clone(m.Normals),
		UVs:          slices.Clone(m.UVs),
		UV2s:         slices.Clone(m.UV2s),
		Colors:       slices.Clone(m.Colors),
		LinearColors: slices.Clone(m.LinearColors),
		Tangents:     slices.Clone(m.Tangents),
		Indices:      slices.Clone(m.Indices),
		Faces:        slices.Clone(m.Faces),
	}
}

// transformMeshCopy returns a copy of m transformed by mat, with normals transformed by the inverse-transpose
// of the upper 3x3, tangents rotated and handedness-adjusted, triangle winding flipped on negative determinant,
// and TEXCOORD_0 shifted by uvShift.
func transformMeshCopy(m render3d.Mesh, vc []math3d.Vec4, mat math3d.Mat4, uvShift [2]float64) (render3d.Mesh, []math3d.Vec4) {
	out := cloneArrayMesh(m)
	outVC := slices.Clone(vc)
	n := len(out.Positions)
	if n == 0 {
		return out, outVC
	}

	// Extract upper 3x3 in float64 for accurate determinant and inverse-transpose normal transform.
	a00, a01, a02 := float64(mat.At(0, 0)), float64(mat.At(0, 1)), float64(mat.At(0, 2))
	a10, a11, a12 := float64(mat.At(1, 0)), float64(mat.At(1, 1)), float64(mat.At(1, 2))
	a20, a21, a22 := float64(mat.At(2, 0)), float64(mat.At(2, 1)), float64(mat.At(2, 2))

	c00 := a11*a22 - a12*a21
	c01 := -(a10*a22 - a12*a20)
	c02 := a10*a21 - a11*a20
	c10 := -(a01*a22 - a02*a21)
	c11 := a00*a22 - a02*a20
	c12 := -(a00*a21 - a01*a20)
	c20 := a01*a12 - a02*a11
	c21 := -(a00*a12 - a02*a10)
	c22 := a00*a11 - a01*a10

	det := a00*c00 + a01*c01 + a02*c02
	// Cofactor matrix is det * (M^-1)^T; scaling by sign(det) keeps outward orientation even under negative scale.
	nSign := 1.0
	if det < 0 {
		nSign = -1.0
	}
	useCofactor := math.Abs(det) > 1e-18

	for i, p := range out.Positions {
		out.Positions[i] = mat.TransformPoint(p)
	}

	if len(out.Normals) == n {
		for i, nm := range out.Normals {
			x, y, z := float64(nm.X), float64(nm.Y), float64(nm.Z)
			var nx, ny, nz float64
			if useCofactor {
				nx = nSign * (c00*x + c01*y + c02*z)
				ny = nSign * (c10*x + c11*y + c12*z)
				nz = nSign * (c20*x + c21*y + c22*z)
			} else {
				nx = a00*x + a01*y + a02*z
				ny = a10*x + a11*y + a12*z
				nz = a20*x + a21*y + a22*z
			}
			if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > 1e-12 {
				out.Normals[i] = math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)}
			}
		}
	}

	if len(out.Tangents) == n {
		wSign := float32(1)
		if det < 0 {
			wSign = -1
		}
		for i, tg := range out.Tangents {
			x, y, z := float64(tg.X), float64(tg.Y), float64(tg.Z)
			tx := a00*x + a01*y + a02*z
			ty := a10*x + a11*y + a12*z
			tz := a20*x + a21*y + a22*z
			if l := math.Sqrt(tx*tx + ty*ty + tz*tz); l > 1e-12 {
				out.Tangents[i] = math3d.Vec4{
					X: float32(tx / l),
					Y: float32(ty / l),
					Z: float32(tz / l),
					W: tg.W * wSign,
				}
			} else {
				out.Tangents[i].W *= wSign
			}
		}
	}

	if (uvShift[0] != 0 || uvShift[1] != 0) && len(out.UVs) == n {
		du, dv := float32(uvShift[0]), float32(uvShift[1])
		for i := range out.UVs {
			out.UVs[i].X += du
			out.UVs[i].Y += dv
		}
	}

	if det < 0 {
		if len(out.Indices) >= 3 {
			for i := 0; i+2 < len(out.Indices); i += 3 {
				out.Indices[i+1], out.Indices[i+2] = out.Indices[i+2], out.Indices[i+1]
			}
		} else if n >= 3 {
			indices := make([]uint32, n)
			for i := 0; i+2 < n; i += 3 {
				indices[i] = uint32(i)
				indices[i+1] = uint32(i + 2)
				indices[i+2] = uint32(i + 1)
			}
			out.Indices = indices
		}
	}

	return out, outVC
}

// MeasureArray reports the counts and bounds of b, whose nodes are the instances of a transforms file.
func MeasureArray(b *scenemodel.Built, copies int) MeshArrayReport {
	return measureArrayReport(b, MeshArrayOptions{Mode: "transforms", SeparateNodes: true}, copies, 0)
}

func measureArrayReport(b *scenemodel.Built, opts MeshArrayOptions, copies, mergedVerts int) MeshArrayReport {
	rep := MeshArrayReport{
		Mode:           opts.Mode,
		Copies:         copies,
		MergedVertices: mergedVerts,
		Nodes:          len(b.Drawables),
		SeparateNodes:  opts.SeparateNodes,
	}
	minP := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxP := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasVerts := false

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		wm := d.Node.WorldMatrix()
		for _, p := range d.Parts {
			rep.Parts++
			rep.Vertices += len(p.Mesh.Positions)
			if len(p.Mesh.Indices) >= 3 {
				rep.Triangles += len(p.Mesh.Indices) / 3
			} else {
				rep.Triangles += len(p.Mesh.Positions) / 3
			}
			for _, pos := range p.Mesh.Positions {
				wp := wm.TransformPoint(pos)
				hasVerts = true
				x, y, z := float64(wp.X), float64(wp.Y), float64(wp.Z)
				if x < minP[0] {
					minP[0] = x
				}
				if y < minP[1] {
					minP[1] = y
				}
				if z < minP[2] {
					minP[2] = z
				}
				if x > maxP[0] {
					maxP[0] = x
				}
				if y > maxP[1] {
					maxP[1] = y
				}
				if z > maxP[2] {
					maxP[2] = z
				}
			}
		}
	}
	if hasVerts {
		rep.Bounds = &ArrayBounds{
			Min:    roundVec3Array(minP),
			Max:    roundVec3Array(maxP),
			Size:   roundVec3Array([3]float64{maxP[0] - minP[0], maxP[1] - minP[1], maxP[2] - minP[2]}),
			Center: roundVec3Array([3]float64{(minP[0] + maxP[0]) * 0.5, (minP[1] + maxP[1]) * 0.5, (minP[2] + maxP[2]) * 0.5}),
		}
	}
	return rep
}

func roundVec3Array(v [3]float64) [3]float64 {
	return [3]float64{
		math.Round(v[0]*10000) / 10000,
		math.Round(v[1]*10000) / 10000,
		math.Round(v[2]*10000) / 10000,
	}
}

func isFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func isFiniteVec3(v [3]float64) bool {
	return isFiniteFloat(v[0]) && isFiniteFloat(v[1]) && isFiniteFloat(v[2])
}
