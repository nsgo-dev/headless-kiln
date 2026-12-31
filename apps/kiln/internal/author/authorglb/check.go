package authorglb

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scene2d"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneinspect"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepalette"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenestable"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefloristry"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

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
	Budget            sceneprop.BudgetOptions
	// Palette is a .hex palette file every colour a CAD, sculpt or assembly file writes must be from, in place of the file's own palette key.
	Palette string
	// LightmapRes, when > 0, holds a model's meshes, or a scene's lightmap-static objects, in TEXCOORD_1 to a lightmap of that many texels per side (LightmapUVFindings), with MinGutterPx texels between charts.
	LightmapRes int
	MinGutterPx int
	// Coplanar adds CoplanarFindings to a scene's check; a model's check always has them, while a scene's objects often sink into one another along a shared face plane, as a crate into a table, so its z-fighting is opt-in.
	Coplanar bool
}

// CheckResult holds the sorted diagnostics and tracked dependencies from Check or CheckFS.
type CheckResult struct {
	Diagnostics  []diag.Diagnostic
	Dependencies []string
	Collision    *authormeshchest.CollisionReport
	// BudgetScore is the score from 0 to 100 of a model held to the platform profile Budget names (GameReadyFindings); nil for a scene or when it names none.
	BudgetScore *int
	// ModelBuilt is whether a model or source file built, so its geometry was checked; false for a scene.
	ModelBuilt bool
}

