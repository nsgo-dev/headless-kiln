package authorseamrepair

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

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
	mwavDefaultMode       = "radial"
	mwavDefaultAxis       = "y"
	mwavDefaultAmplitude  = 0.15
	mwavDefaultWavelength = 1.0
	mwavDefaultPhase      = 0.0
	mwavDefaultFalloff    = 0.0
	mwavWeldScale         = 1e5
	mwavPinEps            = 1e-4
	mwavEps               = 1e-12
)

// MeshWaveOptions configures WaveMeshBuilt and WaveMeshGLB.
type MeshWaveOptions struct {
	// Mode selects the wave pattern: "radial" (default), "linear", or "crossed".
	Mode string
	// Axis selects the displacement direction axis: "x", "y" (default), or "z" (case-insensitive).
	Axis string
	// WaveAxis selects the propagation axis for "linear" mode ("x", "y", or "z");
	// when empty, defaults to an axis perpendicular to Axis.
	WaveAxis string
	// Amplitude is the peak wave displacement in metres (default 0.15).
	Amplitude float64
	// Wavelength is the crest-to-crest wave period in metres (> 0, default 1.0).
	Wavelength float64
	// Phase is the phase offset in cycles [0..1) so 0 and 1 wrap seamlessly (default 0.0).
	Phase float64
	// Falloff is an optional radial attenuation cutoff radius in metres (>= 0; 0 = no falloff).
	Falloff float64
	// PinBorders locks perimeter vertices near the transverse bounding-box edges to zero displacement.
	PinBorders bool
	// RecomputeNormals recomputes smooth vertex normals (and refreshes tangents when present) after deformation.
	RecomputeNormals bool
}

// DefaultMeshWaveOptions returns the default wave modifier options.
func DefaultMeshWaveOptions() MeshWaveOptions {
	return MeshWaveOptions{
		Mode:             mwavDefaultMode,
		Axis:             mwavDefaultAxis,
		WaveAxis:         "",
		Amplitude:        mwavDefaultAmplitude,
		Wavelength:       mwavDefaultWavelength,
		Phase:            mwavDefaultPhase,
		Falloff:          mwavDefaultFalloff,
		PinBorders:       false,
		RecomputeNormals: true,
	}
}

// ParseMeshWaveMode validates and canonicalizes a meshwave mode name.
func ParseMeshWaveMode(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "radial":
		return "radial", nil
	case "linear":
		return "linear", nil
	case "crossed":
		return "crossed", nil
	default:
		return "", fmt.Errorf("unknown mode %q (want radial, linear, or crossed)", s)
	}
}

// ParseMeshWaveAxis validates and canonicalizes a single axis name ("x", "y", or "z").
func ParseMeshWaveAxis(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "x":
		return "x", nil
	case "y":
		return "y", nil
	case "z":
		return "z", nil
	default:
		return "", fmt.Errorf("unknown axis %q (want x, y, or z)", s)
	}
}

