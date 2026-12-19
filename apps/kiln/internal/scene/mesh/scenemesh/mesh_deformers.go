package scenemesh

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"go.yaml.in/yaml/v3"
)

// LatticeInterp selects the 3D interpolation kernel for FFD lattice deformation.
type LatticeInterp string

const (
	LatticeInterpBernstein LatticeInterp = "bernstein"
	LatticeInterpLinear    LatticeInterp = "linear"
)

// LatticeOffset specifies a sparse displacement delta at control point (I, J, K).
type LatticeOffset struct {
	I     int        `yaml:"i"`
	J     int        `yaml:"j"`
	K     int        `yaml:"k"`
	Delta [3]float64 `yaml:"delta"`
}

// LatticeSpec defines a 3D Free-Form Deformation (FFD) lattice mapped onto a mesh's world bounding box.
type LatticeSpec struct {
	Dims    [3]int          `yaml:"dims"`
	Interp  LatticeInterp   `yaml:"interp"`
	Points  [][3]float64    `yaml:"points"`
	Offsets []LatticeOffset `yaml:"offsets"`
}

// CastShape selects the target geometric shape for the Cast deformer.
type CastShape string

const (
	CastSphere   CastShape = "sphere"
	CastCylinder CastShape = "cylinder"
	CastCuboid   CastShape = "cuboid"
)

// WaveAxis selects how the Wave deformer measures spatial phase.
type WaveAxis string

const (
	WaveAxisRadial WaveAxis = "radial"
	WaveAxisX      WaveAxis = "x"
	WaveAxisY      WaveAxis = "y"
	WaveAxisZ      WaveAxis = "z"
)

const maxLatticeDim = 64

type compiledLattice struct {
	nx, ny, nz int
	interp     LatticeInterp
	deltas     [][3]float64
	binomX     []float64
	binomY     []float64
	binomZ     []float64
}

// LoadLatticeFile reads and strictly decodes a YAML FFD lattice specification from path.
func LoadLatticeFile(path string) (*LatticeSpec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseLatticeYAML(data)
}

// ParseLatticeYAML strictly decodes and validates a YAML FFD lattice specification.
func ParseLatticeYAML(data []byte) (*LatticeSpec, error) {
	var spec LatticeSpec
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&spec); err != nil && err != io.EOF {
		return nil, err
	}
	if _, err := CompileLattice(&spec); err != nil {
		return nil, err
	}
	return &spec, nil
}

func CompileLattice(spec *LatticeSpec) (*compiledLattice, error) {
	if spec == nil {
		return nil, fmt.Errorf("lattice spec is nil")
	}
	nx, ny, nz := spec.Dims[0], spec.Dims[1], spec.Dims[2]
	if nx < 2 || ny < 2 || nz < 2 || nx > maxLatticeDim || ny > maxLatticeDim || nz > maxLatticeDim {
		return nil, fmt.Errorf("lattice dims must each be in [2, %d], got %v", maxLatticeDim, spec.Dims)
	}
	interp := LatticeInterp(strings.ToLower(strings.TrimSpace(string(spec.Interp))))
	if interp == "" {
		interp = LatticeInterpBernstein
	}
	switch interp {
	case LatticeInterpBernstein, LatticeInterpLinear:
	default:
		return nil, fmt.Errorf("lattice interp must be linear or bernstein, got %q", spec.Interp)
	}

	total := nx * ny * nz
	deltas := make([][3]float64, total)
	if len(spec.Points) > 0 {
		if len(spec.Points) != total {
			return nil, fmt.Errorf("lattice points length %d does not match dims %dx%dx%d (%d)", len(spec.Points), nx, ny, nz, total)
		}
		for idx, pt := range spec.Points {
			if !scenecore2.FiniteVec3(pt) {
				return nil, fmt.Errorf("lattice points[%d] must be finite, got %v", idx, pt)
			}
			deltas[idx] = pt
		}
	}
	for oi, off := range spec.Offsets {
		if off.I < 0 || off.I >= nx || off.J < 0 || off.J >= ny || off.K < 0 || off.K >= nz {
			return nil, fmt.Errorf("lattice offsets[%d] index (%d,%d,%d) out of bounds for dims %v", oi, off.I, off.J, off.K, spec.Dims)
		}
		if !scenecore2.FiniteVec3(off.Delta) {
			return nil, fmt.Errorf("lattice offsets[%d] delta must be finite, got %v", oi, off.Delta)
		}
		idx := (off.I*ny+off.J)*nz + off.K
		deltas[idx][0] += off.Delta[0]
		deltas[idx][1] += off.Delta[1]
		deltas[idx][2] += off.Delta[2]
	}

	cl := &compiledLattice{
		nx:     nx,
		ny:     ny,
		nz:     nz,
		interp: interp,
		deltas: deltas,
	}
	if interp == LatticeInterpBernstein {
		cl.binomX = binomialRow(nx - 1)
		cl.binomY = binomialRow(ny - 1)
		cl.binomZ = binomialRow(nz - 1)
	}
	return cl, nil
}

