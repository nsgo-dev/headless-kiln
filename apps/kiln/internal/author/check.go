package author

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// UsageError indicates invalid caller options or mismatched file arguments
// (which the CLI reports with ExitUsage).
type UsageError struct{ Msg string }

func (e *UsageError) Error() string { return e.Msg }

func usageErrf(format string, args ...any) error {
	return &UsageError{Msg: fmt.Sprintf(format, args...)}
}

// CheckOptions configures Check and CheckFS.
// The zero value matches `kiln check <path>` with default flags (960x540 viewport).
type CheckOptions struct {
	Camera            string
	Width             int
	Height            int
	ShadowRes         int
	Anim              string
	FPS               int
	Loop              bool
	Params            map[string]float64
	Seed              *int64
	MinClearance      float64
	MinWall           float64
	ColliderTolerance float64
	Budget            scene.BudgetOptions
	// Palette is a .hex palette file every colour a CAD, sculpt or assembly file writes must be from, in place of the file's own palette key.
	Palette string
	// LightmapRes, when > 0, holds a model's meshes, or a scene's lightmap-static objects, in TEXCOORD_1 to a lightmap of that many texels per side (LightmapUVFindings), with MinGutterPx texels between charts.
	LightmapRes int
	MinGutterPx int
}

// CheckResult holds the sorted diagnostics and tracked dependencies from Check or CheckFS.
type CheckResult struct {
	Diagnostics  []diag.Diagnostic
	Dependencies []string
	Collision    *CollisionReport
}

func validateCheckOptions(opts *CheckOptions) error {
	if opts.LightmapRes != 0 && (opts.LightmapRes < lmuvMinResolution || opts.LightmapRes > MaxLightmapCheckResolution) {
		return usageErrf("-lightmap-res must be between %d and %d, got %d", lmuvMinResolution, MaxLightmapCheckResolution, opts.LightmapRes)
	}
	if opts.MinGutterPx < 0 {
		return usageErrf("-min-gutter-px must be >= 0, got %d", opts.MinGutterPx)
	}
	if opts.Width < 0 || opts.Height < 0 || opts.Width > 8192 || opts.Height > 8192 {
		return fmt.Errorf("kiln: viewport size %dx%d out of range", opts.Width, opts.Height)
	}
	if opts.Width == 0 {
		opts.Width = 960
	}
	if opts.Height == 0 {
		opts.Height = 540
	}
	if opts.FPS < 0 || opts.FPS > animcore.MaxFPS {
		return fmt.Errorf("kiln: fps must be between 1 and %d, got %d", animcore.MaxFPS, opts.FPS)
	}
	if opts.FPS == 0 {
		opts.FPS = animcore.DefaultFPS
	}
	if opts.ShadowRes != 0 && (opts.ShadowRes < 16 || opts.ShadowRes > 8192 || (opts.ShadowRes&(opts.ShadowRes-1)) != 0) {
		return fmt.Errorf("kiln: shadow-res must be 0 or a power of two from 16 to 8192, got %d", opts.ShadowRes)
	}
	if math.IsNaN(opts.MinClearance) || math.IsInf(opts.MinClearance, 0) || opts.MinClearance < 0 {
		return fmt.Errorf("kiln: min-clearance must be non-negative metres, got %v", opts.MinClearance)
	}
	if math.IsNaN(opts.MinWall) || math.IsInf(opts.MinWall, 0) || opts.MinWall < 0 {
		return fmt.Errorf("kiln: min-wall must be non-negative metres, got %v", opts.MinWall)
	}
	if math.IsNaN(opts.ColliderTolerance) || math.IsInf(opts.ColliderTolerance, 0) || opts.ColliderTolerance < 0 {
		return fmt.Errorf("kiln: collider-tolerance must be non-negative metres, got %v", opts.ColliderTolerance)
	}
	for k, v := range opts.Params {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("kiln: param %q must be finite, got %v", k, v)
		}
	}
	return nil
}

