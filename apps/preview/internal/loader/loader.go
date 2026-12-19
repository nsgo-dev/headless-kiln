package loader

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

// Asset holds a loaded Kiln scene together with its source metadata, optional
// animation, lighting state, and world bounds.
type Asset struct {
	Path           string
	AnimPath       string
	Kind           kiln.AssetKind
	Scene          *kiln.Scene
	Animation      *Animation
	Animations     []*Animation
	Diagnostics    []kiln.Diagnostic
	Bounds         kiln.AABB
	HasBounds      bool
	StudioLighting bool

	restoreStudio func()
}

// DisplayName returns the base filename of the loaded asset.
func (a *Asset) DisplayName() string {
	if a == nil || strings.TrimSpace(a.Path) == "" {
		return "kiln-preview"
	}
	return filepath.Base(a.Path)
}

// SetStudioLighting switches between Kiln's 3-point studio lookdev rig and the
// asset's original lighting. Returns true when the lighting state changed.
func (a *Asset) SetStudioLighting(on bool) bool {
	if a == nil || a.Scene == nil || a.StudioLighting == on {
		return false
	}
	if on {
		a.restoreStudio = a.Scene.ApplyStudioLighting()
		a.StudioLighting = true
		return true
	}
	if a.restoreStudio != nil {
		a.restoreStudio()
		a.restoreStudio = nil
	}
	a.StudioLighting = false
	return true
}

// Load detects and loads any Kiln-supported asset (.glb, .gltf, .obj, .stl,
// *.scene.yaml, *.sculpt.yaml, *.cad.yaml, or *.assembly.yaml). Non-scene
// assets and unlit scenes receive default studio lighting automatically.
// When animPath is non-empty, it is loaded as a Kiln cutscene; otherwise any
// embedded glTF animation on the loaded asset is attached automatically.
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

	sc, diags, err := kiln.LoadAsset(assetPath, kiln.AssetOptions{})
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
	if kind != kiln.AssetScene || !sc.Built().HasSceneLighting() {
		asset.SetStudioLighting(true)
	}

	if strings.TrimSpace(animPath) != "" {
		cs, animDiags, animErr := kiln.LoadCutscene(animPath, sc, kiln.CutsceneOptions{
			FPS:  30,
			Loop: true,
		})
		if len(animDiags) > 0 {
			asset.Diagnostics = append(asset.Diagnostics, animDiags...)
		}
		if animErr != nil {
			return asset, fmt.Errorf("preview: load animation %q: %w", animPath, animErr)
		}
		if cs == nil {
			return asset, fmt.Errorf("preview: animation %q failed validation", animPath)
		}
		asset.Animation = newCutsceneAnimation(filepath.Base(animPath), cs)
		asset.Animations = []*Animation{asset.Animation}
		asset.Animation.Seek(0)
	} else if clips := findEmbeddedGLTFAnimations(sc); len(clips) > 0 {
		asset.Animations = clips
		asset.Animation = clips[0]
		asset.Animation.Seek(0)
	}

	bounds, hasBounds, err := sc.Bounds("")
	if err == nil && hasBounds {
		asset.Bounds = bounds
		asset.HasBounds = true
	}
	return asset, nil
}
