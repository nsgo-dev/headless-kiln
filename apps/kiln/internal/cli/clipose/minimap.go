package clipose

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/navarea"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

var MinimapCommand = &cliassemble2.Command{
	Name:    "minimap",
	Args:    "<level" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Bake an orthographic top-down game minimap, elevation contour map, walkable mask and world-to-pixel HUD metadata",
	Define:  defineMinimap,
}

type MinimapResult struct {
	clicore.JSONResult
	Input           string                      `json:"input"`
	Output          string                      `json:"output,omitempty"`
	WalkableMask    string                      `json:"walkableMask,omitempty"`
	MetaOutput      string                      `json:"metaOutput,omitempty"`
	Style           string                      `json:"style"`
	Size            int                         `json:"size"`
	Padding         float64                     `json:"padding"`
	MaxSlope        float64                     `json:"maxSlope"`
	MaxStep         float64                     `json:"maxStep"`
	ContourInterval float64                     `json:"contourInterval,omitempty"`
	Triangles       int                         `json:"triangles"`
	PixelHash       string                      `json:"pixelHash,omitempty"`
	Meta            mediatexdelight.MinimapMeta `json:"meta"`
}

func defineMinimap(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath         string
		maskPath        string
		metaPath        string
		mapSize         int
		padding         float64
		styleStr        string
		maxSlope        float64
		maxStep         float64
		contourInterval float64
		areaMap         clispatial.AreaMap
		assetRoot       string
		jsonOut         bool
	)

	fs.StringVar(&outPath, "o", "", "output styled minimap PNG `file` (default out/<name>-minimap.png when no other output is set)")
	fs.StringVar(&maskPath, "walkable-mask", "", "optional PNG `file` with the walkable floor white, and walls, their tops, roofs, liquids too deep to wade and void black")
	fs.StringVar(&metaPath, "meta", "", "optional world-to-pixel and pixel-to-world affine transform metadata JSON `file`")
	fs.IntVar(&mapSize, "size", mediatexdelight.DefaultMinimapSize, fmt.Sprintf("square output width and height in `pixels` (%d-%d)", mediatexdelight.MinimapMinSize, mediatexdelight.MinimapMaxSize))
	fs.Float64Var(&padding, "padding", mediatexdelight.DefaultMinimapPadding, "fractional margin on each side of the framed level (0-0.45)")
	fs.StringVar(&styleStr, "style", mediatexdelight.MinimapStyleTactical, "minimap visual `style`: tactical, topo, radar or height")
	fs.Float64Var(&maxSlope, "max-slope", mediatexdelight.DefaultMinimapMaxSlopeDeg, "maximum walkable slope angle from +Y in `degrees` (0-89.9)")
	fs.Float64Var(&maxStep, "max-step", mediatexdelight.DefaultMinimapMaxStep, "tallest walkable step in `metres`: a surface that stands higher above the floor beside it, such as a wall top or a roof, is not walkable, but ground around pools and trenches less than 1.8 m deep is (0 counts every surface under -max-slope)")
	fs.Float64Var(&contourInterval, "contour-interval", mediatexdelight.DefaultMinimapContourInterval, "elevation spacing between iso-contour lines in `metres` for topo style (0 auto-scales)")
	areaMap.Define(fs)
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("expected one level or model path, got %d", len(args))
		}
		if mapSize < mediatexdelight.MinimapMinSize || mapSize > mediatexdelight.MinimapMaxSize {
			return clicore.Usagef("-size must be between %d and %d, got %d", mediatexdelight.MinimapMinSize, mediatexdelight.MinimapMaxSize, mapSize)
		}
		if math.IsNaN(padding) || math.IsInf(padding, 0) || padding < 0 || padding > 0.45 {
			return clicore.Usagef("-padding must be in [0, 0.45], got %v", padding)
		}
		style, err := mediatexdelight.ParseMinimapStyle(styleStr)
		if err != nil {
			return clicore.Usagef("-style: %v", err)
		}
		if math.IsNaN(maxSlope) || math.IsInf(maxSlope, 0) || maxSlope < 0 || maxSlope >= 90 {
			return clicore.Usagef("-max-slope must be in [0, 90), got %v", maxSlope)
		}
		if math.IsNaN(maxStep) || math.IsInf(maxStep, 0) || maxStep < 0 {
			return clicore.Usagef("-max-step must be >= 0, got %v", maxStep)
		}
		if math.IsNaN(contourInterval) || math.IsInf(contourInterval, 0) || contourInterval < 0 {
			return clicore.Usagef("-contour-interval must be >= 0, got %v", contourInterval)
		}
		rules, err := areaMap.Rules()
		if err != nil {
			return err
		}

		inPath := args[0]
		if outPath == "" && maskPath == "" && metaPath == "" && !jsonOut {
			outPath = filepath.Join("out", clicore.SceneBase(inPath)+"-minimap.png")
		}

		sc, ds, err := LoadMinimapLevel(inPath, assetRoot)
		if err != nil {
			return err
		}

		rep := MinimapResult{
			JSONResult:   clicore.JSONResult{Version: clicore.JsonVersion, Command: "minimap", Diagnostics: ds},
			Input:        inPath,
			Output:       outPath,
			WalkableMask: maskPath,
			MetaOutput:   metaPath,
			Style:        style,
			Size:         mapSize,
			Padding:      padding,
			MaxSlope:     maxSlope,
			MaxStep:      maxStep,
		}
		if style == mediatexdelight.MinimapStyleTopo {
			rep.ContourInterval = contourInterval
		}
		if diag.HasErrors(ds) {
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}

		tris, liquids, err := MinimapTriangles(sc, rules)
		if err != nil {
			return err
		}
		rep.Diagnostics = append(rep.Diagnostics, clispatial.LiquidDiagnostics(inPath, liquids)...)
		res, err := mediatexdelight.BakeMinimap(tris, mediatexdelight.MinimapOptions{
			Size:            mapSize,
			Padding:         padding,
			Style:           style,
			MaxSlopeDeg:     maxSlope,
			MaxStep:         maxStep,
			ContourInterval: contourInterval,
		})
		if err != nil {
			return err
		}

		if outPath != "" {
			if err := climesh.WritePNGFile(outPath, res.Image); err != nil {
				return err
			}
		}
		if maskPath != "" {
			if err := climesh.WritePNGFile(maskPath, res.WalkableMask); err != nil {
				return err
			}
		}
		if metaPath != "" {
			if err := os.MkdirAll(filepath.Dir(metaPath), 0o755); err != nil {
				return err
			}
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(res.Meta); err != nil {
				return fmt.Errorf("encode minimap meta json: %w", err)
			}
			if err := mediaexr.WriteFile(metaPath, buf.Bytes()); err != nil {
				return err
			}
		}

		rep.Triangles = len(tris)
		rep.PixelHash = renderanime.PixelHash(res.Image)
		rep.Meta = res.Meta

		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "minimap: %dx%d %s (%.4f m/px, %.1f%% walkable, %d tris)\n",
				res.Meta.ImageSize, res.Meta.ImageSize, style, res.Meta.MetersPerPixel, res.Meta.WalkablePercent, len(tris))
			if outPath != "" {
				fmt.Fprintf(w, "wrote %s\n", outPath)
			}
			if maskPath != "" {
				fmt.Fprintf(w, "wrote %s\n", maskPath)
			}
			if metaPath != "" {
				fmt.Fprintf(w, "wrote %s\n", metaPath)
			}
		})
	}
}