// Check validates any Kiln-supported source on disk without rendering, matching `kiln check`.
func Check(ctx context.Context, assetPath string, opts CheckOptions) (*CheckResult, error) {
	return checkWithEnv(newDiskEnv(ctx), assetPath, opts)
}

// CheckFS validates any Kiln-supported source inside fsys without rendering, strictly confined to fsys.
func CheckFS(ctx context.Context, fsys fs.FS, name string, opts CheckOptions) (*CheckResult, error) {
	env, err := newFSEnv(ctx, fsys)
	if err != nil {
		return nil, err
	}
	return checkWithEnv(env, name, opts)
}

func checkWithEnv(env *sourceEnv, rawPath string, opts CheckOptions) (*CheckResult, error) {
	if err := env.ctx.Err(); err != nil {
		return &CheckResult{}, err
	}
	if err := validateCheckOptions(&opts); err != nil {
		return &CheckResult{}, err
	}
	entryPath, err := env.normalizeEntry(rawPath)
	if err != nil {
		return &CheckResult{}, err
	}

	// Reject non-scene Kiln/game YAML files with helpful errors matching CLI.
	lower := strings.ToLower(entryPath)
	for _, f := range []struct{ suffix, what, fix string }{
		{".cutscene.yaml", "a cutscene", "pass it with -anim and the scene its scene field names as the argument"},
		{".animation.yaml", "an animation clip", "play it from an animation track of a cutscene passed with -anim, and pass the scene as the argument"},
		{".material.yaml", "a material", "name it in an object's material: in a scene and pass the scene"},
	} {
		if strings.HasSuffix(lower, f.suffix) {
			return &CheckResult{}, usageErrf("%q is %s, not a scene: %s", rawPath, f.what, f.fix)
		}
	}

	kind, ok := DetectKind(entryPath)
	if !ok {
		// Like kiln check, treat other YAML files as scene files so scene schema/parse reports them.
		kind = KindScene
	}

	if len(opts.Params) > 0 && kind != KindCAD && kind != KindSculpt && kind != KindAssembly {
		return &CheckResult{}, usageErrf("-param sets the params of a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file, and %s is not one", rawPath)
	}
	if opts.Seed != nil && kind != KindSculpt && kind != KindAssembly {
		return &CheckResult{}, usageErrf("-seed sets the seed of a *.sculpt.yaml or *.assembly.yaml file, and %s is not one", rawPath)
	}
	if opts.Palette != "" && kind != KindCAD && kind != KindSculpt && kind != KindAssembly {
		return &CheckResult{}, usageErrf("-palette checks the colours of a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file, and %s is not one; check a *.texture.yaml with kiln texture -palette", rawPath)
	}

	switch kind {
	case KindCAD, KindSculpt, KindAssembly, KindModel:
		if opts.Anim != "" {
			return &CheckResult{}, usageErrf("-anim needs a scene, and %s is a model: load the model in a scene to use them", rawPath)
		}
		return checkModelWithEnv(env, entryPath, kind, opts)
	default:
		return checkSceneWithEnv(env, entryPath, opts)
	}
}

