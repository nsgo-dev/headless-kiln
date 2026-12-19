package authormeshchest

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
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mctrDefaultAnchor  = "bottom"
	mctrDefaultMode    = "bounds"
	mctrDefaultFitAxis = "max"
	mctrExtentEps      = 1e-12
)

// MeshCenterOptions configures CenterMeshBuilt and CenterMeshGLB.
type MeshCenterOptions struct {
	// Anchor selects vertical Y alignment: "bottom" (minY == 0), "center" (midY == 0),
	// "top" (maxY == 0), or "keep" (do not shift Y). Default is "bottom".
	Anchor string
	// Mode selects the horizontal XZ reference point: "bounds" (bounding-box midpoint),
	// "centroid" (mean vertex position), or "keep" (do not shift XZ). Default is "bounds".
	Mode string
	// FitSize is an optional uniform scale target in metres (0 disables scaling; > 0 scales
	// the mesh uniformly so its FitAxis extent equals FitSize).
	FitSize float64
	// FitAxis selects which extent FitSize matches: "max", "x", "y", or "z". Default is "max".
	FitAxis string
	// Offset is an optional post-centering world offset (dx, dy, dz) in metres.
	Offset [3]float64
}

// DefaultMeshCenterOptions returns the default mesh origin-alignment and unit-box fit options.
func DefaultMeshCenterOptions() MeshCenterOptions {
	return MeshCenterOptions{
		Anchor:  mctrDefaultAnchor,
		Mode:    mctrDefaultMode,
		FitSize: 0,
		FitAxis: mctrDefaultFitAxis,
	}
}

// ParseMeshCenterAnchor validates and normalizes a vertical anchor name.
func ParseMeshCenterAnchor(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "bottom":
		return "bottom", nil
	case "center":
		return "center", nil
	case "top":
		return "top", nil
	case "keep":
		return "keep", nil
	default:
		return "", fmt.Errorf("meshcenter: anchor %q must be bottom, center, top or keep", s)
	}
}

// ParseMeshCenterMode validates and normalizes a horizontal XZ centering mode name.
func ParseMeshCenterMode(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "bounds":
		return "bounds", nil
	case "centroid":
		return "centroid", nil
	case "keep":
		return "keep", nil
	default:
		return "", fmt.Errorf("meshcenter: mode %q must be bounds, centroid or keep", s)
	}
}

// ParseMeshCenterFitAxis validates and normalizes a fit-axis name.
func ParseMeshCenterFitAxis(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "max":
		return "max", nil
	case "x":
		return "x", nil
	case "y":
		return "y", nil
	case "z":
		return "z", nil
	default:
		return "", fmt.Errorf("meshcenter: fit-axis %q must be max, x, y or z", s)
	}
}

// MeshCenterReport summarizes a CenterMeshBuilt or CenterMeshGLB run.
type MeshCenterReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	VerticesProcessed   int        `json:"verticesProcessed"`
	Anchor              string     `json:"anchor"`
	Mode                string     `json:"mode"`
	ScaleApplied        float64    `json:"scaleApplied"`
	Translation         [3]float64 `json:"translation"`
	BoundsMinBefore     [3]float64 `json:"boundsMinBefore"`
	BoundsMaxBefore     [3]float64 `json:"boundsMaxBefore"`
	BoundsMinAfter      [3]float64 `json:"boundsMinAfter"`
	BoundsMaxAfter      [3]float64 `json:"boundsMaxAfter"`
	SizeAfter           [3]float64 `json:"sizeAfter"`
}

func mctrNormalizeOptions(o *MeshCenterOptions) error {
	if strings.TrimSpace(o.Anchor) == "" {
		o.Anchor = mctrDefaultAnchor
	} else {
		anchor, err := ParseMeshCenterAnchor(o.Anchor)
		if err != nil {
			return err
		}
		o.Anchor = anchor
	}

	if strings.TrimSpace(o.Mode) == "" {
		o.Mode = mctrDefaultMode
	} else {
		mode, err := ParseMeshCenterMode(o.Mode)
		if err != nil {
			return err
		}
		o.Mode = mode
	}

	if !mctrIsFiniteFloat(o.FitSize) || o.FitSize < 0 {
		return fmt.Errorf("meshcenter: fit-size must be non-negative and finite, got %v", o.FitSize)
	}

	if strings.TrimSpace(o.FitAxis) == "" {
		o.FitAxis = mctrDefaultFitAxis
	} else {
		axis, err := ParseMeshCenterFitAxis(o.FitAxis)
		if err != nil {
			return err
		}
		o.FitAxis = axis
	}

	if !mctrIsFiniteFloat(o.Offset[0]) || !mctrIsFiniteFloat(o.Offset[1]) || !mctrIsFiniteFloat(o.Offset[2]) {
		return fmt.Errorf("meshcenter: offset must be finite, got (%v, %v, %v)", o.Offset[0], o.Offset[1], o.Offset[2])
	}
	return nil
}

