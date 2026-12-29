package authormeshtelevision

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mtanModDetEps          = 1e-12
	mtanModMinLen          = 1e-12
	mtanModDefaultWeight   = "angle"
	mtanModDefaultSplitDeg = 180.0
)

// MeshTangentOptions configures ComputeMeshTangentBuilt and ComputeMeshTangentGLB.
type MeshTangentOptions struct {
	// WeightMode selects per-triangle tangent/bitangent accumulation weighting: "angle" (default, MikkTSpace), "area" (triangle area), or "uniform" (equal weight).
	WeightMode string
	// FlipHandedness negates the output handedness sign w (+1 <-> -1) for engines
	// expecting the opposite bitangent sign convention.
	FlipHandedness bool
	// RecomputeNormals regenerates smooth angle-weighted vertex normals before
	// computing tangents (also used automatically when normals are missing).
	RecomputeNormals bool
	// UVChannel selects which UV attribute channel to use: 0 (TEXCOORD_0, default)
	// or 1 (TEXCOORD_1).
	UVChannel int
	// SplitAngle is the optional maximum angle in degrees (0..180, default 180)
	// between a triangle's face normal and a shared vertex's normal for its tangent
	// contribution to merge into that vertex. Zero is treated as 180 (merge all).
	SplitAngle float64
	// Overwrite recomputes tangents on submeshes that already have one per vertex (default true); false keeps them, including the TANGENT attributes a GLB input authored.
	Overwrite bool
}

// DefaultMeshTangentOptions returns the default options, which compute MikkTSpace tangents (see scene.MikkTSpace).
func DefaultMeshTangentOptions() MeshTangentOptions {
	return MeshTangentOptions{
		WeightMode:       mtanModDefaultWeight,
		FlipHandedness:   false,
		RecomputeNormals: false,
		UVChannel:        0,
		SplitAngle:       mtanModDefaultSplitDeg,
		Overwrite:        true,
	}
}

// MeshTangentReport summarizes a ComputeMeshTangentBuilt or ComputeMeshTangentGLB run.
type MeshTangentReport struct {
	Input                 string  `json:"input,omitempty"`
	Output                string  `json:"output,omitempty"`
	Submeshes             int     `json:"submeshes"`
	Vertices              int     `json:"vertices"`
	Triangles             int     `json:"triangles"`
	WeightMode            string  `json:"weightMode"`
	UVChannel             int     `json:"uvChannel"`
	RightHandedCount      int     `json:"rightHandedCount"`
	LeftHandedCount       int     `json:"leftHandedCount"`
	DegenerateUVCount     int     `json:"degenerateUVCount"`
	AvgOrthogonalityError float64 `json:"avgOrthogonalityError"`
	// KeptSubmeshes counts the submeshes whose tangents were kept because Overwrite was false.
	KeptSubmeshes int `json:"keptSubmeshes"`
}

func mtanModNormalizeOptions(opts *MeshTangentOptions) error {
	w := strings.ToLower(strings.TrimSpace(opts.WeightMode))
	if w == "" {
		w = mtanModDefaultWeight
	}
	switch w {
	case "angle", "area", "uniform":
		opts.WeightMode = w
	default:
		return fmt.Errorf("meshtangent: weight mode must be angle, area, or uniform, got %q", opts.WeightMode)
	}

	if opts.UVChannel != 0 && opts.UVChannel != 1 {
		return fmt.Errorf("meshtangent: uv channel must be 0 or 1, got %d", opts.UVChannel)
	}

	if math.IsNaN(opts.SplitAngle) || math.IsInf(opts.SplitAngle, 0) || opts.SplitAngle < 0 || opts.SplitAngle > 180 {
		return fmt.Errorf("meshtangent: split angle must be finite and in [0, 180], got %v", opts.SplitAngle)
	}
	if opts.SplitAngle == 0 {
		opts.SplitAngle = mtanModDefaultSplitDeg
	}
	return nil
}