func checkSceneWithEnv(env *sourceEnv, entryPath string, opts CheckOptions) (*CheckResult, error) {
	res := &CheckResult{}
	data, err := env.readFile(entryPath)
	if err != nil {
		res.Dependencies = env.tracker.list()
		return res, err
	}

	// 2D scenes follow NSGo Game's 2D loader (matching kiln check on 2D scenes like examples/hop/hop.scene.yaml).
	if scene.IsScene2DBytes(entryPath, data) {
		var (
			sc *scene.Scene
			ds []diag.Diagnostic
		)
		if env.isFS() {
			sc, ds, err = scene.Load2DFS(env.rootFS(), entryPath)
		} else {
			sc, ds, err = scene.Load2D(entryPath)
		}
		if err != nil && !errors.Is(err, scene.ErrNotBuilt) {
			res.Dependencies = env.tracker.list()
			return res, err
		}
		if err != nil && !diag.HasErrors(ds) {
			res.Dependencies = env.tracker.list()
			return res, err
		}
		if opts.Anim != "" && sc != nil && sc.Built2D != nil {
			clip, ads, aerr := loadAnimWithEnv(env, opts.Anim, sc, animimport.Options{FPS: opts.FPS, Loop: opts.Loop})
			if aerr != nil {
				res.Dependencies = env.tracker.list()
				return res, aerr
			}
			ds = append(ds, ads...)
			if clip != nil {
				if verr := validateClipLength(opts.Anim, clip, opts.FPS, opts.Loop); verr != nil {
					res.Dependencies = env.tracker.list()
					return res, verr
				}
			}
		}
		diag.Sort(ds)
		res.Diagnostics = ds
		res.Dependencies = env.tracker.list()
		return res, nil
	}

	// 3D scene check.
	sc, ds, err := scene.LoadBytes(entryPath, data, scene.LoadOptions{
		Camera:  opts.Camera,
		FS:      env.dirFS(dirOf(env, entryPath)),
		Context: env.ctx,
	})
	if err != nil && !errors.Is(err, scene.ErrNotBuilt) {
		res.Dependencies = env.tracker.list()
		return res, err
	}
	if err != nil && !diag.HasErrors(ds) {
		res.Dependencies = env.tracker.list()
		return res, err
	}

	var (
		clip       *animimport.Clip
		animFailed bool
	)
	if opts.Anim != "" && sc != nil {
		var ads []diag.Diagnostic
		var aerr error
		clip, ads, aerr = loadAnimWithEnv(env, opts.Anim, sc, animimport.Options{
			FPS:    opts.FPS,
			Loop:   opts.Loop,
			Aspect: float32(opts.Width) / float32(opts.Height),
		})
		if aerr != nil {
			res.Dependencies = env.tracker.list()
			return res, aerr
		}
		animFailed = diag.HasErrors(ads)
		ds = append(ds, ads...)
		if clip != nil {
			if verr := validateClipLength(opts.Anim, clip, opts.FPS, opts.Loop); verr != nil {
				res.Dependencies = env.tracker.list()
				return res, verr
			}
		}
	}

	if sc != nil && sc.Built != nil {
		inspectOpts := scene.InspectOptions{Width: opts.Width, Height: opts.Height, ShadowRes: opts.ShadowRes}
		if clip != nil {
			_, sds := animimport.Sweep(clip, nil)
			ds = append(ds, sds...)
			clip.Pose(0)
			inspectOpts.Camera, inspectOpts.CameraTrack = CutsceneCamera(clip, 0)
		}
		_, ids := scene.Inspect(sc, inspectOpts)
		ds = append(ds, PoseFindings(ids, animFailed)...)
		if opts.Budget.Active() {
			ds = append(ds, scene.CheckBudget(sc, opts.Budget)...)
		}
		if opts.MinClearance > 0 || opts.MinWall > 0 {
			loc := func(object string, _ cadcore.Vec3) (string, int, int) { return sc.Locate(object, "") }
			ds = append(ds, SpatialFindings(entryPath, SpatialParts(sc), loc, SpatialOptions{
				MinClearance: opts.MinClearance,
				MinWall:      opts.MinWall,
			})...)
		}
		if opts.LightmapRes > 0 {
			ds = append(ds, LightmapUVFindings(entryPath, sc.Built, opts.LightmapRes, opts.MinGutterPx, LightmapStaticObjects(sc), func(o string) (string, int, int) { return sc.Locate(o, "") })...)
		}
		cds, cr := ColliderFindings(entryPath, sc, opts.ColliderTolerance)
		ds = append(ds, cds...)
		res.Collision = cr
	}

	diag.Sort(ds)
	res.Diagnostics = ds
	res.Dependencies = env.tracker.list()
	return res, nil
}

