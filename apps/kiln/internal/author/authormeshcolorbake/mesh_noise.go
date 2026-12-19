package authormeshcolorbake

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultMeshNoiseAmplitude is the default surface displacement magnitude in metres.
	DefaultMeshNoiseAmplitude = 0.05
	// DefaultMeshNoiseFrequency is the default spatial frequency of the 3D noise field.
	DefaultMeshNoiseFrequency = 2.0
	// DefaultMeshNoiseOctaves is the default fractal octave count.
	DefaultMeshNoiseOctaves = 4
	// MinMeshNoiseOctaves is the minimum supported octave count.
	MinMeshNoiseOctaves = 1
	// MaxMeshNoiseOctaves is the maximum supported octave count.
	MaxMeshNoiseOctaves = 8
	// DefaultMeshNoisePinMargin is the default normalized bottom height ramp for PinBottom.
	DefaultMeshNoisePinMargin = 0.15
	// MinMeshNoisePinMargin is the minimum PinMargin fraction.
	MinMeshNoisePinMargin = 0.01
	// MaxMeshNoisePinMargin is the maximum PinMargin fraction.
	MaxMeshNoisePinMargin = 0.5
	// DefaultMeshNoiseSeed is the default deterministic noise seed.
	DefaultMeshNoiseSeed int64 = 1

	mnoiPosInvTol = 1e5 // 1e-5 m spatial quantization tolerance for seam welding
	mnoiEps       = 1e-12
)

// MeshNoiseType selects the procedural 3D noise function used to displace vertices.
type MeshNoiseType string

const (
	MeshNoiseTypeFBM        MeshNoiseType = "fbm"
	MeshNoiseTypeRidged     MeshNoiseType = "ridged"
	MeshNoiseTypeVoronoi    MeshNoiseType = "voronoi"
	MeshNoiseTypeTurbulence MeshNoiseType = "turbulence"
)

// ListMeshNoiseTypes returns all supported procedural 3D mesh noise types in canonical order.
func ListMeshNoiseTypes() []MeshNoiseType {
	return []MeshNoiseType{
		MeshNoiseTypeFBM,
		MeshNoiseTypeRidged,
		MeshNoiseTypeVoronoi,
		MeshNoiseTypeTurbulence,
	}
}

// ParseMeshNoiseType validates a mesh noise type name.
func ParseMeshNoiseType(s string) (MeshNoiseType, error) {
	switch MeshNoiseType(strings.ToLower(strings.TrimSpace(s))) {
	case MeshNoiseTypeFBM:
		return MeshNoiseTypeFBM, nil
	case MeshNoiseTypeRidged:
		return MeshNoiseTypeRidged, nil
	case MeshNoiseTypeVoronoi:
		return MeshNoiseTypeVoronoi, nil
	case MeshNoiseTypeTurbulence:
		return MeshNoiseTypeTurbulence, nil
	default:
		return "", fmt.Errorf("unknown noise type %q (want fbm, ridged, voronoi or turbulence)", s)
	}
}

// MeshNoiseAxis selects the displacement direction for mesh noise.
type MeshNoiseAxis string

const (
	MeshNoiseAxisNormal MeshNoiseAxis = "normal"
	MeshNoiseAxisX      MeshNoiseAxis = "x"
	MeshNoiseAxisY      MeshNoiseAxis = "y"
	MeshNoiseAxisZ      MeshNoiseAxis = "z"
	MeshNoiseAxisRadial MeshNoiseAxis = "radial"
)

// ListMeshNoiseAxes returns all supported displacement axes in canonical order.
func ListMeshNoiseAxes() []MeshNoiseAxis {
	return []MeshNoiseAxis{
		MeshNoiseAxisNormal,
		MeshNoiseAxisX,
		MeshNoiseAxisY,
		MeshNoiseAxisZ,
		MeshNoiseAxisRadial,
	}
}

