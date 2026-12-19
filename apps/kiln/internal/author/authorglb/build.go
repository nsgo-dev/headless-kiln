package authorglb

import (
	"context"
	"fmt"
	"io/fs"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// Build builds any Kiln-supported asset from disk with cancellation, dependency
// tracking, optional draft quality, and optional bounded disk caching.
func Build(ctx context.Context, assetPath string, opts authorbuild.BuildOptions) (*authorbuild.BuildResult, error) {
	return buildWithEnv(authorbuild.NewDiskEnv(ctx), assetPath, opts)
}

// BuildFS builds any Kiln-supported asset from fsys, strictly confined to fsys.
func BuildFS(ctx context.Context, fsys fs.FS, name string, opts authorbuild.BuildOptions) (*authorbuild.BuildResult, error) {
	env, err := authorbuild.NewFSEnv(ctx, fsys)
	if err != nil {
		return nil, err
	}
	return buildWithEnv(env, name, opts)
}

func buildWithEnv(env *authorbuild.SourceEnv, rawPath string, opts authorbuild.BuildOptions) (*authorbuild.BuildResult, error) {
	if err := env.Ctx.Err(); err != nil {
		return &authorbuild.BuildResult{Quality: authorbuild.NormalizeQuality(opts.Quality)}, err
	}
	if err := authorbuild.ValidateBuildOptions(opts); err != nil {
		return &authorbuild.BuildResult{Quality: authorbuild.NormalizeQuality(opts.Quality)}, err
	}
	kind, ok := authorbuild.DetectKind(rawPath)
	if !ok {
		return &authorbuild.BuildResult{Quality: authorbuild.NormalizeQuality(opts.Quality)}, fmt.Errorf("kiln: unsupported asset format %q (expected .glb, .gltf, .obj, .stl, *.scene.yaml, *.sculpt.yaml, *.cad.yaml, or *.assembly.yaml)", rawPath)
	}
	entryPath, err := env.NormalizeEntry(rawPath)
	if err != nil {
		return &authorbuild.BuildResult{Kind: kind, Quality: authorbuild.NormalizeQuality(opts.Quality)}, err
	}
	quality := authorbuild.NormalizeQuality(opts.Quality)
	res := &authorbuild.BuildResult{Kind: kind, Quality: quality}

	entryBytes, err := env.ReadFile(entryPath)
	if err != nil {
		res.Dependencies = env.Tracker.List()
		return res, err
	}
	baseKey := computeBaseKey(kind, opts, entryPath, entryBytes)

	// Fast path: check disk cache before doing any build work.
	if opts.CacheDir != "" && isCacheableKind(kind) {
		if cachedSc, cachedDs, depPaths, fullKey, hit := lookupCache(env, opts.CacheDir, baseKey, entryPath, kind); hit {
			if err := authorbuild.PrepareAssetScene(cachedSc, entryPath, opts); err != nil {
				return res, err
			}
			finalSc, finalDs, ferr := authorbuild.FinalizeScene(cachedSc, cachedDs, nil, opts, quality)
			res.Scene = finalSc
			res.Diagnostics = finalDs
			res.Dependencies = depPaths
			res.CacheKey = fullKey
			res.CacheHit = true
			return res, ferr
		}
	}

	if err := env.Ctx.Err(); err != nil {
		res.Dependencies = env.Tracker.List()
		return res, err
	}

	var (
		rawSc *scene.Scene
		ds    []diag.Diagnostic
	)
	// A file that writes colours its palette lacks is not built, as kiln check fails it and kiln cad, sculpt and assemble refuse it.
	if kind == authorbuild.KindSculpt || kind == authorbuild.KindCAD || kind == authorbuild.KindAssembly {
		pds, perr := paletteFindings(env, entryPath, "")
		if perr != nil {
			res.Dependencies = env.Tracker.List()
			return res, perr
		}
		if diag.HasErrors(pds) {
			diag.Sort(pds)
			res.Diagnostics = pds
			res.Dependencies = env.Tracker.List()
			return res, scene.ErrNotBuilt
		}
	}
	switch kind {
	case authorbuild.KindScene:
		rawSc, ds, err = authorbuild.LoadSceneWithEnv(env, entryPath, entryBytes, opts)
		res.Dependencies = env.Tracker.List()
		deps := env.SnapshotDeps()
		res.CacheKey = computeFullKey(baseKey, deps)
		if err != nil {
			diag.Sort(ds)
			res.Diagnostics = ds
			if rawSc != nil {
				res.Scene = rawSc
			}
			return res, err
		}
		finalSc, finalDs, ferr := authorbuild.FinalizeScene(rawSc, ds, nil, opts, quality)
		res.Scene = finalSc
		res.Diagnostics = finalDs
		return res, ferr

	case authorbuild.KindModel:
		rawSc, ds, err = authorbuild.LoadRawModelWithEnv(env, entryPath)
	case authorbuild.KindSculpt:
		rawSc, ds, err = authorbuild.LoadSculptWithEnv(env, entryPath, entryBytes, scene.AssemblyPart{}, scene.Vars{Params: opts.Params, Seed: opts.Seed}, quality)
	case authorbuild.KindCAD:
		rawSc, ds, err = authorbuild.LoadCADWithEnv(env, entryPath, entryBytes, opts.Params, "", "", nil)
		if err == nil && quality != authorbuild.QualityDraft && rawSc != nil && !diag.HasErrors(ds) {
			err = authorbuild.UnwrapCAD(rawSc)
		}
	case authorbuild.KindAssembly:
		rawSc, ds, err = loadAssemblyWithEnv(env, entryPath, entryBytes, scene.Vars{Params: opts.Params, Seed: opts.Seed}, quality)
	}

	res.Dependencies = env.Tracker.List()
	deps := env.SnapshotDeps()
	res.CacheKey = computeFullKey(baseKey, deps)

	if err != nil {
		diag.Sort(ds)
		res.Diagnostics = ds
		return res, err
	}
	if err := env.Ctx.Err(); err != nil {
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

	if err := authorbuild.PrepareAssetScene(rawSc, entryPath, opts); err != nil {
		diag.Sort(ds)
		res.Diagnostics = ds
		return res, err
	}
	diag.Sort(ds)
	finalSc, finalDs, ferr := authorbuild.FinalizeScene(rawSc, ds, nil, opts, quality)
	res.Scene = finalSc
	res.Diagnostics = finalDs
	return res, ferr
}

func loadAssemblyWithEnv(env *authorbuild.SourceEnv, inPath string, raw []byte, vars scene.Vars, quality authorbuild.Quality) (*scene.Scene, []diag.Diagnostic, error) {
	if err := env.Ctx.Err(); err != nil {
		return nil, nil, err
	}
	asmDoc, ds := scene.ParseAssemblyVars(inPath, raw, vars)
	if len(ds) > 0 && diag.HasErrors(ds) {
		return nil, ds, nil
	}
	stem := strings.TrimSuffix(strings.TrimSuffix(authorbuild.BaseOf(env, inPath), ".yaml"), ".yml")
	stem = strings.TrimSuffix(stem, ".assembly")
	if asmDoc.Name == "" {
		asmDoc.Name = authorbuild.SanitizeAssetID(stem)
	}

	type procMat struct {
		res  *scene.ProcTexResult
		tile scene.TileOptions
	}
	procCache := make(map[string]*scene.ProcTexResult)
	getProcMat := func(matName string) (procMat, error) {
		opts, tile, oerr := scene.AssemblyMaterialOptions(asmDoc, matName, func(rel string) (string, []byte, error) {
			p, err := env.ResolveRel(inPath, rel)
			if err != nil {
				return "", nil, err
			}
			raw, err := env.ReadFile(p)
			return p, raw, err
		})
		if oerr != nil {
			return procMat{}, fmt.Errorf("material %q: %w", matName, oerr)
		}
		key := scene.AssemblyMaterialKey(asmDoc, matName)
		if res, ok := procCache[key]; ok {
			return procMat{res, tile}, nil
		}
		if quality == authorbuild.QualityDraft && !(opts.Stack != nil && opts.Stack.IsTrimSheet()) {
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
			if d := max(w, h) / authorbuild.DraftMaxProcTexSize; d > 1 {
				w, h = max(w/d, 64), max(h/d, 64)
			}
			opts.Size, opts.Height = w, h
		}
		res, serr := scene.SynthesizeProcTexCtx(env.Ctx, opts)
		if serr != nil {
			return procMat{}, fmt.Errorf("material %q: %w", matName, serr)
		}
		procCache[key] = res
		return procMat{res, tile}, nil
	}

	loadedParts := make([]scene.LoadedAssemblyPart, 0, len(asmDoc.Parts))
	for i, part := range asmDoc.Parts {
		if err := env.Ctx.Err(); err != nil {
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
			partPath, rerr := env.ResolveRel(inPath, part.Sculpt)
			if rerr != nil {
				return nil, ds, fmt.Errorf("part %q (%s): %w", part.ID, srcRel, rerr)
			}
			partRaw, rerr := env.ReadFile(partPath)
			if rerr != nil {
				return nil, ds, fmt.Errorf("part %q (%s): %w", part.ID, srcRel, rerr)
			}
			sc, pdiags, err = authorbuild.LoadSculptWithEnv(env, partPath, partRaw, part, scene.Vars{Params: part.Params, Seed: asmDoc.Seed, File: inPath, Field: fmt.Sprintf("parts[%d].params", i)}, quality)
		case part.CAD != "":
			srcRel = part.CAD
			partPath, rerr := env.ResolveRel(inPath, part.CAD)
			if rerr != nil {
				return nil, ds, fmt.Errorf("part %q (%s): %w", part.ID, srcRel, rerr)
			}
			partRaw, rerr := env.ReadFile(partPath)
			if rerr != nil {
				return nil, ds, fmt.Errorf("part %q (%s): %w", part.ID, srcRel, rerr)
			}
			sc, pdiags, err = authorbuild.LoadCADWithEnv(env, partPath, partRaw, part.Params, inPath, fmt.Sprintf("parts[%d].params", i), raw)
			// A part with a material is textured by it below.
			if err == nil && quality != authorbuild.QualityDraft && part.Material == "" && sc != nil && !diag.HasErrors(pdiags) {
				err = authorbuild.UnwrapCAD(sc)
			}
		default:
			srcRel = part.Model
			partPath, rerr := env.ResolveRel(inPath, part.Model)
			if rerr != nil {
				return nil, ds, fmt.Errorf("part %q (%s): %w", part.ID, srcRel, rerr)
			}
			sc, pdiags, err = authorbuild.LoadRawModelWithEnv(env, partPath)
			if err == nil && !diag.HasErrors(pdiags) && len(part.HideMaterials) > 0 {
				mRaw, rerr := env.ReadFile(partPath)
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
			if quality == authorbuild.QualityDraft && atlasSize > authorbuild.DraftMaxProcTexSize {
				atlasSize = authorbuild.DraftMaxProcTexSize
			}
			pm.tile.AtlasSize, pm.tile.Repeat = atlasSize, true
			if err := scene.ApplyTiledProcTex(env.Ctx, sc.Built, pm.res, authorbuild.SanitizeAssetID(part.ID+"_"+part.Material), pm.tile); err != nil {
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
