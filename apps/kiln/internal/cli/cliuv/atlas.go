package cliuv

import (
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var AtlasCommand = &cliassemble2.Command{
	Name:    "atlas",
	Args:    "<model.glb>",
	Summary: "Combine multiple GLB materials into a single packed PBR texture atlas and merge static parts into one draw call",
	Define:  defineAtlas,
}

type atlasOutputFiles struct {
	BaseColor string `json:"baseColor"`
	Normal    string `json:"normal,omitempty"`
	ORM       string `json:"orm,omitempty"`
	Emissive  string `json:"emissive,omitempty"`
	Opacity   string `json:"opacity,omitempty"`
}

type AtlasResult struct {
	clicore.JSONResult
	Model      string            `json:"model"`
	File       string            `json:"file,omitempty"`
	Bytes      int               `json:"bytes,omitempty"`
	AtlasFiles *atlasOutputFiles `json:"atlasFiles,omitempty"`
	// ImportSidecar is the import sidecar written beside File with the thresholds of the LOD chain the input holds.
	ImportSidecar string `json:"importSidecar,omitempty"`
	scenelod.MaterialAtlasReport
}

func defineAtlas(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out       string
		sizePx    int
		marginPx  int
		atlasDir  string
		joinParts bool
		keepSkins bool
		modeFlag  string
		mapsFlag  string
		asJSON    bool
	)
	fs.StringVar(&out, "o", "", "output GLB `file` (defaults to out/<model>-atlas.glb)")
	fs.IntVar(&sizePx, "size", scenelod.DefaultMaterialAtlasSize, fmt.Sprintf("square atlas resolution in `pixels` (16-%d)", scenelod.MaxMaterialAtlasSize))
	fs.IntVar(&marginPx, "margin", scenelod.DefaultMaterialAtlasMargin, "edge-padding dilation gutter in `pixels` around each packed tile (>= 0)")
	fs.StringVar(&atlasDir, "atlas-dir", "", "optional `directory` to also write standalone basecolor.png, normal.png and orm.png atlas images (and emissive.png, opacity.png with -maps)")
	fs.BoolVar(&joinParts, "join-parts", true, "merge compatible static un-animated rigid parts into a single draw call")
	fs.BoolVar(&keepSkins, "keep-skins", false, "with -join-parts, also merge skinned parts that share a skeleton, keeping their joints, weights and skin")
	fs.StringVar(&modeFlag, "mode", "remap", "`mode`: remap copies one unit square of each material into its own tile; rebake unwraps a fresh UV0 over every part and bakes each texel through the original UVs and sampler, so tiling materials repeat instead of smearing (power-of-two -size from 64)")
	fs.StringVar(&mapsFlag, "maps", "", "extra atlas `maps` beyond basecolor, normal and orm: +emissive,opacity (the leading + is optional)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("atlas takes one model file, got %d arguments", len(args))
		}
		if sizePx < 16 || sizePx > scenelod.MaxMaterialAtlasSize {
			return clicore.Usagef("-size must be between 16 and %d, got %d", scenelod.MaxMaterialAtlasSize, sizePx)
		}
		if marginPx < 0 {
			return clicore.Usagef("-margin must be >= 0, got %d", marginPx)
		}
		if marginPx*2 >= sizePx {
			return clicore.Usagef("-margin %d is too large for %dpx atlas", marginPx, sizePx)
		}

		mode, err := scenelod.ParseMaterialAtlasMode(modeFlag)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		if mode == scenelod.MaterialAtlasRebake && !scenecore5.IsValidBakeSize(sizePx) {
			return clicore.Usagef("-mode rebake needs a power-of-two -size between 64 and %d, got %d", scenecore3.MaxTextureSize, sizePx)
		}
		if mode == scenelod.MaterialAtlasRebake && marginPx > 64 {
			return clicore.Usagef("-mode rebake needs -margin of at most 64, got %d", marginPx)
		}
		withEmissive, withOpacity, err := parseAtlasMaps(mapsFlag)
		if err != nil {
			return clicore.Usagef("-maps: %v", err)
		}

		modelPath := args[0]
		if out == "" {
			out = filepath.Join("out", clicore.SceneBase(modelPath)+"-atlas.glb")
		}
		if strings.ToLower(filepath.Ext(out)) != ".glb" {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}

		sc, ds, msft, err := LoadAtlasInput(modelPath)
		if err != nil && sc == nil {
			return err
		}
		doc := AtlasResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "atlas", Diagnostics: ds},
			Model:      modelPath,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		atlasRes, err := sceneperf.BuildMaterialAtlas(sc.Built, scenelod.MaterialAtlasOptions{
			Size:      sizePx,
			Margin:    marginPx,
			JoinParts: joinParts,
			KeepSkins: keepSkins,
			Mode:      mode,
			Emissive:  withEmissive,
			Opacity:   withOpacity,
		})
		if err != nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, atlasRes.Diagnostics...)

		if strings.TrimSpace(atlasDir) != "" {
			files := &atlasOutputFiles{
				BaseColor: filepath.Join(atlasDir, "basecolor.png"),
			}
			if err := climesh.WritePNGFile(files.BaseColor, atlasRes.BaseColor); err != nil {
				return err
			}
			if atlasRes.Normal != nil {
				files.Normal = filepath.Join(atlasDir, "normal.png")
				if err := climesh.WritePNGFile(files.Normal, atlasRes.Normal); err != nil {
					return err
				}
			}
			if atlasRes.ORM != nil {
				files.ORM = filepath.Join(atlasDir, "orm.png")
				if err := climesh.WritePNGFile(files.ORM, atlasRes.ORM); err != nil {
					return err
				}
			}
			for _, extra := range []struct {
				img  *image.NRGBA
				name string
				dst  *string
			}{{atlasRes.Emissive, "emissive.png", &files.Emissive}, {atlasRes.Opacity, "opacity.png", &files.Opacity}} {
				if extra.img == nil {
					continue
				}
				*extra.dst = filepath.Join(atlasDir, extra.name)
				if err := climesh.WritePNGFile(*extra.dst, extra.img); err != nil {
					return err
				}
			}
			doc.AtlasFiles = files
		}

		// Coarser detail levels, which carry the atlas UVs too, are written as kiln glbopt writes a chain: each level a <node>_LOD<n> sibling, or an MSFT_lod alternate with its screen coverage when the input's were, with its thresholds in the import sidecar.
		lods := scenelod.UnpackPartLODs(sc.Built)
		if msft.MSFT && lods.Levels >= 2 {
			lods.MSFT, lods.Levels, lods.Coverage = true, msft.Levels, msft.Coverage
		}

		var modelAnims []scenemodel.GLBAnimation
		modelClips, _ := scenefbx.ModelClips(sc.Built, 30)
		for _, mc := range modelClips {
			modelAnims = append(modelAnims, mc.Animation)
		}
		glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
		if err != nil {
			return fmt.Errorf("atlas export: %w", err)
		}
		if len(lods.Bases) > 0 {
			if glbBytes, _, err = sceneface.RepackGLBLODs(glbBytes, lods); err != nil {
				return fmt.Errorf("atlas export: %w", err)
			}
		}
		if err := WriteBytesAtomic(out, glbBytes); err != nil {
			return err
		}
		if len(lods.Bases) > 0 {
			if doc.ImportSidecar, err = climesh.WriteGLBOptLODSidecar(modelPath, out, lods); err != nil {
				return err
			}
		}

		doc.File = out
		doc.Bytes = len(glbBytes)
		doc.MaterialAtlasReport = atlasRes.Report

		if !asJSON {
			rep := atlasRes.Report
			fmt.Fprintf(a.Stdout, "%s (%dx%d atlas, materials: %d -> %d, draw calls: %d -> %d)\n",
				out, rep.AtlasSize, rep.AtlasSize, rep.MaterialsBefore, rep.MaterialsAfter, rep.DrawCallsBefore, rep.DrawCallsAfter)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// loadAtlasInput is loadMeshInput for kiln atlas. NSGo Game loads <node>_LOD<n> chains and, since https://github.com/nsgo-dev/nsgo-game/issues/3918, MSFT_lod alternates into Part.LODs, which BuildMaterialAtlas maps onto the atlas with their part, pairing a level's parts with its finest node's by position whatever their materials: a .glb with MSFT_lod alternates loads as kiln glbopt loads it instead, each level a drawable of its own, and its levels become Part.LODs again (scene.PackLODDrawables) only where their parts use the same materials and skin. It returns the chains the file held, whose MSFT_lod layout and screen coverage the written file keeps, with a warning for each chain whose levels could not follow their part.
func LoadAtlasInput(path string) (*sceneclothedit1.Scene, []diag.Diagnostic, scenelod.GLBLODChains, error) {
	var none scenelod.GLBLODChains
	if !strings.EqualFold(filepath.Ext(path), ".glb") {
		sc, ds, err := climesh.LoadMeshInput(path)
		return sc, ds, none, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		sc, ds, err := climesh.LoadMeshInput(path)
		return sc, ds, none, err
	}
	unpacked, chains, err := scenelod.UnpackGLBLODs(data)
	if err != nil || !chains.MSFT || len(chains.Bases) == 0 {
		sc, ds, err := climesh.LoadMeshInput(path)
		return sc, ds, none, err
	}
	sc, ds, err := climesh.LoadUnpackedGLB(path, unpacked)
	if sc == nil || sc.Built == nil {
		return sc, ds, chains, err
	}
	if dropped := scenelod.PackLODDrawables(sc.Built); len(dropped) > 0 {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeLODSkipped,
			Stage:    diag.StageMesh,
			Message:  fmt.Sprintf("%s keep only their finest detail level, as their coarser levels do not draw the same parts with the same materials and skin", strings.Join(dropped, ", ")),
			Fix:      "generate LODs from the atlased model with kiln lod",
		})
	}
	return sc, ds, chains, err
}

// parseAtlasMaps parses -maps: a comma-separated list of the extra atlas maps emissive and opacity, optionally led by +.
func parseAtlasMaps(spec string) (emissive, opacity bool, err error) {
	spec = strings.TrimPrefix(strings.TrimSpace(spec), "+")
	for raw := range strings.SplitSeq(spec, ",") {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "":
		case "emissive", "emission":
			emissive = true
		case "opacity", "alpha":
			opacity = true
		default:
			return false, false, fmt.Errorf("unknown atlas map %q (valid: emissive, opacity)", raw)
		}
	}
	return emissive, opacity, nil
}