// ParseMeshNoiseAxis validates a mesh noise displacement axis name.
func ParseMeshNoiseAxis(s string) (MeshNoiseAxis, error) {
	switch MeshNoiseAxis(strings.ToLower(strings.TrimSpace(s))) {
	case MeshNoiseAxisNormal:
		return MeshNoiseAxisNormal, nil
	case MeshNoiseAxisX:
		return MeshNoiseAxisX, nil
	case MeshNoiseAxisY:
		return MeshNoiseAxisY, nil
	case MeshNoiseAxisZ:
		return MeshNoiseAxisZ, nil
	case MeshNoiseAxisRadial:
		return MeshNoiseAxisRadial, nil
	default:
		return "", fmt.Errorf("unknown axis %q (want normal, x, y, z or radial)", s)
	}
}

// MeshNoiseOptions configures ApplyMeshNoiseGLB and ApplyMeshNoiseBuilt.
type MeshNoiseOptions struct {
	Type             MeshNoiseType
	Axis             MeshNoiseAxis
	Amplitude        float64
	Frequency        float64
	Octaves          int
	PinBottom        bool
	PinMargin        float64
	Seed             int64
	RecalcNormals    bool
	RecalcNormalsSet bool
}

// DefaultMeshNoiseOptions returns default options for procedural 3D surface displacement.
func DefaultMeshNoiseOptions() MeshNoiseOptions {
	return MeshNoiseOptions{
		Type:             MeshNoiseTypeFBM,
		Axis:             MeshNoiseAxisNormal,
		Amplitude:        DefaultMeshNoiseAmplitude,
		Frequency:        DefaultMeshNoiseFrequency,
		Octaves:          DefaultMeshNoiseOctaves,
		PinBottom:        false,
		PinMargin:        DefaultMeshNoisePinMargin,
		Seed:             DefaultMeshNoiseSeed,
		RecalcNormals:    true,
		RecalcNormalsSet: true,
	}
}

func (o *MeshNoiseOptions) mnoiNormalize() error {
	if strings.TrimSpace(string(o.Type)) == "" {
		o.Type = MeshNoiseTypeFBM
	} else {
		t, err := ParseMeshNoiseType(string(o.Type))
		if err != nil {
			return fmt.Errorf("meshnoise: %w", err)
		}
		o.Type = t
	}

	if strings.TrimSpace(string(o.Axis)) == "" {
		o.Axis = MeshNoiseAxisNormal
	} else {
		ax, err := ParseMeshNoiseAxis(string(o.Axis))
		if err != nil {
			return fmt.Errorf("meshnoise: %w", err)
		}
		o.Axis = ax
	}

	if !mnoiFinite(o.Amplitude) || o.Amplitude < 0 {
		return fmt.Errorf("meshnoise: amplitude must be finite and >= 0, got %v", o.Amplitude)
	}

	if o.Frequency == 0 {
		o.Frequency = DefaultMeshNoiseFrequency
	}
	if !mnoiFinite(o.Frequency) || o.Frequency <= 0 {
		return fmt.Errorf("meshnoise: frequency must be finite and > 0, got %v", o.Frequency)
	}

	if o.Octaves == 0 {
		o.Octaves = DefaultMeshNoiseOctaves
	}
	if o.Octaves < MinMeshNoiseOctaves || o.Octaves > MaxMeshNoiseOctaves {
		return fmt.Errorf("meshnoise: octaves must be in [%d, %d], got %d", MinMeshNoiseOctaves, MaxMeshNoiseOctaves, o.Octaves)
	}

	if o.PinMargin == 0 {
		o.PinMargin = DefaultMeshNoisePinMargin
	}
	if !mnoiFinite(o.PinMargin) || o.PinMargin < MinMeshNoisePinMargin || o.PinMargin > MaxMeshNoisePinMargin {
		return fmt.Errorf("meshnoise: pin-margin must be in [%.2f, %.2f], got %v", MinMeshNoisePinMargin, MaxMeshNoisePinMargin, o.PinMargin)
	}

	if !o.RecalcNormalsSet {
		o.RecalcNormals = true
	}
	return nil
}

