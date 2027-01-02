package authorbuild

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenesurface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneoffice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenestable"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenesubway"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/glassdepth"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefloristry"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Kind identifies the source format of an asset.
type Kind string

const (
	KindScene    Kind = "scene"
	KindModel    Kind = "model"
	KindSculpt   Kind = "sculpt"
	KindCAD      Kind = "cad"
	KindAssembly Kind = "assembly"
)

// Quality selects full or coarse draft build fidelity.
type Quality string

const (
	QualityFull  Quality = "full"
	QualityDraft Quality = "draft"
)

const (
	// draftMaxProcTexSize caps procedural PBR texture synthesis size in QualityDraft.
	DraftMaxProcTexSize = 128
)

// BuildOptions configures Build and BuildFS.
type BuildOptions struct {
	Camera         string
	StudioLighting bool
	Isolate        []string
	Hide           []string
	BakeProbes     bool
	ProbeCacheDir  string
	NoCenter       bool
	NoGround       bool
	Floor          bool
	NormalizeSize  float64

	Quality       Quality
	Params        map[string]float64
	Seed          *int64
	CacheDir      string
	CacheMaxBytes int64
}

// BuildResult holds the built scene, diagnostics, tracked dependencies, and cache metadata.
type BuildResult struct {
	Scene        *sceneclothedit1.Scene
	Kind         Kind
	Quality      Quality
	Diagnostics  []diag.Diagnostic
	Dependencies []string
	CacheKey     string
	CacheHit     bool
}

// DetectKind returns the Kind implied by assetPath's extension (case-insensitive).
func DetectKind(assetPath string) (Kind, bool) {
	l := strings.ToLower(strings.TrimSpace(assetPath))
	switch {
	case strings.HasSuffix(l, ".sculpt.yaml") || strings.HasSuffix(l, ".sculpt.yml"):
		return KindSculpt, true
	case strings.HasSuffix(l, ".cad.yaml") || strings.HasSuffix(l, ".cad.yml"):
		return KindCAD, true
	case strings.HasSuffix(l, ".assembly.yaml") || strings.HasSuffix(l, ".assembly.yml"):
		return KindAssembly, true
	case strings.HasSuffix(l, ".scene.yaml") || strings.HasSuffix(l, ".scene.yml"):
		return KindScene, true
	}
	switch strings.ToLower(path.Ext(filepath.ToSlash(l))) {
	case ".glb", ".gltf", ".obj", ".stl":
		return KindModel, true
	default:
		return "", false
	}
}

func NormalizeQuality(q Quality) Quality {
	if q == "" {
		return QualityFull
	}
	return q
}

func ValidateBuildOptions(opts BuildOptions) error {
	if math.IsNaN(opts.NormalizeSize) || math.IsInf(opts.NormalizeSize, 0) || opts.NormalizeSize < 0 {
		return fmt.Errorf("kiln: normalize size must be non-negative metres, got %v", opts.NormalizeSize)
	}
	switch opts.Quality {
	case "", QualityFull, QualityDraft:
	default:
		return fmt.Errorf("kiln: unknown build quality %q (want %q or %q)", opts.Quality, QualityFull, QualityDraft)
	}
	if opts.CacheMaxBytes < 0 {
		return fmt.Errorf("kiln: cache max bytes must be non-negative, got %d", opts.CacheMaxBytes)
	}
	for k, v := range opts.Params {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("kiln: param %q must be finite, got %v", k, v)
		}
	}
	return nil
}

func LoadSceneWithEnv(env *SourceEnv, entryPath string, data []byte, opts BuildOptions) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	dir := DirOf(env, entryPath)
	return sceneclothedit1.LoadBytes(entryPath, data, scenecore2.LoadOptions{
		Camera:  opts.Camera,
		FS:      env.DirFS(dir),
		Context: env.Ctx,
	})
}

func LoadRawModelWithEnv(env *SourceEnv, modelPath string) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	if _, err := env.stat(modelPath); err != nil {
		return nil, nil, err
	}
	dir := DirOf(env, modelPath)
	base := BaseOf(env, modelPath)
	stem := strings.TrimSuffix(base, path.Ext(base))
	id := SanitizeAssetID(stem)
	wrapper := joinDir(env, dir, "_kiln_asset_model.scene.yaml")
	sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(id, id, base), scenecore2.LoadOptions{
		FS:                env.DirFS(dir),
		SkipAutoLightmaps: true,
		Context:           env.Ctx,
	})
	return sc, scenecore4.WrappedModelDiagnostics(wrapper, modelPath, ds), err
}

