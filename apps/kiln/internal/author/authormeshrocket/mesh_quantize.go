package authormeshrocket

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mqntDefaultPosBits = 12
	mqntMaxBits        = 16
	mqntEps            = 1e-12
	mqntAreaEps        = 1e-12
)

// MeshQuantizeOptions configures QuantizeMeshBuilt and QuantizeMeshGLB.
type MeshQuantizeOptions struct {
	// PosBits quantizes vertex positions across each primitive's bounding box to
	// 2^PosBits - 1 steps per axis (default 12, range [0, 16]; 0 disables bit
	// quantization; ignored when GridStep > 0).
	PosBits int
	// GridStep snaps vertex positions to an explicit world-space grid
	// round(v / GridStep) * GridStep when > 0 (overrides PosBits): the positions the
	// node's transform gives them, except those of a skinned mesh, which ignores it.
	GridStep float64
	// UVBits quantizes UV coordinates to 2^UVBits - 1 steps across [0, 1] when > 0
	// (default 0, range [0, 16]).
	UVBits int
	// DropDegenerate removes triangles collapsed to zero area after quantization (default true).
	DropDegenerate bool
	// RecomputeNormals recomputes area-and-angle-weighted vertex normals after quantization (default false).
	RecomputeNormals bool
}

// DefaultMeshQuantizeOptions returns the default mesh quantization options.
func DefaultMeshQuantizeOptions() MeshQuantizeOptions {
	return MeshQuantizeOptions{
		PosBits:          mqntDefaultPosBits,
		GridStep:         0,
		UVBits:           0,
		DropDegenerate:   true,
		RecomputeNormals: false,
	}
}

// MeshQuantizeReport summarizes a QuantizeMeshBuilt or QuantizeMeshGLB run.
type MeshQuantizeReport struct {
	Input                 string  `json:"input,omitempty"`
	Output                string  `json:"output,omitempty"`
	PrimitivesProcessed   int     `json:"primitivesProcessed"`
	Vertices              int     `json:"vertices"`
	InputTriangles        int     `json:"inputTriangles"`
	OutputTriangles       int     `json:"outputTriangles"`
	DroppedDegenerate     int     `json:"droppedDegenerate"`
	UniquePositionsBefore int     `json:"uniquePositionsBefore"`
	UniquePositionsAfter  int     `json:"uniquePositionsAfter"`
	MaxPosError           float64 `json:"maxPosError"`
	RMSPosError           float64 `json:"rmsPosError"`
	MaxUVError            float64 `json:"maxUVError"`
	PosBits               int     `json:"posBits"`
	GridStep              float64 `json:"gridStep"`
	UVBits                int     `json:"uvBits"`
}

func mqntValidateOptions(opts MeshQuantizeOptions) error {
	if opts.PosBits < 0 || opts.PosBits > mqntMaxBits {
		return fmt.Errorf("meshquantize: pos-bits must be in [0, %d], got %d", mqntMaxBits, opts.PosBits)
	}
	if !mqntIsFiniteFloat(opts.GridStep) || opts.GridStep < 0 {
		return fmt.Errorf("meshquantize: grid must be finite and >= 0, got %v", opts.GridStep)
	}
	if opts.UVBits < 0 || opts.UVBits > mqntMaxBits {
		return fmt.Errorf("meshquantize: uv-bits must be in [0, %d], got %d", mqntMaxBits, opts.UVBits)
	}
	return nil
}

type mqntPosKey [3]uint32

func mqntMakePosKey(v math3d.Vec3) mqntPosKey {
	return mqntPosKey{
		math.Float32bits(mqntCleanZero32(v.X)),
		math.Float32bits(mqntCleanZero32(v.Y)),
		math.Float32bits(mqntCleanZero32(v.Z)),
	}
}

type mqntStats struct {
	uniqueBefore map[mqntPosKey]struct{}
	uniqueAfter  map[mqntPosKey]struct{}
	posCount     int
	sumPosErrSq  float64
	maxPosErr    float64
	maxUVErr     float64
}