// MeshNoiseReport summarizes the procedural noise displacement applied to a mesh or GLB.
type MeshNoiseReport struct {
	Input        string        `json:"input,omitempty"`
	Output       string        `json:"output,omitempty"`
	Type         MeshNoiseType `json:"type"`
	Axis         MeshNoiseAxis `json:"axis"`
	Amplitude    float64       `json:"amplitude"`
	Frequency    float64       `json:"frequency"`
	Octaves      int           `json:"octaves"`
	Seed         int64         `json:"seed"`
	Vertices     int           `json:"vertices"`
	Triangles    int           `json:"triangles"`
	MeanDisp     float64       `json:"meanDisp"`
	MaxDisp      float64       `json:"maxDisp"`
	BoundsBefore [2][3]float64 `json:"boundsBefore"`
	BoundsAfter  [2][3]float64 `json:"boundsAfter"`
}

// ApplyMeshNoiseGLB loads a GLB from inPath, applies deterministic 3D procedural surface noise
// with seam-safe position-keyed displacement, recalculates normals/tangents when enabled, and
// writes the resulting GLB atomically to outPath.
func ApplyMeshNoiseGLB(inPath, outPath string, opts MeshNoiseOptions) (MeshNoiseReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshNoiseReport{}, errors.New("meshnoise: empty input path")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshNoiseReport{}, errors.New("meshnoise: empty output path")
	}
	if err := opts.mnoiNormalize(); err != nil {
		return MeshNoiseReport{}, err
	}

	absModel, err := filepath.Abs(inPath)
	if err != nil {
		return MeshNoiseReport{}, fmt.Errorf("meshnoise: resolve input path: %w", err)
	}
	if _, err := os.Stat(absModel); err != nil {
		return MeshNoiseReport{}, fmt.Errorf("meshnoise: stat input %s: %w", inPath, err)
	}

	mDir := filepath.Dir(absModel)
	mStem := mnoiSanitizeSlug(strings.TrimSuffix(filepath.Base(absModel), filepath.Ext(absModel)))
	if mStem == "" {
		mStem = "model"
	}
	wrapper := filepath.Join(mDir, "_kiln_meshnoise_wrapper.scene.yaml")
	sc, _, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(mStem, mStem, filepath.Base(absModel)), scenecore2.LoadOptions{FS: os.DirFS(mDir)})
	if err != nil || sc == nil || sc.Built == nil {
		if err != nil {
			return MeshNoiseReport{}, fmt.Errorf("meshnoise: load %s: %w", inPath, err)
		}
		return MeshNoiseReport{}, fmt.Errorf("meshnoise: failed to load %s", inPath)
	}

	rep, err := ApplyMeshNoiseBuilt(sc.Built, opts)
	if err != nil {
		return MeshNoiseReport{}, err
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshNoiseReport{}, fmt.Errorf("meshnoise: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshNoiseReport{}, fmt.Errorf("meshnoise: create output dir: %w", err)
	}
	if err := mnoiWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshNoiseReport{}, fmt.Errorf("meshnoise: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

type mnoiPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mnoiPartRef struct {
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

// ApplyMeshNoiseBuilt displaces vertices of every visible drawable part in b in place using
// deterministic 3D procedural noise evaluated strictly from quantized world-space position
// and welded smooth normals so split UV and material seams never tear apart.
func ApplyMeshNoiseBuilt(b *scenemodel.Built, opts MeshNoiseOptions) (MeshNoiseReport, error) {
	if b == nil {
		return MeshNoiseReport{}, errors.New("meshnoise: nil built scene")
	}
	if err := opts.mnoiNormalize(); err != nil {
		return MeshNoiseReport{}, err
	}

	rep := MeshNoiseReport{
		Type:      opts.Type,
		Axis:      opts.Axis,
		Amplitude: opts.Amplitude,
		Frequency: opts.Frequency,
		Octaves:   opts.Octaves,
		Seed:      opts.Seed,
	}

	ident := math3d.Mat4Identity()
	var refs []mnoiPartRef
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mnoiNodeVisible(d.Node) {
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
			needTan := len(p.Mesh.Tangents) > 0 || p.Material.NormalTexture != nil
			refs = append(refs, mnoiPartRef{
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
				refs = append(refs, mnoiPartRef{
					mesh:        &lod.Mesh,
					wm:          wm,
					invM3:       invM3,
					normalM3:    normalM3,
					isIdentity:  isIdent,
					isLOD:       true,
					needTangent: needTan || len(lod.Mesh.Tangents) > 0,
				})
			}
		}
	}

	if len(refs) == 0 {
		return rep, nil
	}

	// Pass 1: group all vertices globally by quantized world position and compute BoundsBefore.
	keyToSpatial := make(map[mnoiPosKey]int)
	var canonicalPos [][3]float64
	var minB, maxB [3]float64
	hasBounds := false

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

			key := mnoiQuantizePos(wx, wy, wz)
			sid, ok := keyToSpatial[key]
			if !ok {
				sid = len(canonicalPos)
				keyToSpatial[key] = sid
				canonicalPos = append(canonicalPos, [3]float64{
					float64(key.X) / mnoiPosInvTol,
					float64(key.Y) / mnoiPosInvTol,
					float64(key.Z) / mnoiPosInvTol,
				})
			}
			ref.spatialIDs[i] = sid

			if !ref.isLOD {
				if !hasBounds {
					minB = [3]float64{wx, wy, wz}
					maxB = [3]float64{wx, wy, wz}
					hasBounds = true
				} else {
					minB[0] = min(minB[0], wx)
					minB[1] = min(minB[1], wy)
					minB[2] = min(minB[2], wz)
					maxB[0] = max(maxB[0], wx)
					maxB[1] = max(maxB[1], wy)
					maxB[2] = max(maxB[2], wz)
				}
			}
		}

		if !ref.isLOD {
			rep.Vertices += n
			rep.Triangles += mnoiTriCount(*m)
		}
	}

	if hasBounds {
		rep.BoundsBefore = [2][3]float64{mnoiCleanVec3(minB), mnoiCleanVec3(maxB)}
	}

	numSpatial := len(canonicalPos)
	center := [3]float64{
		0.5 * (minB[0] + maxB[0]),
		0.5 * (minB[1] + maxB[1]),
		0.5 * (minB[2] + maxB[2]),
	}
	minY := minB[1]
	height := maxB[1] - minB[1]

	// Pass 2: compute welded world-space normals per spatial group (needed for normal axis and radial fallback).
	weldedNormals := mnoiComputeWeldedWorldNormals(refs, numSpatial)

	// Pass 3: compute deterministic world-space displacement vector per spatial group.
	spatialDelta := make([][3]float64, numSpatial)
	if opts.Amplitude > 0 {
		for sid := range numSpatial {
			p := canonicalPos[sid]
			mask := 1.0
			if opts.PinBottom && height > mnoiEps {
				h := (p[1] - minY) / height
				if h <= 0 {
					mask = 0
				} else if h < opts.PinMargin {
					t := h / opts.PinMargin
					mask = t * t * (3.0 - 2.0*t)
				}
			}
			if mask == 0 {
				continue
			}

			val := mnoiEvalNoise(opts.Type, p[0], p[1], p[2], opts.Frequency, opts.Octaves, opts.Seed)
			dir := mnoiAxisDirection(opts.Axis, p, center, weldedNormals[sid])
			mag := val * opts.Amplitude * mask
			dx := dir[0] * mag
			dy := dir[1] * mag
			dz := dir[2] * mag

			if opts.PinBottom && p[1]+dy < minY {
				dy = minY - p[1]
			}
			spatialDelta[sid] = [3]float64{dx, dy, dz}
		}
	}

	// Pass 4: apply displacements to mesh vertices, accumulate displacement metrics and BoundsAfter.
	var afterMin, afterMax [3]float64
	hasAfter := false
	var sumDisp, maxDisp float64
	dispCount := 0

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh
		if opts.Amplitude > 0 {
			for i, sid := range ref.spatialIDs {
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
						X: mnoiCleanZero32(float32(float64(orig.X) + dlx)),
						Y: mnoiCleanZero32(float32(float64(orig.Y) + dly)),
						Z: mnoiCleanZero32(float32(float64(orig.Z) + dlz)),
					}
				}
			}
		}

		if opts.RecalcNormals {
			mnoiRecalcSmoothNormals(m)
			if ref.needTangent || (len(m.UVs) == len(m.Positions) && len(m.Normals) == len(m.Positions)) {
				mnoiRefreshTangents(m)
			}
		}

		if !ref.isLOD {
			for i, pos := range m.Positions {
				wp := pos
				if !ref.isIdentity {
					wp = ref.wm.TransformPoint(pos)
				}
				wx, wy, wz := float64(wp.X), float64(wp.Y), float64(wp.Z)
				if !hasAfter {
					afterMin = [3]float64{wx, wy, wz}
					afterMax = [3]float64{wx, wy, wz}
					hasAfter = true
				} else {
					afterMin[0] = min(afterMin[0], wx)
					afterMin[1] = min(afterMin[1], wy)
					afterMin[2] = min(afterMin[2], wz)
					afterMax[0] = max(afterMax[0], wx)
					afterMax[1] = max(afterMax[1], wy)
					afterMax[2] = max(afterMax[2], wz)
				}
				ow := ref.worldPos[i]
				dx, dy, dz := wx-ow[0], wy-ow[1], wz-ow[2]
				dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
				sumDisp += dist
				if dist > maxDisp {
					maxDisp = dist
				}
				dispCount++
			}
		}
	}

	if hasAfter {
		rep.BoundsAfter = [2][3]float64{mnoiCleanVec3(afterMin), mnoiCleanVec3(afterMax)}
	}
	if dispCount > 0 {
		rep.MeanDisp = mnoiCleanZero(sumDisp / float64(dispCount))
		rep.MaxDisp = mnoiCleanZero(maxDisp)
	}
	return rep, nil
}