func binomialRow(n int) []float64 {
	row := make([]float64, n+1)
	row[0] = 1
	for i := 1; i <= n; i++ {
		row[i] = row[i-1] * float64(n-i+1) / float64(i)
	}
	return row
}

func bernsteinBasis(n int, binom []float64, t float64) []float64 {
	out := make([]float64, n+1)
	omt := 1.0 - t
	for i := 0; i <= n; i++ {
		out[i] = binom[i] * math.Pow(t, float64(i)) * math.Pow(omt, float64(n-i))
	}
	return out
}

// applyLattice deforms world position p using FFD lattice cl mapped onto bounding box b.
func ApplyLattice(p math3d.Vec3, b math3d.AABB, cl *compiledLattice) math3d.Vec3 {
	sz := b.Size()
	u, v, w := 0.5, 0.5, 0.5
	if sz.X >= 1e-6 {
		u = min(max(float64(p.X-b.Min.X)/float64(sz.X), 0.0), 1.0)
	}
	if sz.Y >= 1e-6 {
		v = min(max(float64(p.Y-b.Min.Y)/float64(sz.Y), 0.0), 1.0)
	}
	if sz.Z >= 1e-6 {
		w = min(max(float64(p.Z-b.Min.Z)/float64(sz.Z), 0.0), 1.0)
	}

	var dx, dy, dz float64
	if cl.interp == LatticeInterpLinear {
		fx := u * float64(cl.nx-1)
		fy := v * float64(cl.ny-1)
		fz := w * float64(cl.nz-1)
		i0 := min(int(math.Floor(fx)), cl.nx-2)
		j0 := min(int(math.Floor(fy)), cl.ny-2)
		k0 := min(int(math.Floor(fz)), cl.nz-2)
		tx, ty, tz := fx-float64(i0), fy-float64(j0), fz-float64(k0)
		wx := [2]float64{1 - tx, tx}
		wy := [2]float64{1 - ty, ty}
		wz := [2]float64{1 - tz, tz}
		for di := range 2 {
			for dj := range 2 {
				wxy := wx[di] * wy[dj]
				base := ((i0+di)*cl.ny + (j0 + dj)) * cl.nz
				for dk := range 2 {
					weight := wxy * wz[dk]
					d := cl.deltas[base+k0+dk]
					dx += weight * d[0]
					dy += weight * d[1]
					dz += weight * d[2]
				}
			}
		}
	} else {
		bx := bernsteinBasis(cl.nx-1, cl.binomX, u)
		by := bernsteinBasis(cl.ny-1, cl.binomY, v)
		bz := bernsteinBasis(cl.nz-1, cl.binomZ, w)
		for i := range cl.nx {
			bxi := bx[i]
			for j := range cl.ny {
				bxy := bxi * by[j]
				base := (i*cl.ny + j) * cl.nz
				for k := range cl.nz {
					weight := bxy * bz[k]
					d := cl.deltas[base+k]
					dx += weight * d[0]
					dy += weight * d[1]
					dz += weight * d[2]
				}
			}
		}
	}

	return math3d.Vec3{
		X: p.X + float32(dx),
		Y: p.Y + float32(dy),
		Z: p.Z + float32(dz),
	}
}

