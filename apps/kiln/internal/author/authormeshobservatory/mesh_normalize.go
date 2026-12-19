package authormeshobservatory

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mnrmDefaultAreaEps = 1e-10
	mnrmMinLen         = 1e-12
	mnrmUnitEps        = 1e-5
	mnrmWeightEps      = 1e-5
)

// MeshNormalizeOptions configures NormalizeMeshBuilt and NormalizeMeshGLB.
type MeshNormalizeOptions struct {
	// DropDegenerates removes triangles with repeated vertex indices or area < AreaEps (default true).
	DropDegenerates bool
	// AreaEps is the degenerate triangle area threshold (default 1e-10, must be >= 0).
	AreaEps float64
	// FixNormals normalizes all non-unit normals and replaces zero or NaN normals with computed face normals (default true).
	FixNormals bool
	// FixTangents orthonormalizes existing TANGENT vectors against normals via Gram-Schmidt and enforces w in {-1, +1} (default true).
	FixTangents bool
	// NormalizeWeights normalizes WEIGHTS_0 skinning weights so w0+w1+w2+w3 == 1.0, falling back to (1,0,0,0) if sum == 0 (default true).
	NormalizeWeights bool
	// ClampUVs clamps TEXCOORD_0 coordinates into [0, 1] (default false).
	ClampUVs bool
	// FixNaN replaces any NaN or Inf position or attribute values with 0.0 (default true).
	FixNaN bool
}

// DefaultMeshNormalizeOptions returns the default mesh hygiene and normalization options.
func DefaultMeshNormalizeOptions() MeshNormalizeOptions {
	return MeshNormalizeOptions{
		DropDegenerates:  true,
		AreaEps:          mnrmDefaultAreaEps,
		FixNormals:       true,
		FixTangents:      true,
		NormalizeWeights: true,
		ClampUVs:         false,
		FixNaN:           true,
	}
}

// MeshNormalizeReport summarizes a NormalizeMeshBuilt or NormalizeMeshGLB run.
type MeshNormalizeReport struct {
	Input               string `json:"input,omitempty"`
	Output              string `json:"output,omitempty"`
	PrimitivesProcessed int    `json:"primitivesProcessed"`
	TrianglesBefore     int    `json:"trianglesBefore"`
	TrianglesAfter      int    `json:"trianglesAfter"`
	DegeneratesRemoved  int    `json:"degeneratesRemoved"`
	NormalsFixed        int    `json:"normalsFixed"`
	TangentsFixed       int    `json:"tangentsFixed"`
	WeightsNormalized   int    `json:"weightsNormalized"`
	UVsClamped          int    `json:"uvsClamped"`
	NaNsFixed           int    `json:"nansFixed"`
}

func mnrmValidateOptions(opts MeshNormalizeOptions) error {
	if math.IsNaN(opts.AreaEps) || math.IsInf(opts.AreaEps, 0) || opts.AreaEps < 0 {
		return fmt.Errorf("meshnormalize: area-eps must be finite and >= 0, got %v", opts.AreaEps)
	}
	return nil
}

// NormalizeMeshBuilt repairs NaN/Inf values, removes degenerate triangles, normalizes normals,
// orthonormalizes existing tangents, normalizes skinning weights, and optionally clamps UVs
// across every primitive of b in place.
func NormalizeMeshBuilt(b *scenemodel.Built, opts MeshNormalizeOptions) (MeshNormalizeReport, error) {
	if b == nil {
		return MeshNormalizeReport{}, errors.New("meshnormalize: nil built scene")
	}
	if err := mnrmValidateOptions(opts); err != nil {
		return MeshNormalizeReport{}, err
	}

	var rep MeshNormalizeReport
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var bounds math3d.AABB
		hasBounds := false
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			rep.PrimitivesProcessed++
			mnrmNormalizePart(p, opts, &rep)
			for li := range p.LODs {
				lm := &p.LODs[li].Mesh
				if len(lm.Positions) == 0 {
					continue
				}
				mnrmNormalizeMeshAndSkin(lm, nil, p.LODs[li].Skin, opts, nil)
			}
			if len(p.Mesh.Positions) > 0 {
				pb := p.Mesh.Bounds()
				if !hasBounds {
					bounds = pb
					hasBounds = true
				} else {
					bounds = mnrmUnionAABB(bounds, pb)
				}
			}
		}
		if d.Node != nil && hasBounds {
			d.Node.LocalBounds = bounds
		}
	}
	return rep, nil
}

