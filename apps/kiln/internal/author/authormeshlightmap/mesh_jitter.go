package authormeshlightmap

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mjtrDefaultAmount    = 0.05
	mjtrDefaultFrequency = 2.0
	mjtrDefaultSeed      = int64(1)
	mjtrWeldScale        = 1e5
	mjtrLockBaseEps      = 1e-4
	mjtrEps              = 1e-12
)

// MeshJitterOptions configures JitterMeshBuilt and JitterMeshGLB.
type MeshJitterOptions struct {
	// Amount is the maximum displacement magnitude in metres (> 0, default 0.05).
	Amount float64
	// Mode selects the displacement distribution: "uniform", "normal", or "axes" (default "uniform").
	Mode string
	// Axes selects which spatial axes are displaced: non-empty subset of x, y, z (case-insensitive, default "xyz").
	Axes string
	// Uniformity blends between sharp per-vertex hash jitter (0.0) and smooth spatially-coherent 3D value noise (1.0).
	Uniformity float64
	// Frequency is the spatial frequency in cycles/metre for the smooth noise component (> 0, default 2.0).
	Frequency float64
	// Seed is the deterministic hash seed (default 1).
	Seed int64
	// LockBase pins vertices near minY so grounded assets stay flush on the base plane.
	LockBase bool
	// RecomputeNormals recomputes smooth vertex normals (and refreshes tangents when present) after jittering.
	RecomputeNormals bool
}

// DefaultMeshJitterOptions returns the default organic vertex jitter options.
func DefaultMeshJitterOptions() MeshJitterOptions {
	return MeshJitterOptions{
		Amount:           mjtrDefaultAmount,
		Mode:             "uniform",
		Axes:             "xyz",
		Uniformity:       0.0,
		Frequency:        mjtrDefaultFrequency,
		Seed:             mjtrDefaultSeed,
		LockBase:         false,
		RecomputeNormals: true,
	}
}

// ParseMeshJitterMode validates and normalizes a jitter displacement mode.
func ParseMeshJitterMode(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "uniform":
		return "uniform", nil
	case "normal":
		return "normal", nil
	case "axes":
		return "axes", nil
	default:
		return "", fmt.Errorf("meshjitter: mode %q must be uniform, normal or axes", s)
	}
}

// ParseMeshJitterAxes validates and canonicalizes an axis subset string (e.g. "ZX" -> "xz").
func ParseMeshJitterAxes(s string) (string, error) {
	mask, err := mjtrParseAxesMask(s)
	if err != nil {
		return "", err
	}
	return mask.Canonical(), nil
}