func checkModelWithEnv(env *sourceEnv, entryPath string, kind Kind, opts CheckOptions) (*CheckResult, error) {
	res := &CheckResult{}
	var (
		sc            *scene.Scene
		ds            []diag.Diagnostic
		loc           SpatialLocator
		units         string
		buildFindings func([]diag.Diagnostic) ([]diag.Diagnostic, error)
		err           error
	)

	switch kind {
	case KindCAD:
		raw, rerr := env.readFile(entryPath)
		if rerr != nil {
			res.Dependencies = env.tracker.list()
			return res, rerr
		}
		var asm *cadcompile.CompiledAssembly
		sc, asm, ds, err = compileCADWithEnv(env, entryPath, raw, opts.Params, "", "", nil)
		if err != nil {
			res.Dependencies = env.tracker.list()
			return res, err
		}
		if asm != nil {
			units = asm.Units
			loc = func(object string, _ cadcore.Vec3) (string, int, int) {
				for _, p := range asm.Parts {
					if p.Name == object {
						return "", p.Span.Line, p.Span.Col
					}
				}
				return "", 0, 0
			}
			buildFindings = func(cur []diag.Diagnostic) ([]diag.Diagnostic, error) {
				return append(cur, CADBuildFindings(entryPath, sc, asm)...), nil
			}
		}

	case KindSculpt:
		raw, rerr := env.readFile(entryPath)
		if rerr != nil {
			res.Dependencies = env.tracker.list()
			return res, rerr
		}
		var cs *CompiledSculpt
		cs, ds, err = compileSculptForCheck(env, entryPath, raw, scene.Vars{Params: opts.Params, Seed: opts.Seed})
		if err != nil {
			res.Dependencies = env.tracker.list()
			return res, err
		}
		if cs != nil {
			sc = cs.Scene
			loc = func(_ string, at cadcore.Vec3) (string, int, int) {
				near := cs.Field.NearestPrimitives([3]float64{at.X, at.Y, at.Z}, 1)
				if len(near) == 0 {
					return "", 0, 0
				}
				line, col := scene.SculptFieldLine(cs.Raw, near[0].Path)
				return near[0].Path, line, col
			}
			buildFindings = func(cur []diag.Diagnostic) ([]diag.Diagnostic, error) {
				return SculptBuildFindings(env.ctx, entryPath, cs, cur)
			}
		}

	case KindModel:
		sc, ds, err = loadRawModelWithEnv(env, entryPath)
		if err != nil && !errors.Is(err, scene.ErrNotBuilt) {
			res.Dependencies = env.tracker.list()
			return res, err
		}
		if err != nil && !diag.HasErrors(ds) {
			res.Dependencies = env.tracker.list()
			return res, err
		}
		if sc != nil && sc.Built != nil && !diag.HasErrors(ds) {
			NameModelNodes(sc)
		} else {
			sc = nil
		}

	case KindAssembly:
		raw, rerr := env.readFile(entryPath)
		if rerr != nil {
			res.Dependencies = env.tracker.list()
			return res, rerr
		}
		var doc *scene.AssemblyDoc
		sc, doc, ds, err = loadAssemblyForCheck(env, entryPath, raw, scene.Vars{Params: opts.Params, Seed: opts.Seed})
		if err != nil {
			res.Dependencies = env.tracker.list()
			return res, err
		}
		if sc != nil && doc != nil {
			loc = func(object string, _ cadcore.Vec3) (string, int, int) {
				id, _, _ := strings.Cut(object, "/")
				for i, p := range doc.Parts {
					if p.ID == id {
						field := fmt.Sprintf("parts[%d]", i)
						line, col := loaderr.FindField(raw, field)
						return field, line, col
					}
				}
				return "", 0, 0
			}
		}
	}

	if kind != KindModel {
		pds, perr := paletteFindings(env, entryPath, opts.Palette)
		if perr != nil {
			res.Dependencies = env.tracker.list()
			return res, perr
		}
		ds = append(ds, pds...)
	}

	if sc != nil && sc.Built != nil {
		if opts.MinClearance > 0 || opts.MinWall > 0 {
			ds = append(ds, SpatialFindings(entryPath, SpatialParts(sc), loc, SpatialOptions{
				MinClearance: opts.MinClearance,
				MinWall:      opts.MinWall,
				Units:        units,
			})...)
		}
		if buildFindings != nil {
			ds, err = buildFindings(ds)
			if err != nil {
				res.Dependencies = env.tracker.list()
				return res, err
			}
		}
		if opts.Budget.Active() {
			budgetSc := sc
			switch kind {
			case KindCAD:
				// A CAD file ships with the UVs every build gives it, which the budget's UV and vertex counts see.
				if err := unwrapCAD(sc); err != nil {
					res.Dependencies = env.tracker.list()
					return res, err
				}
			case KindSculpt, KindAssembly:
				// A sculpt or assembly ships as the .glb kiln sculpt or kiln assemble writes: decimated, baked and merged.
				var bds []diag.Diagnostic
				budgetSc, bds, err = shippedBudgetScene(env, kind, entryPath, scene.Vars{Params: opts.Params, Seed: opts.Seed}, ds)
				if err != nil {
					res.Dependencies = env.tracker.list()
					return res, err
				}
				ds = bds
			}
			if budgetSc != nil {
				for _, d := range scene.CheckBudget(budgetSc, opts.Budget) {
					d.File = entryPath
					ds = append(ds, d)
				}
			}
		}
		if opts.LightmapRes > 0 {
			ds = append(ds, LightmapUVFindings(entryPath, sc.Built, opts.LightmapRes, opts.MinGutterPx, nil, nil)...)
		}
		cds, cr := ColliderFindings(entryPath, sc, opts.ColliderTolerance)
		ds = append(ds, cds...)
		res.Collision = cr
	}

	diag.Sort(ds)
	res.Diagnostics = ds
	res.Dependencies = env.tracker.list()
	return res, nil
}

