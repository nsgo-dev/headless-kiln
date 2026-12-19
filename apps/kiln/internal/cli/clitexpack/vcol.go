package clitexpack

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var VcolCommand = &cliassemble2.Command{
	Name:    "vcol",
	Args:    "<input.glb>",
	Summary: "Bake Blender-style vertex colors and game-shader masks (height, ao, slope, wind, curvature, island) into glTF COLOR_0 with single-channel packing",
	Define:  defineVCol,
}

type VcolResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	authormeshcolorbake.VertexColorReport
}

func defineVCol(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr        string
		channelStr     string
		invert         bool
		contrast       float64
		samples        int
		radius         float64
		bottomColorStr string
		topColorStr    string
		slopeThreshold float64
		slopeSoftness  float64
		out            string
		asJSON         bool
	)
	fs.StringVar(&modeStr, "mode", string(authormeshcolorbake.VertexColorHeight), "baking `mode`: height, ao, slope, wind, curvature or island")
	fs.StringVar(&channelStr, "channel", string(authormeshcolorbake.VertexColorChannelRGBA), "target COLOR_0 `channel`: rgba, r, g, b or a")
	fs.BoolVar(&invert, "invert", false, "invert baked values (1 - v) after contrast")
	fs.Float64Var(&contrast, "contrast", authormeshcolorbake.DefaultVertexColorContrast, "contrast `multiplier` around 0.5 (>= 0)")
	fs.IntVar(&samples, "samples", authormeshcolorbake.DefaultVertexColorSamples, "hemisphere ray `count` per vertex for -mode ao")
	fs.Float64Var(&radius, "radius", 0, "maximum AO ray `distance` in metres (0 = auto 20% of mesh diagonal)")
	fs.StringVar(&bottomColorStr, "bottom-color", "", "optional `#rrggbb` tint at min Y for -mode height")
	fs.StringVar(&topColorStr, "top-color", "", "optional `#rrggbb` tint at max Y for -mode height")
	fs.Float64Var(&slopeThreshold, "slope-threshold", authormeshcolorbake.DefaultVertexColorSlopeThreshold, "normal.Y `threshold` in [-1, 1] for -mode slope")
	fs.Float64Var(&slopeSoftness, "slope-softness", authormeshcolorbake.DefaultVertexColorSlopeSoftness, "transition `softness` (> 0) for -mode slope")
	fs.StringVar(&out, "o", "", "required output `.glb` path")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("vcol takes one input mesh file, got %d arguments", len(args))
		}
		inPath := args[0]

		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("-o output .glb path is required")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		mode, err := authormeshcolorbake.ParseVertexColorMode(modeStr)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		channel, err := authormeshcolorbake.ParseVertexColorChannel(channelStr)
		if err != nil {
			return clicore.Usagef("-channel: %v", err)
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < 0 {
			return clicore.Usagef("-contrast must be >= 0, got %v", contrast)
		}
		if samples < 1 {
			return clicore.Usagef("-samples must be >= 1, got %d", samples)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
			return clicore.Usagef("-radius must be >= 0, got %v", radius)
		}
		if math.IsNaN(slopeThreshold) || math.IsInf(slopeThreshold, 0) || slopeThreshold < -1 || slopeThreshold > 1 {
			return clicore.Usagef("-slope-threshold must be in [-1, 1], got %v", slopeThreshold)
		}
		if math.IsNaN(slopeSoftness) || math.IsInf(slopeSoftness, 0) || slopeSoftness <= 0 {
			return clicore.Usagef("-slope-softness must be > 0, got %v", slopeSoftness)
		}

		opts := authormeshcolorbake.VertexColorOptions{
			Mode:              mode,
			Channel:           channel,
			Invert:            invert,
			Contrast:          contrast,
			ContrastSet:       true,
			Samples:           samples,
			Radius:            radius,
			SlopeThreshold:    slopeThreshold,
			SlopeThresholdSet: true,
			SlopeSoftness:     slopeSoftness,
		}
		if strings.TrimSpace(bottomColorStr) != "" {
			c, err := authormeshcolorbake.ParseVertexColorHexRGB(bottomColorStr)
			if err != nil {
				return clicore.Usagef("-bottom-color: %v", err)
			}
			opts.BottomColor = &c
		}
		if strings.TrimSpace(topColorStr) != "" {
			c, err := authormeshcolorbake.ParseVertexColorHexRGB(topColorStr)
			if err != nil {
				return clicore.Usagef("-top-color: %v", err)
			}
			opts.TopColor = &c
		}

		doc := VcolResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "vcol"},
			Input:      inPath,
		}

		inScene, ids, err := climesh.LoadMeshInput(inPath)
		if err != nil && inScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ids...)
		if diag.HasErrors(ids) || inScene == nil || inScene.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := authormeshcolorbake.BakeVertexColorBuilt(inScene.Built, opts)
		if err != nil {
			return err
		}
		for k := range 4 {
			rep.MinRGBA[k] = clispatial.Sig6(rep.MinRGBA[k])
			rep.MaxRGBA[k] = clispatial.Sig6(rep.MaxRGBA[k])
			rep.MeanRGBA[k] = clispatial.Sig6(rep.MeanRGBA[k])
		}
		doc.VertexColorReport = rep

		var modelAnims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(inScene.Built, 30)
		for _, mc := range clips {
			modelAnims = append(modelAnims, mc.Animation)
		}
		outBytes, _, err := sceneexportglb.ExportGLB(inScene.Built, modelAnims)
		if err != nil {
			return err
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s/%s, %d vertices, %d islands, %d bytes)\n",
				out, rep.Mode, rep.Channel, rep.VerticesColored, rep.Islands, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
