package kiln

import (
	"context"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"io/fs"
)

// BuildQuality controls the speed-versus-fidelity trade-off of Build and BuildFS.
type BuildQuality string

const (
	// QualityFull builds the source at full authored fidelity (the default when empty).
	QualityFull BuildQuality = BuildQuality(authorbuild.QualityFull)
	// QualityDraft builds a coarse preview quickly so a host can show a model while the full build runs.
	QualityDraft BuildQuality = BuildQuality(authorbuild.QualityDraft)
)

// DefaultCacheMaxBytes is the default disk cache size limit (512 MiB) used when
// BuildOptions.CacheDir is set and CacheMaxBytes <= 0.
const DefaultCacheMaxBytes int64 = authorglb.DefaultCacheMaxBytes

// BuildOptions configures Build and BuildFS.
// It embeds AssetOptions so callers have every staging, lighting, framing,
// visibility, and probe option alongside quality, CAD parameters, and caching.
type BuildOptions struct {
	AssetOptions

	// Quality selects full (default) or draft quality.
	Quality BuildQuality

	// Params overrides top-level parameters of a *.cad.yaml, *.sculpt.yaml, or *.assembly.yaml file, in the file's units.
	Params map[string]float64

	// Seed overrides the top-level seed of a *.sculpt.yaml or *.assembly.yaml file, keying its rand/randint/jitter calls.
	Seed *int64

	// CacheDir, when non-empty, enables a content-addressed on-disk build cache
	// in that directory. Cached entries are keyed by the contents of the source,
	// every file it read or looked for, the build options, and the build version.
	CacheDir string

	// CacheMaxBytes bounds the total size in bytes of CacheDir via LRU eviction.
	// When <= 0 and CacheDir is set, DefaultCacheMaxBytes (512 MiB) is used.
	CacheMaxBytes int64
}

// BuildResult holds the outcome of Build or BuildFS.
// Even when err is non-nil or error diagnostics are reported, Dependencies
// lists every file the build read or looked for up to the point it stopped.
type BuildResult struct {
	// Scene is the built, ready-to-render Scene, or nil when the build failed or was cancelled.
	Scene *Scene
	// Kind is the detected AssetKind of the source.
	Kind AssetKind
	// Quality is the effective BuildQuality that was built (QualityFull or QualityDraft).
	Quality BuildQuality
	// Diagnostics are the sorted findings reported while building.
	Diagnostics []Diagnostic
	// Dependencies lists every file read or looked for during the build, sorted and deduplicated.
	Dependencies []string
	// CacheKey is the deterministic content-addressed key for this build,
	// populated whenever the source file was read.
	CacheKey string
	// CacheHit reports whether Scene was loaded from CacheDir rather than built fresh.
	CacheHit bool
}

func toAuthorBuildOptions(opts BuildOptions) authorbuild.BuildOptions {
	return authorbuild.BuildOptions{
		Camera:         opts.Camera,
		StudioLighting: opts.StudioLighting,
		Isolate:        opts.Isolate,
		Hide:           opts.Hide,
		BakeProbes:     opts.BakeProbes,
		ProbeCacheDir:  opts.ProbeCacheDir,
		NoCenter:       opts.NoCenter,
		NoGround:       opts.NoGround,
		Floor:          opts.Floor,
		NormalizeSize:  opts.NormalizeSize,
		Quality:        authorbuild.Quality(opts.Quality),
		Params:         opts.Params,
		Seed:           opts.Seed,
		CacheDir:       opts.CacheDir,
		CacheMaxBytes:  opts.CacheMaxBytes,
	}
}

func fromAuthorBuildResult(res *authorbuild.BuildResult) *BuildResult {
	if res == nil {
		return &BuildResult{}
	}
	var sc *Scene
	if res.Scene != nil {
		sc = &Scene{inner: res.Scene}
	}
	return &BuildResult{
		Scene:        sc,
		Kind:         AssetKind(res.Kind),
		Quality:      BuildQuality(res.Quality),
		Diagnostics:  fromInternalDiags(res.Diagnostics),
		Dependencies: res.Dependencies,
		CacheKey:     res.CacheKey,
		CacheHit:     res.CacheHit,
	}
}

// Build builds any Kiln-supported asset on disk (.glb, .gltf, .obj, .stl,
// *.scene.yaml, *.sculpt.yaml, *.cad.yaml, or *.assembly.yaml) with context
// cancellation, dependency tracking, optional draft quality, and optional
// bounded disk caching.
//
// Build returns a non-nil *BuildResult even on failure so callers can inspect
// Dependencies and Diagnostics.
func Build(ctx context.Context, path string, opts BuildOptions) (*BuildResult, error) {
	res, err := authorglb.Build(ctx, path, toAuthorBuildOptions(opts))
	return fromAuthorBuildResult(res), err
}

// BuildFS is Build reading the source and all of its dependencies from fsys,
// strictly confined to fsys.
func BuildFS(ctx context.Context, fsys fs.FS, name string, opts BuildOptions) (*BuildResult, error) {
	res, err := authorglb.BuildFS(ctx, fsys, name, toAuthorBuildOptions(opts))
	return fromAuthorBuildResult(res), err
}