// NormalizeMeshGLB loads inPath, applies mesh hygiene and geometry normalization according to opts,
// and writes the resulting deterministic GLB atomically to outPath.
func NormalizeMeshGLB(inPath, outPath string, opts MeshNormalizeOptions) (MeshNormalizeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshNormalizeReport{}, errors.New("meshnormalize: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshNormalizeReport{}, errors.New("meshnormalize: output path is required")
	}
	if err := mnrmValidateOptions(opts); err != nil {
		return MeshNormalizeReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshNormalizeReport{}, fmt.Errorf("meshnormalize: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshNormalizeReport{}, fmt.Errorf("meshnormalize: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshNormalizeReport{}, fmt.Errorf("meshnormalize: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshNormalizeReport{}, fmt.Errorf("meshnormalize: load %s: %s", inPath, d.Message)
			}
		}
		return MeshNormalizeReport{}, fmt.Errorf("meshnormalize: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	// Preserve raw authored normals, tangents, and skinning weights from the source GLB
	// because scenemodel.Build may omit tangents on non-normal-mapped materials or normalize attributes on load.
	if rawBytes, readErr := os.ReadFile(absIn); readErr == nil {
		mnrmSyncAuthoredAttributes(sc.Built, rawBytes)
	}

	rep, err := NormalizeMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshNormalizeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshNormalizeReport{}, fmt.Errorf("meshnormalize: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshNormalizeReport{}, fmt.Errorf("meshnormalize: mkdir: %w", err)
	}
	if err := mnrmWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshNormalizeReport{}, fmt.Errorf("meshnormalize: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mnrmSyncAuthoredAttributes(b *scenemodel.Built, rawBytes []byte) {
	doc, err := gltf.Load(rawBytes, nil)
	if err != nil || doc == nil {
		return
	}

	var rawPrims []*gltf.Primitive
	var walk func(nodeIdx int)
	walk = func(nodeIdx int) {
		if nodeIdx < 0 || nodeIdx >= len(doc.Nodes) {
			return
		}
		nd := &doc.Nodes[nodeIdx]
		if nd.Mesh >= 0 && nd.Mesh < len(doc.Meshes) {
			gm := &doc.Meshes[nd.Mesh]
			for pi := range gm.Primitives {
				rawPrims = append(rawPrims, &gm.Primitives[pi])
			}
		}
		for _, ch := range nd.Children {
			walk(ch)
		}
	}

	if len(doc.Scenes) > 0 {
		si := doc.Scene
		if si < 0 || si >= len(doc.Scenes) {
			si = 0
		}
		for _, rootIdx := range doc.Scenes[si].Roots {
			walk(rootIdx)
		}
	} else {
		for ni := range doc.Nodes {
			if doc.Nodes[ni].Parent < 0 {
				walk(ni)
			}
		}
	}

	var builtParts []*scenemodel.Part
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			if len(d.Parts[pi].Mesh.Positions) == 0 {
				continue
			}
			builtParts = append(builtParts, &d.Parts[pi])
		}
	}

	if len(rawPrims) != len(builtParts) {
		return
	}
	for i, part := range builtParts {
		rp := rawPrims[i]
		n := len(part.Mesh.Positions)
		if len(rp.Positions) != n || n == 0 {
			continue
		}
		if len(rp.Normals) == n {
			part.Mesh.Normals = append([]math3d.Vec3(nil), rp.Normals...)
		}
		if len(rp.Tangents) == n {
			part.Mesh.Tangents = append([]math3d.Vec4(nil), rp.Tangents...)
		} else {
			part.Mesh.Tangents = nil
		}
		if part.Skin != nil && len(rp.Weights0) == n {
			part.Skin.Weights = append([]math3d.Vec4(nil), rp.Weights0...)
		}
	}
}

func mnrmNormalizePart(p *scenemodel.Part, opts MeshNormalizeOptions, rep *MeshNormalizeReport) {
	mnrmNormalizeMeshAndSkin(&p.Mesh, p.VertexColors, p.Skin, opts, rep)
}

func mnrmNormalizeMeshAndSkin(
	m *render3d.Mesh,
	vertexColors []math3d.Vec4,
	skin *scenemodel.PartSkin,
	opts MeshNormalizeOptions,
	rep *MeshNormalizeReport,
) {
	n := len(m.Positions)
	if n == 0 {
		return
	}

	// Track normals and tangents that originally contained NaN/Inf so FixNormals/FixTangents
	// replace them even after FixNaN zeroes out the non-finite components.
	var badNormals []bool
	if opts.FixNormals && len(m.Normals) == n {
		for i, nv := range m.Normals {
			if !mnrmIsFiniteVec3(nv) {
				if badNormals == nil {
					badNormals = make([]bool, n)
				}
				badNormals[i] = true
			}
		}
	}
	var badTangents []bool
	if opts.FixTangents && len(m.Tangents) == n {
		for i, tv := range m.Tangents {
			if !mnrmIsFiniteVec4(tv) {
				if badTangents == nil {
					badTangents = make([]bool, n)
				}
				badTangents[i] = true
			}
		}
	}

	// Step 1: Fix NaN/Inf across positions and all vertex attributes.
	if opts.FixNaN {
		nans := 0
		nans += mnrmFixNaNVec3Slice(m.Positions)
		nans += mnrmFixNaNVec3Slice(m.Normals)
		nans += mnrmFixNaNVec4Slice(m.Tangents)
		nans += mnrmFixNaNVec2Slice(m.UVs)
		nans += mnrmFixNaNVec2Slice(m.UV2s)
		nans += mnrmFixNaNVec4Slice(m.LinearColors)
		if len(vertexColors) > 0 && !mnrmSameVec4Slice(vertexColors, m.LinearColors) {
			nans += mnrmFixNaNVec4Slice(vertexColors)
		}
		if skin != nil {
			nans += mnrmFixNaNVec4Slice(skin.Weights)
		}
		if rep != nil {
			rep.NaNsFixed += nans
		}
	}

	// Step 2: Drop degenerate triangles (repeated indices or area < AreaEps).
	triBefore := mnrmTriCount(m)
	if rep != nil {
		rep.TrianglesBefore += triBefore
	}
	triAfter := triBefore
	if opts.DropDegenerates && triBefore > 0 {
		kept, removed := mnrmDropDegenerateTriangles(m, opts.AreaEps)
		triAfter = kept
		if rep != nil {
			rep.DegeneratesRemoved += removed
		}
	}
	if rep != nil {
		rep.TrianglesAfter += triAfter
	}

	// Step 3: Normalize non-unit normals and replace zero/NaN normals with computed face normals.
	var faceNormals [][3]float64
	if opts.FixNormals && len(m.Normals) == n {
		fixed := 0
		for i := range n {
			nv := mnrmVec3To64(m.Normals[i])
			isBad := (badNormals != nil && badNormals[i]) || !mnrmIsFinite3(nv)
			l := 0.0
			if !isBad {
				l = mnrmLen3(nv)
			}
			if isBad || l <= mnrmMinLen || !mnrmIsFiniteFloat(l) {
				if faceNormals == nil {
					faceNormals = mnrmComputeVertexFaceNormals(m)
				}
				fn := faceNormals[i]
				m.Normals[i] = math3d.Vec3{
					X: mnrmCleanZero(float32(fn[0])),
					Y: mnrmCleanZero(float32(fn[1])),
					Z: mnrmCleanZero(float32(fn[2])),
				}
				fixed++
				continue
			}
			if math.Abs(l-1.0) > mnrmUnitEps {
				inv := 1.0 / l
				m.Normals[i] = math3d.Vec3{
					X: mnrmCleanZero(float32(nv[0] * inv)),
					Y: mnrmCleanZero(float32(nv[1] * inv)),
					Z: mnrmCleanZero(float32(nv[2] * inv)),
				}
				fixed++
			}
		}
		if rep != nil {
			rep.NormalsFixed += fixed
		}
	}

	// Step 4: Orthonormalize existing TANGENT vectors against normals (Gram-Schmidt) and enforce w in {-1, +1}.
	if opts.FixTangents && len(m.Tangents) == n {
		fixed := 0
		hasNorms := len(m.Normals) == n
		for i := range n {
			var nv [3]float64
			okN := false
			if hasNorms {
				nv, okN = mnrmNormalize3(mnrmVec3To64(m.Normals[i]))
			}
			if !okN {
				if faceNormals == nil {
					faceNormals = mnrmComputeVertexFaceNormals(m)
				}
				nv = faceNormals[i]
			}

			t := m.Tangents[i]
			tv := [3]float64{float64(t.X), float64(t.Y), float64(t.Z)}
			tw := float64(t.W)
			isBad := (badTangents != nil && badTangents[i]) || !mnrmIsFinite3(tv) || !mnrmIsFiniteFloat(tw)

			wNew := 1.0
			if mnrmIsFiniteFloat(tw) && tw < 0 {
				wNew = -1.0
			}

			needsFix := isBad
			if !needsFix {
				tl := mnrmLen3(tv)
				dotNT := math.Abs(mnrmDot3(nv, tv))
				if math.Abs(tl-1.0) > mnrmUnitEps || dotNT > mnrmUnitEps || math.Abs(tw-wNew) > mnrmUnitEps {
					needsFix = true
				}
			}
			if !needsFix {
				continue
			}

			var tUnit [3]float64
			if isBad {
				tUnit = mnrmFallbackTangent(nv)
			} else {
				ndott := mnrmDot3(nv, tv)
				tOrtho := [3]float64{
					tv[0] - nv[0]*ndott,
					tv[1] - nv[1]*ndott,
					tv[2] - nv[2]*ndott,
				}
				var okT bool
				tUnit, okT = mnrmNormalize3(tOrtho)
				if !okT {
					tUnit = mnrmFallbackTangent(nv)
				}
			}

			m.Tangents[i] = math3d.Vec4{
				X: mnrmCleanZero(float32(tUnit[0])),
				Y: mnrmCleanZero(float32(tUnit[1])),
				Z: mnrmCleanZero(float32(tUnit[2])),
				W: float32(wNew),
			}
			fixed++
		}
		if rep != nil {
			rep.TangentsFixed += fixed
		}
	}

	// Step 5: Normalize WEIGHTS_0 skinning weights so w0+w1+w2+w3 == 1.0 (fallback (1,0,0,0) if sum == 0).
	if opts.NormalizeWeights && skin != nil && len(skin.Weights) > 0 {
		normed := 0
		for i, w := range skin.Weights {
			vals := [4]float64{float64(w.X), float64(w.Y), float64(w.Z), float64(w.W)}
			hadInvalid := false
			sum := 0.0
			for k := range 4 {
				if !mnrmIsFiniteFloat(vals[k]) || vals[k] < 0 {
					vals[k] = 0
					hadInvalid = true
				}
				sum += vals[k]
			}
			if !hadInvalid && math.Abs(sum-1.0) <= mnrmWeightEps {
				continue
			}
			if sum <= mnrmMinLen || !mnrmIsFiniteFloat(sum) {
				skin.Weights[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 0}
			} else {
				inv := 1.0 / sum
				skin.Weights[i] = math3d.Vec4{
					X: mnrmCleanZero(float32(vals[0] * inv)),
					Y: mnrmCleanZero(float32(vals[1] * inv)),
					Z: mnrmCleanZero(float32(vals[2] * inv)),
					W: mnrmCleanZero(float32(vals[3] * inv)),
				}
			}
			normed++
		}
		if rep != nil {
			rep.WeightsNormalized += normed
		}
	}

	// Step 6: Optionally clamp TEXCOORD_0 into [0, 1].
	if opts.ClampUVs && len(m.UVs) > 0 {
		clamped := 0
		for i, uv := range m.UVs {
			uNew, uChanged := mnrmClamp01(uv.X)
			vNew, vChanged := mnrmClamp01(uv.Y)
			if uChanged || vChanged {
				m.UVs[i] = math3d.Vec2{
					X: mnrmCleanZero(uNew),
					Y: mnrmCleanZero(vNew),
				}
				clamped++
			}
		}
		if rep != nil {
			rep.UVsClamped += clamped
		}
	}
}

func mnrmDropDegenerateTriangles(m *render3d.Mesh, areaEps float64) (kept, removed int) {
	n := len(m.Positions)
	tc := mnrmTriCount(m)
	if tc == 0 {
		return 0, 0
	}
	keptIdx := make([]uint32, 0, tc*3)
	for t := range tc {
		i0, i1, i2 := mnrmTriIndices(m, t)
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			removed++
			continue
		}
		if i0 == i1 || i1 == i2 || i2 == i0 {
			removed++
			continue
		}
		p0 := mnrmVec3To64(m.Positions[i0])
		p1 := mnrmVec3To64(m.Positions[i1])
		p2 := mnrmVec3To64(m.Positions[i2])
		if !mnrmIsFinite3(p0) || !mnrmIsFinite3(p1) || !mnrmIsFinite3(p2) {
			removed++
			continue
		}
		e1 := mnrmSub3(p1, p0)
		e2 := mnrmSub3(p2, p0)
		area := 0.5 * mnrmLen3(mnrmCross3(e1, e2))
		if !mnrmIsFiniteFloat(area) || area < areaEps || (areaEps == 0 && area == 0) {
			removed++
			continue
		}
		keptIdx = append(keptIdx, i0, i1, i2)
		kept++
	}
	if removed > 0 {
		m.Indices = keptIdx
	}
	return kept, removed
}