func LoadSculptWithEnv(env *SourceEnv, srcPath string, raw []byte, part sceneassembly.AssemblyPart, vars scenecore3.Vars, quality Quality) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	if err := env.Ctx.Err(); err != nil {
		return nil, nil, err
	}
	sdoc, sdiags := sceneparams.ParseSculptVars(srcPath, raw, vars)
	if len(sdiags) > 0 && diag.HasErrors(sdiags) {
		return nil, sdiags, nil
	}
	docCopy := *sdoc
	stem := strings.TrimSuffix(strings.TrimSuffix(BaseOf(env, srcPath), ".yaml"), ".yml")
	stem = strings.TrimSuffix(stem, ".sculpt")
	if docCopy.Name == "" {
		docCopy.Name = SanitizeAssetID(stem)
	}
	if quality != QualityDraft {
		// A full build is the one kiln sculpt (or kiln assemble, for a part) writes.
		o := AssemblySculptOptions(part)
		o.Vars, o.Name = vars, docCopy.Name
		rep := SculptReport{Diagnostics: sdiags}
		b, err := BuildSculpt(env.Ctx, srcPath, raw, o, &rep)
		if err != nil || b == nil {
			return nil, rep.Diagnostics, err
		}
		return b.Scene, rep.Diagnostics, nil
	}

	var (
		field *sceneclothedit2.SculptField
		err   error
	)
	if quality == QualityDraft {
		field, err = sceneoffice.CompileSculptDraftCtx(env.Ctx, &docCopy)
	} else {
		field, err = sceneclothedit2.CompileSculptCtx(env.Ctx, &docCopy, 0)
	}
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, sdiags, err
		}
		return nil, append(sdiags, sceneclothedit2.SculptErrorDiagnostics(env.Ctx, srcPath, raw, &docCopy, 0, err)...), nil
	}

	var shapes []*scenestable.SculptShapeField
	if quality != QualityDraft && len(docCopy.Shapes) > 0 {
		shapes, err = scenestable.CompileSculptShapes(&docCopy, 0, field)
		if err != nil {
			return nil, append(sdiags, scenesculpt.SculptDiagnostic(srcPath, raw, err)), nil
		}
	}

	var sc *sceneclothedit1.Scene
	if field.HasShells() {
		sc, _, err = scenefloristry.BuildSculptShellSceneCtx(env.Ctx, docCopy.Name, field, scenesculpt.SculptSurfaceOptions{})
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, sdiags, err
			}
			return nil, append(sdiags, scenesculpt.SculptDiagnostic(srcPath, raw, err)), nil
		}
	} else {
		mesh, _, _, err := field.PolygonizeStatsCtx(env.Ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, sdiags, err
			}
			return nil, append(sdiags, scenesculpt.SculptDiagnostic(srcPath, raw, err)), nil
		}
		sc = sceneclothedit2.WrapSculptAsScene(docCopy.Name, []scenemodel.Part{{Mesh: mesh, Material: field.BaseMaterial()}})
	}
	sdiags = append(sdiags, sceneclothedit2.ChangedDiagnostics(srcPath, raw, field)...)

	needBakePBR := quality != QualityDraft && part.BakePBR
	needUV := needBakePBR || part.Material != ""
	atlasSize := part.TexSize
	if atlasSize == 0 {
		atlasSize = 512
	}
	if quality == QualityDraft && atlasSize > DraftMaxProcTexSize {
		atlasSize = DraftMaxProcTexSize
	}
	transform := math3d.Mat4Identity()
	if needUV {
		rep, uerr := scenemeshops.ApplyMeshModifiersCtx(env.Ctx, sc.Built, scenemesh.MeshProcessOptions{
			UnwrapUV:        true,
			UnwrapAtlasSize: atlasSize,
			UnwrapAtlasMax:  max(atlasSize, 2048),
		})
		if uerr != nil {
			return nil, sdiags, uerr
		}
		transform = rep.Transform
		if rep.UVAtlasSize > 0 {
			atlasSize = rep.UVAtlasSize
		}
	}

	paint, perr := sceneclinic.PaintSculptCtx(env.Ctx, sc, field, transform, true)
	if perr != nil {
		return nil, sdiags, perr
	}
	if needBakePBR {
		if _, berr := scenetemple.BakeSculptPBRCtx(env.Ctx, sc, field, transform, scenesculpt.SculptPBRBakeOptions{
			Size:              atlasSize,
			BakeAO:            true,
			BakeORM:           true,
			ModulateBaseColor: true,
			BakeNormals:       true,
		}); berr != nil {
			return nil, sdiags, berr
		}
	}
	// Named after the bakes, which may leave one material for all the parts.
	sceneclinic.NameSculptMaterials(sc, paint)
	glassdepth.Apply(sc.Built)
	if field.HasBones() {
		if quality == QualityDraft {
			if serr := scenesubway.SkinSculptJoints(sc, field, transform); serr != nil {
				return nil, sdiags, serr
			}
		} else if _, serr := scenesubway.SkinSculptCtx(env.Ctx, sc, field, transform); serr != nil {
			return nil, sdiags, serr
		}
	}
	if len(shapes) > 0 && quality != QualityDraft {
		if _, merr := scenestable.MorphSculptCtx(env.Ctx, sc, field, shapes, transform, raw); merr != nil {
			return nil, sdiags, merr
		}
	}
	return sc, sdiags, nil
}

