package clitintmask

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothstack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// stackEngine runs kiln stack's engine steps on the engines of kiln boolean, bevel, remesh, wire, subdiv and scatter, reading each block as the command reads its flags, so a step writes what its command would.
type stackEngine struct {
	// scene is the loaded input; its Built is the scene the stack changes.
	scene *sceneclothedit1.Scene
	// inPath is the input file, from which each command names its result.
	inPath string
	// diags collects the diagnostics of the cutters and instances the steps load.
	diags []diag.Diagnostic
}

var _ sceneclothproxy.StepEngine = (*stackEngine)(nil)

func (e *stackEngine) ValidateStep(t sceneclothproxy.ModifierType, s sceneclothproxy.ModifierStep) error {
	var err error
	switch t {
	case sceneclothproxy.ModBoolean:
		_, err = booleanStepOptions(*s.Boolean, "")
	case sceneclothproxy.ModBevel:
		_, err = bevelStepOptions(s.Bevel)
	case sceneclothproxy.ModRemesh:
		var oct *remeshOctreeOptions
		if oct, err = remeshStepOctree(s.Remesh, ""); err == nil && oct == nil {
			_, err = remeshStepOptions(s.Remesh, "")
		}
	case sceneclothproxy.ModWireframe:
		_, err = wireStepOptions(s.Wireframe)
	case sceneclothproxy.ModCatmullClark:
		_, err = catmullClarkStepOptions(s.CatmullClark)
	case sceneclothproxy.ModScatter:
		_, err = scatterStepOptions(*s.Scatter)
	default:
		err = fmt.Errorf("%s is not an engine step", t)
	}
	return err
}

func (e *stackEngine) ApplyStep(ctx context.Context, b *scenemodel.Built, t sceneclothproxy.ModifierType, s sceneclothproxy.ModifierStep, baseDir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch t {
	case sceneclothproxy.ModBoolean:
		// As kiln boolean names its result after the base file.
		name := clicore.SanitizeFilePart(strings.TrimSuffix(filepath.Base(e.inPath), filepath.Ext(e.inPath)))
		opts, err := booleanStepOptions(*s.Boolean, name)
		if err != nil {
			return err
		}
		cutterPath := resolveStackPath(baseDir, s.Boolean.Cutter)
		cutter, ds, err := climesh.LoadMeshInput(cutterPath)
		if err := e.loaded("cutter "+cutterPath, cutter, ds, err); err != nil {
			return err
		}
		res, rep, err := authormeshislands.ApplyMeshBoolean(e.current(b), cutter, opts)
		if err != nil {
			return err
		}
		e.diags = append(e.diags, authormeshislands.BooleanWarnings(rep, e.inPath)...)
		e.replace(b, res)
		return nil

	case sceneclothproxy.ModBevel:
		opts, err := bevelStepOptions(s.Bevel)
		if err != nil {
			return err
		}
		_, err = authorsolidify.BevelBuilt(b, opts)
		return err

	case sceneclothproxy.ModRemesh:
		// As kiln remesh names its result after the input file.
		name := clicore.SanitizeFilePart(e.stem())
		oct, err := remeshStepOctree(s.Remesh, name)
		if err != nil {
			return err
		}
		var res *sceneclothedit1.Scene
		if oct != nil {
			res, _, err = remeshOctreeBuilt(b, *oct)
		} else {
			opts, oerr := remeshStepOptions(s.Remesh, name)
			if oerr != nil {
				return oerr
			}
			res, _, err = sceneperf.RemeshBuilt(b, opts)
		}
		if err != nil {
			return err
		}
		e.replace(b, res)
		return nil

	case sceneclothproxy.ModWireframe:
		opts, err := wireStepOptions(s.Wireframe)
		if err != nil {
			return err
		}
		_, err = authorsolidify.WireframeBuilt(b, opts)
		return err

	case sceneclothproxy.ModCatmullClark:
		opts, err := catmullClarkStepOptions(s.CatmullClark)
		if err != nil {
			return err
		}
		_, err = authormeshdecimate.SubdivBuilt(b, opts)
		return err

	case sceneclothproxy.ModScatter:
		opts, err := scatterStepOptions(*s.Scatter)
		if err != nil {
			return err
		}
		sc := *s.Scatter
		if opts.DensityAttr != nil && sc.DensityTexture != "" {
			img, err := climesh.DecodeImageFile(resolveStackPath(baseDir, sc.DensityTexture))
			if err != nil {
				return err
			}
			opts.DensityAttr.Texture = img
		}
		surface := e.current(b)
		pts, _, err := sceneclothedit3.ScatterPointsFromScene(surface, opts)
		if err != nil {
			return err
		}
		instances := make([]*sceneclothedit1.Scene, 0, len(sc.Instances))
		for _, raw := range sc.Instances {
			p := resolveStackPath(baseDir, raw)
			inst, ds, _, err := clibakemaps.LoadBakeInput(p)
			if err := e.loaded("instance "+p, inst, ds, err); err != nil {
				return err
			}
			instances = append(instances, inst)
		}
		// As kiln scatter names its result after the surface file.
		res, err := sceneclothedit1.BuildScatteredScene(e.stem(), surface, instances, pts, sc.IncludeSurface)
		if err != nil {
			return err
		}
		e.replace(b, res)
		return nil
	}
	return fmt.Errorf("%s is not an engine step", t)
}

