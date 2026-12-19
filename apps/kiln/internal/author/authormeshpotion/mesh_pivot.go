package authormeshpotion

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
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeshPivotPreset selects how the target pivot point is computed from mesh bounds.
type MeshPivotPreset string

const (
	// MeshPivotBottomCenter places the origin at the bottom center of the bounding box.
	MeshPivotBottomCenter MeshPivotPreset = "bottom-center"
	// MeshPivotCenter places the origin at the bounding-box center (or vertex centroid when Centroid is true).
	MeshPivotCenter MeshPivotPreset = "center"
	// MeshPivotTopCenter places the origin at the top center of the bounding box.
	MeshPivotTopCenter MeshPivotPreset = "top-center"
	// MeshPivotMinCorner places the origin at the minimum corner (minX, minY, minZ).
	MeshPivotMinCorner MeshPivotPreset = "min-corner"
	// MeshPivotMaxCorner places the origin at the maximum corner (maxX, maxY, maxZ).
	MeshPivotMaxCorner MeshPivotPreset = "max-corner"
	// MeshPivotFrontBottom places the origin at the front bottom center ((minX+maxX)/2, minY, maxZ).
	MeshPivotFrontBottom MeshPivotPreset = "front-bottom"
	// MeshPivotBackBottom places the origin at the back bottom center ((minX+maxX)/2, minY, minZ).
	MeshPivotBackBottom MeshPivotPreset = "back-bottom"
	// MeshPivotCustom places the origin at the explicit (X, Y, Z) coordinates.
	MeshPivotCustom MeshPivotPreset = "custom"
)

// MeshPivotPresets returns all supported pivot presets in canonical order.
func MeshPivotPresets() []MeshPivotPreset {
	return []MeshPivotPreset{
		MeshPivotBottomCenter,
		MeshPivotCenter,
		MeshPivotTopCenter,
		MeshPivotMinCorner,
		MeshPivotMaxCorner,
		MeshPivotFrontBottom,
		MeshPivotBackBottom,
		MeshPivotCustom,
	}
}

// ParseMeshPivotPreset parses a pivot preset name.
func ParseMeshPivotPreset(s string) (MeshPivotPreset, error) {
	switch MeshPivotPreset(strings.ToLower(strings.TrimSpace(s))) {
	case MeshPivotBottomCenter:
		return MeshPivotBottomCenter, nil
	case MeshPivotCenter:
		return MeshPivotCenter, nil
	case MeshPivotTopCenter:
		return MeshPivotTopCenter, nil
	case MeshPivotMinCorner:
		return MeshPivotMinCorner, nil
	case MeshPivotMaxCorner:
		return MeshPivotMaxCorner, nil
	case MeshPivotFrontBottom:
		return MeshPivotFrontBottom, nil
	case MeshPivotBackBottom:
		return MeshPivotBackBottom, nil
	case MeshPivotCustom:
		return MeshPivotCustom, nil
	default:
		return "", fmt.Errorf("meshpivot: preset %q must be bottom-center, center, top-center, min-corner, max-corner, front-bottom, back-bottom or custom", s)
	}
}

// MeshPivotOptions configures AlignMeshPivotBuilt and AlignMeshPivotGLB.
type MeshPivotOptions struct {
	// Preset selects how the target pivot point is computed (default bottom-center).
	Preset MeshPivotPreset
	// Centroid uses the vertex-position average instead of the bounding-box center when Preset is center.
	Centroid bool
	// X, Y, Z specify the explicit pivot point moved to the origin when Preset is custom.
	X, Y, Z float64
	// OffsetX, OffsetY, OffsetZ specify an optional fine translation added after the preset shift.
	OffsetX, OffsetY, OffsetZ float64
}

// DefaultMeshPivotOptions returns the default mesh pivot alignment options.
func DefaultMeshPivotOptions() MeshPivotOptions {
	return MeshPivotOptions{
		Preset: MeshPivotBottomCenter,
	}
}

// MeshPivotReport summarizes an AlignMeshPivotBuilt or AlignMeshPivotGLB run.
type MeshPivotReport struct {
	Input      string          `json:"input,omitempty"`
	Output     string          `json:"output,omitempty"`
	Preset     MeshPivotPreset `json:"preset"`
	Centroid   bool            `json:"centroid"`
	Vertices   int             `json:"vertices"`
	Primitives int             `json:"primitives"`
	Pivot      [3]float64      `json:"pivot"`
	Delta      [3]float64      `json:"delta"`
	MinBefore  [3]float64      `json:"minBefore"`
	MaxBefore  [3]float64      `json:"maxBefore"`
	MinAfter   [3]float64      `json:"minAfter"`
	MaxAfter   [3]float64      `json:"maxAfter"`
}

