package authormeshweld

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
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	muvtEps       = 1e-12
	muvtMaxMargin = 0.25
)

// MeshUVTransformOptions configures UVTransformMeshBuilt and UVTransformMeshGLB.
type MeshUVTransformOptions struct {
	// Channel selects the UV attribute to transform: 0 for TEXCOORD_0 (default) or 1 for TEXCOORD_1.
	Channel int
	// ScaleU and ScaleV are non-zero horizontal and vertical UV tiling multipliers (default 1.0, 1.0).
	ScaleU float64
	ScaleV float64
	// OffsetU and OffsetV translate UVs after scaling and rotation (default 0.0, 0.0).
	OffsetU float64
	OffsetV float64
	// RotateDeg rotates UVs counter-clockwise in degrees around (PivotU, PivotV).
	RotateDeg float64
	// PivotU and PivotV define the pivot point for scaling and rotation (default 0.5, 0.5).
	PivotU float64
	PivotV float64
	// FlipU mirrors U coordinates (u -> 1 - u).
	FlipU bool
	// FlipV mirrors V coordinates (v -> 1 - v), useful for OpenGL <-> DirectX UV flips.
	FlipV bool
	// Normalize fits transformed UVs into [Margin, 1-Margin]^2.
	Normalize bool
	// Margin is the border padding in [0, 0.25] applied when Normalize is true.
	Margin float64
	// KeepAspect preserves the UV aspect ratio when Normalize is true (default true).
	KeepAspect bool
	// RecomputeTangents refreshes vertex TANGENT vectors after UV transformation.
	RecomputeTangents bool
}

// DefaultMeshUVTransformOptions returns the default UV transform options.
func DefaultMeshUVTransformOptions() MeshUVTransformOptions {
	return MeshUVTransformOptions{
		Channel:    0,
		ScaleU:     1.0,
		ScaleV:     1.0,
		OffsetU:    0.0,
		OffsetV:    0.0,
		RotateDeg:  0.0,
		PivotU:     0.5,
		PivotV:     0.5,
		FlipU:      false,
		FlipV:      false,
		Normalize:  false,
		Margin:     0.0,
		KeepAspect: true,
	}
}

// MeshUVTransformReport summarizes a UVTransformMeshBuilt or UVTransformMeshGLB run.
type MeshUVTransformReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	UVsTransformed      int        `json:"uvsTransformed"`
	Channel             int        `json:"channel"`
	UVMinBefore         [2]float64 `json:"uvMinBefore"`
	UVMaxBefore         [2]float64 `json:"uvMaxBefore"`
	UVMinAfter          [2]float64 `json:"uvMinAfter"`
	UVMaxAfter          [2]float64 `json:"uvMaxAfter"`
}

func muvtValidateOptions(opts MeshUVTransformOptions) error {
	if opts.Channel != 0 && opts.Channel != 1 {
		return fmt.Errorf("meshuvtransform: channel must be 0 or 1, got %d", opts.Channel)
	}
	if !muvtIsFiniteFloat(opts.ScaleU) || opts.ScaleU == 0 {
		return fmt.Errorf("meshuvtransform: scale-u must be finite and non-zero, got %v", opts.ScaleU)
	}
	if !muvtIsFiniteFloat(opts.ScaleV) || opts.ScaleV == 0 {
		return fmt.Errorf("meshuvtransform: scale-v must be finite and non-zero, got %v", opts.ScaleV)
	}
	if !muvtIsFiniteFloat(opts.OffsetU) {
		return fmt.Errorf("meshuvtransform: offset-u must be finite, got %v", opts.OffsetU)
	}
	if !muvtIsFiniteFloat(opts.OffsetV) {
		return fmt.Errorf("meshuvtransform: offset-v must be finite, got %v", opts.OffsetV)
	}
	if !muvtIsFiniteFloat(opts.RotateDeg) {
		return fmt.Errorf("meshuvtransform: rotate must be finite, got %v", opts.RotateDeg)
	}
	if !muvtIsFiniteFloat(opts.PivotU) {
		return fmt.Errorf("meshuvtransform: pivot-u must be finite, got %v", opts.PivotU)
	}
	if !muvtIsFiniteFloat(opts.PivotV) {
		return fmt.Errorf("meshuvtransform: pivot-v must be finite, got %v", opts.PivotV)
	}
	if !muvtIsFiniteFloat(opts.Margin) || opts.Margin < 0 || opts.Margin > muvtMaxMargin {
		return fmt.Errorf("meshuvtransform: margin must be in [0, %.2f], got %v", muvtMaxMargin, opts.Margin)
	}
	return nil
}