func mnrmComputeVertexFaceNormals(m *render3d.Mesh) [][3]float64 {
	n := len(m.Positions)
	accum := make([][3]float64, n)
	tc := mnrmTriCount(m)
	for t := range tc {
		i0, i1, i2 := mnrmTriIndices(m, t)
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		if i0 == i1 || i1 == i2 || i2 == i0 {
			continue
		}
		p0 := mnrmVec3To64(m.Positions[i0])
		p1 := mnrmVec3To64(m.Positions[i1])
		p2 := mnrmVec3To64(m.Positions[i2])
		if !mnrmIsFinite3(p0) || !mnrmIsFinite3(p1) || !mnrmIsFinite3(p2) {
			continue
		}
		cr := mnrmCross3(mnrmSub3(p1, p0), mnrmSub3(p2, p0))
		if mnrmLen3(cr) <= mnrmMinLen || !mnrmIsFinite3(cr) {
			continue
		}
		// Area-weighted face normal accumulation.
		for _, vi := range [3]uint32{i0, i1, i2} {
			accum[vi][0] += cr[0]
			accum[vi][1] += cr[1]
			accum[vi][2] += cr[2]
		}
	}

	out := make([][3]float64, n)
	for i := range n {
		if unit, ok := mnrmNormalize3(accum[i]); ok {
			out[i] = unit
		} else {
			out[i] = [3]float64{0, 1, 0}
		}
	}
	return out
}