// PaletteFindings lints the colours the CAD, sculpt or assembly file at path writes against palette, or its own palette key when palette is "", for kiln check paths that do not go through Check.
func PaletteFindings(ctx context.Context, path, palette string) ([]diag.Diagnostic, error) {
	return paletteFindings(newDiskEnv(ctx), path, palette)
}

// paletteFindings lints the colours the YAML file at entryPath writes against palette, or when that is "" against the palette its own palette key names, relative to it; with neither it finds nothing. A palette file that cannot be read or parsed is a schema error on the file.
func paletteFindings(env *sourceEnv, entryPath, palette string) ([]diag.Diagnostic, error) {
	raw, err := env.readFile(entryPath)
	if err != nil {
		return nil, err
	}
	palPath := palette
	if palPath == "" {
		ref := scene.PaletteRef(raw)
		if ref == "" {
			return nil, nil
		}
		if palPath, err = env.resolveRel(entryPath, ref); err != nil {
			return nil, err
		}
	}
	palRaw, err := env.readFile(palPath)
	var pal *scene.Palette
	if err == nil {
		pal, err = scene.ParsePalette(palPath, palRaw)
	}
	if err != nil {
		if palette != "" {
			return nil, usageErrf("-palette: %v", err)
		}
		line, col := loaderr.FindField(raw, "palette")
		return []diag.Diagnostic{{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: entryPath, Line: line, Column: col, Field: "palette", Message: err.Error(), Fix: "point palette at a .hex file of RRGGBB lines, relative to this file"}}, nil
	}
	return scene.LintPalette(entryPath, raw, pal), nil
}