// UVTransformMeshBuilt transforms UV coordinates in the selected channel of all drawables
// in b in place, optionally normalizing into [Margin, 1-Margin]^2 and refreshing tangents.
// All other attributes, materials, node hierarchy, and animations are preserved.
func UVTransformMeshBuilt(b *scenemodel.Built, opts MeshUVTransformOptions) (MeshUVTransformReport, error) {
	if b == nil {
		return MeshUVTransformReport{}, errors.New("meshuvtransform: nil built scene")
	}
	if err := muvtValidateOptions(opts); err != nil {
		return MeshUVTransformReport{}, err
	}

	rep := MeshUVTransformReport{
		Channel: opts.Channel,
	}

	parts := make([]*scenemodel.Part, 0)
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			if len(muvtChannelSlice(&p.Mesh, opts.Channel)) == 0 {
				continue
			}
			parts = append(parts, p)
		}
	}

	rep.PrimitivesProcessed = len(parts)
	if len(parts) == 0 {
		return rep, nil
	}

	var beforeMin, beforeMax [2]float64
	hasBefore := false
	for _, p := range parts {
		uvs := muvtChannelSlice(&p.Mesh, opts.Channel)
		for _, uv := range uvs {
			if muvtIsFiniteVec2(uv) {
				muvtIncludeBounds([2]float64{float64(uv.X), float64(uv.Y)}, &beforeMin, &beforeMax, &hasBefore)
			}
		}
	}

	rad := opts.RotateDeg * (math.Pi / 180.0)
	cosA := math.Cos(rad)
	sinA := math.Sin(rad)

	var midMin, midMax [2]float64
	hasMid := false
	uvsTransformed := 0

	for _, p := range parts {
		uvs := muvtChannelSlice(&p.Mesh, opts.Channel)
		uvsTransformed += muvtApplyAffine(uvs, opts, cosA, sinA, &midMin, &midMax, &hasMid)
		for li := range p.LODs {
			lodUVs := muvtChannelSlice(&p.LODs[li].Mesh, opts.Channel)
			if len(lodUVs) > 0 {
				muvtApplyAffine(lodUVs, opts, cosA, sinA, nil, nil, nil)
			}
		}
	}

	var afterMin, afterMax [2]float64
	hasAfter := false

	if opts.Normalize && hasMid {
		for _, p := range parts {
			uvs := muvtChannelSlice(&p.Mesh, opts.Channel)
			muvtApplyNormalize(uvs, midMin, midMax, opts.Margin, opts.KeepAspect, &afterMin, &afterMax, &hasAfter)
			for li := range p.LODs {
				lodUVs := muvtChannelSlice(&p.LODs[li].Mesh, opts.Channel)
				if len(lodUVs) > 0 {
					muvtApplyNormalize(lodUVs, midMin, midMax, opts.Margin, opts.KeepAspect, nil, nil, nil)
				}
			}
		}
	} else {
		afterMin = midMin
		afterMax = midMax
		hasAfter = hasMid
	}

	if opts.RecomputeTangents {
		for _, p := range parts {
			muvtRefreshTangents(&p.Mesh)
			for li := range p.LODs {
				muvtRefreshTangents(&p.LODs[li].Mesh)
			}
		}
	}

	rep.UVsTransformed = uvsTransformed
	if hasBefore {
		rep.UVMinBefore = muvtCleanVec2_64(beforeMin)
		rep.UVMaxBefore = muvtCleanVec2_64(beforeMax)
	}
	if hasAfter {
		rep.UVMinAfter = muvtCleanVec2_64(afterMin)
		rep.UVMaxAfter = muvtCleanVec2_64(afterMax)
	}
	return rep, nil
}