func mnrmFallbackTangent(n [3]float64) [3]float64 {
	var ref [3]float64
	if math.Abs(n[0]) < 0.9 {
		ref = [3]float64{1, 0, 0}
	} else {
		ref = [3]float64{0, 1, 0}
	}
	d := mnrmDot3(n, ref)
	proj := [3]float64{
		ref[0] - n[0]*d,
		ref[1] - n[1]*d,
		ref[2] - n[2]*d,
	}
	if unit, ok := mnrmNormalize3(proj); ok {
		return unit
	}
	return [3]float64{1, 0, 0}
}

func mnrmFixNaNVec2Slice(s []math3d.Vec2) int {
	fixed := 0
	for i := range s {
		if !mnrmIsFiniteFloat32(s[i].X) {
			s[i].X = 0
			fixed++
		}
		if !mnrmIsFiniteFloat32(s[i].Y) {
			s[i].Y = 0
			fixed++
		}
	}
	return fixed
}

func mnrmFixNaNVec3Slice(s []math3d.Vec3) int {
	fixed := 0
	for i := range s {
		if !mnrmIsFiniteFloat32(s[i].X) {
			s[i].X = 0
			fixed++
		}
		if !mnrmIsFiniteFloat32(s[i].Y) {
			s[i].Y = 0
			fixed++
		}
		if !mnrmIsFiniteFloat32(s[i].Z) {
			s[i].Z = 0
			fixed++
		}
	}
	return fixed
}