func validateCheckOptions(opts *CheckOptions) error {
	if opts.LightmapRes != 0 && (opts.LightmapRes < authormeshbook.LmuvMinResolution || opts.LightmapRes > authorcore.MaxLightmapCheckResolution) {
		return authorcore.UsageErrf("-lightmap-res must be between %d and %d, got %d", authormeshbook.LmuvMinResolution, authorcore.MaxLightmapCheckResolution, opts.LightmapRes)
	}
	if opts.MinGutterPx < 0 {
		return authorcore.UsageErrf("-min-gutter-px must be >= 0, got %d", opts.MinGutterPx)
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
	return checkWithEnv(authorbuild.NewDiskEnv(ctx), assetPath, opts)
}

// CheckFS validates any Kiln-supported source inside fsys without rendering, strictly confined to fsys.
func CheckFS(ctx context.Context, fsys fs.FS, name string, opts CheckOptions) (*CheckResult, error) {
	env, err := authorbuild.NewFSEnv(ctx, fsys)
	if err != nil {
		return nil, err
	}
	return checkWithEnv(env, name, opts)
}

func checkWithEnv(env *authorbuild.SourceEnv, rawPath string, opts CheckOptions) (*CheckResult, error) {
	if err := env.Ctx.Err(); err != nil {
		return &CheckResult{}, err
	}
	if err := validateCheckOptions(&opts); err != nil {
		return &CheckResult{}, err
	}
	entryPath, err := env.NormalizeEntry(rawPath)
	if err != nil {
		return &CheckResult{}, err
	}

	// Reject kiln's and NSGo Game's other files with the errors the CLI gives.
	if msg, ok := authoruv.NotSceneMessage(rawPath); ok {
		return &CheckResult{}, authorcore.UsageErrf("%s", msg)
	}

	kind, ok := authorbuild.DetectKind(entryPath)
	if !ok {
		switch strings.ToLower(filepath.Ext(entryPath)) {
		case ".yaml", ".yml", ".json", "":
			// Like kiln check, treat other YAML files as scene files so scene schema/parse reports them.
			kind = authorbuild.KindScene
		default:
			// Read as a scene, a binary model fails as undecodable YAML, which hides the mistake.
			return &CheckResult{}, authorcore.UsageErrf("%q is no scene, Kiln source file or model Check reads: it reads YAML files and .glb, .gltf, .obj and .stl models; convert other models to .glb with kiln convert", rawPath)
		}
	}

	if len(opts.Params) > 0 && kind != authorbuild.KindCAD && kind != authorbuild.KindSculpt && kind != authorbuild.KindAssembly {
		return &CheckResult{}, authorcore.UsageErrf("-param sets the params of a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file, and %s is not one", rawPath)
	}
	if opts.Seed != nil && kind != authorbuild.KindSculpt && kind != authorbuild.KindAssembly {
		return &CheckResult{}, authorcore.UsageErrf("-seed sets the seed of a *.sculpt.yaml or *.assembly.yaml file, and %s is not one", rawPath)
	}
	if opts.Palette != "" && kind != authorbuild.KindCAD && kind != authorbuild.KindSculpt && kind != authorbuild.KindAssembly {
		return &CheckResult{}, authorcore.UsageErrf("-palette checks the colours of a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file, and %s is not one; check a *.texture.yaml with kiln texture -palette", rawPath)
	}

	switch kind {
	case authorbuild.KindCAD, authorbuild.KindSculpt, authorbuild.KindAssembly, authorbuild.KindModel:
		if opts.Anim != "" {
			return &CheckResult{}, authorcore.UsageErrf("-anim needs a scene, and %s is a model: load the model in a scene to use them", rawPath)
		}
		return checkModelWithEnv(env, entryPath, kind, opts)
	default:
		return checkSceneWithEnv(env, entryPath, opts)
	}
}

func checkSceneWithEnv(env *authorbuild.SourceEnv, entryPath string, opts CheckOptions) (*CheckResult, error) {
	res := &CheckResult{}
	data, err := env.ReadFile(entryPath)
	if err != nil {
		res.Dependencies = env.Tracker.List()
		return res, err
	}

	// 2D scenes follow NSGo Game's 2D loader (matching kiln check on 2D scenes like examples/hop/hop.scene.yaml).
	if scenefbx.IsScene2DBytes(entryPath, data) {
		var (
			sc *sceneclothedit1.Scene
			ds []diag.Diagnostic
		)
		if env.IsFS() {
			sc, ds, err = scene2d.Load2DFS(env.RootFS(), entryPath)
		} else {
			sc, ds, err = scene2d.Load2D(entryPath)
		}
		if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
			res.Dependencies = env.Tracker.List()
			return res, err
		}
		if err != nil && !diag.HasErrors(ds) {
			res.Dependencies = env.Tracker.List()
			return res, err
		}
		if opts.Anim != "" && sc != nil && sc.Built2D != nil {
			clip, ads, aerr := loadAnimWithEnv(env, opts.Anim, sc, animimport.Options{FPS: opts.FPS, Loop: opts.Loop})
			if aerr != nil {
				res.Dependencies = env.Tracker.List()
				return res, aerr
			}
			ds = append(ds, ads...)
			if clip != nil {
				if verr := validateClipLength(opts.Anim, clip, opts.FPS, opts.Loop); verr != nil {
					res.Dependencies = env.Tracker.List()
					return res, verr
				}
			}
		}
		diag.Sort(ds)
		res.Diagnostics = ds
		res.Dependencies = env.Tracker.List()
		return res, nil
	}

	// 3D scene check.
	sc, ds, err := sceneclothedit1.LoadBytes(entryPath, data, scenecore2.LoadOptions{
		Camera:  opts.Camera,
		FS:      env.DirFS(authorbuild.DirOf(env, entryPath)),
		Context: env.Ctx,
	})
	if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
		res.Dependencies = env.Tracker.List()
		return res, err
	}
	if err != nil && !diag.HasErrors(ds) {
		res.Dependencies = env.Tracker.List()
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
			res.Dependencies = env.Tracker.List()
			return res, aerr
		}
		animFailed = diag.HasErrors(ads)
		ds = append(ds, ads...)
		if clip != nil {
			if verr := validateClipLength(opts.Anim, clip, opts.FPS, opts.Loop); verr != nil {
				res.Dependencies = env.Tracker.List()
				return res, verr
			}
		}
	}

	if sc != nil && sc.Built != nil {
		inspectOpts := scenescatter.InspectOptions{Width: opts.Width, Height: opts.Height, ShadowRes: opts.ShadowRes}
		if clip != nil {
			_, sds := animimport.Sweep(clip, nil)
			ds = append(ds, sds...)
			clip.Pose(0)
			inspectOpts.Camera, inspectOpts.CameraTrack = CutsceneCamera(clip, 0)
			inspectOpts.AnimatedBy = clip.AnimatedBy
		}
		_, ids := sceneinspect.Inspect(sc, inspectOpts)
		ds = append(ds, PoseFindings(ids, animFailed)...)
		if opts.Budget.Active() {
			ds = append(ds, sceneprop.CheckBudget(sc, opts.Budget)...)
		}
		if opts.MinClearance > 0 || opts.MinWall > 0 {
			loc := func(object string, _ cadcore.Vec3) (string, int, int) { return sc.Locate(object, "") }
			ds = append(ds, SpatialFindings(entryPath, SpatialParts(sc), loc, SpatialOptions{
				MinClearance: opts.MinClearance,
				MinWall:      opts.MinWall,
			})...)
		}
		if opts.LightmapRes > 0 {
			ds = append(ds, LightmapUVFindings(entryPath, sc.Built, opts.LightmapRes, opts.MinGutterPx, sceneinspect.LightmapStaticObjects(sc), func(o string) (string, int, int) { return sc.Locate(o, "") })...)
		}
		cds, cr := authormeshchest.ColliderFindings(entryPath, sc, opts.ColliderTolerance)
		ds = append(ds, cds...)
		res.Collision = cr
		if opts.Coplanar {
			ds = append(ds, CoplanarFindings(entryPath, sc, func(object string, _ cadcore.Vec3) (string, int, int) { return sc.Locate(object, "") })...)
		}
	}

	diag.Sort(ds)
	res.Diagnostics = ds
	res.Dependencies = env.Tracker.List()
	return res, nil
}

