package authornormal

import (
	"errors"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// MaskSplitPreset selects a biome PBR palette for procedural slope and height material splitting.
type MaskSplitPreset string

const (
	MaskSplitPresetAlpine    MaskSplitPreset = "alpine"
	MaskSplitPresetDesert    MaskSplitPreset = "desert"
	MaskSplitPresetVolcanic  MaskSplitPreset = "volcanic"
	MaskSplitPresetCoastal   MaskSplitPreset = "coastal"
	MaskSplitPresetMossyRuin MaskSplitPreset = "mossy-ruin"

	// DefaultMaskSplitPreset is the default biome preset for MaskSplitBuilt and MaskSplitGLB.
	DefaultMaskSplitPreset = MaskSplitPresetAlpine
	// DefaultMaskSplitSteepAngleDeg is the default slope threshold in degrees from Y+ for cliff/rock faces.
	DefaultMaskSplitSteepAngleDeg = 35.0
	// DefaultMaskSplitLowHeightPct is the default normalized elevation threshold below which flat faces get low/waterline material.
	DefaultMaskSplitLowHeightPct = 0.2
	// DefaultMaskSplitHighHeightPct is the default normalized elevation threshold above which flat faces get high/peak material.
	DefaultMaskSplitHighHeightPct = 0.72
	// DefaultMaskSplitOverhangAngleDeg is the default angle threshold in degrees from Y+ for underside/overhang faces.
	DefaultMaskSplitOverhangAngleDeg = 105.0
)

const (
	mskpBucketLow      = 0
	mskpBucketMid      = 1
	mskpBucketSteep    = 2
	mskpBucketHigh     = 3
	mskpBucketOverhang = 4
	mskpBucketCount    = 5
)

// ListMaskSplitPresets returns all built-in biome presets in canonical order.
func ListMaskSplitPresets() []MaskSplitPreset {
	return []MaskSplitPreset{
		MaskSplitPresetAlpine,
		MaskSplitPresetDesert,
		MaskSplitPresetVolcanic,
		MaskSplitPresetCoastal,
		MaskSplitPresetMossyRuin,
	}
}

// ParseMaskSplitPreset parses a biome preset name (case-insensitive). Empty selects alpine.
func ParseMaskSplitPreset(raw string) (MaskSplitPreset, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return DefaultMaskSplitPreset, nil
	}
	for _, p := range ListMaskSplitPresets() {
		if s == string(p) {
			return p, nil
		}
	}
	names := make([]string, 0, len(ListMaskSplitPresets()))
	for _, p := range ListMaskSplitPresets() {
		names = append(names, string(p))
	}
	return "", fmt.Errorf("unknown slopemat preset %q (want one of %s)", raw, strings.Join(names, ", "))
}

// MaskSplitOptions configures MaskSplitBuilt and MaskSplitGLB.
type MaskSplitOptions struct {
	// Preset selects the biome PBR material palette (default alpine).
	Preset MaskSplitPreset
	// SteepAngleDeg is the slope angle threshold in degrees from vertical up Y+ (default 35.0).
	SteepAngleDeg float64
	// LowHeightPct is the normalized elevation threshold in [0, 1] for low/waterline material (default 0.2).
	LowHeightPct float64
	// HighHeightPct is the normalized elevation threshold in [0, 1] for high/peak material (default 0.72).
	HighHeightPct float64
	// OverhangAngleDeg is the angle threshold in degrees from Y+ for underside/overhang material (default 105.0).
	OverhangAngleDeg float64
}

// DefaultMaskSplitOptions returns the default procedural slope and height split settings.
func DefaultMaskSplitOptions() MaskSplitOptions {
	return MaskSplitOptions{
		Preset:           DefaultMaskSplitPreset,
		SteepAngleDeg:    DefaultMaskSplitSteepAngleDeg,
		LowHeightPct:     DefaultMaskSplitLowHeightPct,
		HighHeightPct:    DefaultMaskSplitHighHeightPct,
		OverhangAngleDeg: DefaultMaskSplitOverhangAngleDeg,
	}
}