func mnoiQuantizePos(x, y, z float64) mnoiPosKey {
	return mnoiPosKey{
		X: int64(math.Round(x * mnoiPosInvTol)),
		Y: int64(math.Round(y * mnoiPosInvTol)),
		Z: int64(math.Round(z * mnoiPosInvTol)),
	}
}

func mnoiComputeWeldedWorldNormals(refs []mnoiPartRef, numSpatial int) [][3]float64 {
	acc := make([][3]float64, numSpatial)
	fallback := make([][3]float64, numSpatial)
	hasFallback := make([]bool, numSpatial)

	for ri := range refs {
		ref := &refs[ri]
		if ref.isLOD {
			continue
		}
		m := ref.mesh
		tris := mnoiExtractTriangles(m)
		for _, tri := range tris {
			p0 := ref.worldPos[tri[0]]
			p1 := ref.worldPos[tri[1]]
			p2 := ref.worldPos[tri[2]]
			fn, area := mnoiTriangleNormalArea(p0, p1, p2)
			if area <= 0 {
				continue
			}
			angles := [3]float64{
				mnoiCornerAngle(p0, p1, p2),
				mnoiCornerAngle(p1, p2, p0),
				mnoiCornerAngle(p2, p0, p1),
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

	// Fallback to existing vertex normals if a spatial group had only degenerate or LOD triangles.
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
			if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > mnoiEps {
				fallback[sid] = [3]float64{nx / l, ny / l, nz / l}
				hasFallback[sid] = true
			}
		}
	}

	out := make([][3]float64, numSpatial)
	for sid := range numSpatial {
		a := acc[sid]
		if l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2]); l > mnoiEps {
			out[sid] = [3]float64{a[0] / l, a[1] / l, a[2] / l}
		} else if hasFallback[sid] {
			out[sid] = fallback[sid]
		} else {
			out[sid] = [3]float64{0, 1, 0}
		}
	}
	return out
}