func checkModelWithEnv(env *authorbuild.SourceEnv, entryPath string, kind authorbuild.Kind, opts CheckOptions) (*CheckResult, error) {
	res := &CheckResult{}
	var (
		sc            *sceneclothedit1.Scene
		ds            []diag.Diagnostic
		loc           SpatialLocator
		units         string
		buildFindings func([]diag.Diagnostic) ([]diag.Diagnostic, error)
		err           error
	)

	switch kind {
	case authorbuild.KindCAD:
		raw, rerr := env.ReadFile(entryPath)
		if rerr != nil {
			res.Dependencies = env.Tracker.List()
			return res, rerr
		}
		var asm *cadcompile.CompiledAssembly
		sc, asm, ds, err = authorbuild.CompileCADWithEnv(env, entryPath, raw, opts.Params, "", "", nil)
		if err != nil {
			res.Dependencies = env.Tracker.List()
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
				cur = append(cur, CADBuildFindings(entryPath, sc, asm)...)
				if !asm.FinishedEdges {
					cur = append(cur, SharpEdgesFinding(entryPath, sc, func(float64) string { return "add edges: true at the top of the file" })...)
				}
				return cur, nil
			}
		}

	case authorbuild.KindSculpt:
		raw, rerr := env.ReadFile(entryPath)
		if rerr != nil {
			res.Dependencies = env.Tracker.List()
			return res, rerr
		}
		var cs *CompiledSculpt
		cs, ds, err = compileSculptForCheck(env, entryPath, raw, scenecore3.Vars{Params: opts.Params, Seed: opts.Seed})
		if err != nil {
			res.Dependencies = env.Tracker.List()
			return res, err
		}
		if cs != nil {
			sc = cs.Scene
			loc = func(_ string, at cadcore.Vec3) (string, int, int) {
				near := cs.Field.NearestPrimitives([3]float64{at.X, at.Y, at.Z}, 1)
				if len(near) == 0 {
					return "", 0, 0
				}
				line, col := scenesculpt.SculptFieldLine(cs.Raw, near[0].Path)
				return near[0].Path, line, col
			}
			buildFindings = func(cur []diag.Diagnostic) ([]diag.Diagnostic, error) {
				return SculptBuildFindings(env.Ctx, entryPath, cs, cur)
			}
		}

	case authorbuild.KindModel:
		sc, ds, err = authorbuild.LoadRawModelWithEnv(env, entryPath)
		if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
			res.Dependencies = env.Tracker.List()
			return res, err
		}
		if err != nil && !diag.HasErrors(ds) {
			res.Dependencies = env.Tracker.List()
			return res, err
		}
		if sc != nil && sc.Built != nil && !diag.HasErrors(ds) {
			NameModelNodes(sc)
		} else {
			sc = nil
		}

	case authorbuild.KindAssembly:
		raw, rerr := env.ReadFile(entryPath)
		if rerr != nil {
			res.Dependencies = env.Tracker.List()
			return res, rerr
		}
		var doc *sceneassembly.AssemblyDoc
		sc, doc, ds, err = loadAssemblyForCheck(env, entryPath, raw, scenecore3.Vars{Params: opts.Params, Seed: opts.Seed})
		if err != nil {
			res.Dependencies = env.Tracker.List()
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

	if kind != authorbuild.KindModel {
		pds, perr := paletteFindings(env, entryPath, opts.Palette)
		if perr != nil {
			res.Dependencies = env.Tracker.List()
			return res, perr
		}
		ds = append(ds, pds...)
	}

	if sc != nil && sc.Built != nil {
		res.ModelBuilt = true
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
				res.Dependencies = env.Tracker.List()
				return res, err
			}
		}
		if opts.Budget.Active() {
			budgetSc := sc
			switch kind {
			case authorbuild.KindCAD:
				// A CAD file ships with the UVs every build gives it, which the budget's UV and vertex counts see.
				if err := authorbuild.UnwrapCAD(sc); err != nil {
					res.Dependencies = env.Tracker.List()
					return res, err
				}
			case authorbuild.KindSculpt, authorbuild.KindAssembly:
				// A sculpt or assembly ships as the .glb kiln sculpt or kiln assemble writes: decimated, baked and merged.
				var bds []diag.Diagnostic
				budgetSc, bds, err = shippedBudgetScene(env, kind, entryPath, scenecore3.Vars{Params: opts.Params, Seed: opts.Seed}, ds)
				if err != nil {
					res.Dependencies = env.Tracker.List()
					return res, err
				}
				ds = bds
			}
			if budgetSc != nil {
				bds, score, err := BudgetFindings(entryPath, budgetSc, opts.Budget)
				if err == nil && opts.Budget.GLBLimits() {
					var glb []byte
					if glb, err = ModelGLB(entryPath, budgetSc); err == nil {
						var gds []diag.Diagnostic
						gds, err = GLBBudgetFindings(entryPath, glb, opts.Budget)
						bds = append(bds, gds...)
					}
				}
				if err != nil {
					res.Dependencies = env.Tracker.List()
					return res, err
				}
				ds, res.BudgetScore = append(ds, bds...), score
			}
		}
		if kind == authorbuild.KindModel {
			// A source file's triangles are not those of the .glb it builds, so only a finished model is judged by them unasked.
			ds = append(ds, DegenerateWarnings(entryPath, sc, opts.Budget)...)
			ds = append(ds, SharpEdgesFinding(entryPath, sc, func(size float64) string {
				return fmt.Sprintf("add edges: true to the CAD file it was built from, or run kiln bevel -width %.2g -segments 2", 0.005*size)
			})...)
		}
		if opts.LightmapRes > 0 {
			ds = append(ds, LightmapUVFindings(entryPath, sc.Built, opts.LightmapRes, opts.MinGutterPx, nil, nil)...)
		}
		cds, cr := authormeshchest.ColliderFindings(entryPath, sc, opts.ColliderTolerance)
		ds = append(ds, cds...)
		res.Collision = cr
		ds = append(ds, CoplanarFindings(entryPath, sc, loc)...)
	}

	diag.Sort(ds)
	res.Diagnostics = ds
	res.Dependencies = env.Tracker.List()
	return res, nil
}