func LoadCADWithEnv(env *SourceEnv, srcPath string, raw []byte, params map[string]float64, asmPath, field string, asmRaw []byte) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	sc, _, ds, err := CompileCADWithEnv(env, srcPath, raw, params, asmPath, field, asmRaw)
	return sc, ds, err
}

// unwrapCAD gives a full-quality CAD build the UVs kiln cad writes into its .glb, so a library build takes a texture or material remap the same way, and its glazes and coats their maps.
func UnwrapCAD(sc *sceneclothedit1.Scene) error {
	if _, err := scenemeshops.UnwrapCADUVs(sc.Built); err != nil {
		return fmt.Errorf("unwrap UVs: %w", err)
	}
	return SurfaceCAD(sc, 0)
}

// BakeCADAO bakes per-part raytraced geometric crevice ambient occlusion onto an unwrapped CAD scene,
// compositing cleanly with any procedural PBR ORM maps from materials.<name>.texture.
func BakeCADAO(ctx context.Context, sc *sceneclothedit1.Scene, opts sceneproject.CADBakeAOOptions) (sceneproject.CADBakeAOResult, error) {
	if sc == nil || sc.Built == nil {
		return sceneproject.CADBakeAOResult{}, scenecore2.ErrNotBuilt
	}
	return sceneproject.BakeCADAO(ctx, sc.Built, opts)
}