func compileSculptForCheck(env *sourceEnv, srcPath string, raw []byte, vars scene.Vars) (*CompiledSculpt, []diag.Diagnostic, error) {
	if err := env.ctx.Err(); err != nil {
		return nil, nil, err
	}
	sdoc, ds := scene.ParseSculptVars(srcPath, raw, vars)
	if diag.HasErrors(ds) {
		return nil, ds, nil
	}
	docCopy := *sdoc
	if docCopy.Name == "" {
		stem := strings.TrimSuffix(strings.TrimSuffix(baseOf(env, srcPath), ".yaml"), ".yml")
		stem = strings.TrimSuffix(stem, ".sculpt")
		docCopy.Name = sanitizeAssetID(stem)
	}
	field, err := scene.CompileSculptCtx(env.ctx, &docCopy, 0)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, ds, err
		}
		return nil, []diag.Diagnostic{scene.SculptDiagnostic(srcPath, raw, err)}, nil
	}
	cs := &CompiledSculpt{Field: field, Raw: raw}
	if field.HasShells() {
		var surf scene.SculptSurfaces
		if cs.Scene, surf, err = scene.BuildSculptShellSceneCtx(env.ctx, docCopy.Name, field, scene.SculptSurfaceOptions{}); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, ds, err
			}
			return nil, []diag.Diagnostic{scene.SculptDiagnostic(srcPath, raw, err)}, nil
		}
		cs.Shells, cs.Extraction = surf.Shells, surf.Extraction
	} else {
		mesh, _, ext, err := field.PolygonizeStatsCtx(env.ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, ds, err
			}
			return nil, []diag.Diagnostic{scene.SculptDiagnostic(srcPath, raw, err)}, nil
		}
		cs.Scene, cs.Extraction = scene.WrapSculptAsScene(docCopy.Name, []scenemodel.Part{{Mesh: mesh, Material: field.BaseMaterial()}}), ext
	}
	return cs, ds, nil
}

func loadAssemblyForCheck(env *sourceEnv, inPath string, raw []byte, vars scene.Vars) (*scene.Scene, *scene.AssemblyDoc, []diag.Diagnostic, error) {
	asmDoc, ds := scene.ParseAssemblyVars(inPath, raw, vars)
	if diag.HasErrors(ds) || asmDoc == nil {
		return nil, nil, ds, nil
	}
	loadedParts := make([]scene.LoadedAssemblyPart, 0, len(asmDoc.Parts))
	for i, part := range asmDoc.Parts {
		if err := env.ctx.Err(); err != nil {
			return nil, nil, ds, err
		}
		var (
			sc     *scene.Scene
			pdiags []diag.Diagnostic
			err    error
		)
		switch {
		case part.Sculpt != "":
			partPath, rerr := env.resolveRel(inPath, part.Sculpt)
			if rerr != nil {
				return nil, nil, ds, fmt.Errorf("part %q: %w", part.ID, rerr)
			}
			partRaw, rerr := env.readFile(partPath)
			if rerr != nil {
				return nil, nil, ds, fmt.Errorf("part %q: %w", part.ID, rerr)
			}
			cs, sds, serr := compileSculptForCheck(env, partPath, partRaw, scene.Vars{Params: part.Params, Seed: asmDoc.Seed, File: inPath, Field: fmt.Sprintf("parts[%d].params", i)})
			if serr != nil {
				return nil, nil, ds, fmt.Errorf("part %q: %w", part.ID, serr)
			}
			pdiags = sds
			if cs != nil {
				pdiags, err = SculptBuildFindings(env.ctx, partPath, cs, pdiags)
				sc = cs.Scene
			}
		case part.CAD != "":
			partPath, rerr := env.resolveRel(inPath, part.CAD)
			if rerr != nil {
				return nil, nil, ds, fmt.Errorf("part %q: %w", part.ID, rerr)
			}
			partRaw, rerr := env.readFile(partPath)
			if rerr != nil {
				return nil, nil, ds, fmt.Errorf("part %q: %w", part.ID, rerr)
			}
			sc, _, pdiags, err = compileCADWithEnv(env, partPath, partRaw, part.Params, inPath, fmt.Sprintf("parts[%d].params", i), raw)
		default:
			partPath, rerr := env.resolveRel(inPath, part.Model)
			if rerr != nil {
				return nil, nil, ds, fmt.Errorf("part %q: %w", part.ID, rerr)
			}
			sc, pdiags, err = loadRawModelWithEnv(env, partPath)
			if err != nil && errors.Is(err, scene.ErrNotBuilt) && diag.HasErrors(pdiags) {
				err = nil
			}
		}
		ds = append(ds, pdiags...)
		if err != nil {
			return nil, nil, ds, fmt.Errorf("part %q: %w", part.ID, err)
		}
		if diag.HasErrors(pdiags) || sc == nil || sc.Built == nil {
			return nil, nil, ds, nil
		}
		multi := len(sc.Built.Drawables) > 1
		for _, d := range sc.Built.Drawables {
			if d == nil {
				continue
			}
			if !multi || d.Object == "" || d.Object == part.ID {
				d.Object = part.ID
			} else {
				d.Object = part.ID + "/" + d.Object
			}
		}
		loadedParts = append(loadedParts, scene.LoadedAssemblyPart{Spec: part, Scene: sc})
	}
	mergedSc, _, rds, err := scene.MergeAssemblyParts(inPath, asmDoc.Name, loadedParts)
	ds = append(ds, rds...)
	if err != nil {
		return nil, nil, ds, err
	}
	syncBuiltIDs(mergedSc.Built)
	return mergedSc, asmDoc, ds, nil
}