// PaletteFindings lints the colours the CAD, sculpt or assembly file at path writes against palette, or its own palette key when palette is "", for kiln check paths that do not go through Check.
func PaletteFindings(ctx context.Context, path, palette string) ([]diag.Diagnostic, error) {
	return paletteFindings(authorbuild.NewDiskEnv(ctx), path, palette)
}

// paletteFindings lints the colours the YAML file at entryPath writes against palette, or when that is "" against the palette its own palette key names, relative to it; with neither it finds nothing. A palette file that cannot be read or parsed is a schema error on the file.
func paletteFindings(env *authorbuild.SourceEnv, entryPath, palette string) ([]diag.Diagnostic, error) {
	raw, err := env.ReadFile(entryPath)
	if err != nil {
		return nil, err
	}
	palPath := palette
	if palPath == "" {
		ref := scenepalette.PaletteRef(raw)
		if ref == "" {
			return nil, nil
		}
		if palPath, err = env.ResolveRel(entryPath, ref); err != nil {
			return nil, err
		}
	}
	palRaw, err := env.ReadFile(palPath)
	var pal *scenepalette.Palette
	if err == nil {
		pal, err = scenepalette.ParsePalette(palPath, palRaw)
	}
	if err != nil {
		if palette != "" {
			return nil, authorcore.UsageErrf("-palette: %v", err)
		}
		line, col := loaderr.FindField(raw, "palette")
		return []diag.Diagnostic{{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: entryPath, Line: line, Column: col, Field: "palette", Message: err.Error(), Fix: "point palette at a .hex file of RRGGBB lines, relative to this file"}}, nil
	}
	return scenepalette.LintPalette(entryPath, raw, pal), nil
}