// SynthesizeCADTexture returns a CAD texture synthesizer backed by Kiln's procedural PBR generator.
// When maxSize > 0, synthesized map dimensions are capped to maxSize (e.g. for Draft builds).
func SynthesizeCADTexture(maxSize int) cadcompile.TextureSynthesizer {
	return func(ctx context.Context, name string, base scenemodel.Material, spec cadcompile.TextureSpec) (scenemodel.Material, error) {
		if len(spec.Coats) > 0 {
			return markCoats(ctx, name, base, spec, SynthesizeCADTexture(maxSize))
		}
		if spec.Preset == string(scenesurface.Glaze) || spec.Preset == string(scenesurface.Crystal) {
			return markGlaze(name, base, spec)
		}
		preset, err := sceneproctex.ParseProcTexPreset(spec.Preset)
		if err != nil {
			return base, err
		}
		size := spec.Size
		if size == 0 {
			size = 512
		}
		if maxSize > 0 && size > maxSize {
			size = maxSize
		}
		opts := sceneassembly.ProcTexOptions{
			Preset:       preset,
			Size:         size,
			Scale:        spec.Scale,
			Seed:         spec.Seed,
			Metallic:     spec.Metallic,
			BumpStrength: spec.Bump,
			EdgeWear:     spec.EdgeWear,
			CreviceGrime: spec.CreviceGrime,
			OwnRelief:    spec.EdgeWear != nil || spec.CreviceGrime != nil,
		}
		if spec.Roughness != nil {
			r := *spec.Roughness
			half := 0.1
			if ps, perr := sceneproctex.DefaultPresetSpec(preset); perr == nil && ps.RoughMax > ps.RoughMin {
				half = (ps.RoughMax - ps.RoughMin) * 0.5
			}
			rr := [2]float64{math.Max(0.04, r-half), math.Min(1.0, r+half)}
			if rr[0] > rr[1] {
				rr[0] = rr[1]
			}
			opts.Roughness = &rr
		}
		if spec.Color != "" {
			c, err := sceneproctex.ParseHexColorRGB(spec.Color)
			if err != nil {
				return base, err
			}
			opts.BaseColor = &c
		}
		if spec.WearColor != "" {
			c, err := sceneproctex.ParseHexColorRGB(spec.WearColor)
			if err != nil {
				return base, err
			}
			opts.SecondaryColor = &c
		}
		if spec.GrimeColor != "" {
			c, err := sceneproctex.ParseHexColorRGB(spec.GrimeColor)
			if err != nil {
				return base, err
			}
			opts.GrimeColor = &c
		}
		res, err := sceneterraingen.SynthesizeProcTexCtx(ctx, opts)
		if err != nil {
			return base, err
		}
		sampler := render3d.SamplerLinearRepeat()
		mat := base
		mat.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: base.BaseColor.W}
		mat.BaseColorTexture = &scenemodel.Texture{Name: name + "_baseColor", Image: res.BaseColor, Sampler: sampler, Mipmaps: true}
		mat.NormalTexture = &scenemodel.Texture{Name: name + "_normal", Image: res.Normal, Sampler: sampler, Mipmaps: true}
		mat.NormalScale = 1
		orm := &scenemodel.Texture{Name: name + "_orm", Image: res.ORM, Sampler: sampler, Mipmaps: true}
		mat.MetallicRoughnessTexture = orm
		mat.RoughnessTexture = nil
		mat.Roughness = 1
		mat.Metallic = 1
		mat.OcclusionTexture = orm
		mat.OcclusionStrength = 1
		return mat, nil
	}
}

func CompileCADWithEnv(env *SourceEnv, srcPath string, raw []byte, params map[string]float64, asmPath, field string, asmRaw []byte) (*sceneclothedit1.Scene, *cadcompile.CompiledAssembly, []diag.Diagnostic, error) {
	if err := env.Ctx.Err(); err != nil {
		return nil, nil, nil, err
	}
	parsed, diags := cadcore.Parse(srcPath, raw)
	if len(diags) > 0 && diag.HasErrors(diags) {
		return nil, nil, diags, nil
	}
	if len(params) > 0 {
		targetFile := asmPath
		if targetFile == "" {
			targetFile = srcPath
		}
		ods := cadcore.OverrideParams(parsed, params, targetFile, field)
		if len(ods) > 0 {
			if asmPath == "" {
				for i := range ods {
					ods[i].Message = "-param: " + ods[i].Message
				}
			} else if asmRaw != nil {
				for i := range ods {
					ods[i].Line, ods[i].Column = loaderr.FindField(asmRaw, ods[i].Field)
				}
			}
			return nil, nil, append(diags, ods...), nil
		}
	}
	stem := strings.TrimSuffix(strings.TrimSuffix(BaseOf(env, srcPath), ".yaml"), ".yml")
	stem = strings.TrimSuffix(stem, ".cad")
	if parsed.Name == "" {
		parsed.Name = SanitizeAssetID(stem)
	}
	meshLoader := func(meshPath string) ([][3]float64, [][3]int32, error) {
		if err := env.Ctx.Err(); err != nil {
			return nil, nil, err
		}
		resolved, rerr := env.ResolveConfined(meshPath)
		if rerr != nil {
			return nil, nil, rerr
		}
		if _, serr := env.stat(resolved); serr != nil {
			return nil, nil, serr
		}
		dir := DirOf(env, resolved)
		base := BaseOf(env, resolved)
		return sceneclothedit3.LoadMeshTrianglesFS(env.DirFS(dir), base)
	}
	asm, compDiags := cadcompile.CompileWith(parsed, cadcompile.CompileOptions{
		LoadMesh:          meshLoader,
		SynthesizeTexture: SynthesizeCADTexture(0),
		Stuff:             JointStuff,
		Planks:            JointPlanks,
		Context:           env.Ctx,
	})
	if err := env.Ctx.Err(); err != nil {
		return nil, nil, diags, err
	}
	diags = append(append(diags, compDiags...), formspec.AngleUnits(srcPath, raw, "cad")...)
	if diag.HasErrors(diags) {
		return nil, nil, diags, nil
	}
	return buildCADScene(asm, srcPath), asm, diags, nil
}