// MeshWaveReport summarizes a WaveMeshBuilt or WaveMeshGLB run.
type MeshWaveReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	VerticesProcessed   int        `json:"verticesProcessed"`
	VerticesPinned      int        `json:"verticesPinned"`
	Mode                string     `json:"mode"`
	Axis                string     `json:"axis"`
	WaveAxis            string     `json:"waveAxis,omitempty"`
	Amplitude           float64    `json:"amplitude"`
	Wavelength          float64    `json:"wavelength"`
	Phase               float64    `json:"phase"`
	Falloff             float64    `json:"falloff,omitempty"`
	PinBorders          bool       `json:"pinBorders,omitempty"`
	RecomputeNormals    bool       `json:"recomputeNormals,omitempty"`
	MaxDisplacement     float64    `json:"maxDisplacement"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
}

type mwavPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mwavPartRef struct {
	mesh        *render3d.Mesh
	wm          math3d.Mat4
	invM3       math3d.Mat3
	isIdentity  bool
	isLOD       bool
	spatialIDs  []int
	worldPos    [][3]float64
	needTangent bool
}

type mwavResolvedAxes struct {
	dispIdx int
	uIdx    int
	vIdx    int
	waveIdx int
}

func mwavAxisIndex(axis string) int {
	switch axis {
	case "x":
		return 0
	case "y":
		return 1
	default:
		return 2
	}
}

func mwavAxisName(idx int) string {
	switch idx {
	case 0:
		return "x"
	case 1:
		return "y"
	default:
		return "z"
	}
}

func mwavTransverseAxes(dispIdx int) (int, int) {
	switch dispIdx {
	case 0:
		return 2, 1 // Z, Y
	case 1:
		return 0, 2 // X, Z
	default:
		return 0, 1 // X, Y
	}
}

func mwavNormalizeOptions(o *MeshWaveOptions) (mwavResolvedAxes, error) {
	mode, err := ParseMeshWaveMode(o.Mode)
	if err != nil {
		return mwavResolvedAxes{}, fmt.Errorf("meshwave: %w", err)
	}
	o.Mode = mode

	if strings.TrimSpace(o.Axis) == "" {
		o.Axis = mwavDefaultAxis
	} else {
		ax, err := ParseMeshWaveAxis(o.Axis)
		if err != nil {
			return mwavResolvedAxes{}, fmt.Errorf("meshwave: axis: %w", err)
		}
		o.Axis = ax
	}

	dispIdx := mwavAxisIndex(o.Axis)
	uIdx, vIdx := mwavTransverseAxes(dispIdx)
	waveIdx := uIdx

	if strings.TrimSpace(o.WaveAxis) != "" {
		wa, err := ParseMeshWaveAxis(o.WaveAxis)
		if err != nil {
			return mwavResolvedAxes{}, fmt.Errorf("meshwave: wave-axis: %w", err)
		}
		if o.Mode == "linear" && wa == o.Axis {
			return mwavResolvedAxes{}, fmt.Errorf("meshwave: wave-axis %q must be perpendicular to displacement axis %q", wa, o.Axis)
		}
		o.WaveAxis = wa
		waveIdx = mwavAxisIndex(wa)
	} else {
		o.WaveAxis = mwavAxisName(waveIdx)
	}

	if !mwavIsFiniteFloat(o.Amplitude) {
		return mwavResolvedAxes{}, fmt.Errorf("meshwave: amplitude must be finite, got %v", o.Amplitude)
	}
	if !mwavIsFiniteFloat(o.Wavelength) || o.Wavelength <= 0 {
		return mwavResolvedAxes{}, fmt.Errorf("meshwave: wavelength must be finite and > 0, got %v", o.Wavelength)
	}
	if !mwavIsFiniteFloat(o.Phase) {
		return mwavResolvedAxes{}, fmt.Errorf("meshwave: phase must be finite, got %v", o.Phase)
	}
	if !mwavIsFiniteFloat(o.Falloff) || o.Falloff < 0 {
		return mwavResolvedAxes{}, fmt.Errorf("meshwave: falloff must be finite and >= 0, got %v", o.Falloff)
	}

	return mwavResolvedAxes{
		dispIdx: dispIdx,
		uIdx:    uIdx,
		vIdx:    vIdx,
		waveIdx: waveIdx,
	}, nil
}

// WaveMeshBuilt applies radial, linear, or crossed sinusoidal wave deformation
// to all visible drawable parts in b in place. Coincident vertices across UV or
// hard-edge splits share the same quantized position key so seams never tear.
func WaveMeshBuilt(b *scenemodel.Built, opts MeshWaveOptions) (MeshWaveReport, error) {
	if b == nil {
		return MeshWaveReport{}, errors.New("meshwave: nil built scene")
	}
	axes, err := mwavNormalizeOptions(&opts)
	if err != nil {
		return MeshWaveReport{}, err
	}

	rep := MeshWaveReport{
		Mode:             opts.Mode,
		Axis:             opts.Axis,
		WaveAxis:         opts.WaveAxis,
		Amplitude:        mwavCleanZero64(opts.Amplitude),
		Wavelength:       mwavCleanZero64(opts.Wavelength),
		Phase:            mwavCleanZero64(opts.Phase),
		Falloff:          mwavCleanZero64(opts.Falloff),
		PinBorders:       opts.PinBorders,
		RecomputeNormals: opts.RecomputeNormals,
	}

	ident := math3d.Mat4Identity()
	refs := make([]mwavPartRef, 0)
	primaryPrims := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mwavNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		invM3 := math3d.Mat3Identity()
		if !isIdent {
			if inv, ok := wm.Mat3().Inverse(); ok {
				invM3 = inv
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			primaryPrims++
			needTan := len(p.Mesh.Tangents) == len(p.Mesh.Positions) && len(p.Mesh.Tangents) > 0
			refs = append(refs, mwavPartRef{
				mesh:        &p.Mesh,
				wm:          wm,
				invM3:       invM3,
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
				refs = append(refs, mwavPartRef{
					mesh:        &lod.Mesh,
					wm:          wm,
					invM3:       invM3,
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

	// Pass 1: group vertices by quantized world position and compute initial world bounds.
	keyToSpatial := make(map[mwavPosKey]int)
	var canonicalPos [][3]float64
	var initMin, initMax [3]float64
	hasInitBounds := false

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
			w64 := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			ref.worldPos[i] = w64

			key := mwavQuantizePos(w64[0], w64[1], w64[2])
			sid, ok := keyToSpatial[key]
			if !ok {
				sid = len(canonicalPos)
				keyToSpatial[key] = sid
				canonicalPos = append(canonicalPos, [3]float64{
					float64(key.X) / mwavWeldScale,
					float64(key.Y) / mwavWeldScale,
					float64(key.Z) / mwavWeldScale,
				})
			}
			ref.spatialIDs[i] = sid

			if !ref.isLOD && mwavIsFiniteVec3(wp) {
				mwavIncludeBounds(w64, &initMin, &initMax, &hasInitBounds)
			}
		}
		if !ref.isLOD {
			rep.VerticesProcessed += n
		}
	}

	center := [3]float64{
		0.5 * (initMin[0] + initMax[0]),
		0.5 * (initMin[1] + initMax[1]),
		0.5 * (initMin[2] + initMax[2]),
	}
	spanU := initMax[axes.uIdx] - initMin[axes.uIdx]
	spanV := initMax[axes.vIdx] - initMin[axes.vIdx]
	pinEpsU := math.Max(mwavPinEps, spanU*mwavPinEps)
	pinEpsV := math.Max(mwavPinEps, spanV*mwavPinEps)

	// Normalize phase in cycles to [0, 1) so Phase=0 and Phase=1 are bit-identical.
	phaseFrac := opts.Phase - math.Floor(opts.Phase)
	if phaseFrac >= 1.0 || phaseFrac < 0.0 {
		phaseFrac = 0.0
	}
	twoPi := 2.0 * math.Pi
	phaseRad := twoPi * phaseFrac
	waveNum := twoPi / opts.Wavelength

	// Pass 2: evaluate per-spatial-position displacement and border pinning.
	numSpatial := len(canonicalPos)
	spatialDelta := make([][3]float64, numSpatial)
	spatialPinned := make([]bool, numSpatial)

	for sid := range numSpatial {
		p := canonicalPos[sid]
		if opts.PinBorders && hasInitBounds {
			pinU := spanU > mwavPinEps && (p[axes.uIdx] <= initMin[axes.uIdx]+pinEpsU || p[axes.uIdx] >= initMax[axes.uIdx]-pinEpsU)
			pinV := spanV > mwavPinEps && (p[axes.vIdx] <= initMin[axes.vIdx]+pinEpsV || p[axes.vIdx] >= initMax[axes.vIdx]-pinEpsV)
			if pinU || pinV {
				spatialPinned[sid] = true
				continue
			}
		}
		if opts.Amplitude == 0 {
			continue
		}

		du := p[axes.uIdx] - center[axes.uIdx]
		dv := p[axes.vIdx] - center[axes.vIdx]
		r := math.Hypot(du, dv)

		atten := 1.0
		if opts.Falloff > 0 {
			if r >= opts.Falloff {
				atten = 0.0
			} else {
				t := r / opts.Falloff
				atten = 1.0 - t*t*(3.0-2.0*t)
			}
		}
		if atten == 0 {
			continue
		}

		var raw float64
		switch opts.Mode {
		case "radial":
			raw = math.Cos(waveNum*r - phaseRad)
		case "linear":
			coord := p[axes.waveIdx] - center[axes.waveIdx]
			raw = math.Sin(waveNum*coord - phaseRad)
		case "crossed":
			raw = 0.5 * (math.Sin(waveNum*du-phaseRad) + math.Sin(waveNum*dv-phaseRad))
		}

		disp := opts.Amplitude * raw * atten
		if disp != 0 {
			spatialDelta[sid][axes.dispIdx] = disp
		}
	}

	// Pass 3: apply displacements, optionally recompute normals, and collect final metrics.
	var finalMin, finalMax [3]float64
	hasFinalBounds := false
	maxDisp := 0.0
	vertsPinned := 0

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh

		for i, sid := range ref.spatialIDs {
			if spatialPinned[sid] {
				if !ref.isLOD {
					vertsPinned++
				}
				continue
			}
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
					X: mwavCleanZero32(float32(float64(orig.X) + dlx)),
					Y: mwavCleanZero32(float32(float64(orig.Y) + dly)),
					Z: mwavCleanZero32(float32(float64(orig.Z) + dlz)),
				}
			}
		}

		if opts.RecomputeNormals {
			mwavRecalcSmoothNormals(m)
			if ref.needTangent {
				mwavRefreshTangents(m)
			}
		}

		if !ref.isLOD {
			for i, pos := range m.Positions {
				wp := pos
				if !ref.isIdentity {
					wp = ref.wm.TransformPoint(pos)
				}
				if mwavIsFiniteVec3(wp) {
					w64 := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
					mwavIncludeBounds(w64, &finalMin, &finalMax, &hasFinalBounds)
					ow := ref.worldPos[i]
					dx, dy, dz := w64[0]-ow[0], w64[1]-ow[1], w64[2]-ow[2]
					dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
					if dist > maxDisp {
						maxDisp = dist
					}
				}
			}
		}
	}

	rep.VerticesPinned = vertsPinned
	rep.MaxDisplacement = mwavCleanZero64(maxDisp)
	if hasFinalBounds {
		rep.BoundsMin = mwavCleanVec3_64(finalMin)
		rep.BoundsMax = mwavCleanVec3_64(finalMax)
	}
	return rep, nil
}

// WaveMeshGLB loads inPath, applies sinusoidal wave deformation, updates bounds
// and optionally recomputes smooth normals, and writes the resulting GLB
// atomically to outPath.
func WaveMeshGLB(inPath, outPath string, opts MeshWaveOptions) (MeshWaveReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshWaveReport{}, errors.New("meshwave: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshWaveReport{}, errors.New("meshwave: output path is required")
	}
	if _, err := mwavNormalizeOptions(&opts); err != nil {
		return MeshWaveReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshWaveReport{}, fmt.Errorf("meshwave: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshWaveReport{}, fmt.Errorf("meshwave: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshWaveReport{}, fmt.Errorf("meshwave: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshWaveReport{}, fmt.Errorf("meshwave: load %s: %s", inPath, d.Message)
			}
		}
		return MeshWaveReport{}, fmt.Errorf("meshwave: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := WaveMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshWaveReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshWaveReport{}, fmt.Errorf("meshwave: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshWaveReport{}, fmt.Errorf("meshwave: mkdir: %w", err)
	}
	if err := mwavWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshWaveReport{}, fmt.Errorf("meshwave: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Geometry, normal recalculation, and atomic I/O helpers ---

func mwavNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mwavQuantizePos(x, y, z float64) mwavPosKey {
	return mwavPosKey{
		X: int64(math.Round(x * mwavWeldScale)),
		Y: int64(math.Round(y * mwavWeldScale)),
		Z: int64(math.Round(z * mwavWeldScale)),
	}
}

func mwavExtractTriangles(m *render3d.Mesh) [][3]int {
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

func mwavTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= mwavEps || !mwavIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mwavCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= mwavEps || lv <= mwavEps {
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

func mwavRecalcSmoothNormals(m *render3d.Mesh) {
	tris := mwavExtractTriangles(m)
	n := len(m.Positions)
	if n == 0 || len(tris) == 0 {
		return
	}

	vertToSpatial := make([]int, n)
	keyToSpatial := make(map[mwavPosKey]int, n)
	nextSpatial := 0
	for i, p := range m.Positions {
		key := mwavQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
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
		fn, area := mwavTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mwavCornerAngle(p0, p1, p2),
			mwavCornerAngle(p1, p2, p0),
			mwavCornerAngle(p2, p0, p1),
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
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > mwavEps {
			groupNorm[s] = math3d.Vec3{
				X: mwavCleanZero32(float32(sx / l)),
				Y: mwavCleanZero32(float32(sy / l)),
				Z: mwavCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: mwavCleanZero32(float32(fn[0])),
				Y: mwavCleanZero32(float32(fn[1])),
				Z: mwavCleanZero32(float32(fn[2])),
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

func mwavRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
}

func mwavIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mwavIsFiniteVec3(v math3d.Vec3) bool {
	return mwavIsFiniteFloat(float64(v.X)) &&
		mwavIsFiniteFloat(float64(v.Y)) &&
		mwavIsFiniteFloat(float64(v.Z))
}

func mwavCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mwavCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mwavCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mwavCleanZero64(v[0]),
		mwavCleanZero64(v[1]),
		mwavCleanZero64(v[2]),
	}
}

func mwavIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mwavWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshwave-*.tmp")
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