func mnoiAxisDirection(axis MeshNoiseAxis, pos, center, weldedNormal [3]float64) [3]float64 {
	switch axis {
	case MeshNoiseAxisX:
		return [3]float64{1, 0, 0}
	case MeshNoiseAxisY:
		return [3]float64{0, 1, 0}
	case MeshNoiseAxisZ:
		return [3]float64{0, 0, 1}
	case MeshNoiseAxisRadial:
		rx, ry, rz := pos[0]-center[0], pos[1]-center[1], pos[2]-center[2]
		if l := math.Sqrt(rx*rx + ry*ry + rz*rz); l > mnoiEps {
			return [3]float64{rx / l, ry / l, rz / l}
		}
		return weldedNormal
	default:
		return weldedNormal
	}
}

func mnoiRecalcSmoothNormals(m *render3d.Mesh) {
	tris := mnoiExtractTriangles(m)
	n := len(m.Positions)
	if n == 0 || len(tris) == 0 {
		return
	}

	vertToSpatial := make([]int, n)
	keyToSpatial := make(map[mnoiPosKey]int, n)
	nextSpatial := 0
	for i, p := range m.Positions {
		key := mnoiQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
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
		p0 := mnoiVec3To64(m.Positions[tri[0]])
		p1 := mnoiVec3To64(m.Positions[tri[1]])
		p2 := mnoiVec3To64(m.Positions[tri[2]])
		fn, area := mnoiTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mnoiCornerAngle(p0, p1, p2),
			mnoiCornerAngle(p1, p2, p0),
			mnoiCornerAngle(p2, p0, p1),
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
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > mnoiEps {
			groupNorm[s] = math3d.Vec3{
				X: mnoiCleanZero32(float32(sx / l)),
				Y: mnoiCleanZero32(float32(sy / l)),
				Z: mnoiCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: mnoiCleanZero32(float32(fn[0])),
				Y: mnoiCleanZero32(float32(fn[1])),
				Z: mnoiCleanZero32(float32(fn[2])),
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

func mnoiRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
	if len(m.Tangents) > 0 {
		m.Tangents = nil
	}
}

// --- Deterministic 3D Procedural Noise ---

func mnoiEvalNoise(noiseType MeshNoiseType, x, y, z, freq float64, octaves int, seed int64) float64 {
	switch noiseType {
	case MeshNoiseTypeRidged:
		return mnoiRidged3D(x, y, z, freq, octaves, seed)
	case MeshNoiseTypeVoronoi:
		return mnoiVoronoiFBM3D(x, y, z, freq, octaves, seed)
	case MeshNoiseTypeTurbulence:
		return mnoiTurbulence3D(x, y, z, freq, octaves, seed)
	default:
		return mnoiFBM3D(x, y, z, freq, octaves, seed)
	}
}

func mnoiFBM3D(x, y, z, freq float64, octaves int, seed int64) float64 {
	var sum, norm float64
	amp := 1.0
	f := freq
	for o := range octaves {
		sum += amp * mnoiGradNoise3D(x*f, y*f, z*f, seed+int64(o)*1013)
		norm += amp
		amp *= 0.5
		f *= 2.0
	}
	if norm == 0 {
		return 0
	}
	return mnoiClamp(sum/norm, -1, 1)
}

func mnoiRidged3D(x, y, z, freq float64, octaves int, seed int64) float64 {
	var sum, norm float64
	amp := 1.0
	f := freq
	for o := range octaves {
		n := 1.0 - math.Abs(mnoiGradNoise3D(x*f, y*f, z*f, seed+int64(o)*1013))
		n *= n
		sum += amp * n
		norm += amp
		amp *= 0.5
		f *= 2.0
	}
	if norm == 0 {
		return 0
	}
	return mnoiClamp(2.0*(sum/norm)-1.0, -1, 1)
}

func mnoiTurbulence3D(x, y, z, freq float64, octaves int, seed int64) float64 {
	var sum, norm float64
	amp := 1.0
	f := freq
	for o := range octaves {
		n := math.Abs(mnoiGradNoise3D(x*f, y*f, z*f, seed+int64(o)*1013))
		sum += amp * n
		norm += amp
		amp *= 0.5
		f *= 2.0
	}
	if norm == 0 {
		return 0
	}
	return mnoiClamp(2.0*(sum/norm)-1.0, -1, 1)
}

func mnoiVoronoiFBM3D(x, y, z, freq float64, octaves int, seed int64) float64 {
	var sum, norm float64
	amp := 1.0
	f := freq
	for o := range octaves {
		d := mnoiVoronoiF1_3D(x*f, y*f, z*f, seed+int64(o)*1013)
		sum += amp * d
		norm += amp
		amp *= 0.5
		f *= 2.0
	}
	if norm == 0 {
		return 0
	}
	return mnoiClamp(2.0*(sum/norm)-1.0, -1, 1)
}

var mnoiGradients = [16][3]float64{
	{1, 1, 0}, {-1, 1, 0}, {1, -1, 0}, {-1, -1, 0},
	{1, 0, 1}, {-1, 0, 1}, {1, 0, -1}, {-1, 0, -1},
	{0, 1, 1}, {0, -1, 1}, {0, 1, -1}, {0, -1, -1},
	{1, 1, 0}, {-1, 1, 0}, {0, -1, 1}, {0, -1, -1},
}

func mnoiGradNoise3D(x, y, z float64, seed int64) float64 {
	ix := int64(math.Floor(x))
	iy := int64(math.Floor(y))
	iz := int64(math.Floor(z))
	fx := x - float64(ix)
	fy := y - float64(iy)
	fz := z - float64(iz)

	ux := mnoiFade(fx)
	uy := mnoiFade(fy)
	uz := mnoiFade(fz)

	n000 := mnoiGradDot(ix, iy, iz, fx, fy, fz, seed)
	n100 := mnoiGradDot(ix+1, iy, iz, fx-1, fy, fz, seed)
	n010 := mnoiGradDot(ix, iy+1, iz, fx, fy-1, fz, seed)
	n110 := mnoiGradDot(ix+1, iy+1, iz, fx-1, fy-1, fz, seed)
	n001 := mnoiGradDot(ix, iy, iz+1, fx, fy, fz-1, seed)
	n101 := mnoiGradDot(ix+1, iy, iz+1, fx-1, fy, fz-1, seed)
	n011 := mnoiGradDot(ix, iy+1, iz+1, fx, fy-1, fz-1, seed)
	n111 := mnoiGradDot(ix+1, iy+1, iz+1, fx-1, fy-1, fz-1, seed)

	nx00 := mnoiLerp(n000, n100, ux)
	nx10 := mnoiLerp(n010, n110, ux)
	nx01 := mnoiLerp(n001, n101, ux)
	nx11 := mnoiLerp(n011, n111, ux)

	nxy0 := mnoiLerp(nx00, nx10, uy)
	nxy1 := mnoiLerp(nx01, nx11, uy)

	return mnoiClamp(mnoiLerp(nxy0, nxy1, uz), -1, 1)
}

func mnoiGradDot(ix, iy, iz int64, dx, dy, dz float64, seed int64) float64 {
	h := mnoiHash3(ix, iy, iz, seed)
	g := mnoiGradients[h&15]
	return g[0]*dx + g[1]*dy + g[2]*dz
}

func mnoiVoronoiF1_3D(x, y, z float64, seed int64) float64 {
	cx := int64(math.Floor(x))
	cy := int64(math.Floor(y))
	cz := int64(math.Floor(z))
	minDist2 := math.Inf(1)

	for dz := int64(-1); dz <= 1; dz++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dx := int64(-1); dx <= 1; dx++ {
				nx, ny, nz := cx+dx, cy+dy, cz+dz
				jx, jy, jz := mnoiCellJitter(nx, ny, nz, seed)
				px := float64(nx) + jx - x
				py := float64(ny) + jy - y
				pz := float64(nz) + jz - z
				d2 := px*px + py*py + pz*pz
				if d2 < minDist2 {
					minDist2 = d2
				}
			}
		}
	}
	return mnoiClamp(math.Sqrt(minDist2), 0, 1)
}

func mnoiCellJitter(x, y, z, seed int64) (float64, float64, float64) {
	h1 := mnoiHash3(x, y, z, seed)
	h2 := mnoiSplitMix64(h1 ^ 0x9e3779b97f4a7c15)
	h3 := mnoiSplitMix64(h2 ^ 0xbf58476d1ce4e5b9)
	const inv = 1.0 / float64(1<<53)
	return float64(h1>>11) * inv, float64(h2>>11) * inv, float64(h3>>11) * inv
}

func mnoiHash3(x, y, z, seed int64) uint64 {
	h := uint64(seed) ^ 0x9e3779b97f4a7c15
	h = mnoiSplitMix64(h ^ (uint64(x) * 0xbf58476d1ce4e5b9))
	h = mnoiSplitMix64(h ^ (uint64(y) * 0x94d049bb133111eb))
	h = mnoiSplitMix64(h ^ (uint64(z) * 0xd6e8feb86659fd93))
	return h
}

func mnoiSplitMix64(v uint64) uint64 {
	v += 0x9e3779b97f4a7c15
	v = (v ^ (v >> 30)) * 0xbf58476d1ce4e5b9
	v = (v ^ (v >> 27)) * 0x94d049bb133111eb
	return v ^ (v >> 31)
}

func mnoiFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func mnoiLerp(a, b, t float64) float64 {
	return a + t*(b-a)
}

func mnoiClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// --- Geometry & I/O Helpers ---

func mnoiFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mnoiCleanZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mnoiCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mnoiCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mnoiCleanZero(v[0]), mnoiCleanZero(v[1]), mnoiCleanZero(v[2])}
}

func mnoiNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mnoiVec3To64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func mnoiTriCount(m render3d.Mesh) int {
	if len(m.Indices) >= 3 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func mnoiExtractTriangles(m *render3d.Mesh) [][3]uint32 {
	n := len(m.Positions)
	if n == 0 {
		return nil
	}
	if len(m.Indices) > 0 {
		nt := len(m.Indices) / 3
		tris := make([][3]uint32, 0, nt)
		for i := range nt {
			a, b, c := m.Indices[i*3], m.Indices[i*3+1], m.Indices[i*3+2]
			if int(a) < n && int(b) < n && int(c) < n {
				tris = append(tris, [3]uint32{a, b, c})
			}
		}
		return tris
	}
	nt := n / 3
	tris := make([][3]uint32, nt)
	for i := range nt {
		tris[i] = [3]uint32{uint32(i * 3), uint32(i*3 + 1), uint32(i*3 + 2)}
	}
	return tris
}

func mnoiTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := uy*vz - uz*vy
	cy := uz*vx - ux*vz
	cz := ux*vy - uy*vx
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= 1e-18 {
		return [3]float64{0, 1, 0}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mnoiCornerAngle(p, a, b [3]float64) float64 {
	ux, uy, uz := a[0]-p[0], a[1]-p[1], a[2]-p[2]
	vx, vy, vz := b[0]-p[0], b[1]-p[1], b[2]-p[2]
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	vl := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if ul <= 1e-18 || vl <= 1e-18 {
		return 0
	}
	dot := mnoiClamp((ux*vx+uy*vy+uz*vz)/(ul*vl), -1, 1)
	return math.Acos(dot)
}

func mnoiSanitizeSlug(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), "_-")
}

func mnoiWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshnoise-*.tmp")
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
