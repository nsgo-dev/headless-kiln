package modelview

import (
	"context"
	"errors"
	"io/fs"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

// BuildEvent reports a completed draft or full build of a model source.
type BuildEvent struct {
	Kind         kiln.AssetKind
	Quality      kiln.BuildQuality
	Dependencies []string
	Diagnostics  []kiln.Diagnostic
	CacheKey     string
	CacheHit     bool
	Bounds       kiln.AABB
	HasBounds    bool
}

// ErrorEvent reports a failed build, load, or GPU rendering error together with
// any structured diagnostics and discovered file dependencies.
type ErrorEvent struct {
	Err          error
	Diagnostics  []kiln.Diagnostic
	Dependencies []string
}

type builtAsset struct {
	Scene         *kiln.Scene
	Kind          kiln.AssetKind
	Quality       kiln.BuildQuality
	Bounds        kiln.AABB
	HasBounds     bool
	Lighting      Lighting
	restoreLights func()
	Event         BuildEvent
}

func (a *builtAsset) setLighting(mode Lighting) {
	if a == nil || a.Scene == nil {
		return
	}
	if a.restoreLights != nil {
		a.restoreLights()
		a.restoreLights = nil
	}
	a.Lighting = mode
	a.restoreLights = applyLighting(a.Scene, mode, a.Kind)
}

func effectiveBuildOptions(base kiln.BuildOptions, cacheDir string, cacheMaxBytes int64, quality kiln.BuildQuality) kiln.BuildOptions {
	opts := base
	if cacheDir != "" {
		opts.CacheDir = cacheDir
	}
	if cacheMaxBytes > 0 {
		opts.CacheMaxBytes = cacheMaxBytes
	}
	if quality != "" {
		opts.Quality = quality
	} else if opts.Quality == "" {
		opts.Quality = kiln.QualityFull
	}
	return opts
}

func supportsDraftStage(kind kiln.AssetKind) bool {
	return kind == kiln.AssetSculpt || kind == kiln.AssetAssembly
}

type buildRequest struct {
	Source        string
	FS            fs.FS
	CacheDir      string
	CacheMaxBytes int64
	BuildOptions  kiln.BuildOptions
	Lighting      Lighting
}

// runBuildPipeline builds req in the background: for sculpts and assemblies it
// emits a fast draft first followed by the full build; for other formats it
// builds full directly. Cancelled builds exit quietly without calling onError.
func runBuildPipeline(
	ctx context.Context,
	req buildRequest,
	onReady func(*builtAsset),
	onError func(ErrorEvent),
) {
	src := strings.TrimSpace(req.Source)
	if src == "" {
		return
	}
	kind, ok := kiln.DetectAssetKind(src)
	if !ok {
		if ctx.Err() == nil && onError != nil {
			onError(ErrorEvent{Err: errors.New("modelview: unsupported asset format: " + src)})
		}
		return
	}

	buildOne := func(q kiln.BuildQuality) (*builtAsset, ErrorEvent, bool) {
		bopts := effectiveBuildOptions(req.BuildOptions, req.CacheDir, req.CacheMaxBytes, q)
		var (
			res *kiln.BuildResult
			err error
		)
		if req.FS != nil {
			res, err = kiln.BuildFS(ctx, req.FS, src, bopts)
		} else {
			res, err = kiln.Build(ctx, src, bopts)
		}
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return nil, ErrorEvent{}, false
		}
		if err != nil || res == nil || res.Scene == nil || res.Scene.Built() == nil {
			if err == nil {
				err = kiln.ErrNotBuilt
			}
			ev := ErrorEvent{Err: err}
			if res != nil {
				ev.Diagnostics = res.Diagnostics
				ev.Dependencies = res.Dependencies
			}
			return nil, ev, false
		}
		var bounds kiln.AABB
		var hasBounds bool
		if b, ok, berr := res.Scene.Bounds(""); berr == nil && ok {
			bounds = b
			hasBounds = true
		}
		asset := &builtAsset{
			Scene:     res.Scene,
			Kind:      res.Kind,
			Quality:   res.Quality,
			Bounds:    bounds,
			HasBounds: hasBounds,
			Event: BuildEvent{
				Kind:         res.Kind,
				Quality:      res.Quality,
				Dependencies: res.Dependencies,
				Diagnostics:  res.Diagnostics,
				CacheKey:     res.CacheKey,
				CacheHit:     res.CacheHit,
				Bounds:       bounds,
				HasBounds:    hasBounds,
			},
		}
		asset.setLighting(req.Lighting)
		return asset, ErrorEvent{}, true
	}

	if supportsDraftStage(kind) {
		draft, errEv, ok := buildOne(kiln.QualityDraft)
		if ctx.Err() != nil {
			return
		}
		if !ok {
			if onError != nil {
				onError(errEv)
			}
			return
		}
		if onReady != nil {
			onReady(draft)
		}
	}

	full, errEv, ok := buildOne(kiln.QualityFull)
	if ctx.Err() != nil {
		return
	}
	if !ok {
		if onError != nil {
			onError(errEv)
		}
		return
	}
	if onReady != nil {
		onReady(full)
	}
}
