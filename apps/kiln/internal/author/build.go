package author

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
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
	draftMaxProcTexSize = 128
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
	Scene        *scene.Scene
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

func normalizeQuality(q Quality) Quality {
	if q == "" {
		return QualityFull
	}
	return q
}

func validateBuildOptions(opts BuildOptions) error {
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

// Build builds any Kiln-supported asset from disk with cancellation, dependency
// tracking, optional draft quality, and optional bounded disk caching.
func Build(ctx context.Context, assetPath string, opts BuildOptions) (*BuildResult, error) {
	return buildWithEnv(newDiskEnv(ctx), assetPath, opts)
}

// BuildFS builds any Kiln-supported asset from fsys, strictly confined to fsys.
func BuildFS(ctx context.Context, fsys fs.FS, name string, opts BuildOptions) (*BuildResult, error) {
	env, err := newFSEnv(ctx, fsys)
	if err != nil {
		return nil, err
	}
	return buildWithEnv(env, name, opts)
}

func buildWithEnv(env *sourceEnv, rawPath string, opts BuildOptions) (*BuildResult, error) {
	if err := env.ctx.Err(); err != nil {
		return &BuildResult{Quality: normalizeQuality(opts.Quality)}, err
	}
	if err := validateBuildOptions(opts); err != nil {
		return &BuildResult{Quality: normalizeQuality(opts.Quality)}, err
	}
	kind, ok := DetectKind(rawPath)
	if !ok {
		return &BuildResult{Quality: normalizeQuality(opts.Quality)}, fmt.Errorf("kiln: unsupported asset format %q (expected .glb, .gltf, .obj, .stl, *.scene.yaml, *.sculpt.yaml, *.cad.yaml, or *.assembly.yaml)", rawPath)
	}
	entryPath, err := env.normalizeEntry(rawPath)
	if err != nil {
		return &BuildResult{Kind: kind, Quality: normalizeQuality(opts.Quality)}, err
	}
	quality := normalizeQuality(opts.Quality)
	res := &BuildResult{Kind: kind, Quality: quality}

	entryBytes, err := env.readFile(entryPath)
	if err != nil {
		res.Dependencies = env.tracker.list()
		return res, err
	}
	baseKey := computeBaseKey(kind, opts, entryPath, entryBytes)

	// Fast path: check disk cache before doing any build work.
	if opts.CacheDir != "" && isCacheableKind(kind) {
		if cachedSc, cachedDs, depPaths, fullKey, hit := lookupCache(env, opts.CacheDir, baseKey, entryPath, kind); hit {
			if err := prepareAssetScene(cachedSc, entryPath, opts); err != nil {
				return res, err
			}
			finalSc, finalDs, ferr := finalizeScene(cachedSc, cachedDs, nil, opts, quality)
			res.Scene = finalSc
			res.Diagnostics = finalDs
			res.Dependencies = depPaths
			res.CacheKey = fullKey
			res.CacheHit = true
			return res, ferr
		}
	}

	if err := env.ctx.Err(); err != nil {
		res.Dependencies = env.tracker.list()
		return res, err
	}

	var (
		rawSc *scene.Scene
		ds    []diag.Diagnostic
	)
	// A file that writes colours its palette lacks is not built, as kiln check fails it and kiln cad, sculpt and assemble refuse it.
	if kind == KindSculpt || kind == KindCAD || kind == KindAssembly {
		pds, perr := paletteFindings(env, entryPath, "")
		if perr != nil {
			res.Dependencies = env.tracker.list()
			return res, perr
		}
		if diag.HasErrors(pds) {
			diag.Sort(pds)
			res.Diagnostics = pds
			res.Dependencies = env.tracker.list()
			return res, scene.ErrNotBuilt
		}
	}
	switch kind {
	case KindScene:
		rawSc, ds, err = loadSceneWithEnv(env, entryPath, entryBytes, opts)
		res.Dependencies = env.tracker.list()
		deps := env.snapshotDeps()
		res.CacheKey = computeFullKey(baseKey, deps)
		if err != nil {
			diag.Sort(ds)
			res.Diagnostics = ds
			if rawSc != nil {
				res.Scene = rawSc
			}
			return res, err
		}
		finalSc, finalDs, ferr := finalizeScene(rawSc, ds, nil, opts, quality)
		res.Scene = finalSc
		res.Diagnostics = finalDs
		return res, ferr

	case KindModel:
		rawSc, ds, err = loadRawModelWithEnv(env, entryPath)
	case KindSculpt:
		rawSc, ds, err = loadSculptWithEnv(env, entryPath, entryBytes, scene.AssemblyPart{}, scene.Vars{Params: opts.Params, Seed: opts.Seed}, quality)
	case KindCAD:
		rawSc, ds, err = loadCADWithEnv(env, entryPath, entryBytes, opts.Params, "", "", nil)
		if err == nil && quality != QualityDraft && rawSc != nil && !diag.HasErrors(ds) {
			err = unwrapCAD(rawSc)
		}
	case KindAssembly:
		rawSc, ds, err = loadAssemblyWithEnv(env, entryPath, entryBytes, scene.Vars{Params: opts.Params, Seed: opts.Seed}, quality)
	}

	res.Dependencies = env.tracker.list()
	deps := env.snapshotDeps()
	res.CacheKey = computeFullKey(baseKey, deps)

	if err != nil {
		diag.Sort(ds)
		res.Diagnostics = ds
		return res, err
	}
	if err := env.ctx.Err(); err != nil {
		diag.Sort(ds)
		res.Diagnostics = ds
		return res, err
	}
	if diag.HasErrors(ds) || rawSc == nil || rawSc.Built == nil {
		diag.Sort(ds)
		res.Diagnostics = ds
		return res, scene.ErrNotBuilt
	}

	// Store unstaged compiled model in cache before prepareAssetScene mutates it with staging nodes/lights/camera.
	if opts.CacheDir != "" && isCacheableKind(kind) {
		diag.Sort(ds)
		storeCache(opts.CacheDir, opts.CacheMaxBytes, baseKey, res.CacheKey, kind, quality, rawSc, ds, deps)
	}

	if err := prepareAssetScene(rawSc, entryPath, opts); err != nil {
		diag.Sort(ds)
		res.Diagnostics = ds
		return res, err
	}
	diag.Sort(ds)
	finalSc, finalDs, ferr := finalizeScene(rawSc, ds, nil, opts, quality)
	res.Scene = finalSc
	res.Diagnostics = finalDs
	return res, ferr
}

func loadSceneWithEnv(env *sourceEnv, entryPath string, data []byte, opts BuildOptions) (*scene.Scene, []diag.Diagnostic, error) {
	dir := dirOf(env, entryPath)
	return scene.LoadBytes(entryPath, data, scene.LoadOptions{
		Camera:  opts.Camera,
		FS:      env.dirFS(dir),
		Context: env.ctx,
	})
}

func loadRawModelWithEnv(env *sourceEnv, modelPath string) (*scene.Scene, []diag.Diagnostic, error) {
	if _, err := env.stat(modelPath); err != nil {
		return nil, nil, err
	}
	dir := dirOf(env, modelPath)
	base := baseOf(env, modelPath)
	stem := strings.TrimSuffix(base, path.Ext(base))
	id := sanitizeAssetID(stem)
	wrapper := joinDir(env, dir, "_kiln_asset_model.scene.yaml")
	sc, ds, err := scene.LoadBytes(wrapper, scene.WrapModelYAML(id, id, base), scene.LoadOptions{
		FS:                env.dirFS(dir),
		SkipAutoLightmaps: true,
		Context:           env.ctx,
	})
	return sc, scene.WrappedModelDiagnostics(wrapper, modelPath, ds), err
}

func loadSculptWithEnv(env *sourceEnv, srcPath string, raw []byte, part scene.AssemblyPart, vars scene.Vars, quality Quality) (*scene.Scene, []diag.Diagnostic, error) {
	if err := env.ctx.Err(); err != nil {
		return nil, nil, err
	}
	sdoc, sdiags := scene.ParseSculptVars(srcPath, raw, vars)
	if len(sdiags) > 0 && diag.HasErrors(sdiags) {
		return nil, sdiags, nil
	}
	docCopy := *sdoc
	stem := strings.TrimSuffix(strings.TrimSuffix(baseOf(env, srcPath), ".yaml"), ".yml")
	stem = strings.TrimSuffix(stem, ".sculpt")
	if docCopy.Name == "" {
		docCopy.Name = sanitizeAssetID(stem)
	}
	if quality != QualityDraft {
		// A full build is the one kiln sculpt (or kiln assemble, for a part) writes.
		o := AssemblySculptOptions(part)
		o.Vars, o.Name = vars, docCopy.Name
		rep := SculptReport{Diagnostics: sdiags}
		b, err := BuildSculpt(env.ctx, srcPath, raw, o, &rep)
		if err != nil || b == nil {
			return nil, rep.Diagnostics, err
		}
		return b.Scene, rep.Diagnostics, nil
	}

	var (
		field *scene.SculptField
		err   error
	)
	if quality == QualityDraft {
		field, err = scene.CompileSculptDraftCtx(env.ctx, &docCopy)
	} else {
		field, err = scene.CompileSculptCtx(env.ctx, &docCopy, 0)
	}
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, sdiags, err
		}
		return nil, append(sdiags, scene.SculptDiagnostic(srcPath, raw, err)), nil
	}

	var shapes []*scene.SculptShapeField
	if quality != QualityDraft && len(docCopy.Shapes) > 0 {
		shapes, err = scene.CompileSculptShapes(&docCopy, 0, field)
		if err != nil {
			return nil, append(sdiags, scene.SculptDiagnostic(srcPath, raw, err)), nil
		}
	}

	var sc *scene.Scene
	if field.HasShells() {
		sc, _, err = scene.BuildSculptShellSceneCtx(env.ctx, docCopy.Name, field, scene.SculptSurfaceOptions{})
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, sdiags, err
			}
			return nil, append(sdiags, scene.SculptDiagnostic(srcPath, raw, err)), nil
		}
	} else {
		mesh, _, _, err := field.PolygonizeStatsCtx(env.ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, sdiags, err
			}
			return nil, append(sdiags, scene.SculptDiagnostic(srcPath, raw, err)), nil
		}
		sc = scene.WrapSculptAsScene(docCopy.Name, []scenemodel.Part{{Mesh: mesh, Material: field.BaseMaterial()}})
	}

	needBakePBR := quality != QualityDraft && part.BakePBR
	needUV := needBakePBR || part.Material != ""
	atlasSize := part.TexSize
	if atlasSize == 0 {
		atlasSize = 512
	}
	if quality == QualityDraft && atlasSize > draftMaxProcTexSize {
		atlasSize = draftMaxProcTexSize
	}
	transform := math3d.Mat4Identity()
	if needUV {
		rep, uerr := scene.ApplyMeshModifiersCtx(env.ctx, sc.Built, scene.MeshProcessOptions{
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

	if _, perr := scene.PaintSculptCtx(env.ctx, sc, field, transform, true); perr != nil {
		return nil, sdiags, perr
	}
	if needBakePBR {
		if _, berr := scene.BakeSculptColorsCtx(env.ctx, sc, field, transform, atlasSize); berr != nil {
			return nil, sdiags, berr
		}
		if _, berr := scene.BakeSculptPBRCtx(env.ctx, sc, field, transform, scene.SculptPBRBakeOptions{
			Size:              atlasSize,
			BakeAO:            true,
			BakeORM:           true,
			ModulateBaseColor: field.HasAODarken(),
		}); berr != nil {
			return nil, sdiags, berr
		}
		if _, berr := scene.BakeSculptNormalsCtx(env.ctx, sc, field, transform, atlasSize); berr != nil {
			return nil, sdiags, berr
		}
	}
	if field.HasBones() {
		if quality == QualityDraft {
			if serr := scene.SkinSculptJoints(sc, field, transform); serr != nil {
				return nil, sdiags, serr
			}
		} else if _, serr := scene.SkinSculptCtx(env.ctx, sc, field, transform); serr != nil {
			return nil, sdiags, serr
		}
	}
	if len(shapes) > 0 && quality != QualityDraft {
		if _, merr := scene.MorphSculptCtx(env.ctx, sc, field, shapes, transform, raw); merr != nil {
			return nil, sdiags, merr
		}
	}
	return sc, sdiags, nil
}

func loadCADWithEnv(env *sourceEnv, srcPath string, raw []byte, params map[string]float64, asmPath, field string, asmRaw []byte) (*scene.Scene, []diag.Diagnostic, error) {
	sc, _, ds, err := compileCADWithEnv(env, srcPath, raw, params, asmPath, field, asmRaw)
	return sc, ds, err
}

// unwrapCAD gives a full-quality CAD build the UVs kiln cad writes into its .glb, so a library build takes a texture or material remap the same way.
func unwrapCAD(sc *scene.Scene) error {
	if _, err := scene.UnwrapCADUVs(sc.Built); err != nil {
		return fmt.Errorf("unwrap UVs: %w", err)
	}
	return nil
}

func compileCADWithEnv(env *sourceEnv, srcPath string, raw []byte, params map[string]float64, asmPath, field string, asmRaw []byte) (*scene.Scene, *cadcompile.CompiledAssembly, []diag.Diagnostic, error) {
	if err := env.ctx.Err(); err != nil {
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
	stem := strings.TrimSuffix(strings.TrimSuffix(baseOf(env, srcPath), ".yaml"), ".yml")
	stem = strings.TrimSuffix(stem, ".cad")
	if parsed.Name == "" {
		parsed.Name = sanitizeAssetID(stem)
	}
	meshLoader := func(meshPath string) ([][3]float64, [][3]int32, error) {
		if err := env.ctx.Err(); err != nil {
			return nil, nil, err
		}
		resolved, rerr := env.resolveConfined(meshPath)
		if rerr != nil {
			return nil, nil, rerr
		}
		if _, serr := env.stat(resolved); serr != nil {
			return nil, nil, serr
		}
		dir := dirOf(env, resolved)
		base := baseOf(env, resolved)
		return scene.LoadMeshTrianglesFS(env.dirFS(dir), base)
	}
	asm, compDiags := cadcompile.CompileWith(parsed, cadcompile.CompileOptions{
		LoadMesh: meshLoader,
		Context:  env.ctx,
	})
	if err := env.ctx.Err(); err != nil {
		return nil, nil, diags, err
	}
	diags = append(diags, compDiags...)
	if diag.HasErrors(diags) {
		return nil, nil, diags, nil
	}
	return buildCADScene(asm, srcPath), asm, diags, nil
}

func buildCADScene(asm *cadcompile.CompiledAssembly, srcPath string) *scene.Scene {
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
		tris := cp.Mesh.Triangulate(cp.Material)
		if len(tris) == 0 {
			continue
		}
		n := scene3d.NewNode(cp.Name)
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
	p := srcPath
	if p == "" {
		p = asm.Name + ".cad.yaml"
	}
	return &scene.Scene{Path: p, Built: b, MaterialNames: matNames}
}

func loadAssemblyWithEnv(env *sourceEnv, inPath string, raw []byte, vars scene.Vars, quality Quality) (*scene.Scene, []diag.Diagnostic, error) {
	if err := env.ctx.Err(); err != nil {
		return nil, nil, err
	}
	asmDoc, ds := scene.ParseAssemblyVars(inPath, raw, vars)
	if len(ds) > 0 && diag.HasErrors(ds) {
		return nil, ds, nil
	}
	stem := strings.TrimSuffix(strings.TrimSuffix(baseOf(env, inPath), ".yaml"), ".yml")
	stem = strings.TrimSuffix(stem, ".assembly")
	if asmDoc.Name == "" {
		asmDoc.Name = sanitizeAssetID(stem)
	}

	type procMat struct {
		res  *scene.ProcTexResult
		tile scene.TileOptions
	}
	procCache := make(map[string]*scene.ProcTexResult)
	getProcMat := func(matName string) (procMat, error) {
		opts, tile, oerr := scene.AssemblyMaterialOptions(asmDoc, matName, func(rel string) (string, []byte, error) {
			p, err := env.resolveRel(inPath, rel)
			if err != nil {
				return "", nil, err
			}
			raw, err := env.readFile(p)
			return p, raw, err
		})
		if oerr != nil {
			return procMat{}, fmt.Errorf("material %q: %w", matName, oerr)
		}
		key := scene.AssemblyMaterialKey(asmDoc, matName)
		if res, ok := procCache[key]; ok {
			return procMat{res, tile}, nil
		}
		if quality == QualityDraft && !(opts.Stack != nil && opts.Stack.IsTrimSheet()) {
			// A draft keeps the texture's aspect within the draft size.
			w, h := opts.Size, opts.Height
			if w == 0 && opts.Stack != nil {
				w, h = opts.Stack.Size[0], opts.Stack.Size[1]
			}
			if w == 0 {
				w = 512
			}
			if h == 0 {
				h = w
			}
			if d := max(w, h) / draftMaxProcTexSize; d > 1 {
				w, h = max(w/d, 64), max(h/d, 64)
			}
			opts.Size, opts.Height = w, h
		}
		res, serr := scene.SynthesizeProcTexCtx(env.ctx, opts)
		if serr != nil {
			return procMat{}, fmt.Errorf("material %q: %w", matName, serr)
		}
		procCache[key] = res
		return procMat{res, tile}, nil
	}

	loadedParts := make([]scene.LoadedAssemblyPart, 0, len(asmDoc.Parts))
	for i, part := range asmDoc.Parts {
		if err := env.ctx.Err(); err != nil {
			return nil, ds, err
		}
		var (
			sc     *scene.Scene
			pdiags []diag.Diagnostic
			srcRel string
			err    error
		)
		switch {
		case part.Sculpt != "":
			srcRel = part.Sculpt
			partPath, rerr := env.resolveRel(inPath, part.Sculpt)
			if rerr != nil {
				return nil, ds, fmt.Errorf("part %q (%s): %w", part.ID, srcRel, rerr)
			}
			partRaw, rerr := env.readFile(partPath)
			if rerr != nil {
				return nil, ds, fmt.Errorf("part %q (%s): %w", part.ID, srcRel, rerr)
			}
			sc, pdiags, err = loadSculptWithEnv(env, partPath, partRaw, part, scene.Vars{Params: part.Params, Seed: asmDoc.Seed, File: inPath, Field: fmt.Sprintf("parts[%d].params", i)}, quality)
		case part.CAD != "":
			srcRel = part.CAD
			partPath, rerr := env.resolveRel(inPath, part.CAD)
			if rerr != nil {
				return nil, ds, fmt.Errorf("part %q (%s): %w", part.ID, srcRel, rerr)
			}
			partRaw, rerr := env.readFile(partPath)
			if rerr != nil {
				return nil, ds, fmt.Errorf("part %q (%s): %w", part.ID, srcRel, rerr)
			}
			sc, pdiags, err = loadCADWithEnv(env, partPath, partRaw, part.Params, inPath, fmt.Sprintf("parts[%d].params", i), raw)
			// A part with a material is textured by it below.
			if err == nil && quality != QualityDraft && part.Material == "" && sc != nil && !diag.HasErrors(pdiags) {
				err = unwrapCAD(sc)
			}
		default:
			srcRel = part.Model
			partPath, rerr := env.resolveRel(inPath, part.Model)
			if rerr != nil {
				return nil, ds, fmt.Errorf("part %q (%s): %w", part.ID, srcRel, rerr)
			}
			sc, pdiags, err = loadRawModelWithEnv(env, partPath)
			if err == nil && !diag.HasErrors(pdiags) && len(part.HideMaterials) > 0 {
				mRaw, rerr := env.readFile(partPath)
				if rerr != nil {
					return nil, ds, fmt.Errorf("part %q (%s): %w", part.ID, srcRel, rerr)
				}
				if _, herr := scene.FilterModelMaterialsBytes(sc, partPath, mRaw, part.HideMaterials); herr != nil {
					return nil, ds, fmt.Errorf("part %q (%s): %w", part.ID, srcRel, herr)
				}
			}
		}
		if len(pdiags) > 0 {
			ds = append(ds, pdiags...)
		}
		if err != nil {
			return nil, ds, fmt.Errorf("part %q (%s): %w", part.ID, srcRel, err)
		}
		if diag.HasErrors(pdiags) || sc == nil || sc.Built == nil {
			return nil, ds, nil
		}

		if part.Material != "" {
			pm, merr := getProcMat(part.Material)
			if merr != nil {
				return nil, ds, fmt.Errorf("part %q: %w", part.ID, merr)
			}
			atlasSize := part.TexSize
			if quality == QualityDraft && atlasSize > draftMaxProcTexSize {
				atlasSize = draftMaxProcTexSize
			}
			pm.tile.AtlasSize, pm.tile.Repeat = atlasSize, true
			if err := scene.ApplyTiledProcTex(env.ctx, sc.Built, pm.res, sanitizeAssetID(part.ID+"_"+part.Material), pm.tile); err != nil {
				return nil, ds, fmt.Errorf("part %q apply material: %w", part.ID, err)
			}
			SetPartMaterialName(sc, part.Material)
		}

		loadedParts = append(loadedParts, scene.LoadedAssemblyPart{Spec: part, Scene: sc})
	}

	mergedSc, _, rds, err := scene.MergeAssemblyParts(inPath, asmDoc.Name, loadedParts)
	ds = append(ds, rds...)
	if err != nil {
		return nil, ds, err
	}
	// The parts' surfaces that draw alike merge into one material, as kiln assemble writes them.
	specs := make([]scene.AssemblyPart, len(loadedParts))
	for i, lp := range loadedParts {
		specs[i] = lp.Spec
	}
	scene.MergeAssemblyByMaterial(mergedSc, specs)
	return mergedSc, ds, nil
}

// prepareAssetScene equips a compiled sculpt, CAD, model, or assembly scene with
// a scene3d.Scene world, optional centering/grounding/scale normalization, an
// optional floor plane, an auto-framed camera, default key/fill lighting,
// 0-based sequential mesh/material IDs, and deterministic ObjectIDs order.
func prepareAssetScene(sc *scene.Scene, assetPath string, opts BuildOptions) error {
	if sc == nil || sc.Built == nil {
		return scene.ErrNotBuilt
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
		if bounds, ok, _ := scene.TargetBounds(b, ""); ok {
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

	bounds, hasBounds, _ := scene.TargetBounds(b, "")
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
		rad := math.Max(math.Sqrt(float64(sz.X*sz.X+sz.Y*sz.Y+sz.Z*sz.Z))*0.5, scene.MinFrameRadius)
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
		camNear = scene.ImportCameraNear(dist)
	} else {
		camPos = math3d.Vec3{X: 2.2, Y: 1.6, Z: 2.8}
		camPitch, camYaw = -0.35, 0.65
	}

	if opts.Floor {
		planeMesh, err := scenemodel.PrimitiveMesh("plane")
		if err != nil {
			return fmt.Errorf("kiln: build floor mesh: %w", err)
		}
		floorNode := scene3d.NewNode("ground")
		floorNode.SetScale(math3d.Vec3{X: floorSize, Y: 1, Z: floorSize})
		_ = mainLayer.AddChild(floorNode)
		b.Objects["ground"] = floorNode
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{
			Node:   floorNode,
			Object: "ground",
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
		camNode := scene3d.NewNode("cam")
		camNode.SetPosition(camPos)
		camNode.SetRotation(math3d.QuatFromEuler(camPitch, camYaw, 0))
		_ = mainLayer.AddChild(camNode)
		b.Objects["cam"] = camNode
		fov := float32(40)
		b.Cameras = append(b.Cameras, &scenemodel.Camera{
			Node:   camNode,
			Object: "cam",
			Doc: sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    camNear,
				Current: true,
			},
		})
	}

	if len(b.Lights) == 0 {
		makeDir := func(name, colorHex string, intensity float32, shadows bool, y, pitch, yaw float32) *scenemodel.Light {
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
		env, err := scene.DefaultAssetEnvironment()
		if err != nil {
			return fmt.Errorf("kiln: build default environment: %w", err)
		}
		b.Environment = env
	}

	syncBuiltIDs(b)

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

func finalizeScene(sc *scene.Scene, ds []diag.Diagnostic, err error, opts BuildOptions, quality Quality) (*scene.Scene, []diag.Diagnostic, error) {
	if err != nil || sc == nil || sc.Built == nil {
		return sc, ds, err
	}
	if opts.StudioLighting {
		scene.ApplyStudioLighting(sc.Built)
	}
	if len(opts.Isolate) > 0 || len(opts.Hide) > 0 {
		if _, visErr := scene.ApplyVisibility(sc.Built, opts.Isolate, opts.Hide); visErr != nil {
			return nil, ds, visErr
		}
	}
	if opts.BakeProbes && quality != QualityDraft {
		probeDs := scene.BakeProbes(sc, scene.ProbeBakeOptions{CacheDir: opts.ProbeCacheDir})
		if len(probeDs) > 0 {
			ds = append(ds, probeDs...)
			diag.Sort(ds)
		}
	}
	return sc, ds, nil
}

func syncBuiltIDs(b *scenemodel.Built) {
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

func sanitizeAssetID(s string) string {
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

func dirOf(env *sourceEnv, p string) string {
	if env.isFS() {
		return path.Dir(p)
	}
	return filepath.Dir(p)
}

func baseOf(env *sourceEnv, p string) string {
	if env.isFS() {
		return path.Base(p)
	}
	return filepath.Base(p)
}

func joinDir(env *sourceEnv, dir, base string) string {
	if env.isFS() {
		if dir == "." || dir == "" {
			return base
		}
		return path.Join(dir, base)
	}
	return filepath.Join(dir, base)
}
