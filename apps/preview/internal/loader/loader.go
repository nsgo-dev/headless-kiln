package loader

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/pkg/kiln"
)

// Asset holds a loaded Kiln scene together with its source metadata and world bounds.
type Asset struct {
	Path        string
	AnimPath    string
	Kind        kiln.AssetKind
	Scene       *kiln.Scene
	Diagnostics []kiln.Diagnostic
	Bounds      kiln.AABB
	HasBounds   bool
}

// DisplayName returns the base filename of the loaded asset.
func (a *Asset) DisplayName() string {
	if a == nil || strings.TrimSpace(a.Path) == "" {
		return "kiln-preview"
	}
	return filepath.Base(a.Path)
}

// Load detects and loads any Kiln-supported asset (.glb, .gltf, .obj, .stl,
// *.scene.yaml, *.sculpt.yaml, *.cad.yaml, or *.assembly.yaml). Non-scene
// assets and unlit scenes receive default studio lighting automatically.
func Load(assetPath, animPath string) (*Asset, error) {
	if strings.TrimSpace(assetPath) == "" {
		return nil, errors.New("preview: missing asset path")
	}
	kind, ok := kiln.DetectAssetKind(assetPath)
	if !ok {
		return nil, fmt.Errorf("preview: unsupported asset format %q", assetPath)
	}
	if strings.TrimSpace(animPath) != "" {
		if _, err := os.Stat(animPath); err != nil {
			return nil, fmt.Errorf("preview: animation file %q: %w", animPath, err)
		}
	}

	opts := kiln.AssetOptions{
		StudioLighting: kind != kiln.AssetScene,
	}
	sc, diags, err := kiln.LoadAsset(assetPath, opts)
	asset := &Asset{
		Path:        assetPath,
		AnimPath:    animPath,
		Kind:        kind,
		Scene:       sc,
		Diagnostics: diags,
	}
	if err != nil {
		return asset, err
	}
	if sc == nil || sc.Built() == nil {
		return asset, kiln.ErrNotBuilt
	}
	if kind == kiln.AssetScene && !sc.Built().HasSceneLighting() {
		sc.ApplyStudioLighting()
	}

	bounds, hasBounds, err := sc.Bounds("")
	if err == nil && hasBounds {
		asset.Bounds = bounds
		asset.HasBounds = true
	}
	return asset, nil
}