// QuantizeMeshBuilt quantizes vertex positions and optional UVs across all drawables
// in b in place, optionally dropping collapsed degenerate triangles and recomputing
// vertex normals.
func QuantizeMeshBuilt(b *scenemodel.Built, opts MeshQuantizeOptions) (MeshQuantizeReport, error) {
	if b == nil {
		return MeshQuantizeReport{}, errors.New("meshquantize: nil built scene")
	}
	if err := mqntValidateOptions(opts); err != nil {
		return MeshQuantizeReport{}, err
	}

	rep := MeshQuantizeReport{
		PosBits:  opts.PosBits,
		GridStep: mqntCleanZero64(opts.GridStep),
		UVBits:   opts.UVBits,
	}
	st := mqntStats{
		uniqueBefore: make(map[mqntPosKey]struct{}),
		uniqueAfter:  make(map[mqntPosKey]struct{}),
	}

	own := newMqntInstances(b)
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var bounds math3d.AABB
		hasBounds := false
		world, local := math3d.Mat4Identity(), math3d.Mat4Identity()
		if d.Node != nil && opts.GridStep > 0 {
			if m := d.Node.WorldMatrix(); m != world {
				inv, ok := m.Inverse()
				if !ok {
					return MeshQuantizeReport{}, fmt.Errorf("meshquantize: node %q has a zero scale, so its vertices cannot be snapped to a world-space grid", d.Node.Name)
				}
				world, local = m, inv
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			rep.PrimitivesProcessed++
			toWorld, toLocal := world, local
			if scenecore2.PartSkinned(d, p) {
				toWorld, toLocal = math3d.Mat4Identity(), math3d.Mat4Identity()
			}
			if opts.GridStep > 0 {
				p.MeshID = own.mesh(&p.Mesh, p.MeshID, toWorld)
			}
			mqntQuantizeMesh(&p.Mesh, toWorld, toLocal, opts, &rep, &st)
			for li := range p.LODs {
				lm := &p.LODs[li].Mesh
				if len(lm.Positions) == 0 {
					continue
				}
				if opts.GridStep > 0 {
					p.LODs[li].MeshID = own.mesh(lm, p.LODs[li].MeshID, toWorld)
				}
				mqntQuantizeMesh(lm, toWorld, toLocal, opts, nil, nil)
			}
			pb := p.Mesh.Bounds()
			if !hasBounds {
				bounds = pb
				hasBounds = true
			} else {
				bounds = mqntUnionAABB(bounds, pb)
			}
		}
		if d.Node != nil && hasBounds {
			d.Node.LocalBounds = bounds
		}
	}

	rep.UniquePositionsBefore = len(st.uniqueBefore)
	rep.UniquePositionsAfter = len(st.uniqueAfter)
	rep.MaxPosError = mqntCleanZero64(st.maxPosErr)
	if st.posCount > 0 {
		rep.RMSPosError = mqntCleanZero64(math.Sqrt(st.sumPosErrSq / float64(st.posCount)))
	}
	rep.MaxUVError = mqntCleanZero64(st.maxUVErr)
	return rep, nil
}

// mqntInstances gives each placement of a mesh several nodes draw a mesh of its own, since a world-space grid moves the vertices of each by different amounts. Placements of one transform still share.
type mqntInstances struct {
	ids  map[mqntPlacement]uint32
	used map[uint32]bool
	next uint32
}

type mqntPlacement struct {
	id    uint32
	world math3d.Mat4
}

func newMqntInstances(b *scenemodel.Built) *mqntInstances {
	in := &mqntInstances{ids: map[mqntPlacement]uint32{}, used: map[uint32]bool{}}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			in.next = max(in.next, d.Parts[i].MeshID+1)
			for _, l := range d.Parts[i].LODs {
				in.next = max(in.next, l.MeshID+1)
			}
		}
	}
	return in
}