func buildCADScene(asm *cadcompile.CompiledAssembly, srcPath string) *sceneclothedit1.Scene {
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: make(map[string]*scene3d.Node, len(asm.Parts)),
	}

	matIDByName := make(map[string]uint32, len(asm.Materials))
	matByName := make(map[string]scenemodel.Material, len(asm.Materials))
	matNames := make(map[uint32]string, len(asm.Materials))
	var matOrder []string
	var nextMeshID uint32

	for _, cp := range asm.Parts {
		tris := cp.Triangulate()
		if len(tris) == 0 {
			continue
		}
		n := scene3d.NewNode(cp.Name)
		scenesurface.MarkWarp(n, cp.Warp)
		_ = root.AddChild(n)
		b.Objects[cp.Name] = n

		d := &scenemodel.Drawable{
			Node:   n,
			Object: cp.Name,
			Parts:  make([]scenemodel.Part, 0, len(tris)),
		}
		for _, tp := range tris {
			mName := tp.Material
			if mName == "" {
				mName = cadcompile.DefaultMaterialName
			}
			mid, ok := matIDByName[mName]
			if !ok {
				mid = uint32(len(matOrder))
				matIDByName[mName] = mid
				matOrder = append(matOrder, mName)
				matNames[mid] = mName
				if cm, exists := asm.MaterialMap[mName]; exists {
					matByName[mName] = cm.Material
				} else if cm, exists := asm.MaterialMap[cadcompile.DefaultMaterialName]; exists {
					matByName[mName] = cm.Material
				}
			}
			d.Parts = append(d.Parts, scenemodel.Part{
				Mesh:       tp.Mesh,
				MeshID:     nextMeshID,
				Material:   matByName[mName],
				MaterialID: mid,
			})
			nextMeshID++
		}
		b.Drawables = append(b.Drawables, d)
	}
	b.Meshes = int(nextMeshID)
	b.Materials = len(matOrder)
	glassdepth.Apply(b)
	p := srcPath
	if p == "" {
		p = asm.Name + ".cad.yaml"
	}
	return &sceneclothedit1.Scene{Path: p, Built: b, MaterialNames: matNames}
}

