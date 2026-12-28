package cliassetgraph

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// bakeCommand bakes path-traced lightmaps and light probes beside a scene, deterministically on the CPU or with native ray queries on the hardware GPU.
var bakeCommand = &cliassemble2.Command{
	Name:    "bake",
	Args:    "<scene.yaml>",
	Summary: "Bake global illumination (lightmaps and light probes) for static objects into a *.lightmaps.yaml sidecar beside the scene",
	Note:    "It bakes the scene's own lights and sky. To bake them into vertex colors use kiln vbake; for one lightmap PNG of a model under a sun and a sky set by flags use kiln lightbake.",
	Define:  defineBake,
}

type bakeStats struct {
	Atlases         int `json:"atlases"`
	Objects         int `json:"objects"`
	StaticTriangles int `json:"staticTriangles"`
	CoveredTexels   int `json:"coveredTexels"`
	Probes          int `json:"probes"`
}

type BakeResult struct {
	clicore.JSONResult
	clicore.DeviceDoc
	Scene   string     `json:"scene"`
	Sidecar string     `json:"sidecar,omitempty"`
	Files   []string   `json:"files,omitempty"`
	Stats   *bakeStats `json:"stats,omitempty"`
}

func defineBake(a *cliassemble2.App, fsFlags *flag.FlagSet) func(args []string) error {
	var (
		res         int
		tpu         float64
		samples     int
		bounces     int
		padding     int
		format      string
		directional bool
		denoise     string
		seed        uint64
		noProbes    bool
		out         string
		device      string
		asJSON      bool
	)
	fsFlags.IntVar(&res, "resolution", 512, "lightmap atlas resolution in `texels`")
	fsFlags.Float64Var(&tpu, "texels-per-unit", 8, "lightmap texels per world unit `N`")
	fsFlags.IntVar(&samples, "samples", 64, "path-tracing samples per texel `N`")
	fsFlags.IntVar(&bounces, "bounces", 2, "indirect light bounces `N` (0 for direct static light only)")
	fsFlags.IntVar(&padding, "padding", 2, "chart gutter padding in `texels`")
	fsFlags.StringVar(&format, "format", "rgbm", "lightmap atlas `format`: rgbm or hdr")
	fsFlags.BoolVar(&directional, "directional", false, "also bake companion L1 SH directional lightmap atlases")
	fsFlags.StringVar(&denoise, "denoise", "atrous", "post-bake denoise `filter`: atrous, bilateral or none")
	fsFlags.Uint64Var(&seed, "seed", 1, "deterministic path-tracer RNG `seed`")
	fsFlags.BoolVar(&noProbes, "no-probes", false, "skip baking a LightProbeGrid for dynamic objects; for a probe grid alone or reflection probes use kiln probes")
	fsFlags.StringVar(&out, "o", "", "output *.lightmaps.yaml sidecar `file` relative to the scene directory (defaults to scene lightmaps: or <scene>.lightmaps.yaml)")
	fsFlags.StringVar(&device, "device", rendercore.DeviceCPU, "`device` that path-traces the bake: cpu (bit-exact per GOARCH, so the lightmaps are the same on every machine), gpu (native ray queries on the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, its lightmaps match cpu ones within sampling noise; fails where there is none) or auto (gpu when there is one with ray queries, else cpu, recorded as deviceFallback). Scenes with textured or vertex-coloured albedo, triplanar or emissive textures, blended materials or spot cookies still bake on the cpu")
	fsFlags.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("bake takes one scene file, got %d arguments", len(args))
		}
		if res <= 0 {
			return clicore.Usagef("-resolution must be positive, got %d", res)
		}
		if tpu <= 0 {
			return clicore.Usagef("-texels-per-unit must be positive, got %v", tpu)
		}
		if samples <= 0 {
			return clicore.Usagef("-samples must be positive, got %d", samples)
		}
		if bounces < 0 {
			return clicore.Usagef("-bounces must be 0 or more, got %d", bounces)
		}
		if padding < 0 {
			return clicore.Usagef("-padding must be 0 or more, got %d", padding)
		}
		fmtNorm := lightbake.AtlasFormat(strings.ToLower(strings.TrimSpace(format)))
		if fmtNorm != lightbake.AtlasRGBM && fmtNorm != lightbake.AtlasHDR {
			return clicore.Usagef("-format must be rgbm or hdr, got %q", format)
		}
		denoiseNorm := lightbake.DenoiseMode(strings.ToLower(strings.TrimSpace(denoise)))
		if denoiseNorm != lightbake.DenoiseATrous && denoiseNorm != lightbake.DenoiseBilateral && denoiseNorm != lightbake.DenoiseNone {
			return clicore.Usagef("-denoise must be atrous, bilateral or none, got %q", denoise)
		}
		if seed == 0 {
			return clicore.Usagef("-seed must be positive")
		}
		device, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}

		scenePath := args[0]
		dir := filepath.Dir(scenePath)
		base := filepath.Base(scenePath)

		var relOut string
		if trimmed := strings.TrimSpace(out); trimmed != "" {
			if filepath.IsAbs(trimmed) {
				r, err := filepath.Rel(dir, trimmed)
				if err != nil || strings.HasPrefix(r, "..") {
					return clicore.Usagef("-o %q must lie inside the scene's directory %q", out, dir)
				}
				relOut = filepath.ToSlash(r)
			} else {
				relOut = path.Clean(filepath.ToSlash(trimmed))
			}
			if !fs.ValidPath(relOut) {
				return clicore.Usagef("-o %q is not a valid relative path inside %q", out, dir)
			}
			lower := strings.ToLower(relOut)
			if !strings.HasSuffix(lower, ".lightmaps.yaml") && !strings.HasSuffix(lower, ".lightmaps.yml") {
				return clicore.Usagef("-o %q must end with .lightmaps.yaml or .lightmaps.yml", out)
			}
		}

		doc := BakeResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "bake", Diagnostics: []diag.Diagnostic{}},
			Scene:      scenePath,
		}

		data, err := os.ReadFile(scenePath)
		if err != nil {
			return err
		}
		parsed, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: scenePath})
		if err != nil {
			// Run scene.Load to get kiln's standard schema/parse/lint diagnostics on failure.
			_, ds, _ := sceneclothedit1.Load(scenePath, scenecore2.LoadOptions{})
			doc.Diagnostics = ds
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		fsys := os.DirFS(dir)
		assets := scenemodel.NewAssets(fsys)
		resolved := parsed
		if parsed.RefersToScenes() {
			r, err := sceneformat.Resolve(parsed, assets)
			if err != nil {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Error,
					Code:     diag.CodeBuildFailed,
					Stage:    diag.StageBake,
					File:     scenePath,
					Message:  err.Error(),
				})
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			resolved = r
		}

		opts := lightbake.DefaultOptions()
		opts.Resolution = res
		opts.TexelsPerUnit = float32(tpu)
		opts.Samples = samples
		opts.Bounces = bounces
		opts.DirectOnly = bounces == 0
		opts.Padding = padding
		opts.Format = fmtNorm
		opts.Directional = directional
		opts.Denoise = denoiseNorm
		opts.Seed = seed
		opts.GenerateProbeGrid = !noProbes

		hw, info, err := rendercore.OpenRayQueryDevice(device)
		if err != nil {
			return err
		}
		if hw != nil {
			defer hw.Close()
			// lightbake bakes on the GPU only the scenes its compute shader can shade and quietly bakes the rest on the CPU without saying so (nsgo-dev/nsgo-game#4844), so deviceFallback cannot report it.
			opts.Hardware = hw
		}
		doc.DeviceDoc = clicore.DeviceDocOf(info)

		switch {
		case relOut != "":
			opts.SidecarPath = relOut
		case strings.TrimSpace(parsed.Lightmaps) != "":
			opts.SidecarPath = strings.TrimSpace(parsed.Lightmaps)
		default:
			opts.SidecarPath = render3d.LightmapSidecarPath(base)
		}

		resBake, err := lightbake.BakeScene(resolved, assets, base, opts)
		if err != nil {
			doc.Diagnostics = append(doc.Diagnostics, bakeErrorDiag(scenePath, err))
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		root, err := os.OpenRoot(dir)
		if err != nil {
			return err
		}
		defer root.Close()
		if err := resBake.WriteToRoot(root); err != nil {
			return err
		}

		files := make([]string, 0, len(resBake.Files))
		for rel := range resBake.Files {
			files = append(files, filepath.ToSlash(filepath.Join(dir, filepath.FromSlash(rel))))
		}
		slices.Sort(files)

		doc.Sidecar = filepath.ToSlash(filepath.Join(dir, filepath.FromSlash(resBake.SidecarPath)))
		doc.Files = files
		doc.Stats = &bakeStats{
			Atlases:         resBake.Stats.Atlases,
			Objects:         resBake.Stats.Objects,
			StaticTriangles: resBake.Stats.StaticTriangles,
			CoveredTexels:   resBake.Stats.CoveredTexels,
			Probes:          resBake.Stats.Probes,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s: %d atlas(es), %d object(s), %d texels, %d probe(s)\n",
				doc.Sidecar, doc.Stats.Atlases, doc.Stats.Objects, doc.Stats.CoveredTexels, doc.Stats.Probes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func bakeErrorDiag(scenePath string, err error) diag.Diagnostic {
	msg := strings.TrimPrefix(err.Error(), "lightbake: ")
	if strings.Contains(msg, "no visible static objects") {
		return diag.Diagnostic{
			Severity: diag.Error,
			Code:     diag.CodeBakeNoStatic,
			Stage:    diag.StageBake,
			File:     scenePath,
			Message:  msg,
			Fix:      "mark static geometry objects with lightmap: {static: true} and static lights with bake: static",
		}
	}
	return diag.Diagnostic{
		Severity: diag.Error,
		Code:     diag.CodeBakeFailed,
		Stage:    diag.StageBake,
		File:     scenePath,
		Message:  msg,
		Fix:      "check the scene's geometry, materials and static lightmap settings",
	}
}