func loadAnimWithEnv(env *sourceEnv, animPath string, sc *scene.Scene, opts animimport.Options) (*animimport.Clip, []diag.Diagnostic, error) {
	if env.isFS() {
		clean, err := env.resolveConfined(animPath)
		if err != nil {
			return nil, nil, err
		}
		return animimport.LoadFS(env.rootFS(), clean, sc, opts)
	}
	// Record the cutscene file itself and any animation files it references; load it under the caller's spelling so diagnostics name it as given.
	if raw, err := env.readFile(animPath); err == nil {
		_ = raw
	}
	clip, ds, err := animimport.Load(animPath, sc, opts)
	if clip != nil {
		for _, a := range clip.Anims {
			if a != nil && a.File != "" {
				env.tracker.recordSeen(filepath.Clean(a.File))
			}
		}
	}
	return clip, ds, err
}

func validateClipLength(animPath string, clip *animimport.Clip, fps int, loop bool) error {
	length := clip.Length()
	switch {
	case clip.Frames < 1:
		return usageErrf("%s is %v long, less than one frame at -fps %d", animPath, length, fps)
	case loop && !clip.FramesExact():
		return usageErrf("-loop needs a length that is a whole number of frames: %s is %v long, %.4g frames at -fps %d; change its length or -fps", animPath, length, length.Seconds()*float64(fps), fps)
	}
	return nil
}

// PoseFindings drops framing findings that depend on object positions when an animation failed to load.
func PoseFindings(ds []diag.Diagnostic, animFailed bool) []diag.Diagnostic {
	if !animFailed {
		return ds
	}
	return slices.DeleteFunc(ds, func(d diag.Diagnostic) bool {
		switch d.Code {
		case diag.CodeFloatingPart, diag.CodeOutsideView, diag.CodeBehindCamera, diag.CodeTooSmall, diag.CodeCameraInside:
			return true
		}
		return false
	})
}

// CutsceneCamera returns the cutscene camera at t and its track label, or nil when the scene's own camera applies.
func CutsceneCamera(clip *animimport.Clip, t time.Duration) (*scene3d.Camera, string) {
	if cam, ok := clip.Camera(t); ok {
		return cam, clip.CameraTrack(t)
	}
	return nil, ""
}
