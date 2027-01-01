package authormeshchest

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mtanDetEps = 1e-12
	mtanMinLen = 1e-12
)

// MeshTangentsOptions configures ComputeMeshTangentsBuilt and ComputeMeshTangentsGLB.
type MeshTangentsOptions struct {
	// AngleWeight computes MikkTSpace tangents (default true), the ones Blender, Substance, Unreal and Unity bake and shade normal maps with. When false, area-weighted UV-derivative tangents are Gram-Schmidt orthogonalized against each normal.
	AngleWeight bool
	// FlipHandedness negates the output w handedness sign (+1 <-> -1) for DirectX vs OpenGL conventions.
	FlipHandedness bool
	// RecomputeNormals regenerates smooth angle-weighted vertex normals before computing tangents.
	RecomputeNormals bool
	// Overwrite recomputes TANGENT on primitives that already have per-vertex tangents (default true).
	// When false, primitives that already have TANGENT are left untouched.
	Overwrite bool
}

// DefaultMeshTangentsOptions returns the default glTF 2.0 per-vertex tangent generation options.
func DefaultMeshTangentsOptions() MeshTangentsOptions {
	return MeshTangentsOptions{
		AngleWeight:      true,
		FlipHandedness:   false,
		RecomputeNormals: false,
		Overwrite:        true,
	}
}

// MeshTangentsReport summarizes a ComputeMeshTangentsBuilt or ComputeMeshTangentsGLB run.
type MeshTangentsReport struct {
	Input             string  `json:"input,omitempty"`
	Output            string  `json:"output,omitempty"`
	AngleWeight       bool    `json:"angleWeight"`
	FlipHandedness    bool    `json:"flipHandedness"`
	RecomputeNormals  bool    `json:"recomputeNormals"`
	Overwrite         bool    `json:"overwrite"`
	Primitives        int     `json:"primitives"`
	PrimitivesUpdated int     `json:"primitivesUpdated"`
	Vertices          int     `json:"vertices"`
	PosHanded         int     `json:"posHanded"`
	NegHanded         int     `json:"negHanded"`
	FallbackVertices  int     `json:"fallbackVertices"`
	MaxOrthoError     float64 `json:"maxOrthoError"`
}

// ComputeMeshTangentsBuilt computes glTF 2.0 per-vertex TANGENT (Vec4) attributes across every primitive of b in place: MikkTSpace's by default (see scene.MikkTSpace), area-weighted Gram-Schmidt tangents when opts.AngleWeight is false. W follows glTF and NSGo Game: +1 for UVs laid out as glTF reads an image, -1 where they are mirrored.
// All positions, UVs, vertex colors, materials, skinning weights/joints, and triangle
// indices are preserved.
func ComputeMeshTangentsBuilt(b *scenemodel.Built, opts MeshTangentsOptions) (MeshTangentsReport, error) {
	if b == nil {
		return MeshTangentsReport{}, errors.New("meshtangents: nil built scene")
	}

	rep := MeshTangentsReport{
		AngleWeight:      opts.AngleWeight,
		FlipHandedness:   opts.FlipHandedness,
		RecomputeNormals: opts.RecomputeNormals,
		Overwrite:        opts.Overwrite,
	}

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			rep.Primitives++
			rep.Vertices += n

			if !opts.Overwrite && len(p.Mesh.Tangents) == n {
				mtanAccumExistingStats(&p.Mesh, &rep)
			} else {
				mtanComputeMeshTangents(&p.Mesh, opts, &rep)
				rep.PrimitivesUpdated++
			}

			for li := range p.LODs {
				lm := &p.LODs[li].Mesh
				ln := len(lm.Positions)
				if ln == 0 {
					continue
				}
				if !opts.Overwrite && len(lm.Tangents) == ln {
					continue
				}
				mtanComputeMeshTangents(lm, opts, nil)
			}
		}
	}

	rep.MaxOrthoError = mtanCleanZero64(rep.MaxOrthoError)
	return rep, nil
}