func mpvtNormalizeOptions(o *MeshPivotOptions) error {
	if strings.TrimSpace(string(o.Preset)) == "" {
		o.Preset = MeshPivotBottomCenter
	} else {
		p, err := ParseMeshPivotPreset(string(o.Preset))
		if err != nil {
			return err
		}
		o.Preset = p
	}
	if !mpvtIsFiniteFloat(o.X) || !mpvtIsFiniteFloat(o.Y) || !mpvtIsFiniteFloat(o.Z) {
		return fmt.Errorf("meshpivot: custom pivot coordinates must be finite, got (%v, %v, %v)", o.X, o.Y, o.Z)
	}
	if !mpvtIsFiniteFloat(o.OffsetX) || !mpvtIsFiniteFloat(o.OffsetY) || !mpvtIsFiniteFloat(o.OffsetZ) {
		return fmt.Errorf("meshpivot: offset must be finite, got (%v, %v, %v)", o.OffsetX, o.OffsetY, o.OffsetZ)
	}
	return nil
}

type mpvtPrimRef struct {
	part     *scenemodel.Part
	hasWM    bool
	wm       math3d.Mat4
	invWM    math3d.Mat4
	hasInvWM bool
	worldPos [][3]float64
}

// AlignMeshPivotBuilt translates all mesh vertices in b in place so the chosen pivot
// sits at the model origin (plus any fine offset), while preserving normals, UVs,
// tangents, vertex colors, materials, skinning weights/joints, and triangle winding.
func AlignMeshPivotBuilt(b *scenemodel.Built, opts MeshPivotOptions) (MeshPivotReport, error) {
	if b == nil {
		return MeshPivotReport{}, errors.New("meshpivot: nil built scene")
	}
	if err := mpvtNormalizeOptions(&opts); err != nil {
		return MeshPivotReport{}, err
	}

	rep := MeshPivotReport{
		Preset:   opts.Preset,
		Centroid: opts.Centroid,
	}

	ident := math3d.Mat4Identity()
	prims := make([]mpvtPrimRef, 0)
	totalVerts := 0
	finiteVerts := 0
	var gMin, gMax [3]float64
	var sumPos [3]float64
	hasGlobal := false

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
			wpos := make([][3]float64, n)
			for i, pos := range p.Mesh.Positions {
				wp := pos
				if hasWM {
					wp = wm.TransformPoint(pos)
				}
				v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				wpos[i] = v
				if mpvtIsFiniteVec3(wp) {
					mpvtIncludeBounds(v, &gMin, &gMax, &hasGlobal)
					sumPos[0] += v[0]
					sumPos[1] += v[1]
					sumPos[2] += v[2]
					finiteVerts++
				}
			}
			prims = append(prims, mpvtPrimRef{
				part:     p,
				hasWM:    hasWM,
				wm:       wm,
				invWM:    invWM,
				hasInvWM: hasInvWM,
				worldPos: wpos,
			})
			totalVerts += n
		}
	}

	rep.Vertices = totalVerts
	rep.Primitives = len(prims)
	if !hasGlobal || len(prims) == 0 {
		return rep, nil
	}

	rep.MinBefore = gMin
	rep.MaxBefore = gMax

	pivot := mpvtComputePivot(opts, gMin, gMax, sumPos, finiteVerts)
	delta := [3]float64{
		mpvtCleanZero64(-pivot[0] + opts.OffsetX),
		mpvtCleanZero64(-pivot[1] + opts.OffsetY),
		mpvtCleanZero64(-pivot[2] + opts.OffsetZ),
	}
	rep.Pivot = [3]float64{
		mpvtCleanZero64(pivot[0]),
		mpvtCleanZero64(pivot[1]),
		mpvtCleanZero64(pivot[2]),
	}
	rep.Delta = delta

	var afterMin, afterMax [3]float64
	hasAfter := false
	hasDelta := delta[0] != 0 || delta[1] != 0 || delta[2] != 0

	for pi := range prims {
		pr := &prims[pi]
		m := &pr.part.Mesh
		for i := range m.Positions {
			if hasDelta {
				if pr.hasWM && pr.hasInvWM {
					newWorld := math3d.Vec3{
						X: float32(pr.worldPos[i][0] + delta[0]),
						Y: float32(pr.worldPos[i][1] + delta[1]),
						Z: float32(pr.worldPos[i][2] + delta[2]),
					}
					lp := pr.invWM.TransformPoint(newWorld)
					m.Positions[i] = math3d.Vec3{
						X: mpvtCleanZero(lp.X),
						Y: mpvtCleanZero(lp.Y),
						Z: mpvtCleanZero(lp.Z),
					}
				} else {
					m.Positions[i] = math3d.Vec3{
						X: mpvtCleanZero(float32(float64(m.Positions[i].X) + delta[0])),
						Y: mpvtCleanZero(float32(float64(m.Positions[i].Y) + delta[1])),
						Z: mpvtCleanZero(float32(float64(m.Positions[i].Z) + delta[2])),
					}
				}
			}
			wp := m.Positions[i]
			if pr.hasWM {
				wp = pr.wm.TransformPoint(wp)
			}
			if mpvtIsFiniteVec3(wp) {
				mpvtIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &afterMin, &afterMax, &hasAfter)
			}
		}

		// Keep LOD meshes aligned with the primary mesh.
		if hasDelta {
			for li := range pr.part.LODs {
				lod := &pr.part.LODs[li]
				for i, pos := range lod.Mesh.Positions {
					if pr.hasWM && pr.hasInvWM {
						wp := pr.wm.TransformPoint(pos)
						newWorld := math3d.Vec3{
							X: float32(float64(wp.X) + delta[0]),
							Y: float32(float64(wp.Y) + delta[1]),
							Z: float32(float64(wp.Z) + delta[2]),
						}
						lp := pr.invWM.TransformPoint(newWorld)
						lod.Mesh.Positions[i] = math3d.Vec3{
							X: mpvtCleanZero(lp.X),
							Y: mpvtCleanZero(lp.Y),
							Z: mpvtCleanZero(lp.Z),
						}
					} else {
						lod.Mesh.Positions[i] = math3d.Vec3{
							X: mpvtCleanZero(float32(float64(pos.X) + delta[0])),
							Y: mpvtCleanZero(float32(float64(pos.Y) + delta[1])),
							Z: mpvtCleanZero(float32(float64(pos.Z) + delta[2])),
						}
					}
				}
			}
		}
	}

	if hasAfter {
		rep.MinAfter = afterMin
		rep.MaxAfter = afterMax
	} else {
		rep.MinAfter = rep.MinBefore
		rep.MaxAfter = rep.MaxBefore
	}
	return rep, nil
}

