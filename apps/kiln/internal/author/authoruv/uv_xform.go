package authoruv

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const uvxfEps = 1e-12

// UVXformOptions configures TransformUVsBuilt and TransformUVsGLB.
//
// Transform order when applied to each matched primitive's UV channel:
//  1. Normalize (optional): remap UV bounding box into [0, 1] x [0, 1].
//  2. FlipU / FlipV (optional): mirror around Pivot (2*pivot - coord).
//  3. ScaleU / ScaleV: scale/tile around Pivot.
//  4. RotateDeg: rotate counter-clockwise in UV space around Pivot.
//  5. OffsetU / OffsetV: translate UV coordinates.
//  6. Clamp (optional): clamp output UV coordinates into [0, 1].
type UVXformOptions struct {
	// Channel selects the UV attribute to transform: 0 for TEXCOORD_0 (default) or 1 for TEXCOORD_1.
	Channel int
	// OffsetU and OffsetV translate UV coordinates after flip, scale and rotation.
	OffsetU float64
	OffsetV float64
	// ScaleU and ScaleV scale/tile UV coordinates around Pivot (0, 0 defaults to 1, 1).
	ScaleU float64
	ScaleV float64
	// PivotU and PivotV set the pivot for flip, scale and rotation (DefaultUVXformOptions sets 0.5, 0.5).
	PivotU float64
	PivotV float64
	// RotateDeg rotates UV coordinates counter-clockwise in degrees around Pivot.
	RotateDeg float64
	// FlipU mirrors U around PivotU: u' = 2*PivotU - u.
	FlipU bool
	// FlipV mirrors V around PivotV: v' = 2*PivotV - v.
	FlipV bool
	// Normalize remaps the UV bounding box of matched primitives into [0, 1] before other transforms.
	Normalize bool
	// Clamp clamps output UV coordinates into [0, 1] after all transforms.
	Clamp bool
	// MaterialIndex restricts transforms to primitives with that material index (>= 0); -1 transforms all primitives.
	MaterialIndex int
	// RecalcTangents recomputes glTF tangents on transformed primitives when Channel == 0.
	RecalcTangents bool
}

// DefaultUVXformOptions returns default UV transform options:
// channel 0, unit scale (1, 1), pivot (0.5, 0.5), all materials (-1), RecalcTangents true.
func DefaultUVXformOptions() UVXformOptions {
	return UVXformOptions{
		Channel:        0,
		ScaleU:         1,
		ScaleV:         1,
		PivotU:         0.5,
		PivotV:         0.5,
		MaterialIndex:  -1,
		RecalcTangents: true,
	}
}

// UVBounds records the 2D axis-aligned bounding box of UV coordinates.
type UVBounds struct {
	MinU float64 `json:"minU"`
	MinV float64 `json:"minV"`
	MaxU float64 `json:"maxU"`
	MaxV float64 `json:"maxV"`
}

// UVXformReport summarizes the UV transform pass, vertex/primitive counts, and before/after UV bounds.
type UVXformReport struct {
	Input                 string   `json:"input,omitempty"`
	Output                string   `json:"output,omitempty"`
	Channel               int      `json:"channel"`
	VerticesTransformed   int      `json:"verticesTransformed"`
	PrimitivesTransformed int      `json:"primitivesTransformed"`
	BoundsBefore          UVBounds `json:"boundsBefore"`
	BoundsAfter           UVBounds `json:"boundsAfter"`
}

// ParseUVXformPair parses a "u,v" float pair into (u, v).
func ParseUVXformPair(s string) (float64, float64, error) {
	trimmed := strings.TrimSpace(s)
	parts := strings.Split(trimmed, ",")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("expected u,v pair, got %q", s)
	}
	u, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	if err != nil || !uvxfFinite(u) {
		return 0, 0, fmt.Errorf("invalid U value %q", parts[0])
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil || !uvxfFinite(v) {
		return 0, 0, fmt.Errorf("invalid V value %q", parts[1])
	}
	return u, v, nil
}

// ParseUVXformScale parses either a uniform scale "s" or a pair "su,sv" into (su, sv).
func ParseUVXformScale(s string) (float64, float64, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return 1, 1, nil
	}
	parts := strings.Split(trimmed, ",")
	switch len(parts) {
	case 1:
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || !uvxfFinite(v) || v == 0 {
			return 0, 0, fmt.Errorf("invalid scale %q (must be a finite non-zero number)", s)
		}
		return v, v, nil
	case 2:
		su, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || !uvxfFinite(su) || su == 0 {
			return 0, 0, fmt.Errorf("invalid U scale %q (must be finite and non-zero)", parts[0])
		}
		sv, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if err != nil || !uvxfFinite(sv) || sv == 0 {
			return 0, 0, fmt.Errorf("invalid V scale %q (must be finite and non-zero)", parts[1])
		}
		return su, sv, nil
	default:
		return 0, 0, fmt.Errorf("expected s or su,sv scale, got %q", s)
	}
}