// mesh detaches the vertices quantizing m rewrites from the other drawables of mesh id and returns the ID m is to have.
func (in *mqntInstances) mesh(m *render3d.Mesh, id uint32, world math3d.Mat4) uint32 {
	m.Positions, m.Normals, m.Tangents = slices.Clone(m.Positions), slices.Clone(m.Normals), slices.Clone(m.Tangents)
	key := mqntPlacement{id, world}
	got, ok := in.ids[key]
	if !ok {
		got = id
		if in.used[id] {
			got = in.next
			in.next++
		}
		in.used[id], in.ids[key] = true, got
	}
	return got
}

// QuantizeMeshGLB loads inPath, quantizes vertex positions and optional UVs according
// to opts, updates mesh bounds, and writes the resulting deterministic GLB atomically
// to outPath.
func QuantizeMeshGLB(inPath, outPath string, opts MeshQuantizeOptions) (MeshQuantizeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshQuantizeReport{}, errors.New("meshquantize: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshQuantizeReport{}, errors.New("meshquantize: output path is required")
	}
	if err := mqntValidateOptions(opts); err != nil {
		return MeshQuantizeReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshQuantizeReport{}, fmt.Errorf("meshquantize: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshQuantizeReport{}, fmt.Errorf("meshquantize: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshQuantizeReport{}, fmt.Errorf("meshquantize: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshQuantizeReport{}, fmt.Errorf("meshquantize: load %s: %s", inPath, d.Message)
			}
		}
		return MeshQuantizeReport{}, fmt.Errorf("meshquantize: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := QuantizeMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshQuantizeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshQuantizeReport{}, fmt.Errorf("meshquantize: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshQuantizeReport{}, fmt.Errorf("meshquantize: mkdir: %w", err)
	}
	if err := mqntWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshQuantizeReport{}, fmt.Errorf("meshquantize: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// mqntQuantizeMesh quantizes m, whose vertices toWorld places in the scene and toLocal takes back.
func mqntQuantizeMesh(m *render3d.Mesh, toWorld, toLocal math3d.Mat4, opts MeshQuantizeOptions, rep *MeshQuantizeReport, st *mqntStats) {
	n := len(m.Positions)
	if n == 0 {
		return
	}

	if rep != nil {
		rep.Vertices += n
	}

	if st != nil {
		for _, p := range m.Positions {
			st.uniqueBefore[mqntMakePosKey(p)] = struct{}{}
		}
	}

	// Quantize positions.
	if opts.GridStep > 0 {
		invGrid := 1.0 / opts.GridStep
		moved := toWorld != math3d.Mat4Identity()
		for i, old := range m.Positions {
			if moved {
				old = toWorld.TransformPoint(old)
			}
			ox, oy, oz := float64(old.X), float64(old.Y), float64(old.Z)
			if !mqntIsFiniteFloat(ox) || !mqntIsFiniteFloat(oy) || !mqntIsFiniteFloat(oz) {
				continue
			}
			qx := math.Round(ox*invGrid) * opts.GridStep
			qy := math.Round(oy*invGrid) * opts.GridStep
			qz := math.Round(oz*invGrid) * opts.GridStep
			np := math3d.Vec3{
				X: mqntCleanZero32(float32(qx)),
				Y: mqntCleanZero32(float32(qy)),
				Z: mqntCleanZero32(float32(qz)),
			}
			m.Positions[i] = np
			if moved {
				m.Positions[i] = toLocal.TransformPoint(np)
			}
			if st != nil {
				mqntAccumPosError(st, old, np)
			}
		}
	} else if opts.PosBits > 0 {
		bMin, bMax, hasB := mqntPositionBounds(m.Positions)
		if hasB {
			levels := float64((int(1) << opts.PosBits) - 1)
			span := [3]float64{
				bMax[0] - bMin[0],
				bMax[1] - bMin[1],
				bMax[2] - bMin[2],
			}
			for i, old := range m.Positions {
				ox, oy, oz := float64(old.X), float64(old.Y), float64(old.Z)
				if !mqntIsFiniteFloat(ox) || !mqntIsFiniteFloat(oy) || !mqntIsFiniteFloat(oz) {
					continue
				}
				qx := mqntQuantizeAxis(ox, bMin[0], span[0], levels)
				qy := mqntQuantizeAxis(oy, bMin[1], span[1], levels)
				qz := mqntQuantizeAxis(oz, bMin[2], span[2], levels)
				np := math3d.Vec3{
					X: mqntCleanZero32(float32(qx)),
					Y: mqntCleanZero32(float32(qy)),
					Z: mqntCleanZero32(float32(qz)),
				}
				m.Positions[i] = np
				if st != nil {
					mqntAccumPosError(st, old, np)
				}
			}
		}
	} else if st != nil {
		st.posCount += n
	}

	if st != nil {
		for _, p := range m.Positions {
			st.uniqueAfter[mqntMakePosKey(p)] = struct{}{}
		}
	}

	// Quantize UVs when requested.
	if opts.UVBits > 0 {
		uvLevels := float64((int(1) << opts.UVBits) - 1)
		mqntQuantizeUVSlice(m.UVs, uvLevels, st)
		mqntQuantizeUVSlice(m.UV2s, uvLevels, st)
	}

	// Drop degenerate triangles collapsed by quantization.
	triBefore := mqntTriCount(m)
	triAfter := triBefore
	dropped := 0
	if opts.DropDegenerate && triBefore > 0 {
		kept := make([]uint32, 0, triBefore*3)
		for t := range triBefore {
			i0, i1, i2 := mqntTriIndices(m, t)
			if int(i0) >= n || int(i1) >= n || int(i2) >= n {
				dropped++
				continue
			}
			if i0 == i1 || i1 == i2 || i2 == i0 {
				dropped++
				continue
			}
			_, area := mqntTriNormalArea(
				mqntVec3To64(m.Positions[i0]),
				mqntVec3To64(m.Positions[i1]),
				mqntVec3To64(m.Positions[i2]),
			)
			if area <= mqntAreaEps {
				dropped++
				continue
			}
			kept = append(kept, i0, i1, i2)
		}
		if dropped > 0 {
			if len(kept) > 0 {
				m.Indices = kept
			} else {
				m.Indices = nil
			}
		}
		triAfter = len(kept) / 3
	}

	if rep != nil {
		rep.InputTriangles += triBefore
		rep.OutputTriangles += triAfter
		rep.DroppedDegenerate += dropped
	}

	// Optionally recompute normals from quantized positions.
	if opts.RecomputeNormals && triAfter > 0 {
		mqntRecalcSmoothNormals(m)
		if len(m.Tangents) == n && len(m.UVs) == n {
			_ = authorcore.GenerateGLTFAwareTangents(m)
		}
	}
}

func mqntPositionBounds(positions []math3d.Vec3) ([3]float64, [3]float64, bool) {
	var bMin, bMax [3]float64
	has := false
	for _, p := range positions {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		if !mqntIsFiniteFloat(x) || !mqntIsFiniteFloat(y) || !mqntIsFiniteFloat(z) {
			continue
		}
		if !has {
			bMin = [3]float64{x, y, z}
			bMax = [3]float64{x, y, z}
			has = true
			continue
		}
		if x < bMin[0] {
			bMin[0] = x
		}
		if y < bMin[1] {
			bMin[1] = y
		}
		if z < bMin[2] {
			bMin[2] = z
		}
		if x > bMax[0] {
			bMax[0] = x
		}
		if y > bMax[1] {
			bMax[1] = y
		}
		if z > bMax[2] {
			bMax[2] = z
		}
	}
	return bMin, bMax, has
}

func mqntQuantizeAxis(v, minVal, span, levels float64) float64 {
	if span <= mqntEps {
		return minVal
	}
	norm := (v - minVal) / span
	q := math.Round(norm*levels) / levels
	return minVal + q*span
}

func mqntAccumPosError(st *mqntStats, oldPos, newPos math3d.Vec3) {
	dx := float64(newPos.X) - float64(oldPos.X)
	dy := float64(newPos.Y) - float64(oldPos.Y)
	dz := float64(newPos.Z) - float64(oldPos.Z)
	d2 := dx*dx + dy*dy + dz*dz
	st.sumPosErrSq += d2
	st.posCount++
	d := math.Sqrt(d2)
	if d > st.maxPosErr {
		st.maxPosErr = d
	}
}

func mqntQuantizeUVSlice(uvs []math3d.Vec2, levels float64, st *mqntStats) {
	for i, old := range uvs {
		ou, ov := float64(old.X), float64(old.Y)
		if !mqntIsFiniteFloat(ou) || !mqntIsFiniteFloat(ov) {
			continue
		}
		qu := math.Round(ou*levels) / levels
		qv := math.Round(ov*levels) / levels
		nuv := math3d.Vec2{
			X: mqntCleanZero32(float32(qu)),
			Y: mqntCleanZero32(float32(qv)),
		}
		uvs[i] = nuv
		if st != nil {
			du := math.Abs(float64(nuv.X) - ou)
			dv := math.Abs(float64(nuv.Y) - ov)
			errUV := max(du, dv)
			if errUV > st.maxUVErr {
				st.maxUVErr = errUV
			}
		}
	}
}

func mqntRecalcSmoothNormals(m *render3d.Mesh) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	acc := make([][3]float64, n)
	triCount := mqntTriCount(m)
	for t := range triCount {
		i0, i1, i2 := mqntTriIndices(m, t)
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0 := mqntVec3To64(m.Positions[i0])
		p1 := mqntVec3To64(m.Positions[i1])
		p2 := mqntVec3To64(m.Positions[i2])
		fn, area := mqntTriNormalArea(p0, p1, p2)
		if area <= mqntAreaEps {
			continue
		}
		a0 := mqntCornerAngle(p0, p1, p2)
		a1 := mqntCornerAngle(p1, p2, p0)
		a2 := mqntCornerAngle(p2, p0, p1)
		w0 := area * a0
		w1 := area * a1
		w2 := area * a2
		acc[i0][0] += fn[0] * w0
		acc[i0][1] += fn[1] * w0
		acc[i0][2] += fn[2] * w0
		acc[i1][0] += fn[0] * w1
		acc[i1][1] += fn[1] * w1
		acc[i1][2] += fn[2] * w1
		acc[i2][0] += fn[0] * w2
		acc[i2][1] += fn[1] * w2
		acc[i2][2] += fn[2] * w2
	}

	if len(m.Normals) != n {
		m.Normals = make([]math3d.Vec3, n)
	}
	for i := range n {
		if u, ok := mqntNormalize3(acc[i]); ok {
			m.Normals[i] = math3d.Vec3{
				X: mqntCleanZero32(float32(u[0])),
				Y: mqntCleanZero32(float32(u[1])),
				Z: mqntCleanZero32(float32(u[2])),
			}
		} else {
			m.Normals[i] = math3d.Vec3{X: 0, Y: 1, Z: 0}
		}
	}
}

func mqntTriNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= mqntEps || !mqntIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mqntCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= mqntEps || lv <= mqntEps {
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

func mqntTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func mqntTriIndices(m *render3d.Mesh, tri int) (uint32, uint32, uint32) {
	base := tri * 3
	if len(m.Indices) >= base+3 {
		return m.Indices[base], m.Indices[base+1], m.Indices[base+2]
	}
	return uint32(base), uint32(base + 1), uint32(base + 2)
}

func mqntUnionAABB(a, b math3d.AABB) math3d.AABB {
	return math3d.AABB{
		Min: math3d.Vec3{
			X: min(a.Min.X, b.Min.X),
			Y: min(a.Min.Y, b.Min.Y),
			Z: min(a.Min.Z, b.Min.Z),
		},
		Max: math3d.Vec3{
			X: max(a.Max.X, b.Max.X),
			Y: max(a.Max.Y, b.Max.Y),
			Z: max(a.Max.Z, b.Max.Z),
		},
	}
}

func mqntVec3To64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func mqntNormalize3(v [3]float64) ([3]float64, bool) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= mqntEps || !mqntIsFiniteFloat(l) {
		return [3]float64{}, false
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}, true
}

func mqntIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mqntCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mqntCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mqntWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshquantize-*.tmp")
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