// prepareAssetScene equips a compiled sculpt, CAD, model, or assembly scene with
// a scene3d.Scene world, optional centering/grounding/scale normalization, an
// optional floor plane, an auto-framed camera, default key/fill lighting,
// 0-based sequential mesh/material IDs, and deterministic ObjectIDs order.
func PrepareAssetScene(sc *sceneclothedit1.Scene, assetPath string, opts BuildOptions) error {
	if sc == nil || sc.Built == nil {
		return scenecore2.ErrNotBuilt
	}
	sc.Path = assetPath
	sc.Dir = filepath.Dir(assetPath)
	b := sc.Built

	if b.Layers == nil {
		b.Layers = map[string]*scene3d.Node{}
	}
	mainLayer := b.Layers["main"]
	if mainLayer == nil {
		mainLayer = scene3d.NewNode("main")
		b.Layers["main"] = mainLayer
	}
	if b.Objects == nil {
		b.Objects = map[string]*scene3d.Node{}
	}

	world := scene3d.NewScene()
	layerNames := make([]string, 0, len(b.Layers))
	for ln := range b.Layers {
		layerNames = append(layerNames, ln)
	}
	sort.Strings(layerNames)
	for _, ln := range layerNames {
		if n := b.Layers[ln]; n != nil && n.Parent() == nil {
			_ = world.Add(n)
		}
	}
	sc.World = world
	world.UpdateTransforms()

	center := !opts.NoCenter
	ground := !opts.NoGround
	if opts.NormalizeSize > 0 || center || ground {
		if bounds, ok, _ := scenecore8.TargetBounds(b, ""); ok {
			scale := 1.0
			if opts.NormalizeSize > 0 {
				sz := bounds.Size()
				maxDim := math.Max(float64(sz.X), math.Max(float64(sz.Y), float64(sz.Z)))
				if maxDim > 1e-6 {
					scale = opts.NormalizeSize / maxDim
				}
			}
			sMin := [3]float64{float64(bounds.Min.X) * scale, float64(bounds.Min.Y) * scale, float64(bounds.Min.Z) * scale}
			sMax := [3]float64{float64(bounds.Max.X) * scale, float64(bounds.Max.Y) * scale, float64(bounds.Max.Z) * scale}
			var offset [3]float64
			if center {
				offset[0] = -(sMin[0] + sMax[0]) * 0.5
				offset[2] = -(sMin[2] + sMax[2]) * 0.5
				if !ground {
					offset[1] = -(sMin[1] + sMax[1]) * 0.5
				}
			}
			if ground {
				offset[1] = -sMin[1]
			}

			needTransform := math.Abs(scale-1.0) > 1e-4 ||
				math.Abs(offset[0]) > 1e-4 ||
				math.Abs(offset[1]) > 1e-4 ||
				math.Abs(offset[2]) > 1e-4
			if needTransform {
				wrapper := scene3d.NewNode("_asset_root")
				children := append([]*scene3d.Node(nil), mainLayer.Children()...)
				for _, ch := range children {
					_ = ch.SetParent(wrapper, false)
				}
				wrapper.SetScale(math3d.Vec3{X: float32(scale), Y: float32(scale), Z: float32(scale)})
				wrapper.SetPosition(math3d.Vec3{X: float32(offset[0]), Y: float32(offset[1]), Z: float32(offset[2])})
				_ = mainLayer.AddChild(wrapper)
				world.UpdateTransforms()
			}
		}
	}

	bounds, hasBounds, _ := scenecore8.TargetBounds(b, "")
	var (
		camPos    math3d.Vec3
		camPitch  float32
		camYaw    float32
		floorSize float32 = 6
		camNear   *float32
	)
	if hasBounds {
		c := bounds.Center()
		sz := bounds.Size()
		rad := math.Max(math.Sqrt(float64(sz.X*sz.X+sz.Y*sz.Y+sz.Z*sz.Z))*0.5, scenecore4.MinFrameRadius)
		dist := rad * 3.1
		dirX, dirY, dirZ := 0.58, 0.42, 0.70
		nLen := math.Sqrt(dirX*dirX + dirY*dirY + dirZ*dirZ)
		dirX, dirY, dirZ = dirX/nLen, dirY/nLen, dirZ/nLen
		camPos = math3d.Vec3{
			X: float32(float64(c.X) + dirX*dist),
			Y: float32(float64(c.Y) + dirY*dist),
			Z: float32(float64(c.Z) + dirZ*dist),
		}
		toX := float64(c.X - camPos.X)
		toY := float64(c.Y - camPos.Y)
		toZ := float64(c.Z - camPos.Z)
		camYaw = float32(math.Atan2(-toX, -toZ))
		horiz := math.Sqrt(toX*toX + toZ*toZ)
		camPitch = float32(math.Atan2(toY, horiz))
		floorSize = float32(math.Max(4, math.Ceil(rad*6)))
		camNear = scenecore4.ImportCameraNear(dist)
	} else {
		camPos = math3d.Vec3{X: 2.2, Y: 1.6, Z: 2.8}
		camPitch, camYaw = -0.35, 0.65
	}

	// The objects staged around the asset leave the IDs of its own objects alone, such as those of a model named cam.glb.
	preview := func(name string) string {
		return scenecore2.PreviewID(name, func(id string) bool { return b.Objects[id] != nil })
	}
	if opts.Floor {
		planeMesh, err := scenemodel.PrimitiveMesh("plane")
		if err != nil {
			return fmt.Errorf("kiln: build floor mesh: %w", err)
		}
		floorID := preview("ground")
		floorNode := scene3d.NewNode(floorID)
		floorNode.SetScale(math3d.Vec3{X: floorSize, Y: 1, Z: floorSize})
		_ = mainLayer.AddChild(floorNode)
		b.Objects[floorID] = floorNode
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{
			Node:   floorNode,
			Object: floorID,
			Parts: []scenemodel.Part{{
				Mesh: planeMesh,
				Material: scenemodel.Material{
					BaseColor: math3d.Vec4{X: 0.55, Y: 0.55, Z: 0.58, W: 1},
					Roughness: 0.9,
				},
			}},
		})
	}

	if len(b.Cameras) == 0 {
		camID := preview("cam")
		camNode := scene3d.NewNode(camID)
		camNode.SetPosition(camPos)
		camNode.SetRotation(math3d.QuatFromEuler(camPitch, camYaw, 0))
		_ = mainLayer.AddChild(camNode)
		b.Objects[camID] = camNode
		fov := float32(40)
		b.Cameras = append(b.Cameras, &scenemodel.Camera{
			Node:   camNode,
			Object: camID,
			Doc: sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    camNear,
				Current: true,
			},
		})
	}

	if len(b.Lights) == 0 {
		makeDir := func(name, colorHex string, intensity float32, shadows bool, y, pitch, yaw float32) *scenemodel.Light {
			name = preview(name)
			n := scene3d.NewNode(name)
			n.SetPosition(math3d.Vec3{Y: y})
			n.SetRotation(math3d.QuatFromEuler(pitch, yaw, 0))
			_ = mainLayer.AddChild(n)
			b.Objects[name] = n
			in := intensity
			return &scenemodel.Light{
				Node:   n,
				Object: name,
				Doc: sceneformat.LightDoc{
					Kind:      sceneformat.LightDirectional,
					Color:     colorHex,
					Intensity: &in,
					Shadows:   shadows,
				},
			}
		}
		b.Lights = []*scenemodel.Light{
			makeDir("key_light", "#fff4e6", 2.4, true, 6, -0.65, 0.6),
			makeDir("fill_light", "#c8dcff", 0.8, false, 4, -0.35, -0.85),
		}
	}
	if !b.Environment.Present {
		env, err := scenecore6.DefaultAssetEnvironment()
		if err != nil {
			return fmt.Errorf("kiln: build default environment: %w", err)
		}
		b.Environment = env
	}

	SyncBuiltIDs(b)

	if len(sc.Order) == 0 && len(b.Objects) > 0 {
		order := make([]string, 0, len(b.Objects))
		for id := range b.Objects {
			order = append(order, id)
		}
		sort.Strings(order)
		sc.Order = order
	}

	world.UpdateTransforms()
	return nil
}