func mnrmFixNaNVec4Slice(s []math3d.Vec4) int {
	fixed := 0
	for i := range s {
		if !mnrmIsFiniteFloat32(s[i].X) {
			s[i].X = 0
			fixed++
		}
		if !mnrmIsFiniteFloat32(s[i].Y) {
			s[i].Y = 0
			fixed++
		}
		if !mnrmIsFiniteFloat32(s[i].Z) {
			s[i].Z = 0
			fixed++
		}
		if !mnrmIsFiniteFloat32(s[i].W) {
			s[i].W = 0
			fixed++
		}
	}
	return fixed
}

func mnrmSameVec4Slice(a, b []math3d.Vec4) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	return &a[0] == &b[0]
}

func mnrmClamp01(v float32) (float32, bool) {
	if !mnrmIsFiniteFloat32(v) {
		return 0, true
	}
	if v < 0 {
		return 0, true
	}
	if v > 1 {
		return 1, true
	}
	return v, false
}

func mnrmTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func mnrmTriIndices(m *render3d.Mesh, tri int) (uint32, uint32, uint32) {
	base := tri * 3
	if len(m.Indices) >= base+3 {
		return m.Indices[base], m.Indices[base+1], m.Indices[base+2]
	}
	return uint32(base), uint32(base + 1), uint32(base + 2)
}