// stem is the input's name as kiln names a mesh or scene input's results.
func (e *stackEngine) stem() string {
	if clicore.IsMeshModel(e.inPath) {
		return strings.TrimSuffix(filepath.Base(e.inPath), filepath.Ext(e.inPath))
	}
	return clicore.SceneBase(e.inPath)
}

// current is the scene whose Built is b, with the material names Kiln gave it.
func (e *stackEngine) current(b *scenemodel.Built) *sceneclothedit1.Scene {
	if e.scene != nil && e.scene.Built == b {
		return e.scene
	}
	return &sceneclothedit1.Scene{Built: b}
}

// replace makes b the scene an engine built, keeping the pointer the stack and its caller hold.
func (e *stackEngine) replace(b *scenemodel.Built, res *sceneclothedit1.Scene) {
	*b = *res.Built
	if e.scene != nil && e.scene.Built == b {
		e.scene.MaterialNames = res.MaterialNames
	}
}

// loaded records a loaded cutter's or instance's diagnostics and turns a failed load into an error.
func (e *stackEngine) loaded(what string, sc *sceneclothedit1.Scene, ds []diag.Diagnostic, err error) error {
	e.diags = append(e.diags, ds...)
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	for _, d := range ds {
		if d.Severity == diag.Error {
			return fmt.Errorf("%s: %s", what, d.Message)
		}
	}
	if sc == nil || sc.Built == nil {
		return fmt.Errorf("%s: nothing was built", what)
	}
	return nil
}