// MaskSplitBucket reports the triangle count and share assigned to one biome material slot.
type MaskSplitBucket struct {
	Material  string  `json:"material"`
	Triangles int     `json:"triangles"`
	Percent   float64 `json:"percent"`
}

// MaskSplitReport summarizes a MaskSplitBuilt or MaskSplitGLB run.
type MaskSplitReport struct {
	// Warnings name the clips that lost their shape keys.
	Warnings       []diag.Diagnostic `json:"-" yaml:"-" xml:"-"`
	Input          string            `json:"input,omitempty"`
	Output         string            `json:"output,omitempty"`
	Preset         MaskSplitPreset   `json:"preset"`
	TotalTriangles int               `json:"totalTriangles"`
	MaterialCount  int               `json:"materialCount"`
	Buckets        []MaskSplitBucket `json:"buckets"`
}

type mskpMaterialSpec struct {
	Name      string
	BaseColor [4]float32
	Metallic  float32
	Roughness float32
	Emissive  [3]float32
}

func mskpPresetMaterials(p MaskSplitPreset) [mskpBucketCount]mskpMaterialSpec {
	switch p {
	case MaskSplitPresetDesert:
		return [mskpBucketCount]mskpMaterialSpec{
			mskpBucketLow:      {Name: "wadi_sand", BaseColor: [4]float32{0.76, 0.64, 0.44, 1}, Metallic: 0.0, Roughness: 0.88},
			mskpBucketMid:      {Name: "dune_ochre", BaseColor: [4]float32{0.72, 0.52, 0.28, 1}, Metallic: 0.0, Roughness: 0.84},
			mskpBucketSteep:    {Name: "canyon_sandstone", BaseColor: [4]float32{0.56, 0.30, 0.18, 1}, Metallic: 0.02, Roughness: 0.80},
			mskpBucketHigh:     {Name: "mesa_caprock", BaseColor: [4]float32{0.66, 0.56, 0.42, 1}, Metallic: 0.02, Roughness: 0.74},
			mskpBucketOverhang: {Name: "overhang_shale", BaseColor: [4]float32{0.22, 0.17, 0.15, 1}, Metallic: 0.04, Roughness: 0.90},
		}
	case MaskSplitPresetVolcanic:
		return [mskpBucketCount]mskpMaterialSpec{
			mskpBucketLow:      {Name: "lava_crust", BaseColor: [4]float32{0.12, 0.08, 0.07, 1}, Metallic: 0.05, Roughness: 0.72, Emissive: [3]float32{0.35, 0.09, 0.02}},
			mskpBucketMid:      {Name: "basalt_ash", BaseColor: [4]float32{0.18, 0.18, 0.19, 1}, Metallic: 0.02, Roughness: 0.92},
			mskpBucketSteep:    {Name: "obsidian_cliff", BaseColor: [4]float32{0.10, 0.10, 0.13, 1}, Metallic: 0.15, Roughness: 0.28},
			mskpBucketHigh:     {Name: "sulfur_rim", BaseColor: [4]float32{0.62, 0.56, 0.20, 1}, Metallic: 0.0, Roughness: 0.78},
			mskpBucketOverhang: {Name: "overhang_basalt", BaseColor: [4]float32{0.07, 0.07, 0.08, 1}, Metallic: 0.08, Roughness: 0.86},
		}
	case MaskSplitPresetCoastal:
		return [mskpBucketCount]mskpMaterialSpec{
			mskpBucketLow:      {Name: "wet_sand", BaseColor: [4]float32{0.48, 0.42, 0.31, 1}, Metallic: 0.0, Roughness: 0.36},
			mskpBucketMid:      {Name: "coastal_turf", BaseColor: [4]float32{0.28, 0.38, 0.21, 1}, Metallic: 0.0, Roughness: 0.84},
			mskpBucketSteep:    {Name: "sea_cliff", BaseColor: [4]float32{0.36, 0.35, 0.33, 1}, Metallic: 0.03, Roughness: 0.80},
			mskpBucketHigh:     {Name: "chalk_crest", BaseColor: [4]float32{0.82, 0.81, 0.76, 1}, Metallic: 0.0, Roughness: 0.76},
			mskpBucketOverhang: {Name: "overhang_rock", BaseColor: [4]float32{0.15, 0.16, 0.17, 1}, Metallic: 0.05, Roughness: 0.62},
		}
	case MaskSplitPresetMossyRuin:
		return [mskpBucketCount]mskpMaterialSpec{
			mskpBucketLow:      {Name: "damp_earth", BaseColor: [4]float32{0.19, 0.16, 0.12, 1}, Metallic: 0.0, Roughness: 0.90},
			mskpBucketMid:      {Name: "top_moss", BaseColor: [4]float32{0.18, 0.33, 0.14, 1}, Metallic: 0.0, Roughness: 0.88},
			mskpBucketSteep:    {Name: "weathered_stone", BaseColor: [4]float32{0.42, 0.42, 0.39, 1}, Metallic: 0.03, Roughness: 0.82},
			mskpBucketHigh:     {Name: "bleached_limestone", BaseColor: [4]float32{0.70, 0.68, 0.61, 1}, Metallic: 0.0, Roughness: 0.76},
			mskpBucketOverhang: {Name: "overhang_shadow_stone", BaseColor: [4]float32{0.15, 0.15, 0.14, 1}, Metallic: 0.04, Roughness: 0.90},
		}
	default: // alpine
		return [mskpBucketCount]mskpMaterialSpec{
			mskpBucketLow:      {Name: "valley_mud", BaseColor: [4]float32{0.24, 0.19, 0.14, 1}, Metallic: 0.0, Roughness: 0.86},
			mskpBucketMid:      {Name: "alpine_grass", BaseColor: [4]float32{0.22, 0.34, 0.16, 1}, Metallic: 0.0, Roughness: 0.82},
			mskpBucketSteep:    {Name: "cliff_granite", BaseColor: [4]float32{0.38, 0.39, 0.41, 1}, Metallic: 0.04, Roughness: 0.78},
			mskpBucketHigh:     {Name: "peak_snow", BaseColor: [4]float32{0.88, 0.91, 0.95, 1}, Metallic: 0.0, Roughness: 0.45},
			mskpBucketOverhang: {Name: "overhang_slate", BaseColor: [4]float32{0.16, 0.18, 0.21, 1}, Metallic: 0.05, Roughness: 0.88},
		}
	}
}