// applyCast morphs world position p toward a sphere, cylinder (around Y), or cuboid centered at b.Center().
func ApplyCast(p math3d.Vec3, b math3d.AABB, shape CastShape, factor, radius float64) math3d.Vec3 {
	if factor == 0 {
		return p
	}
	c := b.Center()
	sz := b.Size()
	hx, hy, hz := float64(sz.X)*0.5, float64(sz.Y)*0.5, float64(sz.Z)*0.5

	r := radius
	if r <= 0 {
		switch shape {
		case CastCylinder:
			r = max(hx, hz)
			if r < 1e-6 {
				r = max(hx, max(hy, hz))
			}
		default:
			r = max(hx, max(hy, hz))
		}
	}
	if r < 1e-9 {
		return p
	}

	dx := float64(p.X - c.X)
	dy := float64(p.Y - c.Y)
	dz := float64(p.Z - c.Z)

	tx, ty, tz := float64(p.X), float64(p.Y), float64(p.Z)
	switch shape {
	case CastCylinder:
		rXZ := math.Hypot(dx, dz)
		if rXZ > 1e-12 {
			scale := r / rXZ
			tx = float64(c.X) + dx*scale
			tz = float64(c.Z) + dz*scale
		}
	case CastCuboid:
		m := max(math.Abs(dx), max(math.Abs(dy), math.Abs(dz)))
		if m > 1e-12 {
			scale := r / m
			tx = float64(c.X) + dx*scale
			ty = float64(c.Y) + dy*scale
			tz = float64(c.Z) + dz*scale
		}
	default: // CastSphere
		l := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if l > 1e-12 {
			scale := r / l
			tx = float64(c.X) + dx*scale
			ty = float64(c.Y) + dy*scale
			tz = float64(c.Z) + dz*scale
		}
	}

	return math3d.Vec3{
		X: float32(float64(p.X) + factor*(tx-float64(p.X))),
		Y: float32(float64(p.Y) + factor*(ty-float64(p.Y))),
		Z: float32(float64(p.Z) + factor*(tz-float64(p.Z))),
	}
}

// applyWave displaces world position p along +Y by a radial or directional sine wave.
func ApplyWave(p math3d.Vec3, b math3d.AABB, axis WaveAxis, height, width, speed, offset float64) math3d.Vec3 {
	if height == 0 || width <= 0 {
		return p
	}
	c := b.Center()
	var dist float64
	switch axis {
	case WaveAxisX:
		dist = float64(p.X - c.X)
	case WaveAxisY:
		dist = float64(p.Y - c.Y)
	case WaveAxisZ:
		dist = float64(p.Z - c.Z)
	default: // WaveAxisRadial
		dist = math.Hypot(float64(p.X-c.X), float64(p.Z-c.Z))
	}
	phase := 2.0 * math.Pi * (dist/width - speed*offset)
	dy := height * math.Sin(phase)
	return math3d.Vec3{X: p.X, Y: p.Y + float32(dy), Z: p.Z}
}

// applyShear linearly shears world position p along dir proportional to normalized position along axis.
func ApplyShear(p math3d.Vec3, b math3d.AABB, axis, dir string, amount float64) math3d.Vec3 {
	if amount == 0 || axis == dir {
		return p
	}
	ax := scenesculpt.AxisIdx(axis)
	di := scenesculpt.AxisIdx(dir)
	sz := b.Size()
	span := float64(vecAxis(sz, ax))
	if span < 1e-6 {
		return p
	}
	t := float64(vecAxis(p, ax)-vecAxis(b.Min, ax)) / span
	delta := float32(amount * span * t)
	return setVecAxis(p, di, vecAxis(p, di)+delta)
}