// ComputeMeshTangentsGLB loads inPath, computes orthogonalized per-vertex glTF 2.0 TANGENT
// attributes according to opts, and writes the resulting deterministic GLB atomically to outPath.
func ComputeMeshTangentsGLB(inPath, outPath string, opts MeshTangentsOptions) (MeshTangentsReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshTangentsReport{}, errors.New("meshtangents: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshTangentsReport{}, errors.New("meshtangents: output path is required")
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshTangentsReport{}, fmt.Errorf("meshtangents: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshTangentsReport{}, fmt.Errorf("meshtangents: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshTangentsReport{}, fmt.Errorf("meshtangents: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshTangentsReport{}, fmt.Errorf("meshtangents: load %s: %s", inPath, d.Message)
			}
		}
		return MeshTangentsReport{}, fmt.Errorf("meshtangents: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	if !opts.Overwrite {
		if rawBytes, readErr := os.ReadFile(absIn); readErr == nil {
			SyncAuthoredTangents(sc.Built, rawBytes)
		}
	}

	rep, err := ComputeMeshTangentsBuilt(sc.Built, opts)
	if err != nil {
		return MeshTangentsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshTangentsReport{}, fmt.Errorf("meshtangents: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTangentsReport{}, fmt.Errorf("meshtangents: mkdir: %w", err)
	}
	if err := mtanWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTangentsReport{}, fmt.Errorf("meshtangents: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// SyncAuthoredTangents aligns each primitive's Tangents slice in b with the authored TANGENT attributes in rawBytes, the glTF/GLB file b was built from, because scenemodel.Build only populates Tangents on normal-mapped materials and may auto-generate them when absent.
func SyncAuthoredTangents(b *scenemodel.Built, rawBytes []byte) {
	doc, err := modelfile.Load(rawBytes, nil)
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
		if len(rp.Tangents) == n && n > 0 {
			part.Mesh.Tangents = append([]math3d.Vec4(nil), rp.Tangents...)
		} else {
			part.Mesh.Tangents = nil
		}
	}
}

func mtanAccumExistingStats(m *render3d.Mesh, rep *MeshTangentsReport) {
	if rep == nil {
		return
	}
	n := len(m.Positions)
	hasNorms := len(m.Normals) == n
	for i := range n {
		t := m.Tangents[i]
		if t.W < 0 {
			rep.NegHanded++
		} else {
			rep.PosHanded++
		}
		if hasNorms {
			nv := [3]float64{float64(m.Normals[i].X), float64(m.Normals[i].Y), float64(m.Normals[i].Z)}
			tv := [3]float64{float64(t.X), float64(t.Y), float64(t.Z)}
			if mtanIsFinite3(nv) && mtanIsFinite3(tv) {
				err := math.Abs(mtanDot3(nv, tv))
				if err > rep.MaxOrthoError {
					rep.MaxOrthoError = err
				}
			}
		}
	}
}

func mtanComputeMeshTangents(m *render3d.Mesh, opts MeshTangentsOptions, rep *MeshTangentsReport) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	tc := mtanTriCount(m)

	if opts.RecomputeNormals || len(m.Normals) != n {
		mtanRecomputeNormals(m, tc)
	}

	hasUVs := len(m.UVs) == n
	if opts.AngleWeight && hasUVs && m.Validate() == nil {
		tangents, unassigned := scenemesh.MikkTSpace(m.Positions, m.Normals, m.UVs, m.Indices)
		if opts.FlipHandedness {
			for i := range tangents {
				tangents[i].W = -tangents[i].W
			}
		}
		m.Tangents = tangents
		if rep != nil {
			rep.FallbackVertices += unassigned
			mtanAccumExistingStats(m, rep)
		}
		return
	}

	tan1 := make([][3]float64, n)
	tan2 := make([][3]float64, n)

	if hasUVs && tc > 0 {
		for t := range tc {
			i0, i1, i2 := mtanTriIndices(m, t)
			if int(i0) >= n || int(i1) >= n || int(i2) >= n {
				continue
			}
			p0 := mtanVec3To64(m.Positions[i0])
			p1 := mtanVec3To64(m.Positions[i1])
			p2 := mtanVec3To64(m.Positions[i2])
			if !mtanIsFinite3(p0) || !mtanIsFinite3(p1) || !mtanIsFinite3(p2) {
				continue
			}

			uv0 := [2]float64{float64(m.UVs[i0].X), float64(m.UVs[i0].Y)}
			uv1 := [2]float64{float64(m.UVs[i1].X), float64(m.UVs[i1].Y)}
			uv2 := [2]float64{float64(m.UVs[i2].X), float64(m.UVs[i2].Y)}
			if !mtanIsFinite2(uv0) || !mtanIsFinite2(uv1) || !mtanIsFinite2(uv2) {
				continue
			}

			dp1 := mtanSub3(p1, p0)
			dp2 := mtanSub3(p2, p0)
			duv1 := [2]float64{uv1[0] - uv0[0], uv1[1] - uv0[1]}
			duv2 := [2]float64{uv2[0] - uv0[0], uv2[1] - uv0[1]}

			det := duv1[0]*duv2[1] - duv2[0]*duv1[1]
			if math.Abs(det) <= mtanDetEps || !mtanIsFiniteFloat(det) {
				continue
			}
			invDet := 1.0 / det

			tfRaw := [3]float64{
				(dp1[0]*duv2[1] - dp2[0]*duv1[1]) * invDet,
				(dp1[1]*duv2[1] - dp2[1]*duv1[1]) * invDet,
				(dp1[2]*duv2[1] - dp2[2]*duv1[1]) * invDet,
			}
			bfRaw := [3]float64{
				(dp2[0]*duv1[0] - dp1[0]*duv2[0]) * invDet,
				(dp2[1]*duv1[0] - dp1[1]*duv2[0]) * invDet,
				(dp2[2]*duv1[0] - dp1[2]*duv2[0]) * invDet,
			}

			tf, okT := mtanNormalize3(tfRaw)
			bf, okB := mtanNormalize3(bfRaw)
			if !okT || !okB {
				continue
			}

			var w0, w1, w2 float64
			if opts.AngleWeight {
				w0 = mtanCornerAngle(p0, p1, p2)
				w1 = mtanCornerAngle(p1, p2, p0)
				w2 = mtanCornerAngle(p2, p0, p1)
			} else {
				area := 0.5 * mtanLen3(mtanCross3(dp1, dp2))
				if area <= mtanMinLen || !mtanIsFiniteFloat(area) {
					continue
				}
				w0, w1, w2 = area, area, area
			}

			verts := [3]uint32{i0, i1, i2}
			weights := [3]float64{w0, w1, w2}
			for c := range 3 {
				w := weights[c]
				if w <= 0 || !mtanIsFiniteFloat(w) {
					continue
				}
				vi := verts[c]
				tan1[vi][0] += tf[0] * w
				tan1[vi][1] += tf[1] * w
				tan1[vi][2] += tf[2] * w
				tan2[vi][0] += bf[0] * w
				tan2[vi][1] += bf[1] * w
				tan2[vi][2] += bf[2] * w
			}
		}
	}

	tangents := make([]math3d.Vec4, n)
	for i := range n {
		nv, okN := mtanNormalize3(mtanVec3To64(m.Normals[i]))
		if !okN {
			nv = [3]float64{0, 1, 0}
		}

		tAccum := tan1[i]
		bAccum := tan2[i]

		// Gram-Schmidt orthogonalize T against N: T' = normalize(T - N * dot(N, T)).
		ndott := mtanDot3(nv, tAccum)
		tOrtho := [3]float64{
			tAccum[0] - nv[0]*ndott,
			tAccum[1] - nv[1]*ndott,
			tAccum[2] - nv[2]*ndott,
		}

		tUnit, okT := mtanNormalize3(tOrtho)
		var w float64
		if !okT {
			tUnit = mtanFallbackTangent(nv)
			w = 1.0
			if rep != nil {
				rep.FallbackVertices++
			}
		} else {
			// glTF's bitangent, cross(N, T) * w, points up the image, against the accumulated +V direction.
			if mtanDot3(mtanCross3(nv, tUnit), bAccum) < 0 {
				w = 1.0
			} else {
				w = -1.0
			}
		}

		if opts.FlipHandedness {
			w = -w
		}

		t32 := math3d.Vec4{
			X: mtanCleanZero(float32(tUnit[0])),
			Y: mtanCleanZero(float32(tUnit[1])),
			Z: mtanCleanZero(float32(tUnit[2])),
			W: float32(w),
		}
		tangents[i] = t32

		if rep != nil {
			if w < 0 {
				rep.NegHanded++
			} else {
				rep.PosHanded++
			}
			n32 := mtanVec3To64(m.Normals[i])
			if unitN32, ok := mtanNormalize3(n32); ok {
				err := math.Abs(mtanDot3(unitN32, [3]float64{float64(t32.X), float64(t32.Y), float64(t32.Z)}))
				if err > rep.MaxOrthoError {
					rep.MaxOrthoError = err
				}
			}
		}
	}

	m.Tangents = tangents
}

// mtanRecomputeNormals computes smooth corner-angle-weighted vertex normals in place.
func mtanRecomputeNormals(m *render3d.Mesh, tc int) {
	n := len(m.Positions)
	accum := make([][3]float64, n)
	for t := range tc {
		i0, i1, i2 := mtanTriIndices(m, t)
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0 := mtanVec3To64(m.Positions[i0])
		p1 := mtanVec3To64(m.Positions[i1])
		p2 := mtanVec3To64(m.Positions[i2])
		if !mtanIsFinite3(p0) || !mtanIsFinite3(p1) || !mtanIsFinite3(p2) {
			continue
		}
		fn, ok := mtanNormalize3(mtanCross3(mtanSub3(p1, p0), mtanSub3(p2, p0)))
		if !ok {
			continue
		}
		a0 := mtanCornerAngle(p0, p1, p2)
		a1 := mtanCornerAngle(p1, p2, p0)
		a2 := mtanCornerAngle(p2, p0, p1)
		verts := [3]uint32{i0, i1, i2}
		angles := [3]float64{a0, a1, a2}
		for c := range 3 {
			w := angles[c]
			if w <= 0 {
				w = 1e-6
			}
			vi := verts[c]
			accum[vi][0] += fn[0] * w
			accum[vi][1] += fn[1] * w
			accum[vi][2] += fn[2] * w
		}
	}

	normals := make([]math3d.Vec3, n)
	for i := range n {
		unit, ok := mtanNormalize3(accum[i])
		if !ok {
			unit = [3]float64{0, 1, 0}
		}
		normals[i] = math3d.Vec3{
			X: mtanCleanZero(float32(unit[0])),
			Y: mtanCleanZero(float32(unit[1])),
			Z: mtanCleanZero(float32(unit[2])),
		}
	}
	m.Normals = normals
}

// mtanFallbackTangent builds a deterministic unit tangent perpendicular to unit normal n.
func mtanFallbackTangent(n [3]float64) [3]float64 {
	var ref [3]float64
	if math.Abs(n[0]) < 0.9 {
		ref = [3]float64{1, 0, 0}
	} else {
		ref = [3]float64{0, 1, 0}
	}
	d := mtanDot3(n, ref)
	proj := [3]float64{
		ref[0] - n[0]*d,
		ref[1] - n[1]*d,
		ref[2] - n[2]*d,
	}
	if unit, ok := mtanNormalize3(proj); ok {
		return unit
	}
	return [3]float64{1, 0, 0}
}

func mtanTriCount(m *render3d.Mesh) int {
	if len(m.Indices) >= 3 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func mtanTriIndices(m *render3d.Mesh, tri int) (uint32, uint32, uint32) {
	base := tri * 3
	if len(m.Indices) >= base+3 {
		return m.Indices[base], m.Indices[base+1], m.Indices[base+2]
	}
	return uint32(base), uint32(base + 1), uint32(base + 2)
}

func mtanCornerAngle(a, b, c [3]float64) float64 {
	e1, ok1 := mtanNormalize3(mtanSub3(b, a))
	e2, ok2 := mtanNormalize3(mtanSub3(c, a))
	if !ok1 || !ok2 {
		return 0
	}
	cosA := mtanDot3(e1, e2)
	if cosA > 1 {
		cosA = 1
	} else if cosA < -1 {
		cosA = -1
	}
	return math.Acos(cosA)
}

func mtanVec3To64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func mtanSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mtanCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mtanDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mtanLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mtanNormalize3(v [3]float64) ([3]float64, bool) {
	l := mtanLen3(v)
	if l <= mtanMinLen || !mtanIsFiniteFloat(l) {
		return [3]float64{}, false
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}, true
}

func mtanIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtanIsFinite2(v [2]float64) bool {
	return mtanIsFiniteFloat(v[0]) && mtanIsFiniteFloat(v[1])
}

func mtanIsFinite3(v [3]float64) bool {
	return mtanIsFiniteFloat(v[0]) && mtanIsFiniteFloat(v[1]) && mtanIsFiniteFloat(v[2])
}

func mtanCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mtanCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mtanWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtangents-*.tmp")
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