func mskpToSceneMaterial(s mskpMaterialSpec) scenemodel.Material {
	return scenemodel.Material{
		Name:      s.Name,
		BaseColor: math3d.Vec4{X: s.BaseColor[0], Y: s.BaseColor[1], Z: s.BaseColor[2], W: s.BaseColor[3]},
		Metallic:  s.Metallic,
		Roughness: s.Roughness,
		Emissive:  math3d.Vec3{X: s.Emissive[0], Y: s.Emissive[1], Z: s.Emissive[2]},
	}
}

func mskpNormalizeOptions(o *MaskSplitOptions) error {
	preset, err := ParseMaskSplitPreset(string(o.Preset))
	if err != nil {
		return fmt.Errorf("slopemat: %w", err)
	}
	o.Preset = preset

	if o.SteepAngleDeg == 0 && o.OverhangAngleDeg == 0 && o.LowHeightPct == 0 && o.HighHeightPct == 0 {
		o.SteepAngleDeg = DefaultMaskSplitSteepAngleDeg
		o.LowHeightPct = DefaultMaskSplitLowHeightPct
		o.HighHeightPct = DefaultMaskSplitHighHeightPct
		o.OverhangAngleDeg = DefaultMaskSplitOverhangAngleDeg
	} else {
		if o.SteepAngleDeg == 0 {
			o.SteepAngleDeg = DefaultMaskSplitSteepAngleDeg
		}
		if o.OverhangAngleDeg == 0 {
			o.OverhangAngleDeg = DefaultMaskSplitOverhangAngleDeg
		}
	}

	if math.IsNaN(o.SteepAngleDeg) || math.IsInf(o.SteepAngleDeg, 0) || o.SteepAngleDeg < 0 || o.SteepAngleDeg > 180 {
		return fmt.Errorf("slopemat: steep-angle must be in [0, 180], got %v", o.SteepAngleDeg)
	}
	if math.IsNaN(o.OverhangAngleDeg) || math.IsInf(o.OverhangAngleDeg, 0) || o.OverhangAngleDeg < 0 || o.OverhangAngleDeg > 180 {
		return fmt.Errorf("slopemat: overhang-angle must be in [0, 180], got %v", o.OverhangAngleDeg)
	}
	if o.OverhangAngleDeg < o.SteepAngleDeg {
		return fmt.Errorf("slopemat: overhang-angle (%v) must be >= steep-angle (%v)", o.OverhangAngleDeg, o.SteepAngleDeg)
	}
	if math.IsNaN(o.LowHeightPct) || math.IsInf(o.LowHeightPct, 0) || o.LowHeightPct < 0 || o.LowHeightPct > 1 {
		return fmt.Errorf("slopemat: low-pct must be in [0, 1], got %v", o.LowHeightPct)
	}
	if math.IsNaN(o.HighHeightPct) || math.IsInf(o.HighHeightPct, 0) || o.HighHeightPct < 0 || o.HighHeightPct > 1 {
		return fmt.Errorf("slopemat: high-pct must be in [0, 1], got %v", o.HighHeightPct)
	}
	if o.LowHeightPct > o.HighHeightPct {
		return fmt.Errorf("slopemat: low-pct (%v) must be <= high-pct (%v)", o.LowHeightPct, o.HighHeightPct)
	}
	return nil
}