func resolveStackPath(baseDir, p string) string {
	if baseDir == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(baseDir, p)
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func orFloat(p *float64, def float64) float64 {
	if p != nil {
		return *p
	}
	return def
}

func orBool(p *bool, def bool) bool {
	if p != nil {
		return *p
	}
	return def
}

// booleanStepOptions reads a boolean block as kiln boolean reads its flags.
func booleanStepOptions(s sceneclothstack.BooleanStep, name string) (authormeshislands.MeshBooleanOptions, error) {
	op, err := authormeshislands.ParseMeshBooleanOp(s.Op)
	if err != nil {
		return authormeshislands.MeshBooleanOptions{}, fmt.Errorf("op: %w", err)
	}
	o := authormeshislands.MeshBooleanOptions{
		Op:            op,
		Scale:         [3]float64{1, 1, 1},
		CutMaterial:   s.CutMaterial,
		CutColor:      s.CutColor,
		AutoUV:        orBool(s.AutoUV, true),
		UVScale:       orFloat(s.UVScale, authormeshislands.DefaultBooleanUVScale),
		RecalcNormals: orBool(s.RecalcNormals, true),
		HardAngleDeg:  orFloat(s.HardAngle, authormeshislands.DefaultBooleanHardAngleDeg),
		RepairInputs:  orBool(s.Repair, true),
		Name:          name,
	}
	for _, v := range []struct {
		key     string
		src     *[3]float64
		dst     *[3]float64
		nonZero bool
	}{{"offset", s.Offset, &o.Offset, false}, {"rot", s.Rot, &o.RotDeg, false}, {"scale", s.Scale, &o.Scale, true}} {
		if v.src == nil {
			continue
		}
		for i, c := range v.src {
			if !finite(c) {
				return o, fmt.Errorf("%s component %d must be finite, got %v", v.key, i+1, c)
			}
			if v.nonZero && c == 0 {
				return o, fmt.Errorf("%s component %d must be non-zero", v.key, i+1)
			}
		}
		*v.dst = *v.src
	}
	if strings.TrimSpace(s.CutColor) != "" {
		if _, err := authormeshislands.ParseBooleanHexColor(s.CutColor); err != nil {
			return o, fmt.Errorf("cutColor: %w", err)
		}
	}
	if !finite(o.UVScale) || o.UVScale <= 0 {
		return o, fmt.Errorf("uvScale must be > 0, got %v", o.UVScale)
	}
	if !finite(o.HardAngleDeg) || o.HardAngleDeg < 0 || o.HardAngleDeg > 180 {
		return o, fmt.Errorf("hardAngle must be in [0, 180], got %v", o.HardAngleDeg)
	}
	return o, nil
}

// bevelStepOptions reads a bevel block, nil for all defaults, as kiln bevel reads its flags.
func bevelStepOptions(s *sceneclothstack.BevelStep) (authorsolidify.BevelOptions, error) {
	if s == nil {
		s = &sceneclothstack.BevelStep{}
	}
	o := authorsolidify.BevelOptions{
		Width:           orFloat(s.Width, authorsolidify.DefaultBevelWidth),
		Segments:        s.Segments,
		AngleDeg:        orFloat(s.Angle, authorsolidify.DefaultBevelAngleDeg),
		ClampOverlap:    orBool(s.ClampOverlap, true),
		WeightedNormals: orBool(s.WeightedNormals, true),
		Solidify:        s.Solidify,
		Offset:          orFloat(s.Offset, authorsolidify.DefaultSolidifyOffset),
		FillRim:         orBool(s.FillRim, true),
	}
	if o.Segments == 0 {
		o.Segments = authorsolidify.DefaultBevelSegments
	}
	if !finite(o.Width) || o.Width < 0 {
		return o, fmt.Errorf("width must be >= 0, got %v", o.Width)
	}
	if o.Segments < 1 || o.Segments > authorsolidify.MaxBevelSegments {
		return o, fmt.Errorf("segments must be between 1 and %d, got %d", authorsolidify.MaxBevelSegments, o.Segments)
	}
	if !finite(o.AngleDeg) || o.AngleDeg < 0 || o.AngleDeg > 180 {
		return o, fmt.Errorf("angle must be in [0, 180], got %v", o.AngleDeg)
	}
	if !finite(o.Solidify) || o.Solidify < 0 {
		return o, fmt.Errorf("solidify must be >= 0, got %v", o.Solidify)
	}
	if !finite(o.Offset) || o.Offset < -1 || o.Offset > 1 {
		return o, fmt.Errorf("offset must be in [-1, 1], got %v", o.Offset)
	}
	affect := s.Affect
	if affect == "" {
		affect = string(authorsolidify.BevelAffectEdges)
	}
	var err error
	if o.Affect, err = authorsolidify.ParseBevelAffect(affect); err != nil {
		return o, fmt.Errorf("affect: %w", err)
	}
	if o.Width == 0 && o.Solidify == 0 && !o.WeightedNormals {
		return o, errors.New("bevel needs at least one active operation (width > 0, solidify > 0, or weightedNormals)")
	}
	return o, nil
}

// remeshStepOctree reads a remesh block in mode blocks, smooth or sharp as kiln remesh reads its flags, and returns nil for one in voxel mode, which remeshStepOptions reads; each mode's block may set only its own fields.
func remeshStepOctree(s *sceneclothstack.RemeshStep, name string) (*remeshOctreeOptions, error) {
	if s == nil {
		return nil, nil
	}
	mode := strings.ToLower(strings.TrimSpace(s.Mode))
	_, octree := remeshOctreeModes[mode]
	if !octree && mode != "" && mode != "voxel" {
		return nil, fmt.Errorf("mode must be voxel, blocks, smooth or sharp, got %q", s.Mode)
	}
	voxel := s.Resolution != 0 || s.VoxelSize != 0 || s.Sharp || s.Smooth != nil || s.TargetTris != 0 || s.ProjectDetails || s.UnwrapUV
	if octree && voxel {
		return nil, fmt.Errorf("mode %s takes octreeDepth, octreeScale and removeDisconnected, not the voxel mode's fields", mode)
	}
	if !octree {
		if s.OctreeDepth != 0 || s.OctreeScale != nil || s.RemoveDisconnected != 0 {
			return nil, errors.New("octreeDepth, octreeScale and removeDisconnected need mode blocks, smooth or sharp")
		}
		return nil, nil
	}
	o := remeshOctreeOptions{Name: name, Mode: mode, Depth: s.OctreeDepth, Scale: remeshOctreeDefaultScale, RemoveDisconnected: s.RemoveDisconnected}
	if o.Depth == 0 {
		o.Depth = remeshOctreeDefaultDepth
	}
	if s.OctreeScale != nil {
		o.Scale = *s.OctreeScale
	}
	field := map[string]string{"mode": "mode", "octree-depth": "octreeDepth", "octree-scale": "octreeScale", "remove-disconnected": "removeDisconnected"}
	if err := o.validate(func(f string) string { return field[f] }); err != nil {
		return nil, err
	}
	return &o, nil
}

// remeshStepOptions reads a remesh block, nil for all defaults, as kiln remesh reads its flags.
func remeshStepOptions(s *sceneclothstack.RemeshStep, name string) (scenemesh.RemeshOptions, error) {
	if s == nil {
		s = &sceneclothstack.RemeshStep{}
	}
	o := scenemesh.RemeshOptions{
		Name:            name,
		Resolution:      s.Resolution,
		VoxelSize:       s.VoxelSize,
		Sharp:           s.Sharp,
		Smooth:          2,
		TargetTriangles: s.TargetTris,
		ProjectDetails:  s.ProjectDetails,
		UnwrapUV:        s.UnwrapUV,
	}
	if s.Smooth != nil {
		o.Smooth = *s.Smooth
	}
	if !finite(o.VoxelSize) || o.VoxelSize < 0 {
		return o, fmt.Errorf("voxelSize must be non-negative, got %v", o.VoxelSize)
	}
	if s.Resolution != 0 && o.VoxelSize > 0 {
		return o, errors.New("resolution and voxelSize are mutually exclusive")
	}
	if o.VoxelSize > 0 {
		o.Resolution = 0
	} else {
		if o.Resolution == 0 {
			o.Resolution = scenemesh.RemeshDefaultResolution
		}
		if o.Resolution < scenesculpt.SculptMinResolution || o.Resolution > scenesculpt.SculptMaxResolution {
			return o, fmt.Errorf("resolution must be between %d and %d, got %d", scenesculpt.SculptMinResolution, scenesculpt.SculptMaxResolution, o.Resolution)
		}
	}
	if o.Smooth < 0 || o.Smooth > scenemesh.RemeshMaxSmooth {
		return o, fmt.Errorf("smooth must be between 0 and %d, got %d", scenemesh.RemeshMaxSmooth, o.Smooth)
	}
	if o.TargetTriangles < 0 {
		return o, fmt.Errorf("targetTris must be non-negative, got %d", o.TargetTriangles)
	}
	return o, nil
}

// wireStepOptions reads a wireframe block, nil for all defaults, as kiln wire reads its flags.
func wireStepOptions(s *sceneclothstack.WireframeStep) (authorsolidify.WireframeOptions, error) {
	if s == nil {
		s = &sceneclothstack.WireframeStep{}
	}
	o := authorsolidify.WireframeOptions{
		Thickness:     s.Thickness,
		Sides:         s.Sides,
		SkipDiagonals: orBool(s.SkipDiagonals, true),
		MinAngleDeg:   s.MinAngle,
		Joints:        orBool(s.Joints, true),
		Replace:       orBool(s.Replace, true),
		Color:         s.Color,
		Metallic:      orFloat(s.Metallic, authorsolidify.DefaultWireMetallic),
		Roughness:     orFloat(s.Roughness, authorsolidify.DefaultWireRoughness),
		Emissive:      s.Emissive,
	}
	if o.Thickness == 0 {
		o.Thickness = authorsolidify.DefaultWireThickness
	}
	if o.Sides == 0 {
		o.Sides = authorsolidify.DefaultWireSides
	}
	if o.Color == "" {
		o.Color = authorsolidify.DefaultWireColor
	}
	if !finite(o.Thickness) || o.Thickness <= 0 {
		return o, fmt.Errorf("thickness must be > 0, got %v", o.Thickness)
	}
	if o.Sides < authorsolidify.MinWireSides || o.Sides > authorsolidify.MaxWireSides {
		return o, fmt.Errorf("sides must be between %d and %d, got %d", authorsolidify.MinWireSides, authorsolidify.MaxWireSides, o.Sides)
	}
	if !finite(o.MinAngleDeg) || o.MinAngleDeg < 0 || o.MinAngleDeg > 180 {
		return o, fmt.Errorf("minAngle must be in [0, 180], got %v", o.MinAngleDeg)
	}
	if !finite(o.Metallic) || o.Metallic < 0 || o.Metallic > 1 {
		return o, fmt.Errorf("metallic must be in [0, 1], got %v", o.Metallic)
	}
	if !finite(o.Roughness) || o.Roughness < 0 || o.Roughness > 1 {
		return o, fmt.Errorf("roughness must be in [0, 1], got %v", o.Roughness)
	}
	if !finite(o.Emissive) || o.Emissive < 0 {
		return o, fmt.Errorf("emissive must be >= 0, got %v", o.Emissive)
	}
	if _, err := authorsolidify.ParseWireframeColor(o.Color); err != nil {
		return o, fmt.Errorf("color %q must be a 6-digit hex colour (#RRGGBB)", o.Color)
	}
	return o, nil
}

// catmullClarkStepOptions reads a catmullClark block, nil for all defaults, as kiln subdiv -scheme catmull reads its flags.
func catmullClarkStepOptions(s *sceneclothstack.CatmullClarkStep) (authormeshdecimate.SubdivOptions, error) {
	if s == nil {
		s = &sceneclothstack.CatmullClarkStep{}
	}
	o := authormeshdecimate.SubdivOptions{
		Scheme:           authormeshdecimate.SubdivCatmull,
		Levels:           s.Levels,
		CreaseAngleDeg:   orFloat(s.CreaseAngle, authormeshdecimate.DefaultSubdivCreaseAngleDeg),
		SmoothIterations: s.Smooth,
		Limit:            orBool(s.Limit, true),
	}
	if o.Levels == 0 {
		o.Levels = authormeshdecimate.DefaultSubdivLevels
	}
	if o.Levels < 1 || o.Levels > authormeshdecimate.MaxSubdivLevels {
		return o, fmt.Errorf("levels must be between 1 and %d, got %d", authormeshdecimate.MaxSubdivLevels, o.Levels)
	}
	if !finite(o.CreaseAngleDeg) || o.CreaseAngleDeg < 0 || o.CreaseAngleDeg > 180 {
		return o, fmt.Errorf("creaseAngle must be in [0, 180], got %v", o.CreaseAngleDeg)
	}
	if o.SmoothIterations < 0 {
		return o, fmt.Errorf("smooth must be >= 0, got %d", o.SmoothIterations)
	}
	return o, nil
}

// scatterStepOptions reads a scatter block as kiln scatter reads its per-layer flags; the density texture is decoded when the step runs.
func scatterStepOptions(s sceneclothstack.ScatterStep) (scenescatter.ScatterOptions, error) {
	o := scenescatter.ScatterOptions{
		Count:         s.Count,
		Density:       s.Density,
		MinDist:       s.MinDist,
		Seed:          1,
		MaxSlopeDeg:   orFloat(s.MaxSlope, 90),
		MaxSlopeSet:   true,
		HasMinHeight:  s.MinHeight != nil,
		MinHeight:     orFloat(s.MinHeight, 0),
		HasMaxHeight:  s.MaxHeight != nil,
		MaxHeight:     orFloat(s.MaxHeight, 0),
		NormalAlign:   s.NormalAlign,
		ScaleMin:      1,
		ScaleMax:      1,
		YawRandom:     orBool(s.YawRandom, true),
		TiltMaxDeg:    s.TiltMax,
		Sink:          s.Sink,
		InstanceCount: len(s.Instances),
		Weights:       s.Weights,
	}
	if s.Seed != nil {
		o.Seed = *s.Seed
	}
	if o.Count < 0 {
		return o, fmt.Errorf("count must be >= 0, got %d", o.Count)
	}
	if !finite(o.Density) || o.Density < 0 {
		return o, fmt.Errorf("density must be finite and >= 0, got %v", o.Density)
	}
	if o.Count > 0 && o.Density > 0 {
		return o, errors.New("count and density are mutually exclusive")
	}
	if !finite(o.MinDist) || o.MinDist < 0 {
		return o, fmt.Errorf("minDist must be finite and >= 0, got %v", o.MinDist)
	}
	if !finite(o.MaxSlopeDeg) || o.MaxSlopeDeg < 0 || o.MaxSlopeDeg > 180 {
		return o, fmt.Errorf("maxSlope must be in [0, 180], got %v", o.MaxSlopeDeg)
	}
	if !finite(o.MinHeight) || !finite(o.MaxHeight) {
		return o, errors.New("minHeight and maxHeight must be finite")
	}
	if o.HasMinHeight && o.HasMaxHeight && o.MinHeight > o.MaxHeight {
		return o, fmt.Errorf("minHeight (%v) exceeds maxHeight (%v)", o.MinHeight, o.MaxHeight)
	}
	if !finite(o.NormalAlign) || o.NormalAlign < 0 || o.NormalAlign > 1 {
		return o, fmt.Errorf("normalAlign must be in [0, 1], got %v", o.NormalAlign)
	}
	if !finite(o.TiltMaxDeg) || o.TiltMaxDeg < 0 || o.TiltMaxDeg > 180 {
		return o, fmt.Errorf("tiltMax must be in [0, 180], got %v", o.TiltMaxDeg)
	}
	if !finite(o.Sink) {
		return o, fmt.Errorf("sink must be finite, got %v", o.Sink)
	}
	if s.ScaleRange != nil {
		lo, hi := s.ScaleRange[0], s.ScaleRange[1]
		if !finite(lo) || !finite(hi) || lo <= 0 || lo > hi {
			return o, fmt.Errorf("scaleRange must be [min, max] with 0 < min <= max, got %v", *s.ScaleRange)
		}
		o.ScaleMin, o.ScaleMax = lo, hi
	}
	if len(s.Weights) > 0 {
		var sum float64
		for i, w := range s.Weights {
			if !finite(w) || w < 0 {
				return o, fmt.Errorf("weights[%d] must be finite and >= 0, got %v", i, w)
			}
			sum += w
		}
		if sum <= 0 {
			return o, errors.New("weights must have a positive sum")
		}
		if len(s.Weights) != len(s.Instances) {
			return o, fmt.Errorf("weights has %d values but instances has %d files", len(s.Weights), len(s.Instances))
		}
	}
	if s.DensityAttr != "" {
		attr, err := scenescatter.ParseScatterDensityAttr(s.DensityAttr)
		if err != nil {
			return o, fmt.Errorf("densityAttr: %w", err)
		}
		if (attr.Kind == scenescatter.ScatterDensityTexture) != (s.DensityTexture != "") {
			return o, errors.New("densityTexture goes with densityAttr texture:<channel> and only with it")
		}
		attr.Threshold = orFloat(s.DensityThreshold, 0)
		if !finite(attr.Threshold) || attr.Threshold < 0 || attr.Threshold > 1 {
			return o, fmt.Errorf("densityThreshold must be in [0, 1], got %v", attr.Threshold)
		}
		o.DensityAttr = &attr
	} else if s.DensityTexture != "" || s.DensityThreshold != nil {
		return o, errors.New("densityTexture and densityThreshold need densityAttr")
	}
	return o, nil
}