// applyStretch applies volume-preserving squash-and-stretch along axis centered at b.Center().
func ApplyStretch(p math3d.Vec3, b math3d.AABB, axis string, factor float64) math3d.Vec3 {
	if factor == 0 {
		return p
	}
	sAxis := max(0.05, 1.0+factor)
	sPerp := 1.0 / math.Sqrt(sAxis)
	c := b.Center()
	dx := float64(p.X - c.X)
	dy := float64(p.Y - c.Y)
	dz := float64(p.Z - c.Z)
	switch axis {
	case "x":
		return math3d.Vec3{
			X: c.X + float32(dx*sAxis),
			Y: c.Y + float32(dy*sPerp),
			Z: c.Z + float32(dz*sPerp),
		}
	case "z":
		return math3d.Vec3{
			X: c.X + float32(dx*sPerp),
			Y: c.Y + float32(dy*sPerp),
			Z: c.Z + float32(dz*sAxis),
		}
	default: // "y"
		return math3d.Vec3{
			X: c.X + float32(dx*sPerp),
			Y: c.Y + float32(dy*sAxis),
			Z: c.Z + float32(dz*sPerp),
		}
	}
}

// resolveLattice loads and compiles the lattice configured on opts, if any, before entering world space.
func ResolveLattice(opts MeshModifiersOptions) (*compiledLattice, error) {
	if !opts.HasLattice() {
		return nil, nil
	}
	spec := opts.Lattice
	if spec == nil {
		var err error
		spec, err = LoadLatticeFile(opts.LatticePath)
		if err != nil {
			return nil, fmt.Errorf("-lattice %s: %w", opts.LatticePath, err)
		}
	}
	cl, err := CompileLattice(spec)
	if err != nil {
		return nil, fmt.Errorf("-lattice: %w", err)
	}
	return cl, nil
}

// applyExtraDeformers runs lattice, cast, wave, shear and stretch inside an active world-space pass.
func ApplyExtraDeformers(ctx context.Context, b *scenemodel.Built, opts MeshModifiersOptions, cl *compiledLattice, mm *MeshMutator) error {
	if cl != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
		if bounds, ok := WorkingBounds(b); ok {
			if err := deformScenePositions(b, mm, "-lattice", func(p math3d.Vec3) math3d.Vec3 {
				return ApplyLattice(p, bounds, cl)
			}); err != nil {
				return err
			}
		}
	}

	if opts.HasCast() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if bounds, ok := WorkingBounds(b); ok {
			if err := deformScenePositions(b, mm, "-cast", func(p math3d.Vec3) math3d.Vec3 {
				return ApplyCast(p, bounds, opts.CastShape, opts.CastFactor, opts.CastRadius)
			}); err != nil {
				return err
			}
		}
	}

	if opts.HasWave() {
		if err := ctx.Err(); err != nil {
			return err
		}
		axis := opts.WaveAxis
		if axis == "" {
			axis = WaveAxisRadial
		}
		speed := opts.WaveSpeed
		if !opts.WaveSpeedSet && speed == 0 {
			speed = 1
		}
		if bounds, ok := WorkingBounds(b); ok {
			if err := deformScenePositions(b, mm, "-wave", func(p math3d.Vec3) math3d.Vec3 {
				return ApplyWave(p, bounds, axis, opts.WaveHeight, opts.WaveWidth, speed, opts.WaveOffset)
			}); err != nil {
				return err
			}
		}
	}

	if opts.HasShear() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if bounds, ok := WorkingBounds(b); ok {
			if err := deformScenePositions(b, mm, "-shear", func(p math3d.Vec3) math3d.Vec3 {
				return ApplyShear(p, bounds, opts.ShearAxis, opts.ShearDir, opts.ShearAmount)
			}); err != nil {
				return err
			}
		}
	}

	if opts.HasStretch() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if bounds, ok := WorkingBounds(b); ok {
			if err := deformScenePositions(b, mm, "-stretch", func(p math3d.Vec3) math3d.Vec3 {
				return ApplyStretch(p, bounds, opts.StretchAxis, opts.StretchFactor)
			}); err != nil {
				return err
			}
		}
	}

	return nil
}