// MaskSplitGLB loads a .glb file, splits its triangles into procedural slope/height PBR material slots, and writes the resulting .glb atomically to outPath.
func MaskSplitGLB(inPath, outPath string, opts MaskSplitOptions) (MaskSplitReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MaskSplitReport{}, errors.New("slopemat: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MaskSplitReport{}, errors.New("slopemat: output path is required")
	}
	if err := mskpNormalizeOptions(&opts); err != nil {
		return MaskSplitReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MaskSplitReport{}, fmt.Errorf("slopemat: %w", err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MaskSplitReport{}, fmt.Errorf("slopemat: %w", err)
	}

	mDir := filepath.Dir(absIn)
	mStem := mskpSanitizeStem(strings.TrimSuffix(filepath.Base(absIn), filepath.Ext(absIn)))
	wrapper := filepath.Join(mDir, "_kiln_masksplit_wrapper.scene.yaml")
	sc, _, err := sceneclothedit1.LoadWrappedModel(wrapper, inPath, scenecore8.WrapModelYAML(mStem, mStem, filepath.Base(absIn)), scenecore2.LoadOptions{
		FS:                os.DirFS(mDir),
		SkipAutoLightmaps: true,
	})
	if err != nil {
		return MaskSplitReport{}, fmt.Errorf("slopemat: load %s: %w", inPath, err)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := MaskSplitBuilt(sc.Built, opts)
	if err != nil {
		return MaskSplitReport{}, err
	}

	rep.Warnings = scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "slopemat")
	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MaskSplitReport{}, fmt.Errorf("slopemat: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MaskSplitReport{}, fmt.Errorf("slopemat: mkdir: %w", err)
	}
	if err := mskpWriteFileAtomic(outPath, glbBytes); err != nil {
		return MaskSplitReport{}, fmt.Errorf("slopemat: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// MaskSplitBuilt splits every drawable part's triangles in b in place into procedural slope and height PBR material slots.
func MaskSplitBuilt(b *scenemodel.Built, opts MaskSplitOptions) (MaskSplitReport, error) {
	if b == nil {
		return MaskSplitReport{}, errors.New("slopemat: nil built scene")
	}
	if err := mskpNormalizeOptions(&opts); err != nil {
		return MaskSplitReport{}, err
	}

	minY, maxY, hasVerts := mskpComputeWorldYBounds(b)
	if !hasVerts {
		return MaskSplitReport{}, errors.New("slopemat: input scene contains no triangles")
	}

	specs := mskpPresetMaterials(opts.Preset)
	var mats [mskpBucketCount]scenemodel.Material
	for i := range mskpBucketCount {
		mats[i] = mskpToSceneMaterial(specs[i])
	}

	var bucketTris [mskpBucketCount]int
	totalTris := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		worldMat := math3d.Mat4Identity()
		if d.Node != nil {
			worldMat = d.Node.WorldMatrix()
		}
		flipWinding := mskpMat3Det(worldMat) < 0

		newParts := make([]scenemodel.Part, 0, len(d.Parts)*2)
		for pi := range d.Parts {
			p := &d.Parts[pi]
			tris := mskpExtractTriangles(p.Mesh)
			if len(tris) == 0 {
				continue
			}

			var grouped [mskpBucketCount][][3]uint32
			for _, tri := range tris {
				p0 := worldMat.TransformPoint(p.Mesh.Positions[tri[0]])
				p1 := worldMat.TransformPoint(p.Mesh.Positions[tri[1]])
				p2 := worldMat.TransformPoint(p.Mesh.Positions[tri[2]])
				if flipWinding {
					p1, p2 = p2, p1
				}
				bucket := mskpClassifyTriangle(p0, p1, p2, minY, maxY, opts)
				grouped[bucket] = append(grouped[bucket], tri)
				bucketTris[bucket]++
				totalTris++
			}

			for bi := range mskpBucketCount {
				if len(grouped[bi]) == 0 {
					continue
				}
				splitPart := mskpCompactPart(p, grouped[bi], mats[bi], uint32(bi+1))
				newParts = append(newParts, splitPart)
			}
		}
		d.Parts = newParts
	}

	if totalTris == 0 {
		return MaskSplitReport{}, errors.New("slopemat: input scene contains no valid triangles")
	}

	// Assign compact sequential MaterialIDs for active buckets and sequential MeshIDs.
	var bucketMatID [mskpBucketCount]uint32
	var nextMatID uint32 = 1
	buckets := make([]MaskSplitBucket, 0, mskpBucketCount)
	for bi := range mskpBucketCount {
		if bucketTris[bi] == 0 {
			continue
		}
		bucketMatID[bi] = nextMatID
		nextMatID++
		pct := math.Round(float64(bucketTris[bi])*10000.0/float64(totalTris)) / 100.0
		buckets = append(buckets, MaskSplitBucket{
			Material:  specs[bi].Name,
			Triangles: bucketTris[bi],
			Percent:   pct,
		})
	}

	var nextMeshID uint32 = 1
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			rawBucket := int(d.Parts[pi].MaterialID) - 1
			if rawBucket >= 0 && rawBucket < mskpBucketCount {
				d.Parts[pi].MaterialID = bucketMatID[rawBucket]
			}
			d.Parts[pi].MeshID = nextMeshID
			nextMeshID++
		}
	}

	b.Meshes = int(nextMeshID - 1)
	b.Materials = len(buckets)

	return MaskSplitReport{
		Preset:         opts.Preset,
		TotalTriangles: totalTris,
		MaterialCount:  len(buckets),
		Buckets:        buckets,
	}, nil
}

func mskpComputeWorldYBounds(b *scenemodel.Built) (minY, maxY float64, ok bool) {
	minY = math.Inf(1)
	maxY = math.Inf(-1)
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		worldMat := math3d.Mat4Identity()
		if d.Node != nil {
			worldMat = d.Node.WorldMatrix()
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			tris := mskpExtractTriangles(p.Mesh)
			for _, tri := range tris {
				for _, idx := range tri {
					wp := worldMat.TransformPoint(p.Mesh.Positions[idx])
					y := float64(wp.Y)
					if y < minY {
						minY = y
					}
					if y > maxY {
						maxY = y
					}
					ok = true
				}
			}
		}
	}
	return minY, maxY, ok
}

