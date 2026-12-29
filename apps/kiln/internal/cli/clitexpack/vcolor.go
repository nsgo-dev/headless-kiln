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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var VcolorCommand = &cliassemble2.Command{
	Name:    "vcolor",
	Args:    "<input" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Bake geometric fields (AO, curvature, dirt in the crevices, height, slope, radial distance, position, normal, solid), noise and checker patterns, the material's base colour, a colour per mesh part (material ID) or a random value per loose part into COLOR_0 vertex colours with RGBA channel packing, colour ramps and replace, multiply or add blending",
	Define:  defineVColor,
}

type VcolorResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	scenevetclinic.VColorReport
	// DeviceDoc is the device that traced the ao rays, absent without them.
	// Dirty describes the mask of -bake dirty.
	Dirty *authormeshcolorbake.DirtyVCReport `json:"dirty,omitempty"`
	clicore.DeviceDoc
}

func defineVColor(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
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
		gamma      float64
		rampStr    string
		mix        float64
		blendStr   string
		axisStr    string
		scale      float64
		contrast   float64
		out        string
		device     string
		asJSON     bool
	)
	fs.StringVar(&bakeStr, "bake", "", "single `field` to bake into RGB (ao, ao-height, curvature, dirty (Blender's Dirty Vertex Colors: dark crevices and light ridges over the whole model, keeping the alpha channel), height, slope, radial, noise, checker, position, normal, random, material-id, solid or solid:#rrggbb[aa]) or RGBA (basecolor, which then clears the material's base colour factor and texture); excludes -r/-g/-b/-a")
	fs.StringVar(&rStr, "r", "", "`field` to pack into the red channel of COLOR_0 (one of -bake's; basecolor gives its own channel, random one value per loose part)")
	fs.StringVar(&gStr, "g", "", "`field` to pack into the green channel of COLOR_0 (one of -bake's; basecolor gives its own channel, random one value per loose part)")
	fs.StringVar(&bStr, "b", "", "`field` to pack into the blue channel of COLOR_0 (one of -bake's; basecolor gives its own channel, random one value per loose part)")
	fs.StringVar(&aStr, "a", "", "`field` to pack into the alpha channel of COLOR_0 (one of -bake's; basecolor gives its own channel, random one value per loose part)")
	fs.StringVar(&colorStr, "color", "", "uniform `#rrggbb` or #rrggbbaa hex colour for solid mode (default #ffffff)")
	fs.IntVar(&samples, "samples", scenevetclinic.DefaultVColorAOSamples, fmt.Sprintf("hemisphere ray count `N` per vertex for ao baking (%d-%d)", scenevetclinic.MinVColorAOSamples, scenevetclinic.MaxVColorAOSamples))
	fs.Float64Var(&aoDistance, "ao-distance", 0, "maximum world-space ray distance for ao in `metres` (0 unlimited)")
	fs.IntVar(&smooth, "smooth", 0, "Laplacian vertex colour smoothing `iterations` across mesh neighbours")
	fs.Int64Var(&seed, "seed", 0, "`seed` of the random field's per-island values and of the noise field")
	fs.StringVar(&axisStr, "axis", "y", "up `axis` of the height, slope, radial and ao-height fields: x, y or z")
	fs.Float64Var(&scale, "scale", 1, "`factor` (> 0) multiplying object-space positions for the noise and checker fields, so 4 makes cells a quarter of a metre")
	fs.BoolVar(&invert, "invert", false, "invert RGB channels (1 - c) after baking and smoothing")
	fs.StringVar(&levelsStr, "levels", "", "remap contrast range as `min,max` (for example 0.2,0.8)")
	fs.Float64Var(&gamma, "gamma", 1, "raise each value to the `power` after -levels and before -invert (above 1 darkens the mid-tones)")
	fs.Float64Var(&contrast, "contrast", 1, "contrast `multiplier` (>= 0) around 0.5 after -gamma and before -invert")
	fs.StringVar(&rampStr, "ramp", "", "two `#rrggbb,#rrggbb` colours to tint a grey -bake field with, the first at 0 and the second at 1, after -invert")
	fs.Float64Var(&mix, "mix", 1, "blend `factor` in [0, 1] from the existing COLOR_0 (white where there is none) at 0 to the -blend result at 1")
	fs.StringVar(&blendStr, "blend", "replace", "`mode` combining the baked colours with the existing COLOR_0 at -mix: replace, multiply or add")
	dirty := defineVColorDirty(fs)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-vcolor.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.StringVar(&device, "device", rendercore.DeviceCPU, "`device` that traces the ao rays: cpu (bit-exact per GOARCH, so the colours are the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Vulkan, Direct3D 11 or OpenGL renderer, with ray queries where it has them; faster on large meshes, and its occlusion matches the cpu's but at rays grazing an edge; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("vcolor takes one input mesh or scene file, got %d arguments", len(args))
		}
		inPath := args[0]
		device, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}

		opts := scenevetclinic.VColorOptions{
			Device:     device,
			Samples:    samples,
			AODistance: aoDistance,
			Smooth:     smooth,
			Invert:     invert,
			Seed:       seed,
			Axis:       axisStr,
			Scale:      scale,
		}
		if _, err := scenevetclinic.ParseVColorAxis(axisStr); err != nil {
			return clicore.Usagef("-axis: %v", err)
		}
		blend, err := scenevetclinic.ParseVColorBlend(blendStr)
		if err != nil {
			return clicore.Usagef("-blend: %v", err)
		}
		opts.Blend = blend
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clicore.Usagef("-scale must be > 0, got %v", scale)
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < 0 {
			return clicore.Usagef("-contrast must be >= 0, got %v", contrast)
		}
		opts.Contrast, opts.HasContrast = contrast, contrast != 1

		if strings.TrimSpace(colorStr) != "" {
			c, err := scenevetclinic.ParseHexColor(colorStr)
			if err != nil {
				return clicore.Usagef("-color: %v", err)
			}
			opts.SolidColor = &c
		}

		if strings.TrimSpace(bakeStr) != "" {
			f, inlineCol, err := scenevetclinic.ParseVColorField(bakeStr)
			if err != nil {
				return clicore.Usagef("-bake: %v", err)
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
				return clicore.Usagef("%s: %v", cs.flag, err)
			}
			*cs.dst = f
			if inlineCol != nil {
				opts.ChannelSolid[i] = inlineCol
			}
		}

		if opts.Bake != scenevetclinic.VColorNone && opts.Channels.Any() {
			return clicore.Usagef("-bake cannot be combined with -r, -g, -b or -a")
		}
		if strings.TrimSpace(levelsStr) != "" {
			lo, hi, err := scenevetclinic.ParseVColorLevels(levelsStr)
			if err != nil {
				return clicore.Usagef("-levels: %v", err)
			}
			opts.HasLevels = true
			opts.LevelsMin = lo
			opts.LevelsMax = hi
		}
		if math.IsNaN(gamma) || math.IsInf(gamma, 0) || gamma <= 0 {
			return clicore.Usagef("-gamma must be a positive number, got %v", gamma)
		}
		opts.Gamma = gamma
		if strings.TrimSpace(rampStr) != "" {
			lo, hi, ok := strings.Cut(rampStr, ",")
			loC, errLo := scenevetclinic.ParseHexColor(lo)
			hiC, errHi := scenevetclinic.ParseHexColor(hi)
			if !ok || errLo != nil || errHi != nil {
				return clicore.Usagef("-ramp wants two colours as #rrggbb,#rrggbb, got %q", rampStr)
			}
			if !scenevetclinic.IsScalarVColorField(opts.Bake) {
				return clicore.Usagef("-ramp tints a grey -bake field: ao, ao-height, curvature, dirty, height, slope, radial, noise or checker")
			}
			opts.Ramp = &[2]math3d.Vec4{loC.Color, hiC.Color}
		}
		if math.IsNaN(mix) || mix < 0 || mix > 1 {
			return clicore.Usagef("-mix must be in [0, 1], got %v", mix)
		}
		opts.Mix, opts.HasMix = mix, mix != 1
		if opts.Bake == scenevetclinic.VColorNone && !opts.Channels.Any() && opts.Smooth == 0 && !opts.Invert && !opts.HasLevels && gamma == 1 && !opts.HasContrast {
			return clicore.Usagef("vcolor needs -bake <field>, at least one of -r/-g/-b/-a, or a post-op (-smooth, -levels, -gamma, -contrast, -invert)")
		}
		if samples < scenevetclinic.MinVColorAOSamples || samples > scenevetclinic.MaxVColorAOSamples {
			return clicore.Usagef("-samples must be between %d and %d, got %d", scenevetclinic.MinVColorAOSamples, scenevetclinic.MaxVColorAOSamples, samples)
		}
		if math.IsNaN(aoDistance) || math.IsInf(aoDistance, 0) || aoDistance < 0 {
			return clicore.Usagef("-ao-distance must be non-negative, got %v", aoDistance)
		}
		if smooth < 0 {
			return clicore.Usagef("-smooth must be non-negative, got %d", smooth)
		}

		if err := dirty.check(fs, opts); err != nil {
			return err
		}

		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-vcolor.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}
		if dirty.Attr != "" && format != "glb" {
			return clicore.Usagef("-attr needs a .glb output, as no other format holds a named attribute")
		}

		doc := VcolorResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "vcolor"},
			Input:      inPath,
			Format:     format,
		}

		inScene, ids, err := climesh.LoadMeshInput(inPath)
		if err != nil && inScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ids...)
		if diag.HasErrors(ids) || inScene == nil || inScene.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		if vcolorUsesDirty(opts) {
			mask, drep, err := authormeshcolorbake.DirtyVertexColors(inScene.Built, dirty.DirtyVCOptions)
			if err != nil {
				return err
			}
			opts.Dirty, doc.Dirty = mask, &drep
		}
		rep := scenevetclinic.VColorReport{Mode: string(opts.Bake)}
		if dirty.Attr != "" {
			// The mask is in its own attribute, so COLOR_0 stays as it is.
			rep.PartsProcessed, rep.TotalVertices = doc.Dirty.Primitives, doc.Dirty.Vertices
			for k := range 3 {
				rep.MinColor[k], rep.MaxColor[k] = doc.Dirty.MinTone, doc.Dirty.MaxTone
			}
		} else if rep, err = sceneproject.BakeVertexColors(inScene.Built, opts); err != nil {
			return err
		}
		for k := range 4 {
			rep.MinColor[k] = clispatial.Sig6(rep.MinColor[k])
			rep.MaxColor[k] = clispatial.Sig6(rep.MaxColor[k])
		}
		doc.VColorReport = rep
		if rep.Device.Device != "" {
			doc.DeviceDoc = clicore.DeviceDocOf(rep.Device)
		}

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
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(inScene.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = clibakemaps.WriteMeshFiles(out, sidecars); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d vertices, %s, %d bytes)\n",
				out, rep.TotalVertices, rep.Mode, doc.Bytes)
			if doc.Dirty != nil && doc.Dirty.Bake != "" {
				fmt.Fprintf(a.Stdout, "%s (%dx%d, %d texels)\n", doc.Dirty.Bake, doc.Dirty.BakeSize, doc.Dirty.BakeSize, doc.Dirty.BakedTexels)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