// ComputeMeshTangentBuilt computes per-vertex glTF 2.0 TANGENT (Vec4 with handedness w in {-1, +1}, +1 for UVs laid out as glTF reads an image) attributes across every submesh of b in place: MikkTSpace's with the default angle weighting and split angle, Gram-Schmidt orthogonalized UV-derivative tangents for the area and uniform weightings or a narrower split angle.
func ComputeMeshTangentBuilt(b *scenemodel.Built, opts MeshTangentOptions) (MeshTangentReport, error) {
	if b == nil {
		return MeshTangentReport{}, errors.New("meshtangent: nil built scene")
	}
	if err := mtanModNormalizeOptions(&opts); err != nil {
		return MeshTangentReport{}, err
	}

	rep := MeshTangentReport{
		WeightMode: opts.WeightMode,
		UVChannel:  opts.UVChannel,
	}

	var orthoSum float64
	var orthoCount int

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
			rep.Submeshes++
			rep.Vertices += n
			rep.Triangles += mtanModTriCount(&p.Mesh)
			if !opts.Overwrite && len(p.Mesh.Tangents) == n {
				rep.KeptSubmeshes++
			} else {
				mtanModComputeMesh(&p.Mesh, opts, &rep, &orthoSum, &orthoCount)
			}

			for li := range p.LODs {
				lm := &p.LODs[li].Mesh
				if len(lm.Positions) == 0 || (!opts.Overwrite && len(lm.Tangents) == len(lm.Positions)) {
					continue
				}
				mtanModComputeMesh(lm, opts, nil, nil, nil)
			}
		}
	}

	if orthoCount > 0 {
		rep.AvgOrthogonalityError = mtanModCleanZero64(orthoSum / float64(orthoCount))
	}
	return rep, nil
}