func compileSculptForCheck(env *authorbuild.SourceEnv, srcPath string, raw []byte, vars scenecore3.Vars) (*CompiledSculpt, []diag.Diagnostic, error) {
	if err := env.Ctx.Err(); err != nil {
		return nil, nil, err
	}
	sdoc, ds := sceneparams.ParseSculptVars(srcPath, raw, vars)
	if diag.HasErrors(ds) {
		return nil, ds, nil
	}
	docCopy := *sdoc
	if docCopy.Name == "" {
		stem := strings.TrimSuffix(strings.TrimSuffix(authorbuild.BaseOf(env, srcPath), ".yaml"), ".yml")
		stem = strings.TrimSuffix(stem, ".sculpt")
		docCopy.Name = authorbuild.SanitizeAssetID(stem)
	}
	field, err := sceneclothedit2.CompileSculptCtx(env.Ctx, &docCopy, 0)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, ds, err
		}
		return nil, sceneclothedit2.SculptErrorDiagnostics(env.Ctx, srcPath, raw, &docCopy, 0, err), nil
	}
	shapes, err := scenestable.CompileSculptShapes(&docCopy, 0, field)
	if err != nil {
		return nil, []diag.Diagnostic{scenesculpt.SculptDiagnostic(srcPath, raw, err)}, nil
	}
	cs := &CompiledSculpt{Field: field, Raw: raw, Shapes: shapes}
	if field.HasShells() {
		var surf scenesculpt.SculptSurfaces
		if cs.Scene, surf, err = scenefloristry.BuildSculptShellSceneCtx(env.Ctx, docCopy.Name, field, scenesculpt.SculptSurfaceOptions{}); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, ds, err
			}
			return nil, []diag.Diagnostic{scenesculpt.SculptDiagnostic(srcPath, raw, err)}, nil
		}
		cs.Shells, cs.Extraction = surf.Shells, surf.Extraction
	} else {
		mesh, _, ext, err := field.PolygonizeStatsCtx(env.Ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, ds, err
			}
			return nil, []diag.Diagnostic{scenesculpt.SculptDiagnostic(srcPath, raw, err)}, nil
		}
		cs.Scene, cs.Extraction = sceneclothedit2.WrapSculptAsScene(docCopy.Name, []scenemodel.Part{{Mesh: mesh, Material: field.BaseMaterial()}}), ext
	}
	return cs, ds, nil
}