func mskpExtractTriangles(m render3d.Mesh) [][3]uint32 {
	nPos := len(m.Positions)
	if nPos < 3 {
		return nil
	}
	indexed := len(m.Indices) >= 3
	triCount := len(m.Indices) / 3
	if !indexed {
		triCount = nPos / 3
	}
	tris := make([][3]uint32, 0, triCount)
	for t := range triCount {
		var i0, i1, i2 uint32
		if indexed {
			i0, i1, i2 = m.Indices[3*t], m.Indices[3*t+1], m.Indices[3*t+2]
		} else {
			i0, i1, i2 = uint32(3*t), uint32(3*t+1), uint32(3*t+2)
		}
		if int(i0) >= nPos || int(i1) >= nPos || int(i2) >= nPos {
			continue
		}
		if i0 == i1 || i1 == i2 || i2 == i0 {
			continue
		}
		tris = append(tris, [3]uint32{i0, i1, i2})
	}
	return tris
}

func mskpClassifyTriangle(p0, p1, p2 math3d.Vec3, minY, maxY float64, opts MaskSplitOptions) int {
	e1x := float64(p1.X - p0.X)
	e1y := float64(p1.Y - p0.Y)
	e1z := float64(p1.Z - p0.Z)
	e2x := float64(p2.X - p0.X)
	e2y := float64(p2.Y - p0.Y)
	e2z := float64(p2.Z - p0.Z)

	nx := e1y*e2z - e1z*e2y
	ny := e1z*e2x - e1x*e2z
	nz := e1x*e2y - e1y*e2x
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)

	cosTheta := 1.0
	if nLen > 1e-12 {
		cosTheta = ny / nLen
		if cosTheta > 1.0 {
			cosTheta = 1.0
		} else if cosTheta < -1.0 {
			cosTheta = -1.0
		}
	}
	angleDeg := math.Acos(cosTheta) * (180.0 / math.Pi)

	if angleDeg >= opts.OverhangAngleDeg {
		return mskpBucketOverhang
	}
	if angleDeg >= opts.SteepAngleDeg {
		return mskpBucketSteep
	}

	cy := (float64(p0.Y) + float64(p1.Y) + float64(p2.Y)) / 3.0
	h := 0.5
	if span := maxY - minY; span > 1e-9 {
		h = (cy - minY) / span
		if h < 0 {
			h = 0
		} else if h > 1 {
			h = 1
		}
	}

	if h < opts.LowHeightPct {
		return mskpBucketLow
	}
	if h >= opts.HighHeightPct {
		return mskpBucketHigh
	}
	return mskpBucketMid
}

