package kiln

import (
	"context"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
)

// AssetKind identifies the source format of an asset loaded by LoadAsset or Build.
type AssetKind string

const (
	// AssetScene is a standard NSGo Game scene file (*.scene.yaml or *.scene.yml).
	AssetScene AssetKind = AssetKind(authorbuild.KindScene)
	// AssetModel is a standalone 3D model (.glb, .gltf, .obj, or .stl).
	AssetModel AssetKind = AssetKind(authorbuild.KindModel)
	// AssetSculpt is a declarative Kiln SDF sculpt (*.sculpt.yaml or *.sculpt.yml).
	AssetSculpt AssetKind = AssetKind(authorbuild.KindSculpt)
	// AssetCAD is a parametric Kiln CAD model (*.cad.yaml or *.cad.yml).
	AssetCAD AssetKind = AssetKind(authorbuild.KindCAD)
	// AssetAssembly is a hybrid Kiln assembly recipe (*.assembly.yaml or *.assembly.yml).
	AssetAssembly AssetKind = AssetKind(authorbuild.KindAssembly)
)

// AssetOptions configures LoadAsset (and is embedded by BuildOptions) for any
// Kiln-supported asset format (.glb, .gltf, .obj, .stl, *.scene.yaml,
// *.sculpt.yaml, *.cad.yaml, *.assembly.yaml).
//
// The zero value loads *.scene.yaml files as authored and loads standalone models,
// sculpts, CAD models, and assemblies with auto-framing, horizontal centering,
// grounding at Y=0, and default key/fill lighting (without a ground plane).
type AssetOptions struct {
	// Camera, when non-empty, selects the named camera object as the active camera (for *.scene.yaml).
	Camera string
	// StudioLighting replaces lights with Kiln's calibrated 3-point studio lookdev rig and ensures ambient fill and backdrop sky when missing.
	StudioLighting bool
	// Isolate restricts visible drawables to these object IDs and their subtrees. Lights and cameras are never hidden.
	Isolate []string
	// Hide excludes these object IDs and their subtrees from rendering.
	Hide []string
	// BakeProbes bakes any unbaked reflectionProbe and lightProbeGrid objects at rest pose after loading (for *.scene.yaml).
	BakeProbes bool
	// ProbeCacheDir overrides the probe cache directory when BakeProbes is true (empty uses <user cache dir>/kiln/probes; "-" disables disk caching).
	ProbeCacheDir string
	// NoCenter disables horizontal centering at X=0, Z=0 (and Y=0 when NoGround is also true) for non-scene assets.
	NoCenter bool
	// NoGround disables placing the bottom of non-scene assets at Y=0.
	NoGround bool
	// Floor adds a neutral ground plane under non-scene assets.
	Floor bool
	// NormalizeSize, when > 0, uniformly scales non-scene assets so their largest dimension equals NormalizeSize metres.
	NormalizeSize float64
}

// DetectAssetKind returns the AssetKind implied by assetPath's extension
// (case-insensitive) and true when the format is supported by LoadAsset and Build.
func DetectAssetKind(assetPath string) (AssetKind, bool) {
	k, ok := authorbuild.DetectKind(assetPath)
	return AssetKind(k), ok
}

// LoadAsset detects and loads any Kiln-supported asset (.glb, .gltf, .obj, .stl,
// *.scene.yaml, *.sculpt.yaml, *.cad.yaml, or *.assembly.yaml) into a built,
// ready-to-render Scene. Non-scene assets receive auto-framing, optional
// centering/grounding/scale normalization, and default lighting (or studio
// lighting when opts.StudioLighting is true).
func LoadAsset(assetPath string, opts AssetOptions) (*Scene, []Diagnostic, error) {
	res, err := Build(context.Background(), assetPath, BuildOptions{
		AssetOptions: opts,
		Quality:      QualityFull,
	})
	if res == nil {
		return nil, nil, err
	}
	return res.Scene, res.Diagnostics, err
}