func loadAssemblyForCheck(env *authorbuild.SourceEnv, inPath string, raw []byte, vars scenecore3.Vars) (*sceneclothedit1.Scene, *sceneassembly.AssemblyDoc, []diag.Diagnostic, error) {
	asmDoc, ds := sceneassembly.ParseAssemblyVars(inPath, raw, vars)
	if diag.HasErrors(ds) || asmDoc == nil {
		return nil, nil, ds, nil
	}
	ds = append(ds, formspec.AngleUnits(inPath, raw, "assembly")...)
	loadedParts := make([]sceneassembly.LoadedAssemblyPart, 0, len(asmDoc.Parts))
	for i, part := range asmDoc.Parts {
		if err := env.Ctx.Err(); err != nil {
			return nil, nil, ds, err
		}
		var (
			sc     *sceneclothedit1.Scene
			pdiags []diag.Diagnostic
			err    error
		)
		switch {
		case part.Sculpt != "":
			partPath, rerr := env.ResolveRel(inPath, part.Sculpt)
			if rerr != nil {
				return nil, nil, ds, fmt.Errorf("part %q: %w", part.ID, rerr)
			}
			partRaw, rerr := env.ReadFile(partPath)
			if rerr != nil {
				return nil, nil, ds, fmt.Errorf("part %q: %w", part.ID, rerr)
			}
			cs, sds, serr := compileSculptForCheck(env, partPath, partRaw, scenecore3.Vars{Params: part.Params, Seed: asmDoc.Seed, File: inPath, Field: fmt.Sprintf("parts[%d].params", i)})
			if serr != nil {
				return nil, nil, ds, fmt.Errorf("part %q: %w", part.ID, serr)
			}
			pdiags = sds
			if cs != nil {
				pdiags, err = SculptBuildFindings(env.Ctx, partPath, cs, pdiags)
				sc = cs.Scene
			}
		case part.CAD != "":
			partPath, rerr := env.ResolveRel(inPath, part.CAD)
			if rerr != nil {
				return nil, nil, ds, fmt.Errorf("part %q: %w", part.ID, rerr)
			}
			partRaw, rerr := env.ReadFile(partPath)
			if rerr != nil {
				return nil, nil, ds, fmt.Errorf("part %q: %w", part.ID, rerr)
			}
			sc, _, pdiags, err = authorbuild.CompileCADWithEnv(env, partPath, partRaw, part.Params, inPath, fmt.Sprintf("parts[%d].params", i), raw)
		default:
			partPath, rerr := env.ResolveRel(inPath, part.Model)
			if rerr != nil {
				return nil, nil, ds, fmt.Errorf("part %q: %w", part.ID, rerr)
			}
			sc, pdiags, err = authorbuild.LoadRawModelWithEnv(env, partPath)
			if err != nil && errors.Is(err, scenecore2.ErrNotBuilt) && diag.HasErrors(pdiags) {
				err = nil
			}
			if err == nil && !diag.HasErrors(pdiags) && len(part.HideMaterials) > 0 {
				var hds []diag.Diagnostic
				hds, err = hidePartMaterials(env, sc, inPath, raw, i, part, partPath)
				pdiags = append(pdiags, hds...)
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
		loadedParts = append(loadedParts, sceneassembly.LoadedAssemblyPart{Spec: part, Scene: sc})
	}
	mergedSc, _, rds, err := sceneface.MergeAssemblyParts(inPath, asmDoc.Name, loadedParts)
	ds = append(ds, rds...)
	if err != nil {
		return nil, nil, ds, err
	}
	authorbuild.SyncSceneIDs(mergedSc)
	return mergedSc, asmDoc, ds, nil
}

func loadAnimWithEnv(env *authorbuild.SourceEnv, animPath string, sc *sceneclothedit1.Scene, opts animimport.Options) (*animimport.Clip, []diag.Diagnostic, error) {
	if env.IsFS() {
		clean, err := env.ResolveConfined(animPath)
		if err != nil {
			return nil, nil, err
		}
		return animimport.LoadFS(env.RootFS(), clean, sc, opts)
	}
	// Record the cutscene file itself and any animation files it references; load it under the caller's spelling so diagnostics name it as given.
	if raw, err := env.ReadFile(animPath); err == nil {
		_ = raw
	}
	clip, ds, err := animimport.Load(animPath, sc, opts)
	if clip != nil {
		for _, a := range clip.Anims {
			if a != nil && a.File != "" {
				env.Tracker.RecordSeen(filepath.Clean(a.File))
			}
		}
	}
	return clip, ds, err
}

func validateClipLength(animPath string, clip *animimport.Clip, fps int, loop bool) error {
	length := clip.Length()
	switch {
	case clip.Frames < 1:
		return authorcore.UsageErrf("%s is %v long, less than one frame at -fps %d", animPath, length, fps)
	case loop && !clip.FramesExact():
		return authorcore.UsageErrf("-loop needs a length that is a whole number of frames: %s is %v long, %.4g frames at -fps %d; change its length or -fps", animPath, length, length.Seconds()*float64(fps), fps)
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