func FinalizeScene(sc *sceneclothedit1.Scene, ds []diag.Diagnostic, err error, opts BuildOptions, quality Quality) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	if err != nil || sc == nil || sc.Built == nil {
		return sc, ds, err
	}
	if opts.StudioLighting {
		scenecore8.ApplyStudioLighting(sc.Built)
	}
	if len(opts.Isolate) > 0 || len(opts.Hide) > 0 {
		if _, visErr := scenecore6.ApplyVisibility(sc.Built, opts.Isolate, opts.Hide); visErr != nil {
			return nil, ds, visErr
		}
	}
	if opts.BakeProbes && quality != QualityDraft {
		probeDs := scenelighting.BakeProbes(sc, scenelighting.ProbeBakeOptions{CacheDir: opts.ProbeCacheDir})
		if len(probeDs) > 0 {
			ds = append(ds, probeDs...)
			diag.Sort(ds)
		}
	}
	return sc, ds, nil
}

func SyncBuiltIDs(b *scenemodel.Built) {
	if b == nil {
		return
	}
	var nextMesh, nextMat uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			d.Parts[pi].MeshID = nextMesh
			nextMesh++
			d.Parts[pi].MaterialID = nextMat
			nextMat++
		}
	}
	b.Meshes = int(nextMesh)
	b.Materials = int(nextMat)
}

// SyncSceneIDs is SyncBuiltIDs on sc's meshes, with sc's material names carried over to the new ids.
func SyncSceneIDs(sc *sceneclothedit1.Scene) {
	var names []string
	for _, d := range sc.Built.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			names = append(names, sc.MaterialNames[d.Parts[pi].MaterialID])
		}
	}
	SyncBuiltIDs(sc.Built)
	sc.MaterialNames = map[uint32]string{}
	for id, n := range names {
		if n != "" {
			sc.MaterialNames[uint32(id)] = n
		}
	}
}

func SanitizeAssetID(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "asset"
	}
	return out
}

func DirOf(env *SourceEnv, p string) string {
	if env.IsFS() {
		return path.Dir(p)
	}
	return filepath.Dir(p)
}

func BaseOf(env *SourceEnv, p string) string {
	if env.IsFS() {
		return path.Base(p)
	}
	return filepath.Base(p)
}

func joinDir(env *SourceEnv, dir, base string) string {
	if env.IsFS() {
		if dir == "." || dir == "" {
			return base
		}
		return path.Join(dir, base)
	}
	return filepath.Join(dir, base)
}