// AlignMeshPivotGLB loads inPath, shifts all mesh vertices so the chosen pivot sits
// at the origin (plus any fine offset), and writes the resulting deterministic GLB
// atomically to outPath.
func AlignMeshPivotGLB(inPath, outPath string, opts MeshPivotOptions) (MeshPivotReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshPivotReport{}, errors.New("meshpivot: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshPivotReport{}, errors.New("meshpivot: output path is required")
	}
	if err := mpvtNormalizeOptions(&opts); err != nil {
		return MeshPivotReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshPivotReport{}, fmt.Errorf("meshpivot: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshPivotReport{}, fmt.Errorf("meshpivot: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshPivotReport{}, fmt.Errorf("meshpivot: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshPivotReport{}, fmt.Errorf("meshpivot: load %s: %s", inPath, d.Message)
			}
		}
		return MeshPivotReport{}, fmt.Errorf("meshpivot: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := AlignMeshPivotBuilt(sc.Built, opts)
	if err != nil {
		return MeshPivotReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshPivotReport{}, fmt.Errorf("meshpivot: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPivotReport{}, fmt.Errorf("meshpivot: mkdir: %w", err)
	}
	if err := mpvtWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshPivotReport{}, fmt.Errorf("meshpivot: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mpvtComputePivot(opts MeshPivotOptions, bMin, bMax, sumPos [3]float64, finiteVerts int) [3]float64 {
	cx := 0.5 * (bMin[0] + bMax[0])
	cy := 0.5 * (bMin[1] + bMax[1])
	cz := 0.5 * (bMin[2] + bMax[2])

	switch opts.Preset {
	case MeshPivotCenter:
		if opts.Centroid && finiteVerts > 0 {
			inv := 1.0 / float64(finiteVerts)
			return [3]float64{sumPos[0] * inv, sumPos[1] * inv, sumPos[2] * inv}
		}
		return [3]float64{cx, cy, cz}
	case MeshPivotTopCenter:
		return [3]float64{cx, bMax[1], cz}
	case MeshPivotMinCorner:
		return bMin
	case MeshPivotMaxCorner:
		return bMax
	case MeshPivotFrontBottom:
		return [3]float64{cx, bMin[1], bMax[2]}
	case MeshPivotBackBottom:
		return [3]float64{cx, bMin[1], bMin[2]}
	case MeshPivotCustom:
		return [3]float64{opts.X, opts.Y, opts.Z}
	default: // MeshPivotBottomCenter
		return [3]float64{cx, bMin[1], cz}
	}
}

func mpvtIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mpvtIsFiniteVec3(v math3d.Vec3) bool {
	return mpvtIsFiniteFloat(float64(v.X)) &&
		mpvtIsFiniteFloat(float64(v.Y)) &&
		mpvtIsFiniteFloat(float64(v.Z))
}

func mpvtCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mpvtCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mpvtIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mpvtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshpivot-*.tmp")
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