// MeshJitterReport summarizes a JitterMeshBuilt or JitterMeshGLB run.
type MeshJitterReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	VerticesProcessed   int        `json:"verticesProcessed"`
	UniquePositions     int        `json:"uniquePositions"`
	VerticesLocked      int        `json:"verticesLocked"`
	MaxDisplacement     float64    `json:"maxDisplacement"`
	MeanDisplacement    float64    `json:"meanDisplacement"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
	Mode                string     `json:"mode"`
	Axes                string     `json:"axes,omitempty"`
	Amount              float64    `json:"amount"`
	Uniformity          float64    `json:"uniformity,omitempty"`
	Frequency           float64    `json:"frequency,omitempty"`
	Seed                int64      `json:"seed"`
	LockBase            bool       `json:"lockBase,omitempty"`
	RecomputeNormals    bool       `json:"recomputeNormals,omitempty"`
}

type mjtrAxisMask struct {
	x, y, z bool
}

func (m mjtrAxisMask) Canonical() string {
	var b strings.Builder
	if m.x {
		b.WriteByte('x')
	}
	if m.y {
		b.WriteByte('y')
	}
	if m.z {
		b.WriteByte('z')
	}
	return b.String()
}

func mjtrParseAxesMask(s string) (mjtrAxisMask, error) {
	trimmed := strings.ToLower(strings.TrimSpace(s))
	if trimmed == "" {
		return mjtrAxisMask{}, fmt.Errorf("meshjitter: axes %q must contain at least one of x, y, z", s)
	}
	var mask mjtrAxisMask
	for i := range len(trimmed) {
		switch trimmed[i] {
		case 'x':
			mask.x = true
		case 'y':
			mask.y = true
		case 'z':
			mask.z = true
		default:
			return mjtrAxisMask{}, fmt.Errorf("meshjitter: invalid axis %q in %q (allowed: x, y, z)", string(trimmed[i]), s)
		}
	}
	return mask, nil
}

func mjtrNormalizeOptions(o *MeshJitterOptions) (mjtrAxisMask, error) {
	if !mjtrIsFiniteFloat(o.Amount) || o.Amount <= 0 {
		return mjtrAxisMask{}, fmt.Errorf("meshjitter: amount must be finite and > 0, got %v", o.Amount)
	}
	if !mjtrIsFiniteFloat(o.Uniformity) || o.Uniformity < 0 || o.Uniformity > 1 {
		return mjtrAxisMask{}, fmt.Errorf("meshjitter: uniformity must be in [0, 1], got %v", o.Uniformity)
	}
	if !mjtrIsFiniteFloat(o.Frequency) || o.Frequency <= 0 {
		return mjtrAxisMask{}, fmt.Errorf("meshjitter: frequency must be finite and > 0, got %v", o.Frequency)
	}

	if strings.TrimSpace(o.Mode) == "" {
		o.Mode = "uniform"
	} else {
		mode, err := ParseMeshJitterMode(o.Mode)
		if err != nil {
			return mjtrAxisMask{}, err
		}
		o.Mode = mode
	}

	var mask mjtrAxisMask
	if strings.TrimSpace(o.Axes) == "" {
		mask = mjtrAxisMask{x: true, y: true, z: true}
		o.Axes = "xyz"
	} else {
		var err error
		mask, err = mjtrParseAxesMask(o.Axes)
		if err != nil {
			return mjtrAxisMask{}, err
		}
		o.Axes = mask.Canonical()
	}
	return mask, nil
}

type mjtrPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mjtrPartRef struct {
	mesh        *render3d.Mesh
	wm          math3d.Mat4
	invM3       math3d.Mat3
	normalM3    math3d.Mat3
	isIdentity  bool
	isLOD       bool
	spatialIDs  []int
	worldPos    [][3]float64
	needTangent bool
}

// JitterMeshBuilt applies deterministic welded-position vertex jitter to all visible
// drawable parts in b in place. Coincident vertices across UV or hard-edge splits share
// the exact same quantized position key and receive identical displacement, preventing seams
// from tearing apart.
func JitterMeshBuilt(b *scenemodel.Built, opts MeshJitterOptions) (MeshJitterReport, error) {
	if b == nil {
		return MeshJitterReport{}, errors.New("meshjitter: nil built scene")
	}
	mask, err := mjtrNormalizeOptions(&opts)
	if err != nil {
		return MeshJitterReport{}, err
	}

	rep := MeshJitterReport{
		Mode:             opts.Mode,
		Axes:             opts.Axes,
		Amount:           mjtrCleanZero64(opts.Amount),
		Uniformity:       mjtrCleanZero64(opts.Uniformity),
		Frequency:        mjtrCleanZero64(opts.Frequency),
		Seed:             opts.Seed,
		LockBase:         opts.LockBase,
		RecomputeNormals: opts.RecomputeNormals,
	}

	ident := math3d.Mat4Identity()
	refs := make([]mjtrPartRef, 0)
	primaryPrims := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mjtrNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		m3 := wm.Mat3()
		invM3 := math3d.Mat3Identity()
		normalM3 := math3d.Mat3Identity()
		if !isIdent {
			if inv, ok := m3.Inverse(); ok {
				invM3 = inv
				normalM3 = inv.Transpose()
			} else {
				normalM3 = m3
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			primaryPrims++
			needTan := len(p.Mesh.Tangents) == len(p.Mesh.Positions) && len(p.Mesh.Tangents) > 0
			refs = append(refs, mjtrPartRef{
				mesh:        &p.Mesh,
				wm:          wm,
				invM3:       invM3,
				normalM3:    normalM3,
				isIdentity:  isIdent,
				isLOD:       false,
				needTangent: needTan,
			})
			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				lodNeedTan := len(lod.Mesh.Tangents) == len(lod.Mesh.Positions) && len(lod.Mesh.Tangents) > 0
				refs = append(refs, mjtrPartRef{
					mesh:        &lod.Mesh,
					wm:          wm,
					invM3:       invM3,
					normalM3:    normalM3,
					isIdentity:  isIdent,
					isLOD:       true,
					needTangent: lodNeedTan,
				})
			}
		}
	}

	rep.PrimitivesProcessed = primaryPrims
	if len(refs) == 0 {
		return rep, nil
	}

	// Pass 1: group all vertices globally by 1e-5 quantized world position so UV and hard-edge splits stay welded.
	keyToSpatial := make(map[mjtrPosKey]int)
	var keys []mjtrPosKey
	var canonicalPos [][3]float64
	primarySpatialSeen := make(map[int]struct{})
	minY := math.Inf(1)
	hasMinY := false

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh
		n := len(m.Positions)
		ref.spatialIDs = make([]int, n)
		ref.worldPos = make([][3]float64, n)

		for i, pos := range m.Positions {
			wp := pos
			if !ref.isIdentity {
				wp = ref.wm.TransformPoint(pos)
			}
			wx, wy, wz := float64(wp.X), float64(wp.Y), float64(wp.Z)
			ref.worldPos[i] = [3]float64{wx, wy, wz}

			key := mjtrQuantizePos(wx, wy, wz)
			sid, ok := keyToSpatial[key]
			if !ok {
				sid = len(keys)
				keyToSpatial[key] = sid
				keys = append(keys, key)
				canonicalPos = append(canonicalPos, [3]float64{
					float64(key.X) / mjtrWeldScale,
					float64(key.Y) / mjtrWeldScale,
					float64(key.Z) / mjtrWeldScale,
				})
			}
			ref.spatialIDs[i] = sid

			if !ref.isLOD {
				primarySpatialSeen[sid] = struct{}{}
				if mjtrIsFiniteFloat(wy) && wy < minY {
					minY = wy
					hasMinY = true
				}
			}
		}
		if !ref.isLOD {
			rep.VerticesProcessed += n
		}
	}
	rep.UniquePositions = len(primarySpatialSeen)

	numSpatial := len(keys)

	// Pass 2: compute welded world-space normals per spatial group (required for normal mode).
	var weldedNormals [][3]float64
	if opts.Mode == "normal" {
		weldedNormals = mjtrComputeWeldedWorldNormals(refs, numSpatial)
	}

	// Pass 3: compute deterministic world-space displacement vector per unique quantized position.
	spatialDelta := make([][3]float64, numSpatial)
	spatialLocked := make([]bool, numSpatial)

	for sid := range numSpatial {
		p := canonicalPos[sid]
		if opts.LockBase && hasMinY && p[1] <= minY+mjtrLockBaseEps {
			spatialLocked[sid] = true
			continue
		}
		key := keys[sid]
		var nrm [3]float64
		if len(weldedNormals) > 0 {
			nrm = weldedNormals[sid]
		}
		spatialDelta[sid] = mjtrComputeDisplacement(key, p, nrm, opts, mask)
	}

	// Pass 4: apply welded displacements, optionally recompute normals, and collect metrics.
	var finalMin, finalMax [3]float64
	hasFinalBounds := false
	var sumDisp, maxDisp float64
	dispCount := 0
	vertsLocked := 0

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh

		for i, sid := range ref.spatialIDs {
			if spatialLocked[sid] {
				if !ref.isLOD {
					vertsLocked++
				}
			} else {
				deltaW := spatialDelta[sid]
				if deltaW[0] != 0 || deltaW[1] != 0 || deltaW[2] != 0 {
					var dlx, dly, dlz float64
					if ref.isIdentity {
						dlx, dly, dlz = deltaW[0], deltaW[1], deltaW[2]
					} else {
						dl := ref.invM3.MulVec3(math3d.Vec3{
							X: float32(deltaW[0]),
							Y: float32(deltaW[1]),
							Z: float32(deltaW[2]),
						})
						dlx, dly, dlz = float64(dl.X), float64(dl.Y), float64(dl.Z)
					}
					orig := m.Positions[i]
					m.Positions[i] = math3d.Vec3{
						X: mjtrCleanZero32(float32(float64(orig.X) + dlx)),
						Y: mjtrCleanZero32(float32(float64(orig.Y) + dly)),
						Z: mjtrCleanZero32(float32(float64(orig.Z) + dlz)),
					}
				}
			}
		}

		if opts.RecomputeNormals {
			mjtrRecalcSmoothNormals(m)
			if ref.needTangent {
				mjtrRefreshTangents(m)
			}
		}

		if !ref.isLOD {
			for i, pos := range m.Positions {
				wp := pos
				if !ref.isIdentity {
					wp = ref.wm.TransformPoint(pos)
				}
				if mjtrIsFiniteVec3(wp) {
					w64 := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
					mjtrIncludeBounds(w64, &finalMin, &finalMax, &hasFinalBounds)
					ow := ref.worldPos[i]
					dx, dy, dz := w64[0]-ow[0], w64[1]-ow[1], w64[2]-ow[2]
					dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
					sumDisp += dist
					if dist > maxDisp {
						maxDisp = dist
					}
					dispCount++
				}
			}
		}
	}

	rep.VerticesLocked = vertsLocked
	rep.MaxDisplacement = mjtrCleanZero64(maxDisp)
	if dispCount > 0 {
		rep.MeanDisplacement = mjtrCleanZero64(sumDisp / float64(dispCount))
	}
	if hasFinalBounds {
		rep.BoundsMin = mjtrCleanVec3_64(finalMin)
		rep.BoundsMax = mjtrCleanVec3_64(finalMax)
	}
	return rep, nil
}

// JitterMeshGLB loads inPath, applies deterministic seam-welded vertex jitter,
// updates bounds and optionally recomputes normals, and writes the resulting GLB
// atomically to outPath.
func JitterMeshGLB(inPath, outPath string, opts MeshJitterOptions) (MeshJitterReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshJitterReport{}, errors.New("meshjitter: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshJitterReport{}, errors.New("meshjitter: output path is required")
	}
	if _, err := mjtrNormalizeOptions(&opts); err != nil {
		return MeshJitterReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshJitterReport{}, fmt.Errorf("meshjitter: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshJitterReport{}, fmt.Errorf("meshjitter: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshJitterReport{}, fmt.Errorf("meshjitter: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshJitterReport{}, fmt.Errorf("meshjitter: load %s: %s", inPath, d.Message)
			}
		}
		return MeshJitterReport{}, fmt.Errorf("meshjitter: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := JitterMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshJitterReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshJitterReport{}, fmt.Errorf("meshjitter: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshJitterReport{}, fmt.Errorf("meshjitter: mkdir: %w", err)
	}
	if err := mjtrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshJitterReport{}, fmt.Errorf("meshjitter: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mjtrComputeDisplacement(
	key mjtrPosKey,
	pos [3]float64,
	weldedNormal [3]float64,
	opts MeshJitterOptions,
	mask mjtrAxisMask,
) [3]float64 {
	u := opts.Uniformity
	freq := opts.Frequency
	seed := opts.Seed

	switch opts.Mode {
	case "normal":
		rVal := mjtrHashSigned(key.X, key.Y, key.Z, seed, 0)
		var nVal float64
		if u > 0 {
			nVal = mjtrValueNoise3D(pos[0]*freq, pos[1]*freq, pos[2]*freq, seed, 0)
		}
		mag := ((1.0-u)*rVal + u*nVal) * opts.Amount
		return [3]float64{
			weldedNormal[0] * mag,
			weldedNormal[1] * mag,
			weldedNormal[2] * mag,
		}

	case "axes":
		var out [3]float64
		if mask.x {
			rx := mjtrHashSigned(key.X, key.Y, key.Z, seed, 1)
			var nx float64
			if u > 0 {
				nx = mjtrValueNoise3D(pos[0]*freq, pos[1]*freq, pos[2]*freq, seed, 1)
			}
			out[0] = ((1.0-u)*rx + u*nx) * opts.Amount
		}
		if mask.y {
			ry := mjtrHashSigned(key.X, key.Y, key.Z, seed, 2)
			var ny float64
			if u > 0 {
				ny = mjtrValueNoise3D(pos[0]*freq, pos[1]*freq, pos[2]*freq, seed, 2)
			}
			out[1] = ((1.0-u)*ry + u*ny) * opts.Amount
		}
		if mask.z {
			rz := mjtrHashSigned(key.X, key.Y, key.Z, seed, 3)
			var nz float64
			if u > 0 {
				nz = mjtrValueNoise3D(pos[0]*freq, pos[1]*freq, pos[2]*freq, seed, 3)
			}
			out[2] = ((1.0-u)*rz + u*nz) * opts.Amount
		}
		return out

	default: // "uniform"
		rv := mjtrHashUnitSphere(key, seed)
		var nv [3]float64
		if u > 0 {
			nv = mjtrValueNoiseVec3(pos[0]*freq, pos[1]*freq, pos[2]*freq, seed)
		}
		vx := (1.0-u)*rv[0] + u*nv[0]
		vy := (1.0-u)*rv[1] + u*nv[1]
		vz := (1.0-u)*rv[2] + u*nv[2]
		if !mask.x {
			vx = 0
		}
		if !mask.y {
			vy = 0
		}
		if !mask.z {
			vz = 0
		}
		return [3]float64{
			vx * opts.Amount,
			vy * opts.Amount,
			vz * opts.Amount,
		}
	}
}

// --- Deterministic position-keyed hashing and smooth 3D value noise ---

func mjtrSplitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func mjtrHashUint64(ix, iy, iz, seed, channel int64) uint64 {
	h := uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(channel)*0xbf58476d1ce4e5b9
	h = mjtrSplitMix64(h ^ uint64(ix)*0x517cc1b727220a95)
	h = mjtrSplitMix64(h ^ uint64(iy)*0x2545f4914f6cdd1d)
	h = mjtrSplitMix64(h ^ uint64(iz)*0x94d049bb133111eb)
	return h
}

// mjtrHashUnit returns a deterministic float64 in [0, 1).
func mjtrHashUnit(ix, iy, iz, seed, channel int64) float64 {
	h := mjtrHashUint64(ix, iy, iz, seed, channel)
	return float64(h>>11) * (1.0 / (1 << 53))
}

// mjtrHashSigned returns a deterministic float64 in [-1, 1].
func mjtrHashSigned(ix, iy, iz, seed, channel int64) float64 {
	return mjtrHashUnit(ix, iy, iz, seed, channel)*2.0 - 1.0
}

// mjtrHashUnitSphere maps a quantized vertex position deterministically to a point inside the unit sphere.
func mjtrHashUnitSphere(key mjtrPosKey, seed int64) [3]float64 {
	u1 := mjtrHashUnit(key.X, key.Y, key.Z, seed, 10)
	u2 := mjtrHashUnit(key.X, key.Y, key.Z, seed, 11)
	u3 := mjtrHashUnit(key.X, key.Y, key.Z, seed, 12)

	cosTheta := 2.0*u1 - 1.0
	sinTheta := math.Sqrt(max(0.0, 1.0-cosTheta*cosTheta))
	phi := 2.0 * math.Pi * u2
	r := math.Cbrt(u3)

	return [3]float64{
		r * sinTheta * math.Cos(phi),
		r * cosTheta,
		r * sinTheta * math.Sin(phi),
	}
}

func mjtrFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func mjtrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

// mjtrValueNoise3D evaluates smooth, spatially-coherent 3D value noise in [-1, 1].
func mjtrValueNoise3D(x, y, z float64, seed, channel int64) float64 {
	x0 := int64(math.Floor(x))
	y0 := int64(math.Floor(y))
	z0 := int64(math.Floor(z))

	fx := mjtrFade(x - float64(x0))
	fy := mjtrFade(y - float64(y0))
	fz := mjtrFade(z - float64(z0))

	c000 := mjtrHashSigned(x0, y0, z0, seed, channel+100)
	c100 := mjtrHashSigned(x0+1, y0, z0, seed, channel+100)
	c010 := mjtrHashSigned(x0, y0+1, z0, seed, channel+100)
	c110 := mjtrHashSigned(x0+1, y0+1, z0, seed, channel+100)
	c001 := mjtrHashSigned(x0, y0, z0+1, seed, channel+100)
	c101 := mjtrHashSigned(x0+1, y0, z0+1, seed, channel+100)
	c011 := mjtrHashSigned(x0, y0+1, z0+1, seed, channel+100)
	c111 := mjtrHashSigned(x0+1, y0+1, z0+1, seed, channel+100)

	x00 := mjtrLerp(c000, c100, fx)
	x10 := mjtrLerp(c010, c110, fx)
	x01 := mjtrLerp(c001, c101, fx)
	x11 := mjtrLerp(c011, c111, fx)

	y0v := mjtrLerp(x00, x10, fy)
	y1v := mjtrLerp(x01, x11, fy)

	return mjtrLerp(y0v, y1v, fz)
}

// mjtrValueNoiseVec3 returns a smooth 3D noise vector clamped inside the unit sphere.
func mjtrValueNoiseVec3(x, y, z float64, seed int64) [3]float64 {
	vx := mjtrValueNoise3D(x, y, z, seed, 21)
	vy := mjtrValueNoise3D(x, y, z, seed, 22)
	vz := mjtrValueNoise3D(x, y, z, seed, 23)
	l := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if l > 1.0 {
		vx /= l
		vy /= l
		vz /= l
	}
	return [3]float64{vx, vy, vz}
}

// --- Welded normals and geometry helpers ---

func mjtrNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mjtrQuantizePos(x, y, z float64) mjtrPosKey {
	return mjtrPosKey{
		X: int64(math.Round(x * mjtrWeldScale)),
		Y: int64(math.Round(y * mjtrWeldScale)),
		Z: int64(math.Round(z * mjtrWeldScale)),
	}
}

func mjtrExtractTriangles(m *render3d.Mesh) [][3]int {
	n := len(m.Positions)
	if len(m.Indices) >= 3 {
		tris := make([][3]int, 0, len(m.Indices)/3)
		for i := 0; i+2 < len(m.Indices); i += 3 {
			i0, i1, i2 := int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
			if i0 >= 0 && i0 < n && i1 >= 0 && i1 < n && i2 >= 0 && i2 < n {
				tris = append(tris, [3]int{i0, i1, i2})
			}
		}
		return tris
	}
	tris := make([][3]int, 0, n/3)
	for i := 0; i+2 < n; i += 3 {
		tris = append(tris, [3]int{i, i + 1, i + 2})
	}
	return tris
}

func mjtrTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= mjtrEps || !mjtrIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mjtrCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= mjtrEps || lv <= mjtrEps {
		return 0
	}
	dot := (ux*vx + uy*vy + uz*vz) / (lu * lv)
	if dot < -1 {
		dot = -1
	} else if dot > 1 {
		dot = 1
	}
	return math.Acos(dot)
}

func mjtrComputeWeldedWorldNormals(refs []mjtrPartRef, numSpatial int) [][3]float64 {
	acc := make([][3]float64, numSpatial)
	fallback := make([][3]float64, numSpatial)
	hasFallback := make([]bool, numSpatial)

	for ri := range refs {
		ref := &refs[ri]
		if ref.isLOD {
			continue
		}
		tris := mjtrExtractTriangles(ref.mesh)
		for _, tri := range tris {
			p0 := ref.worldPos[tri[0]]
			p1 := ref.worldPos[tri[1]]
			p2 := ref.worldPos[tri[2]]
			fn, area := mjtrTriangleNormalArea(p0, p1, p2)
			if area <= 0 {
				continue
			}
			angles := [3]float64{
				mjtrCornerAngle(p0, p1, p2),
				mjtrCornerAngle(p1, p2, p0),
				mjtrCornerAngle(p2, p0, p1),
			}
			for c := range 3 {
				sid := ref.spatialIDs[tri[c]]
				w := area * angles[c]
				if w <= 1e-18 {
					w = angles[c]
				}
				if w <= 1e-18 {
					w = area
				}
				acc[sid][0] += fn[0] * w
				acc[sid][1] += fn[1] * w
				acc[sid][2] += fn[2] * w
				if !hasFallback[sid] {
					fallback[sid] = fn
					hasFallback[sid] = true
				}
			}
		}
	}

	// Fallback to existing vertex normals for vertices without non-degenerate primary triangles.
	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh
		if len(m.Normals) != len(m.Positions) {
			continue
		}
		for i, nrm := range m.Normals {
			sid := ref.spatialIDs[i]
			if hasFallback[sid] {
				continue
			}
			wn := nrm
			if !ref.isIdentity {
				wn = ref.normalM3.MulVec3(nrm)
			}
			nx, ny, nz := float64(wn.X), float64(wn.Y), float64(wn.Z)
			if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > mjtrEps {
				fallback[sid] = [3]float64{nx / l, ny / l, nz / l}
				hasFallback[sid] = true
			}
		}
	}

	out := make([][3]float64, numSpatial)
	for sid := range numSpatial {
		a := acc[sid]
		if l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2]); l > mjtrEps {
			out[sid] = [3]float64{a[0] / l, a[1] / l, a[2] / l}
		} else if hasFallback[sid] {
			out[sid] = fallback[sid]
		} else {
			out[sid] = [3]float64{0, 1, 0}
		}
	}
	return out
}

func mjtrRecalcSmoothNormals(m *render3d.Mesh) {
	tris := mjtrExtractTriangles(m)
	n := len(m.Positions)
	if n == 0 || len(tris) == 0 {
		return
	}

	vertToSpatial := make([]int, n)
	keyToSpatial := make(map[mjtrPosKey]int, n)
	nextSpatial := 0
	for i, p := range m.Positions {
		key := mjtrQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
		if sid, ok := keyToSpatial[key]; ok {
			vertToSpatial[i] = sid
		} else {
			keyToSpatial[key] = nextSpatial
			vertToSpatial[i] = nextSpatial
			nextSpatial++
		}
	}

	acc := make([][3]float64, nextSpatial)
	fallback := make([][3]float64, nextSpatial)
	hasFallback := make([]bool, nextSpatial)

	for _, tri := range tris {
		p0 := [3]float64{float64(m.Positions[tri[0]].X), float64(m.Positions[tri[0]].Y), float64(m.Positions[tri[0]].Z)}
		p1 := [3]float64{float64(m.Positions[tri[1]].X), float64(m.Positions[tri[1]].Y), float64(m.Positions[tri[1]].Z)}
		p2 := [3]float64{float64(m.Positions[tri[2]].X), float64(m.Positions[tri[2]].Y), float64(m.Positions[tri[2]].Z)}
		fn, area := mjtrTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mjtrCornerAngle(p0, p1, p2),
			mjtrCornerAngle(p1, p2, p0),
			mjtrCornerAngle(p2, p0, p1),
		}
		for c := range 3 {
			s := vertToSpatial[tri[c]]
			w := area * angles[c]
			if w <= 1e-18 {
				w = angles[c]
			}
			if w <= 1e-18 {
				w = area
			}
			acc[s][0] += fn[0] * w
			acc[s][1] += fn[1] * w
			acc[s][2] += fn[2] * w
			if !hasFallback[s] {
				fallback[s] = fn
				hasFallback[s] = true
			}
		}
	}

	groupNorm := make([]math3d.Vec3, nextSpatial)
	for s := range nextSpatial {
		sx, sy, sz := acc[s][0], acc[s][1], acc[s][2]
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > mjtrEps {
			groupNorm[s] = math3d.Vec3{
				X: mjtrCleanZero32(float32(sx / l)),
				Y: mjtrCleanZero32(float32(sy / l)),
				Z: mjtrCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: mjtrCleanZero32(float32(fn[0])),
				Y: mjtrCleanZero32(float32(fn[1])),
				Z: mjtrCleanZero32(float32(fn[2])),
			}
		} else {
			groupNorm[s] = math3d.Vec3{Y: 1}
		}
	}

	outNorm := make([]math3d.Vec3, n)
	for i := range n {
		outNorm[i] = groupNorm[vertToSpatial[i]]
	}
	m.Normals = outNorm
}

func mjtrRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
}

func mjtrIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mjtrIsFiniteVec3(v math3d.Vec3) bool {
	return mjtrIsFiniteFloat(float64(v.X)) &&
		mjtrIsFiniteFloat(float64(v.Y)) &&
		mjtrIsFiniteFloat(float64(v.Z))
}

func mjtrCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mjtrCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mjtrCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mjtrCleanZero64(v[0]),
		mjtrCleanZero64(v[1]),
		mjtrCleanZero64(v[2]),
	}
}

func mjtrIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
	if !*hasBounds {
		*bMin = p
		*bMax = p
		*hasBounds = true
		return
	}
	bMin[0] = min(bMin[0], p[0])
	bMin[1] = min(bMin[1], p[1])
	bMin[2] = min(bMin[2], p[2])
	bMax[0] = max(bMax[0], p[0])
	bMax[1] = max(bMax[1], p[1])
	bMax[2] = max(bMax[2], p[2])
}

func mjtrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshjitter-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
