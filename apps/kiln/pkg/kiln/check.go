package kiln

import (
	"context"
	"fmt"
	"io/fs"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// BudgetOptions configures optional game-asset budget checks in Check and CheckFS.
//
// A *.cad.yaml file is measured as kiln cad writes it, UVs included. A *.sculpt.yaml or *.assembly.yaml file is measured on the library's own build of it, not on the .glb kiln sculpt or kiln assemble writes: the library skips those commands' decimation to a sculpt's triangles, map baking and material merging, which live in the CLI and read files outside an fs.FS, so it can measure several times the triangles and materials the shipped file has. kiln check -budget measures the shipped .glb (https://github.com/nsgo-dev/headless-kiln/issues/197).
type BudgetOptions struct {
	// Preset selects a built-in budget: "mobile", "desktop", or "hero".
	Preset string
	// MaxTriangles fails if visible triangles exceed this limit (overrides Preset when > 0).
	MaxTriangles int
	// MaxMaterials fails if distinct materials exceed this limit (overrides Preset when > 0).
	MaxMaterials int
	// MaxBones fails if total skin bones exceed this limit (overrides Preset when > 0).
	MaxBones int
	// RequireUV fails if any visible mesh part lacks UV coordinates.
	RequireUV bool
	// RequireWatertight fails if any visible mesh is non-watertight or has inverted winding.
	RequireWatertight bool
	// RequireGrounded fails if the asset bottom minY deviates from y=0 by more than 0.01 m.
	RequireGrounded bool
	// MaxVertices fails if visible vertices, after seams split them, exceed this limit (overrides Preset when > 0).
	MaxVertices int
	// MaxDrawCalls fails if visible mesh parts, one draw call each, exceed this limit (overrides Preset when > 0).
	MaxDrawCalls int
	// MaxTextureSize fails if a texture's longer side exceeds this many texels (overrides Preset when > 0).
	MaxTextureSize int
	// MaxTextureMB fails if the textures' estimated GPU memory, block-compressed at a byte per texel with full mip chains, exceeds this many MiB (overrides Preset when > 0).
	MaxTextureMB float64
	// MaxTexelSpread fails if the highest texel density of a textured part is more than this many times the lowest.
	MaxTexelSpread float64
	// PBRRanges warns on materials whose mean base colour is outside the PBR albedo range or whose metalness is mostly neither 0 nor 1.
	PBRRanges bool
}

// CheckOptions configures Check and CheckFS.
// The zero value matches `kiln check <path>` with its default flags (960x540 framing viewport, no rendering).
type CheckOptions struct {
	// Camera selects the named camera ID for scene framing checks (equivalent to -camera).
	Camera string
	// Width and Height set the framing viewport in pixels (0 defaults to 960x540, equivalent to -size).
	Width  int
	Height int
	// ShadowRes sets the shadow map resolution in texels for coarse-shadow checks (0 uses 512, equivalent to -shadow-res).
	ShadowRes int
	// Anim is an optional *.cutscene.yaml path (disk path for Check, fs.FS path for CheckFS) to check against a scene (equivalent to -anim).
	Anim string
	// FPS is the frame rate for Anim (0 defaults to 24, equivalent to -fps).
	FPS int
	// Loop checks that the Anim cutscene loops cleanly (equivalent to -loop).
	Loop bool
	// Params overrides top-level parameters of a *.cad.yaml, *.sculpt.yaml, or *.assembly.yaml file, in the file's units (equivalent to -param).
	Params map[string]float64
	// Seed overrides the top-level seed of a *.sculpt.yaml or *.assembly.yaml file (equivalent to -seed).
	Seed *int64
	// MinClearance fails on intersecting objects or gaps smaller than this distance in metres (equivalent to -min-clearance).
	MinClearance float64
	// MinWall fails on walls thinner than this thickness in metres (equivalent to -min-wall).
	MinWall float64
	// Palette is a .hex palette file every colour a CAD, sculpt or assembly file writes must be from, in place of the file's own palette key (equivalent to -palette).
	Palette string
	// ColliderTolerance overrides the overshoot tolerance in metres for model collision nodes (0 uses 5% of the model's longest side).
	ColliderTolerance float64
	// Budget configures optional game-asset budget checks.
	Budget BudgetOptions
}

// CheckResult holds the diagnostics and dependencies collected by Check or CheckFS.
type CheckResult struct {
	// Diagnostics are the sorted findings (schema, parse, lint, build, framing, animation, craftsmanship, spatial, colliders, budget), matching `kiln check`.
	Diagnostics []Diagnostic
	// Dependencies lists every file read or looked for while checking, sorted and deduplicated.
	Dependencies []string
}

func toAuthorCheckOptions(opts CheckOptions) (author.CheckOptions, error) {
	b := opts.Budget
	limits := scene.BudgetOptions{
		MaxTriangles: b.MaxTriangles, MaxMaterials: b.MaxMaterials, MaxBones: b.MaxBones, MaxVertices: b.MaxVertices, MaxDrawCalls: b.MaxDrawCalls,
		MaxTextureSize: b.MaxTextureSize, MaxTextureMB: b.MaxTextureMB, MaxTexelSpread: b.MaxTexelSpread,
		RequireUV: b.RequireUV, RequireWatertight: b.RequireWatertight, RequireGrounded: b.RequireGrounded, PBRRanges: b.PBRRanges,
	}
	if limits.Invalid() {
		return author.CheckOptions{}, fmt.Errorf("kiln: budget limits must be non-negative")
	}
	var bOpts scene.BudgetOptions
	if p := strings.ToLower(strings.TrimSpace(b.Preset)); p != "" {
		var err error
		bOpts, err = scene.BudgetPreset(p)
		if err != nil {
			return author.CheckOptions{}, fmt.Errorf("kiln: budget preset: %w", err)
		}
	}
	bOpts = bOpts.Merge(limits)
	return author.CheckOptions{
		Camera:            opts.Camera,
		Width:             opts.Width,
		Height:            opts.Height,
		ShadowRes:         opts.ShadowRes,
		Anim:              opts.Anim,
		FPS:               opts.FPS,
		Loop:              opts.Loop,
		Params:            opts.Params,
		Seed:              opts.Seed,
		MinClearance:      opts.MinClearance,
		MinWall:           opts.MinWall,
		Palette:           opts.Palette,
		ColliderTolerance: opts.ColliderTolerance,
		Budget:            bOpts,
	}, nil
}

// Check validates any Kiln-supported source on disk (*.scene.yaml 2D or 3D,
// *.sculpt.yaml, *.cad.yaml, *.assembly.yaml, .glb, .gltf, .obj, or .stl)
// without rendering, returning the same diagnostics `kiln check` reports.
//
// Problems in the source itself are reported in CheckResult.Diagnostics with a
// nil error; a non-nil error indicates invalid options, context cancellation,
// or an unreadable primary source file.
func Check(ctx context.Context, path string, opts CheckOptions) (*CheckResult, error) {
	aOpts, err := toAuthorCheckOptions(opts)
	if err != nil {
		return &CheckResult{}, err
	}
	res, err := author.Check(ctx, path, aOpts)
	if res == nil {
		return &CheckResult{}, err
	}
	return &CheckResult{
		Diagnostics:  fromInternalDiags(res.Diagnostics),
		Dependencies: res.Dependencies,
	}, err
}

// CheckFS validates any Kiln-supported source inside fsys without rendering,
// strictly confined to fsys, returning the same diagnostics `kiln check` reports.
func CheckFS(ctx context.Context, fsys fs.FS, name string, opts CheckOptions) (*CheckResult, error) {
	aOpts, err := toAuthorCheckOptions(opts)
	if err != nil {
		return &CheckResult{}, err
	}
	res, err := author.CheckFS(ctx, fsys, name, aOpts)
	if res == nil {
		return &CheckResult{}, err
	}
	return &CheckResult{
		Diagnostics:  fromInternalDiags(res.Diagnostics),
		Dependencies: res.Dependencies,
	}, err
}