func mnrmUnionAABB(a, b math3d.AABB) math3d.AABB {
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

func mnrmVec3To64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func mnrmSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mnrmCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mnrmDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mnrmLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mnrmNormalize3(v [3]float64) ([3]float64, bool) {
	l := mnrmLen3(v)
	if l <= mnrmMinLen || !mnrmIsFiniteFloat(l) {
		return [3]float64{}, false
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}, true
}

func mnrmIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mnrmIsFiniteFloat32(v float32) bool {
	f := float64(v)
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}

func mnrmIsFinite3(v [3]float64) bool {
	return mnrmIsFiniteFloat(v[0]) && mnrmIsFiniteFloat(v[1]) && mnrmIsFiniteFloat(v[2])
}

func mnrmIsFiniteVec3(v math3d.Vec3) bool {
	return mnrmIsFiniteFloat32(v.X) && mnrmIsFiniteFloat32(v.Y) && mnrmIsFiniteFloat32(v.Z)
}

func mnrmIsFiniteVec4(v math3d.Vec4) bool {
	return mnrmIsFiniteFloat32(v.X) && mnrmIsFiniteFloat32(v.Y) && mnrmIsFiniteFloat32(v.Z) && mnrmIsFiniteFloat32(v.W)
}

func mnrmCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mnrmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshnormalize-*.tmp")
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
