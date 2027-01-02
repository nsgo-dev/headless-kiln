package scenecore5

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// DefaultAssetEnvironmentDoc returns the default environment document shared by
// standalone model imports (ImportModelYAML) and source assets loaded via
// kiln.LoadAsset.
func DefaultAssetEnvironmentDoc() *sceneformat.EnvironmentDoc {
	ambient := scenecore3.DefaultAssetAmbientIntensity
	return &sceneformat.EnvironmentDoc{
		Sky:              &sceneformat.SkyDoc{Kind: scenecore3.DefaultAssetSkyKind},
		AmbientIntensity: &ambient,
	}
}

// StudioPresets lists all supported studio lighting preset names.
var StudioPresets = []string{
	scenecore3.StudioPreset3Point,
	scenecore3.StudioPresetRembrandt,
	scenecore3.StudioPresetRim,
	scenecore3.StudioPresetProduct,
	scenecore3.StudioPresetOutdoor,
	scenecore3.StudioPresetDramatic,
	scenecore3.StudioPresetFlat,
}

type StudioRigSpec struct {
	Lights       []scenecore3.StudioLightSpec `json:"-" yaml:"-" xml:"-"`
	AmbientColor math3d.Vec3                  `json:"-" yaml:"-" xml:"-"`
	AmbientInt   float32
	// floorAmbient keeps the legacy behavior for 3-point (only raising ambient if below ambientInt).
	FloorAmbient bool        `json:"-" yaml:"-" xml:"-"`
	SkyColor     math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	SkyClear     core.Color
	// Softbox is how bright the softbox room of StudioOptions.Softbox is, and StageColor and StageClear its backdrop, in linear light and as drawn; a preset that is dark on purpose keeps its own.
	Softbox float32
	// Fill is how much of its light the softbox room lays on the model; what metal and gloss mirror of it dims as much.
	Fill       float32
	StageColor math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	StageClear core.Color
}

// ApplyHDRIOverride replaces b.Environment's sky cubemap and IBL with the equirectangular HDR/EXR file at opts.Path,
// preserving tone mapping, fog, post-processing and other environment fields.
// The returned closure restores b.Environment verbatim.
func ApplyHDRIOverride(b *scenemodel.Built, opts scenecore3.HDRIOptions) (func(), error) {
	if b == nil || strings.TrimSpace(opts.Path) == "" {
		return func() {}, nil
	}
	absPath, err := filepath.Abs(opts.Path)
	if err != nil {
		return nil, fmt.Errorf("hdri %q: %w", opts.Path, err)
	}
	if _, err := os.Stat(absPath); err != nil {
		return nil, fmt.Errorf("hdri %q: %w", opts.Path, err)
	}
	strength := float32(1.0)
	if opts.StrengthSet {
		strength = opts.Strength
	}
	yawRad := float32(opts.RotateDeg * math.Pi / 180.0)
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:     sceneformat.SkyHDR,
				HDR:      filepath.Base(absPath),
				Rotation: [3]float32{0, yawRad, 0},
			},
			IBLIntensity: &strength,
		},
	}
	assets := scenemodel.NewAssets(os.DirFS(filepath.Dir(absPath))).MaxDecodedBytes(modelfile.MaxDecodedBytes)
	builtHDR, err := scenemodel.Build(doc, scene3d.NewNode(""), assets)
	if err != nil {
		return nil, fmt.Errorf("hdri %q: %w", opts.Path, err)
	}

	origEnv := b.Environment
	env := origEnv
	if !env.Present && env.ToneMap == (render3d.ToneMapOptions{}) {
		if def, derr := scenecore3.BuildEnvironment(nil); derr == nil {
			env = def
		}
	}
	env.Present = true
	env.SkyKind = builtHDR.Environment.SkyKind
	env.SkyCubemap = builtHDR.Environment.SkyCubemap
	env.IBLIrradiance = builtHDR.Environment.IBLIrradiance
	env.IBLPrefilter = builtHDR.Environment.IBLPrefilter
	env.IBLIntensity = builtHDR.Environment.IBLIntensity
	b.Environment = env

	return func() {
		b.Environment = origEnv
	}, nil
}

// allToonShaded reports whether b draws a visible lit part and every visible lit part draws with toon shading; unlit parts take no light and do not count.
func AllToonShaded(b *scenemodel.Built) bool {
	any := false
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for _, p := range d.Parts {
			if p.Material.Unlit {
				continue
			}
			if p.Material.Shading != scenemodel.MaterialToon {
				return false
			}
			any = true
		}
	}
	return any
}