func mskpCompactPart(src *scenemodel.Part, tris [][3]uint32, mat scenemodel.Material, rawBucketID uint32) scenemodel.Part {
	nVerts := len(src.Mesh.Positions)
	remap := make([]int32, nVerts)
	for i := range remap {
		remap[i] = -1
	}

	hasNormals := len(src.Mesh.Normals) == nVerts
	hasUVs := len(src.Mesh.UVs) == nVerts
	hasUV2s := len(src.Mesh.UV2s) == nVerts
	hasTangents := len(src.Mesh.Tangents) == nVerts
	hasColors := len(src.Mesh.Colors) == nVerts
	hasLinColors := len(src.Mesh.LinearColors) == nVerts
	hasVertColors := len(src.VertexColors) == nVerts
	hasSkin := src.Skin != nil && len(src.Skin.Joints) == nVerts && len(src.Skin.Weights) == nVerts

	estVerts := min(nVerts, len(tris)*3)
	dst := render3d.Mesh{
		Positions: make([]math3d.Vec3, 0, estVerts),
		Indices:   make([]uint32, 0, len(tris)*3),
	}
	if hasNormals {
		dst.Normals = make([]math3d.Vec3, 0, estVerts)
	}
	if hasUVs {
		dst.UVs = make([]math3d.Vec2, 0, estVerts)
	}
	if hasUV2s {
		dst.UV2s = make([]math3d.Vec2, 0, estVerts)
	}
	if hasTangents {
		dst.Tangents = make([]math3d.Vec4, 0, estVerts)
	}
	if hasColors {
		dst.Colors = make([]core.Color, 0, estVerts)
	}
	if hasLinColors {
		dst.LinearColors = make([]math3d.Vec4, 0, estVerts)
	}

	var dstVertColors []math3d.Vec4
	if hasVertColors {
		dstVertColors = make([]math3d.Vec4, 0, estVerts)
	}
	var dstSkin *scenemodel.PartSkin
	if hasSkin {
		dstSkin = &scenemodel.PartSkin{
			Joints:  make([][4]uint16, 0, estVerts),
			Weights: make([]math3d.Vec4, 0, estVerts),
		}
	}

	for _, tri := range tris {
		for _, oldIdx := range tri {
			ni := remap[oldIdx]
			if ni < 0 {
				ni = int32(len(dst.Positions))
				remap[oldIdx] = ni
				dst.Positions = append(dst.Positions, src.Mesh.Positions[oldIdx])
				if hasNormals {
					dst.Normals = append(dst.Normals, src.Mesh.Normals[oldIdx])
				}
				if hasUVs {
					dst.UVs = append(dst.UVs, src.Mesh.UVs[oldIdx])
				}
				if hasUV2s {
					dst.UV2s = append(dst.UV2s, src.Mesh.UV2s[oldIdx])
				}
				if hasTangents {
					dst.Tangents = append(dst.Tangents, src.Mesh.Tangents[oldIdx])
				}
				if hasColors {
					dst.Colors = append(dst.Colors, src.Mesh.Colors[oldIdx])
				}
				if hasLinColors {
					dst.LinearColors = append(dst.LinearColors, src.Mesh.LinearColors[oldIdx])
				}
				if hasVertColors {
					dstVertColors = append(dstVertColors, src.VertexColors[oldIdx])
				}
				if hasSkin {
					dstSkin.Joints = append(dstSkin.Joints, src.Skin.Joints[oldIdx])
					dstSkin.Weights = append(dstSkin.Weights, src.Skin.Weights[oldIdx])
				}
			}
			dst.Indices = append(dst.Indices, uint32(ni))
		}
	}

	if hasVertColors && hasLinColors {
		dst.LinearColors = dstVertColors
	}

	meshfaces.Carry(&dst, &src.Mesh)
	return scenemodel.Part{
		Mesh:         dst,
		VertexColors: dstVertColors,
		Material:     mat,
		MaterialID:   rawBucketID,
		Skin:         dstSkin,
	}
}

func mskpMat3Det(m math3d.Mat4) float32 {
	a, b, c := m[0], m[4], m[8]
	d, e, f := m[1], m[5], m[9]
	g, h, i := m[2], m[6], m[10]
	return a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
}

func mskpSanitizeStem(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	res := strings.Trim(b.String(), "_-")
	if res == "" {
		return "model"
	}
	return res
}

func mskpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-masksplit-*.tmp")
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