type mctrPrimRef struct {
	part     *scenemodel.Part
	hasWM    bool
	wm       math3d.Mat4
	invWM    math3d.Mat4
	hasInvWM bool
}

// CenterMeshBuilt aligns the origin of all mesh geometry in b in place according to
// opts (horizontal XZ centering, vertical Y anchoring, optional uniform target-size
// fitting, and optional post-centering world offset), preserving normals, tangents,
// UVs, vertex colors, materials, skinning weights/joints, and triangle winding.
func CenterMeshBuilt(b *scenemodel.Built, opts MeshCenterOptions) (MeshCenterReport, error) {
	if b == nil {
		return MeshCenterReport{}, errors.New("meshcenter: nil built scene")
	}
	if err := mctrNormalizeOptions(&opts); err != nil {
		return MeshCenterReport{}, err
	}

	rep := MeshCenterReport{
		Anchor:       opts.Anchor,
		Mode:         opts.Mode,
		ScaleApplied: 1.0,
	}

	ident := math3d.Mat4Identity()
	prims := make([]mctrPrimRef, 0)
	totalVerts := 0
	finiteVerts := 0
	var bMin, bMax [3]float64
	var sumPos [3]float64
	hasBounds := false

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var wm, invWM math3d.Mat4
		hasWM := false
		hasInvWM := false
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			if m != ident {
				wm = m
				hasWM = true
				if inv, ok := m.Inverse(); ok {
					invWM = inv
					hasInvWM = true
				}
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			for _, pos := range p.Mesh.Positions {
				wp := pos
				if hasWM {
					wp = wm.TransformPoint(pos)
				}
				if mctrIsFiniteVec3(wp) {
					v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
					mctrIncludeBounds(v, &bMin, &bMax, &hasBounds)
					sumPos[0] += v[0]
					sumPos[1] += v[1]
					sumPos[2] += v[2]
					finiteVerts++
				}
			}
			prims = append(prims, mctrPrimRef{
				part:     p,
				hasWM:    hasWM,
				wm:       wm,
				invWM:    invWM,
				hasInvWM: hasInvWM,
			})
			totalVerts += n
		}
	}

	rep.PrimitivesProcessed = len(prims)
	rep.VerticesProcessed = totalVerts
	if !hasBounds || len(prims) == 0 {
		return rep, nil
	}

	rep.BoundsMinBefore = mctrCleanVec3_64(bMin)
	rep.BoundsMaxBefore = mctrCleanVec3_64(bMax)

	scale := 1.0
	if opts.FitSize > 0 {
		sizeBefore := [3]float64{
			bMax[0] - bMin[0],
			bMax[1] - bMin[1],
			bMax[2] - bMin[2],
		}
		var extent float64
		switch opts.FitAxis {
		case "x":
			extent = sizeBefore[0]
		case "y":
			extent = sizeBefore[1]
		case "z":
			extent = sizeBefore[2]
		default: // "max"
			extent = max(sizeBefore[0], max(sizeBefore[1], sizeBefore[2]))
		}
		if extent <= mctrExtentEps || !mctrIsFiniteFloat(extent) {
			return MeshCenterReport{}, fmt.Errorf("meshcenter: cannot fit %s extent to %g because mesh extent on that axis is zero", opts.FitAxis, opts.FitSize)
		}
		scale = opts.FitSize / extent
	}

	ref := mctrComputeReference(opts, bMin, bMax, sumPos, finiteVerts)
	// Combined affine transform: p' = (p - ref) * scale + Offset = p * scale + (-ref * scale + Offset).
	translation := [3]float64{
		mctrCleanZero64(-ref[0]*scale + opts.Offset[0]),
		mctrCleanZero64(-ref[1]*scale + opts.Offset[1]),
		mctrCleanZero64(-ref[2]*scale + opts.Offset[2]),
	}

	rep.ScaleApplied = mctrCleanZero64(scale)
	rep.Translation = translation

	needsTransform := scale != 1.0 || translation[0] != 0 || translation[1] != 0 || translation[2] != 0

	var afterMin, afterMax [3]float64
	hasAfter := false

	for pi := range prims {
		pr := &prims[pi]
		if needsTransform {
			mctrTransformPositions(&pr.part.Mesh, scale, translation, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)
			for li := range pr.part.LODs {
				mctrTransformPositions(&pr.part.LODs[li].Mesh, scale, translation, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)
			}
		}
		for _, pos := range pr.part.Mesh.Positions {
			wp := pos
			if pr.hasWM {
				wp = pr.wm.TransformPoint(pos)
			}
			if mctrIsFiniteVec3(wp) {
				mctrIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &afterMin, &afterMax, &hasAfter)
			}
		}
	}

	if hasAfter {
		rep.BoundsMinAfter = mctrCleanVec3_64(afterMin)
		rep.BoundsMaxAfter = mctrCleanVec3_64(afterMax)
		rep.SizeAfter = mctrCleanVec3_64([3]float64{
			afterMax[0] - afterMin[0],
			afterMax[1] - afterMin[1],
			afterMax[2] - afterMin[2],
		})
	} else {
		rep.BoundsMinAfter = rep.BoundsMinBefore
		rep.BoundsMaxAfter = rep.BoundsMaxBefore
		rep.SizeAfter = mctrCleanVec3_64([3]float64{
			rep.BoundsMaxBefore[0] - rep.BoundsMinBefore[0],
			rep.BoundsMaxBefore[1] - rep.BoundsMinBefore[1],
			rep.BoundsMaxBefore[2] - rep.BoundsMinBefore[2],
		})
	}
	return rep, nil
}