// ComputeMeshTangentGLB loads inPath, computes orthogonalized per-vertex glTF 2.0 TANGENT
// attributes according to opts, and writes the resulting deterministic GLB atomically to outPath.
func ComputeMeshTangentGLB(inPath, outPath string, opts MeshTangentOptions) (MeshTangentReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshTangentReport{}, errors.New("meshtangent: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshTangentReport{}, errors.New("meshtangent: output path is required")
	}
	if err := mtanModNormalizeOptions(&opts); err != nil {
		return MeshTangentReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshTangentReport{}, fmt.Errorf("meshtangent: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshTangentReport{}, fmt.Errorf("meshtangent: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshTangentReport{}, fmt.Errorf("meshtangent: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshTangentReport{}, fmt.Errorf("meshtangent: load %s: %s", inPath, d.Message)
			}
		}
		return MeshTangentReport{}, fmt.Errorf("meshtangent: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	if !opts.Overwrite {
		if raw, err := os.ReadFile(absIn); err == nil {
			authormeshchest.SyncAuthoredTangents(sc.Built, raw)
		}
	}
	rep, err := ComputeMeshTangentBuilt(sc.Built, opts)
	if err != nil {
		return MeshTangentReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshTangentReport{}, fmt.Errorf("meshtangent: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTangentReport{}, fmt.Errorf("meshtangent: mkdir: %w", err)
	}
	if err := mtanModWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTangentReport{}, fmt.Errorf("meshtangent: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mtanModComputeMesh(m *render3d.Mesh, opts MeshTangentOptions, rep *MeshTangentReport, orthoSum *float64, orthoCount *int) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	tc := mtanModTriCount(m)

	if opts.RecomputeNormals || len(m.Normals) != n {
		mtanModRecomputeNormals(m, tc)
	}

	var uvs []math3d.Vec2
	if opts.UVChannel == 1 {
		uvs = m.UV2s
	} else {
		uvs = m.UVs
	}
	hasUVs := len(uvs) == n

	if opts.WeightMode == "angle" && opts.SplitAngle >= 180.0-1e-6 && hasUVs && m.Validate() == nil {
		out, _ := scenemesh.MikkTSpace(m.Positions, m.Normals, uvs, m.Indices)
		for i := range out {
			if opts.FlipHandedness {
				out[i].W = -out[i].W
			}
			if rep != nil {
				if out[i].W > 0 {
					rep.RightHandedCount++
				} else {
					rep.LeftHandedCount++
				}
			}
			if orthoSum != nil && orthoCount != nil {
				n32, okN := mtanModNormalize3(mtanModVec3To64(m.Normals[i]))
				t32, okT := mtanModNormalize3([3]float64{float64(out[i].X), float64(out[i].Y), float64(out[i].Z)})
				if okN && okT {
					*orthoSum += math.Abs(mtanModDot3(n32, t32))
					*orthoCount++
				}
			}
		}
		if rep != nil {
			for t := range tc {
				i0, i1, i2 := mtanModTriIndices(m, t)
				a, b, c := uvs[i0], uvs[i1], uvs[i2]
				if det := float64(b.X-a.X)*float64(c.Y-a.Y) - float64(c.X-a.X)*float64(b.Y-a.Y); math.Abs(det) <= mtanModDetEps {
					rep.DegenerateUVCount++
				}
			}
		}
		m.Tangents = out
		return
	}

	tan1 := make([][3]float64, n)
	tan2 := make([][3]float64, n)
	var tan1Fallback, tan2Fallback [][3]float64
	useSplit := opts.SplitAngle < 180.0-1e-6
	cosSplit := -1.0
	if useSplit {
		cosSplit = math.Cos(opts.SplitAngle * math.Pi / 180.0)
		tan1Fallback = make([][3]float64, n)
		tan2Fallback = make([][3]float64, n)
	}

	if tc > 0 {
		for t := range tc {
			i0, i1, i2 := mtanModTriIndices(m, t)
			if int(i0) >= n || int(i1) >= n || int(i2) >= n {
				if rep != nil {
					rep.DegenerateUVCount++
				}
				continue
			}
			if !hasUVs {
				if rep != nil {
					rep.DegenerateUVCount++
				}
				continue
			}

			p0 := mtanModVec3To64(m.Positions[i0])
			p1 := mtanModVec3To64(m.Positions[i1])
			p2 := mtanModVec3To64(m.Positions[i2])
			if !mtanModIsFinite3(p0) || !mtanModIsFinite3(p1) || !mtanModIsFinite3(p2) {
				if rep != nil {
					rep.DegenerateUVCount++
				}
				continue
			}

			uv0 := [2]float64{float64(uvs[i0].X), float64(uvs[i0].Y)}
			uv1 := [2]float64{float64(uvs[i1].X), float64(uvs[i1].Y)}
			uv2 := [2]float64{float64(uvs[i2].X), float64(uvs[i2].Y)}
			if !mtanModIsFinite2(uv0) || !mtanModIsFinite2(uv1) || !mtanModIsFinite2(uv2) {
				if rep != nil {
					rep.DegenerateUVCount++
				}
				continue
			}

			dp1 := mtanModSub3(p1, p0)
			dp2 := mtanModSub3(p2, p0)
			duv1 := [2]float64{uv1[0] - uv0[0], uv1[1] - uv0[1]}
			duv2 := [2]float64{uv2[0] - uv0[0], uv2[1] - uv0[1]}

			det := duv1[0]*duv2[1] - duv2[0]*duv1[1]
			if math.Abs(det) <= mtanModDetEps || !mtanModIsFiniteFloat(det) {
				if rep != nil {
					rep.DegenerateUVCount++
				}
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

			tf, okT := mtanModNormalize3(tfRaw)
			bf, okB := mtanModNormalize3(bfRaw)
			if !okT || !okB {
				if rep != nil {
					rep.DegenerateUVCount++
				}
				continue
			}

			var w0, w1, w2 float64
			switch opts.WeightMode {
			case "angle":
				w0 = mtanModCornerAngle(p0, p1, p2)
				w1 = mtanModCornerAngle(p1, p2, p0)
				w2 = mtanModCornerAngle(p2, p0, p1)
			case "area":
				area := 0.5 * mtanModLen3(mtanModCross3(dp1, dp2))
				w0, w1, w2 = area, area, area
			case "uniform":
				w0, w1, w2 = 1.0, 1.0, 1.0
			}

			var fn [3]float64
			var hasFN bool
			if useSplit {
				fn, hasFN = mtanModNormalize3(mtanModCross3(dp1, dp2))
			}

			idxs := [3]uint32{i0, i1, i2}
			ws := [3]float64{w0, w1, w2}
			for ci := range 3 {
				vi := idxs[ci]
				w := ws[ci]
				if w <= 0 || !mtanModIsFiniteFloat(w) {
					continue
				}
				if useSplit && hasFN {
					tan1Fallback[vi] = mtanModAddScaled3(tan1Fallback[vi], tf, w)
					tan2Fallback[vi] = mtanModAddScaled3(tan2Fallback[vi], bf, w)
					vn, okN := mtanModNormalize3(mtanModVec3To64(m.Normals[vi]))
					if okN && mtanModDot3(fn, vn) < cosSplit {
						continue
					}
				}
				tan1[vi] = mtanModAddScaled3(tan1[vi], tf, w)
				tan2[vi] = mtanModAddScaled3(tan2[vi], bf, w)
			}
		}
	}

	out := make([]math3d.Vec4, n)
	for i := range n {
		nv, okN := mtanModNormalize3(mtanModVec3To64(m.Normals[i]))
		if !okN {
			nv = [3]float64{0, 1, 0}
			m.Normals[i] = math3d.Vec3{X: 0, Y: 1, Z: 0}
		}

		tAcc := tan1[i]
		bAcc := tan2[i]
		if useSplit && mtanModLen3(tAcc) <= mtanModMinLen {
			tAcc = tan1Fallback[i]
			bAcc = tan2Fallback[i]
		}

		// Gram-Schmidt orthogonalize T against N: T' = normalize(T - N * dot(N, T)).
		nt := mtanModDot3(nv, tAcc)
		tProj := mtanModSub3(tAcc, mtanModScale3(nv, nt))
		tOrtho, okT := mtanModNormalize3(tProj)

		var w float64
		if !okT {
			tOrtho = mtanModFallbackTangent(nv)
			w = 1.0
		} else {
			c := mtanModCross3(nv, tOrtho)
			// glTF's bitangent, cross(N, T) * w, points up the image, against the accumulated +V direction.
			if mtanModDot3(c, bAcc) < 0 {
				w = 1.0
			} else {
				w = -1.0
			}
		}
		if opts.FlipHandedness {
			w = -w
		}

		out[i] = math3d.Vec4{
			X: float32(tOrtho[0]),
			Y: float32(tOrtho[1]),
			Z: float32(tOrtho[2]),
			W: float32(w),
		}

		if rep != nil {
			if w > 0 {
				rep.RightHandedCount++
			} else {
				rep.LeftHandedCount++
			}
		}
		if orthoSum != nil && orthoCount != nil {
			n32, okN32 := mtanModNormalize3(mtanModVec3To64(m.Normals[i]))
			t32, okT32 := mtanModNormalize3([3]float64{float64(out[i].X), float64(out[i].Y), float64(out[i].Z)})
			if okN32 && okT32 {
				*orthoSum += math.Abs(mtanModDot3(n32, t32))
				*orthoCount++
			}
		}
	}

	m.Tangents = out
}

func mtanModRecomputeNormals(m *render3d.Mesh, tc int) {
	n := len(m.Positions)
	acc := make([][3]float64, n)
	for t := range tc {
		i0, i1, i2 := mtanModTriIndices(m, t)
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0 := mtanModVec3To64(m.Positions[i0])
		p1 := mtanModVec3To64(m.Positions[i1])
		p2 := mtanModVec3To64(m.Positions[i2])
		if !mtanModIsFinite3(p0) || !mtanModIsFinite3(p1) || !mtanModIsFinite3(p2) {
			continue
		}
		fn, ok := mtanModNormalize3(mtanModCross3(mtanModSub3(p1, p0), mtanModSub3(p2, p0)))
		if !ok {
			continue
		}
		a0 := mtanModCornerAngle(p0, p1, p2)
		a1 := mtanModCornerAngle(p1, p2, p0)
		a2 := mtanModCornerAngle(p2, p0, p1)
		acc[i0] = mtanModAddScaled3(acc[i0], fn, a0)
		acc[i1] = mtanModAddScaled3(acc[i1], fn, a1)
		acc[i2] = mtanModAddScaled3(acc[i2], fn, a2)
	}
	norms := make([]math3d.Vec3, n)
	for i := range n {
		nv, ok := mtanModNormalize3(acc[i])
		if !ok {
			nv = [3]float64{0, 1, 0}
		}
		norms[i] = math3d.Vec3{X: float32(nv[0]), Y: float32(nv[1]), Z: float32(nv[2])}
	}
	m.Normals = norms
}

func mtanModFallbackTangent(n [3]float64) [3]float64 {
	ref := [3]float64{1, 0, 0}
	if math.Abs(n[0]) > 0.9 {
		ref = [3]float64{0, 1, 0}
	}
	proj := mtanModSub3(ref, mtanModScale3(n, mtanModDot3(n, ref)))
	t, ok := mtanModNormalize3(proj)
	if !ok {
		return [3]float64{1, 0, 0}
	}
	return t
}

func mtanModTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func mtanModTriIndices(m *render3d.Mesh, t int) (uint32, uint32, uint32) {
	base := t * 3
	if len(m.Indices) > 0 {
		return m.Indices[base], m.Indices[base+1], m.Indices[base+2]
	}
	return uint32(base), uint32(base + 1), uint32(base + 2)
}

func mtanModCornerAngle(a, b, c [3]float64) float64 {
	u, okU := mtanModNormalize3(mtanModSub3(b, a))
	v, okV := mtanModNormalize3(mtanModSub3(c, a))
	if !okU || !okV {
		return 0
	}
	d := mtanModDot3(u, v)
	if d > 1 {
		d = 1
	} else if d < -1 {
		d = -1
	}
	return math.Acos(d)
}

func mtanModVec3To64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func mtanModSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mtanModScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mtanModAddScaled3(a, b [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] + b[0]*s, a[1] + b[1]*s, a[2] + b[2]*s}
}

func mtanModDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mtanModCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mtanModLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mtanModNormalize3(a [3]float64) ([3]float64, bool) {
	if !mtanModIsFinite3(a) {
		return [3]float64{}, false
	}
	l := mtanModLen3(a)
	if l <= mtanModMinLen || !mtanModIsFiniteFloat(l) {
		return [3]float64{}, false
	}
	inv := 1.0 / l
	return [3]float64{a[0] * inv, a[1] * inv, a[2] * inv}, true
}

func mtanModIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtanModIsFinite2(v [2]float64) bool {
	return mtanModIsFiniteFloat(v[0]) && mtanModIsFiniteFloat(v[1])
}

func mtanModIsFinite3(v [3]float64) bool {
	return mtanModIsFiniteFloat(v[0]) && mtanModIsFiniteFloat(v[1]) && mtanModIsFiniteFloat(v[2])
}

func mtanModCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mtanModWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtangent-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