// UVTransformMeshGLB loads inPath, transforms UVs in the selected channel according to opts,
// optionally normalizes UVs and recomputes tangents, and writes the resulting deterministic
// GLB atomically to outPath.
func UVTransformMeshGLB(inPath, outPath string, opts MeshUVTransformOptions) (MeshUVTransformReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshUVTransformReport{}, errors.New("meshuvtransform: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshUVTransformReport{}, errors.New("meshuvtransform: output path is required")
	}
	if err := muvtValidateOptions(opts); err != nil {
		return MeshUVTransformReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshUVTransformReport{}, fmt.Errorf("meshuvtransform: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshUVTransformReport{}, fmt.Errorf("meshuvtransform: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshUVTransformReport{}, fmt.Errorf("meshuvtransform: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshUVTransformReport{}, fmt.Errorf("meshuvtransform: load %s: %s", inPath, d.Message)
			}
		}
		return MeshUVTransformReport{}, fmt.Errorf("meshuvtransform: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := UVTransformMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshUVTransformReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshUVTransformReport{}, fmt.Errorf("meshuvtransform: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshUVTransformReport{}, fmt.Errorf("meshuvtransform: mkdir: %w", err)
	}
	if err := muvtWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshUVTransformReport{}, fmt.Errorf("meshuvtransform: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func muvtChannelSlice(m *render3d.Mesh, channel int) []math3d.Vec2 {
	if channel == 1 {
		return m.UV2s
	}
	return m.UVs
}

func muvtApplyAffine(
	uvs []math3d.Vec2,
	opts MeshUVTransformOptions,
	cosA, sinA float64,
	bMin, bMax *[2]float64,
	hasBounds *bool,
) int {
	count := 0
	for i, uv := range uvs {
		if !muvtIsFiniteVec2(uv) {
			continue
		}
		du := (float64(uv.X) - opts.PivotU) * opts.ScaleU
		dv := (float64(uv.Y) - opts.PivotV) * opts.ScaleV

		u := du*cosA - dv*sinA + opts.PivotU + opts.OffsetU
		v := du*sinA + dv*cosA + opts.PivotV + opts.OffsetV

		if opts.FlipU {
			u = 1.0 - u
		}
		if opts.FlipV {
			v = 1.0 - v
		}

		out := math3d.Vec2{
			X: muvtCleanZero32(float32(u)),
			Y: muvtCleanZero32(float32(v)),
		}
		uvs[i] = out
		if bMin != nil && bMax != nil && hasBounds != nil {
			muvtIncludeBounds([2]float64{float64(out.X), float64(out.Y)}, bMin, bMax, hasBounds)
		}
		count++
	}
	return count
}

func muvtApplyNormalize(
	uvs []math3d.Vec2,
	srcMin, srcMax [2]float64,
	margin float64,
	keepAspect bool,
	bMin, bMax *[2]float64,
	hasBounds *bool,
) {
	spanU := srcMax[0] - srcMin[0]
	spanV := srcMax[1] - srcMin[1]
	targetSpan := 1.0 - 2.0*margin

	var scaleU, scaleV, baseU, baseV float64
	if keepAspect {
		maxSpan := max(spanU, spanV)
		if maxSpan > muvtEps {
			s := targetSpan / maxSpan
			scaleU = s
			scaleV = s
			baseU = margin + 0.5*(targetSpan-spanU*s)
			baseV = margin + 0.5*(targetSpan-spanV*s)
		}
	} else {
		if spanU > muvtEps {
			scaleU = targetSpan / spanU
			baseU = margin
		}
		if spanV > muvtEps {
			scaleV = targetSpan / spanV
			baseV = margin
		}
	}

	for i, uv := range uvs {
		if !muvtIsFiniteVec2(uv) {
			continue
		}
		var nu, nv float64
		if scaleU > 0 {
			nu = baseU + (float64(uv.X)-srcMin[0])*scaleU
		} else {
			nu = 0.5
		}
		if scaleV > 0 {
			nv = baseV + (float64(uv.Y)-srcMin[1])*scaleV
		} else {
			nv = 0.5
		}
		out := math3d.Vec2{
			X: muvtCleanZero32(float32(nu)),
			Y: muvtCleanZero32(float32(nv)),
		}
		uvs[i] = out
		if bMin != nil && bMax != nil && hasBounds != nil {
			muvtIncludeBounds([2]float64{float64(out.X), float64(out.Y)}, bMin, bMax, hasBounds)
		}
	}
}

func muvtRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if n < 3 || len(m.UVs) != n {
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

func muvtIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func muvtIsFiniteVec2(v math3d.Vec2) bool {
	return muvtIsFiniteFloat(float64(v.X)) && muvtIsFiniteFloat(float64(v.Y))
}

func muvtCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func muvtCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func muvtCleanVec2_64(v [2]float64) [2]float64 {
	return [2]float64{
		muvtCleanZero64(v[0]),
		muvtCleanZero64(v[1]),
	}
}

func muvtIncludeBounds(p [2]float64, bMin, bMax *[2]float64, hasBounds *bool) {
	if !*hasBounds {
		*bMin = p
		*bMax = p
		*hasBounds = true
		return
	}
	bMin[0] = min(bMin[0], p[0])
	bMin[1] = min(bMin[1], p[1])
	bMax[0] = max(bMax[0], p[0])
	bMax[1] = max(bMax[1], p[1])
}

func muvtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshuvtransform-*.tmp")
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