// CenterMeshGLB loads inPath, centers and optionally unit-box fits the mesh according
// to opts, and writes the resulting deterministic GLB atomically to outPath.
func CenterMeshGLB(inPath, outPath string, opts MeshCenterOptions) (MeshCenterReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshCenterReport{}, errors.New("meshcenter: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshCenterReport{}, errors.New("meshcenter: output path is required")
	}
	if err := mctrNormalizeOptions(&opts); err != nil {
		return MeshCenterReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshCenterReport{}, fmt.Errorf("meshcenter: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshCenterReport{}, fmt.Errorf("meshcenter: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshCenterReport{}, fmt.Errorf("meshcenter: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshCenterReport{}, fmt.Errorf("meshcenter: load %s: %s", inPath, d.Message)
			}
		}
		return MeshCenterReport{}, fmt.Errorf("meshcenter: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := CenterMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshCenterReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshCenterReport{}, fmt.Errorf("meshcenter: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCenterReport{}, fmt.Errorf("meshcenter: mkdir: %w", err)
	}
	if err := mctrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCenterReport{}, fmt.Errorf("meshcenter: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mctrComputeReference(opts MeshCenterOptions, bMin, bMax, sumPos [3]float64, finiteVerts int) [3]float64 {
	var ref [3]float64
	switch opts.Mode {
	case "bounds":
		ref[0] = 0.5 * (bMin[0] + bMax[0])
		ref[2] = 0.5 * (bMin[2] + bMax[2])
	case "centroid":
		if finiteVerts > 0 {
			inv := 1.0 / float64(finiteVerts)
			ref[0] = sumPos[0] * inv
			ref[2] = sumPos[2] * inv
		}
	case "keep":
		ref[0] = 0
		ref[2] = 0
	}

	switch opts.Anchor {
	case "bottom":
		ref[1] = bMin[1]
	case "center":
		ref[1] = 0.5 * (bMin[1] + bMax[1])
	case "top":
		ref[1] = bMax[1]
	case "keep":
		ref[1] = 0
	}
	return ref
}

func mctrTransformPositions(
	m *render3d.Mesh,
	scale float64,
	translation [3]float64,
	hasWM, hasInvWM bool,
	wm, invWM math3d.Mat4,
) {
	useWM := hasWM && hasInvWM
	for i, pos := range m.Positions {
		if useWM {
			wp := wm.TransformPoint(pos)
			if !mctrIsFiniteVec3(wp) {
				continue
			}
			newWorld := math3d.Vec3{
				X: mctrCleanZero32(float32(float64(wp.X)*scale + translation[0])),
				Y: mctrCleanZero32(float32(float64(wp.Y)*scale + translation[1])),
				Z: mctrCleanZero32(float32(float64(wp.Z)*scale + translation[2])),
			}
			lp := invWM.TransformPoint(newWorld)
			m.Positions[i] = math3d.Vec3{
				X: mctrCleanZero32(lp.X),
				Y: mctrCleanZero32(lp.Y),
				Z: mctrCleanZero32(lp.Z),
			}
		} else {
			if !mctrIsFiniteVec3(pos) {
				continue
			}
			m.Positions[i] = math3d.Vec3{
				X: mctrCleanZero32(float32(float64(pos.X)*scale + translation[0])),
				Y: mctrCleanZero32(float32(float64(pos.Y)*scale + translation[1])),
				Z: mctrCleanZero32(float32(float64(pos.Z)*scale + translation[2])),
			}
		}
	}
}

func mctrIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mctrIsFiniteVec3(v math3d.Vec3) bool {
	return mctrIsFiniteFloat(float64(v.X)) &&
		mctrIsFiniteFloat(float64(v.Y)) &&
		mctrIsFiniteFloat(float64(v.Z))
}

func mctrCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mctrCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mctrCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mctrCleanZero64(v[0]),
		mctrCleanZero64(v[1]),
		mctrCleanZero64(v[2]),
	}
}

func mctrIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mctrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshcenter-*.tmp")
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
