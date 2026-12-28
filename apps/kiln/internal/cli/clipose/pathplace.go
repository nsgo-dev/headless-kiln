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
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// pathplaceCommand places level assets evenly along a 3D Catmull-Rom spline with tangent alignment and side offsets.
var PathplaceCommand = &cliassemble2.Command{
	Name:    "pathplace",
	Args:    "<asset.glb|.gltf|.obj|.stl>",
	Summary: "Place level assets evenly along a 3D Catmull-Rom spline with tangent alignment, side offsets, and scene/manifest output; to bend or tile one mesh along a curve use kiln curve -deform",
	Define:  definePathPlace,
}

type pathplaceResult struct {
	clicore.JSONResult
	Asset          string                          `json:"asset"`
	Output         string                          `json:"output"`
	SceneIn        string                          `json:"sceneIn,omitempty"`
	Manifest       string                          `json:"manifest,omitempty"`
	Closed         bool                            `json:"closed"`
	ArcLength      float64                         `json:"arcLength"`
	Side           string                          `json:"side"`
	SideOffset     float64                         `json:"sideOffset"`
	TotalInstances int                             `json:"totalInstances"`
	Instances      []scenespline.PathPlaceInstance `json:"instances"`
}

func definePathPlace(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		pointsStr     string
		closed        bool
		spacing       float64
		count         int
		side          string
		sideOffset    float64
		alignTangent  bool
		faceInward    bool
		yawOffsetDeg  float64
		yawJitterDeg  float64
		scaleRangeStr string
		posJitter     float64
		seed          int64
		sceneIn       string
		manifestOut   string
		out           string
		asJSON        bool
	)

	fs.StringVar(&pointsStr, "points", "", "semicolon-separated 3D `x,y,z` Catmull-Rom spline control points (required)")
	fs.BoolVar(&closed, "closed", false, "close the spline into a seamless loop")
	fs.Float64Var(&spacing, "spacing", scenespline.DefaultPathPlaceSpacing, "exact arc-length distance in `metres` between placement stations (excludes -count)")
	fs.IntVar(&count, "count", 0, "exact number `N` of evenly spaced placement stations along the spline (excludes -spacing)")
	fs.StringVar(&side, "side", scenespline.DefaultPathPlaceSide, fmt.Sprintf("lateral placement `mode`: %s", strings.Join(scenespline.PathPlaceSides(), ", ")))
	fs.Float64Var(&sideOffset, "side-offset", scenespline.DefaultPathPlaceSideOffset, "perpendicular distance in `metres` from the spline centerline when -side is not center")
	fs.BoolVar(&alignTangent, "align-tangent", true, "orient asset yaw along the horizontal curve tangent")
	fs.BoolVar(&faceInward, "face-inward", false, "rotate left/right side assets to face toward the spline centerline")
	fs.Float64Var(&yawOffsetDeg, "yaw-offset", 0, "constant additional yaw in `degrees` applied to every instance")
	fs.Float64Var(&yawJitterDeg, "yaw-jitter", 0, "uniform random yaw jitter range `+/-deg`")
	fs.StringVar(&scaleRangeStr, "scale-range", "1,1", "uniform random scale `min,max` (e.g. 0.9,1.15)")
	fs.Float64Var(&posJitter, "pos-jitter", 0, "uniform random XZ position jitter range `+/-metres`")
	fs.Int64Var(&seed, "seed", scenespline.DefaultPathPlaceSeed, "deterministic PRNG `seed`")
	fs.StringVar(&sceneIn, "scene-in", "", "existing `.scene.yaml` file to append placed instances into without losing existing objects")
	fs.StringVar(&manifestOut, "manifest", "", "optional `.json` file to export engine-ready instance TRS list")
	fs.StringVar(&out, "o", "", "output `.scene.yaml` file, required; '-' writes YAML to stdout")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("pathplace takes one asset file argument, got %d", len(args))
		}
		assetArg := strings.TrimSpace(args[0])
		if assetArg == "" {
			return clicore.Usagef("pathplace requires a non-empty asset file argument")
		}
		if strings.TrimSpace(pointsStr) == "" {
			return clicore.Usagef("pathplace needs -points \"x0,y0,z0;x1,y1,z1;...\"")
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clicore.Usagef("pathplace needs -o <out.scene.yaml>")
		}
		if out == "-" && asJSON {
			return clicore.Usagef("-o - cannot be combined with -json")
		}
		if out != "-" {
			ext := strings.ToLower(filepath.Ext(out))
			if ext != ".yaml" && ext != ".yml" {
				return clicore.Usagef("-o must end in .yaml or .yml, got %q", out)
			}
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		if set["spacing"] && set["count"] {
			return clicore.Usagef("-spacing and -count are mutually exclusive")
		}
		if set["spacing"] && (math.IsNaN(spacing) || math.IsInf(spacing, 0) || spacing <= 0) {
			return clicore.Usagef("-spacing must be finite and > 0, got %v", spacing)
		}
		if set["count"] && count < 1 {
			return clicore.Usagef("-count must be >= 1, got %d", count)
		}

		pts, err := scenespline.ParseSplinePointsFlag(pointsStr)
		if err != nil {
			return clicore.Usagef("-points: %v", err)
		}
		resolvedSide, err := scenespline.ParsePathPlaceSide(side)
		if err != nil {
			return clicore.Usagef("-side: %v", err)
		}
		if math.IsNaN(sideOffset) || math.IsInf(sideOffset, 0) || sideOffset < 0 {
			return clicore.Usagef("-side-offset must be finite and >= 0, got %v", sideOffset)
		}
		if math.IsNaN(yawOffsetDeg) || math.IsInf(yawOffsetDeg, 0) {
			return clicore.Usagef("-yaw-offset must be finite, got %v", yawOffsetDeg)
		}
		if math.IsNaN(yawJitterDeg) || math.IsInf(yawJitterDeg, 0) || yawJitterDeg < 0 {
			return clicore.Usagef("-yaw-jitter must be finite and >= 0, got %v", yawJitterDeg)
		}
		if math.IsNaN(posJitter) || math.IsInf(posJitter, 0) || posJitter < 0 {
			return clicore.Usagef("-pos-jitter must be finite and >= 0, got %v", posJitter)
		}
		scaleMin, scaleMax, err := clispatial.ParseScaleRange(scaleRangeStr)
		if err != nil {
			return clicore.Usagef("-scale-range: %v", err)
		}

		var baseDoc *sceneformat.SceneDoc
		sceneIn = strings.TrimSpace(sceneIn)
		if sceneIn != "" {
			raw, err := os.ReadFile(sceneIn)
			if err != nil {
				return fmt.Errorf("read -scene-in %s: %w", sceneIn, err)
			}
			baseDoc, err = sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: sceneIn})
			if err != nil {
				return fmt.Errorf("parse -scene-in %s: %w", sceneIn, err)
			}
		}

		assetRef := resolvePathPlaceAssetRef(assetArg, out)
		alignVal := alignTangent
		spec := scenespline.PathPlaceSpec{
			Asset:         assetRef,
			Points:        pts,
			Closed:        closed,
			Side:          resolvedSide,
			SideOffset:    sideOffset,
			SideOffsetSet: set["side-offset"],
			AlignTangent:  &alignVal,
			FaceInward:    faceInward,
			YawOffsetDeg:  yawOffsetDeg,
			YawJitterDeg:  yawJitterDeg,
			ScaleMin:      scaleMin,
			ScaleMax:      scaleMax,
			PosJitter:     posJitter,
			Seed:          seed,
		}
		if set["count"] {
			spec.Count = count
		} else {
			spec.Spacing = spacing
		}

		res, err := scenespline.BuildPathPlacement(spec, baseDoc)
		if err != nil {
			return clicore.Usagef("%v", err)
		}

		if out == "-" {
			_, err := a.Stdout.Write(res.SceneYAML)
			return err
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, res.SceneYAML); err != nil {
			return err
		}

		manifestOut = strings.TrimSpace(manifestOut)
		if manifestOut != "" {
			if err := os.MkdirAll(filepath.Dir(manifestOut), 0o755); err != nil {
				return err
			}
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(res.Manifest); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(manifestOut, buf.Bytes()); err != nil {
				return err
			}
		}

		doc := pathplaceResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "pathplace",
				Diagnostics: []diag.Diagnostic{},
			},
			Asset:          res.Manifest.Asset,
			Output:         out,
			SceneIn:        sceneIn,
			Manifest:       manifestOut,
			Closed:         res.Manifest.Closed,
			ArcLength:      res.Manifest.ArcLength,
			Side:           res.Manifest.Side,
			SideOffset:     res.Manifest.SideOffset,
			TotalInstances: res.Manifest.TotalInstances,
			Instances:      res.Manifest.Instances,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "placed %d instance(s) of %s along %.2fm spline (side=%s, offset=%.2fm) -> %s\n",
				res.Manifest.TotalInstances, res.Manifest.Asset, res.Manifest.ArcLength,
				res.Manifest.Side, res.Manifest.SideOffset, out)
			if manifestOut != "" {
				fmt.Fprintf(w, "manifest: %s\n", manifestOut)
			}
		})
	}
}

func resolvePathPlaceAssetRef(assetArg, outPath string) string {
	if outPath == "-" {
		return filepath.ToSlash(assetArg)
	}
	absOut, err := filepath.Abs(outPath)
	if err != nil {
		return filepath.ToSlash(assetArg)
	}
	if filepath.IsAbs(assetArg) {
		if rel, err := filepath.Rel(filepath.Dir(absOut), assetArg); err == nil {
			return filepath.ToSlash(rel)
		}
		return filepath.ToSlash(assetArg)
	}
	if _, err := os.Stat(assetArg); err == nil {
		if absAsset, err := filepath.Abs(assetArg); err == nil {
			if rel, err := filepath.Rel(filepath.Dir(absOut), absAsset); err == nil && !strings.HasPrefix(rel, "..") {
				return filepath.ToSlash(rel)
			}
		}
	}
	return filepath.ToSlash(assetArg)
}