// LoadMinimapLevel loads what kiln minimap and kiln heatmap draw: a model file, or a scene with assets under assetRoot when it is set. The diagnostics are never nil.
func LoadMinimapLevel(inPath, assetRoot string) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	var (
		sc  *sceneclothedit1.Scene
		ds  []diag.Diagnostic
		err error
	)
	if clispatial.IsModelFile(inPath) {
		sc, ds, _, err = clispatial.LoadModelFile(inPath, clicore.ModelVars{})
	} else {
		sc, ds, err = climesh.LoadProjectScene(inPath, "", assetRoot)
	}
	if ds == nil {
		ds = []diag.Diagnostic{}
	}
	return sc, ds, err
}

// MinimapTriangles returns the world-space triangles of every mesh in sc, which BakeMinimap rasterizes, and the liquids among their materials, rules saying which materials are floor or none.
func MinimapTriangles(sc *sceneclothedit1.Scene, rules []navarea.MapRule) ([]mediatexdelight.MinimapTriangle, []navarea.Liquid, error) {
	in, err := sceneobject.NavMeshInputOf(sc)
	if err != nil {
		return nil, nil, err
	}
	kinds, liquids := navarea.Ground(in, rules)
	tris := make([]mediatexdelight.MinimapTriangle, len(in.Tris))
	for i, t := range in.Tris {
		tris[i] = mediatexdelight.MinimapTriangle{A: t[0], B: t[1], C: t[2]}
		if kinds != nil {
			tris[i].Ground = kinds[i]
		}
	}
	return tris, liquids, nil
}