// TransformUVsGLB loads a GLB from inPath, transforms UV coordinates according to opts,
// and writes the resulting GLB atomically to outPath.
func TransformUVsGLB(inPath, outPath string, opts UVXformOptions) (UVXformReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return UVXformReport{}, errors.New("uvxform: empty input path")
	}
	if strings.TrimSpace(outPath) == "" {
		return UVXformReport{}, errors.New("uvxform: empty output path")
	}
	if _, _, err := uvxfValidateOptions(opts); err != nil {
		return UVXformReport{}, err
	}

	absModel, err := filepath.Abs(inPath)
	if err != nil {
		return UVXformReport{}, fmt.Errorf("uvxform: resolve input path: %w", err)
	}
	if _, err := os.Stat(absModel); err != nil {
		return UVXformReport{}, fmt.Errorf("uvxform: stat input %s: %w", inPath, err)
	}

	mDir := filepath.Dir(absModel)
	mStem := uvxfSanitizeSlug(strings.TrimSuffix(filepath.Base(absModel), filepath.Ext(absModel)))
	if mStem == "" {
		mStem = "model"
	}
	wrapper := filepath.Join(mDir, "_kiln_uvxform_wrapper.scene.yaml")
	sc, _, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(mStem, mStem, filepath.Base(absModel)), scenecore2.LoadOptions{FS: os.DirFS(mDir)})
	if err != nil || sc == nil || sc.Built == nil {
		if err != nil {
			return UVXformReport{}, fmt.Errorf("uvxform: load %s: %w", inPath, err)
		}
		return UVXformReport{}, fmt.Errorf("uvxform: failed to load %s", inPath)
	}

	rep, err := TransformUVsBuilt(sc.Built, opts)
	if err != nil {
		return UVXformReport{}, err
	}

	var modelAnims []scenemodel.GLBAnimation
	if modelClips, err := scenefbx.ModelClips(sc.Built, 30); err == nil {
		for _, mc := range modelClips {
			modelAnims = append(modelAnims, mc.Animation)
		}
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return UVXformReport{}, fmt.Errorf("uvxform: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return UVXformReport{}, fmt.Errorf("uvxform: create output dir: %w", err)
	}
	if err := uvxfWriteFileAtomic(outPath, glbBytes); err != nil {
		return UVXformReport{}, fmt.Errorf("uvxform: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// TransformUVsBuilt transforms UV coordinates on matching primitives of b in place,
// preserving all geometry, normals, materials, other UV channels, vertex colors, morph targets, and skinning.
func TransformUVsBuilt(b *scenemodel.Built, opts UVXformOptions) (UVXformReport, error) {
	if b == nil {
		return UVXformReport{}, errors.New("uvxform: nil built scene")
	}
	scaleU, scaleV, err := uvxfValidateOptions(opts)
	if err != nil {
		return UVXformReport{}, err
	}

	var primaryMeshes []*render3d.Mesh
	var lodMeshes []*render3d.Mesh
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if opts.MaterialIndex >= 0 && int(p.MaterialID) != opts.MaterialIndex {
				continue
			}
			m := &p.Mesh
			if len(m.Positions) > 0 && len(uvxfChannelSlice(m, opts.Channel)) == len(m.Positions) {
				primaryMeshes = append(primaryMeshes, m)
			}
			for li := range p.LODs {
				lm := &p.LODs[li].Mesh
				if len(lm.Positions) > 0 && len(uvxfChannelSlice(lm, opts.Channel)) == len(lm.Positions) {
					lodMeshes = append(lodMeshes, lm)
				}
			}
		}
	}

	if len(primaryMeshes) == 0 {
		if opts.MaterialIndex >= 0 {
			return UVXformReport{}, fmt.Errorf("uvxform: no mesh primitives with UV channel %d and material %d found", opts.Channel, opts.MaterialIndex)
		}
		return UVXformReport{}, fmt.Errorf("uvxform: no mesh primitives with UV channel %d found", opts.Channel)
	}

	boundsBefore, _ := uvxfMeasureMeshes(primaryMeshes, opts.Channel)

	rad := opts.RotateDeg * math.Pi / 180.0
	cosR := math.Cos(rad)
	sinR := math.Sin(rad)
	if math.Abs(cosR) < 1e-15 {
		cosR = 0
	}
	if math.Abs(sinR) < 1e-15 {
		sinR = 0
	}

	spanU := boundsBefore.MaxU - boundsBefore.MinU
	spanV := boundsBefore.MaxV - boundsBefore.MinV

	applyMesh := func(m *render3d.Mesh) int {
		sl := uvxfChannelSlice(m, opts.Channel)
		for i, tc := range sl {
			u, v := float64(tc.X), float64(tc.Y)

			// 1. Normalize into [0, 1] x [0, 1] if requested.
			if opts.Normalize {
				if spanU > uvxfEps {
					u = (u - boundsBefore.MinU) / spanU
				} else {
					u = 0.5
				}
				if spanV > uvxfEps {
					v = (v - boundsBefore.MinV) / spanV
				} else {
					v = 0.5
				}
			}

			// 2. Flip around pivot.
			if opts.FlipU {
				u = 2.0*opts.PivotU - u
			}
			if opts.FlipV {
				v = 2.0*opts.PivotV - v
			}

			// 3. Scale around pivot.
			if scaleU != 1 || scaleV != 1 {
				u = (u-opts.PivotU)*scaleU + opts.PivotU
				v = (v-opts.PivotV)*scaleV + opts.PivotV
			}

			// 4. Rotate counter-clockwise around pivot.
			if opts.RotateDeg != 0 {
				du := u - opts.PivotU
				dv := v - opts.PivotV
				u = du*cosR - dv*sinR + opts.PivotU
				v = du*sinR + dv*cosR + opts.PivotV
			}

			// 5. Translate by offset.
			u += opts.OffsetU
			v += opts.OffsetV

			// 6. Clamp to [0, 1] if requested.
			if opts.Clamp {
				u = uvxfClamp01(u)
				v = uvxfClamp01(v)
			}

			sl[i] = math3d.Vec2{
				X: uvxfCleanZero32(float32(u)),
				Y: uvxfCleanZero32(float32(v)),
			}
		}
		if opts.RecalcTangents && opts.Channel == 0 {
			uvxfRecalcTangents(m)
		}
		return len(sl)
	}

	vertsTransformed := 0
	for _, m := range primaryMeshes {
		vertsTransformed += applyMesh(m)
	}
	for _, lm := range lodMeshes {
		applyMesh(lm)
	}

	boundsAfter, _ := uvxfMeasureMeshes(primaryMeshes, opts.Channel)

	return UVXformReport{
		Channel:               opts.Channel,
		VerticesTransformed:   vertsTransformed,
		PrimitivesTransformed: len(primaryMeshes),
		BoundsBefore:          uvxfCleanBounds(boundsBefore),
		BoundsAfter:           uvxfCleanBounds(boundsAfter),
	}, nil
}

func uvxfValidateOptions(o UVXformOptions) (float64, float64, error) {
	if o.Channel != 0 && o.Channel != 1 {
		return 0, 0, fmt.Errorf("uvxform: channel must be 0 or 1, got %d", o.Channel)
	}
	if o.MaterialIndex < -1 {
		return 0, 0, fmt.Errorf("uvxform: material index must be >= -1, got %d", o.MaterialIndex)
	}
	if !uvxfFinite(o.OffsetU) || !uvxfFinite(o.OffsetV) {
		return 0, 0, fmt.Errorf("uvxform: offset must be finite, got (%v, %v)", o.OffsetU, o.OffsetV)
	}
	if !uvxfFinite(o.PivotU) || !uvxfFinite(o.PivotV) {
		return 0, 0, fmt.Errorf("uvxform: pivot must be finite, got (%v, %v)", o.PivotU, o.PivotV)
	}
	if !uvxfFinite(o.RotateDeg) {
		return 0, 0, fmt.Errorf("uvxform: rotate must be finite, got %v", o.RotateDeg)
	}
	su, sv := o.ScaleU, o.ScaleV
	if su == 0 && sv == 0 {
		su, sv = 1, 1
	}
	if !uvxfFinite(su) || !uvxfFinite(sv) || su == 0 || sv == 0 {
		return 0, 0, fmt.Errorf("uvxform: scale must be finite and non-zero, got (%v, %v)", o.ScaleU, o.ScaleV)
	}
	return su, sv, nil
}

func uvxfChannelSlice(m *render3d.Mesh, channel int) []math3d.Vec2 {
	if channel == 1 {
		return m.UV2s
	}
	return m.UVs
}

func uvxfMeasureMeshes(meshes []*render3d.Mesh, channel int) (UVBounds, bool) {
	minU, minV := math.Inf(1), math.Inf(1)
	maxU, maxV := math.Inf(-1), math.Inf(-1)
	found := false
	for _, m := range meshes {
		for _, tc := range uvxfChannelSlice(m, channel) {
			u, v := float64(tc.X), float64(tc.Y)
			if u < minU {
				minU = u
			}
			if u > maxU {
				maxU = u
			}
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
			found = true
		}
	}
	if !found {
		return UVBounds{}, false
	}
	return UVBounds{MinU: minU, MinV: minV, MaxU: maxU, MaxV: maxV}, true
}

func uvxfRecalcTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if n < 3 || len(m.UVs) != n {
		m.Tangents = nil
		return
	}
	hadNormals := len(m.Normals) == n
	m.Tangents = nil
	if err := authorcore.GenerateGLTFAwareTangents(m); err != nil {
		m.Tangents = nil
	}
	if !hadNormals {
		m.Normals = nil
	}
}

func uvxfFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func uvxfClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func uvxfCleanZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func uvxfCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func uvxfCleanBounds(b UVBounds) UVBounds {
	return UVBounds{
		MinU: uvxfCleanZero(b.MinU),
		MinV: uvxfCleanZero(b.MinV),
		MaxU: uvxfCleanZero(b.MaxU),
		MaxV: uvxfCleanZero(b.MaxV),
	}
}

func uvxfSanitizeSlug(s string) string {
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

func uvxfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-uvxform-*.tmp")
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
