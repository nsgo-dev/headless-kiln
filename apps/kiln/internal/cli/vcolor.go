package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenevetclinic"
)

var vcolorCommand = &command{
	name:    "vcolor",
	args:    "<input.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Bake geometric fields (AO, curvature, height, slope, position, normal, solid), the material's base colour or a random value per loose part into COLOR_0 vertex colours with RGBA channel packing",
	define:  defineVColor,
}

type vcolorResult struct {
	result
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	scenevetclinic.VColorReport
}

func defineVColor(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		bakeStr    string
		rStr       string
		gStr       string
		bStr       string
		aStr       string
		colorStr   string
		samples    int
		aoDistance float64
		smooth     int
		seed       int64
		invert     bool
		levelsStr  string
		out        string
		asJSON     bool
	)
	fs.StringVar(&bakeStr, "bake", "", "single `field` to bake into RGB (ao, curvature, dirty, height, slope, position, normal, random, solid or solid:#rrggbb[aa]) or RGBA (basecolor, which then clears the material's base colour factor and texture); excludes -r/-g/-b/-a")
	fs.StringVar(&rStr, "r", "", "`field` to pack into the red channel of COLOR_0 (one of -bake's; basecolor gives its own channel, random one value per loose part)")
	fs.StringVar(&gStr, "g", "", "`field` to pack into the green channel of COLOR_0 (one of -bake's; basecolor gives its own channel, random one value per loose part)")
	fs.StringVar(&bStr, "b", "", "`field` to pack into the blue channel of COLOR_0 (one of -bake's; basecolor gives its own channel, random one value per loose part)")
	fs.StringVar(&aStr, "a", "", "`field` to pack into the alpha channel of COLOR_0 (one of -bake's; basecolor gives its own channel, random one value per loose part)")
	fs.StringVar(&colorStr, "color", "", "uniform `#rrggbb` or `#rrggbbaa` hex colour for solid mode (default #ffffff)")
	fs.IntVar(&samples, "samples", scenevetclinic.DefaultVColorAOSamples, fmt.Sprintf("hemisphere ray count `N` per vertex for ao baking (%d-%d)", scenevetclinic.MinVColorAOSamples, scenevetclinic.MaxVColorAOSamples))
	fs.Float64Var(&aoDistance, "ao-distance", 0, "maximum world-space ray distance for ao in `metres` (0 unlimited)")
	fs.IntVar(&smooth, "smooth", 0, "Laplacian vertex colour smoothing `iterations` across mesh neighbours")
	fs.Int64Var(&seed, "seed", 0, "`seed` of the random field's per-island values")
	fs.BoolVar(&invert, "invert", false, "invert RGB channels (1 - c) after baking and smoothing")
	fs.StringVar(&levelsStr, "levels", "", "remap contrast range as `min,max` (for example 0.2,0.8)")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-vcolor.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("vcolor takes one input mesh or scene file, got %d arguments", len(args))
		}
		inPath := args[0]

		opts := scenevetclinic.VColorOptions{
			Samples:    samples,
			AODistance: aoDistance,
			Smooth:     smooth,
			Invert:     invert,
			Seed:       seed,
		}

		if strings.TrimSpace(colorStr) != "" {
			c, err := scenevetclinic.ParseHexColor(colorStr)
			if err != nil {
				return usagef("-color: %v", err)
			}
			opts.SolidColor = &c
		}

		if strings.TrimSpace(bakeStr) != "" {
			f, inlineCol, err := scenevetclinic.ParseVColorField(bakeStr)
			if err != nil {
				return usagef("-bake: %v", err)
			}
			opts.Bake = f
			if inlineCol != nil {
				opts.SolidColor = inlineCol
			}
		}

		chSpecs := [4]struct {
			flag string
			raw  string
			dst  *scenevetclinic.VColorField
		}{
			{"-r", rStr, &opts.Channels.R},
			{"-g", gStr, &opts.Channels.G},
			{"-b", bStr, &opts.Channels.B},
			{"-a", aStr, &opts.Channels.A},
		}
		for i, cs := range chSpecs {
			if strings.TrimSpace(cs.raw) == "" {
				continue
			}
			f, inlineCol, err := scenevetclinic.ParseVColorField(cs.raw)
			if err != nil {
				return usagef("%s: %v", cs.flag, err)
			}
			*cs.dst = f
			if inlineCol != nil {
				opts.ChannelSolid[i] = inlineCol
			}
		}

		if opts.Bake != scenevetclinic.VColorNone && opts.Channels.Any() {
			return usagef("-bake cannot be combined with -r, -g, -b or -a")
		}
		if strings.TrimSpace(levelsStr) != "" {
			lo, hi, err := scenevetclinic.ParseVColorLevels(levelsStr)
			if err != nil {
				return usagef("-levels: %v", err)
			}
			opts.HasLevels = true
			opts.LevelsMin = lo
			opts.LevelsMax = hi
		}
		if opts.Bake == scenevetclinic.VColorNone && !opts.Channels.Any() && opts.Smooth == 0 && !opts.Invert && !opts.HasLevels {
			return usagef("vcolor needs -bake <field>, at least one of -r/-g/-b/-a, or a post-op (-smooth, -levels, -invert)")
		}
		if samples < scenevetclinic.MinVColorAOSamples || samples > scenevetclinic.MaxVColorAOSamples {
			return usagef("-samples must be between %d and %d, got %d", scenevetclinic.MinVColorAOSamples, scenevetclinic.MaxVColorAOSamples, samples)
		}
		if math.IsNaN(aoDistance) || math.IsInf(aoDistance, 0) || aoDistance < 0 {
			return usagef("-ao-distance must be non-negative, got %v", aoDistance)
		}
		if smooth < 0 {
			return usagef("-smooth must be non-negative, got %d", smooth)
		}

		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-vcolor.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := vcolorResult{
			result: result{Version: jsonVersion, Command: "vcolor"},
			Input:  inPath,
			Format: format,
		}

		inScene, ids, err := loadMeshInput(inPath)
		if err != nil && inScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ids...)
		if diag.HasErrors(ids) || inScene == nil || inScene.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := sceneproject.BakeVertexColors(inScene.Built, opts)
		if err != nil {
			return err
		}
		for k := range 4 {
			rep.MinColor[k] = sig6(rep.MinColor[k])
			rep.MaxColor[k] = sig6(rep.MaxColor[k])
		}
		doc.VColorReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(inScene.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			outBytes, _, err = sceneexportglb.ExportGLB(inScene.Built, modelAnims)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = encodeMeshFile(inScene.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.finish(asJSON, &doc, &doc.result)
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = writeMeshFiles(out, sidecars); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d vertices, %s, %d bytes)\n",
				out, rep.TotalVertices, rep.Mode, doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
