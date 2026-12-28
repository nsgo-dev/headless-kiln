package clidraw

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorchip"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var ChipCommand = &cliassemble2.Command{
	Name:    "chip",
	Args:    "<prop" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Cut chipped and worn edges into a game prop's geometry: seeded stone chunks, wood splinters or metal nicks and dents along its convex edges, watertight, with UVs, a damage mask attribute and a triangle budget",
	Define:  defineChip,
}

type ChipResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorchip.Report
}

func defineChip(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	d := authorchip.DefaultOptions()
	opts := d
	var (
		presetStr  string
		sizeStr    string
		maskStr    string
		protectStr string
		out        string
		asJSON     bool
	)
	fs.StringVar(&presetStr, "preset", string(d.Preset), "damage `preset`: stone (angular chunks), wood (splinters along the grain) or metal (bevelled nicks and dents)")
	fs.Float64Var(&opts.Amount, "amount", d.Amount, "`share` in [0, 1] of the eligible edge length the chips cover")
	fs.StringVar(&sizeStr, "size", "auto", fmt.Sprintf("chip size range `min,max` in metres, or auto (%g%% to %g%% of the bounds' diagonal)", authorchip.AutoSizeMin*100, authorchip.AutoSizeMax*100))
	fs.Float64Var(&opts.Depth, "depth", d.Depth, fmt.Sprintf("how deep a chip bites as a `share` of its size, in [%g, %g]", authorchip.MinDepth, authorchip.MaxDepth))
	fs.Float64Var(&opts.Roughness, "roughness", d.Roughness, "how irregular each chip's outline is, a `share` in [0, 1]")
	fs.Float64Var(&opts.NoiseFreq, "noise-freq", 0, fmt.Sprintf("spatial `frequency` in cycles per metre of the noise that clusters chips along the edges (default %g over the bounds' diagonal)", authorchip.AutoNoiseCycles))
	fs.Float64Var(&opts.Angle, "angle", d.Angle, "ridge turning angle in `degrees` (0-180) at and above which an edge is chipped: the dihedral angle of a sharp edge, or the turn of a rounded one across a chip's width")
	fs.StringVar(&maskStr, "mask", "", "limit chips to part of the surface: material:`name`[|name...], attr:_NAME (a FLOAT vertex attribute), color (COLOR_0 luminance) or texture:file.png (sampled through TEXCOORD_0)")
	fs.StringVar(&protectStr, "protect", authorchip.DefaultProtect, "comma-separated `faces` chips stay off so props still sit flat: bottom, top, +x, -x, +y, -y, +z, -z (faces within 30 degrees of the axis), material:name, or none")
	fs.StringVar(&opts.Grain, "grain", d.Grain, "wood grain `direction` splinters run along: auto (along each edge), x, y or z")
	fs.StringVar(&opts.ChipColor, "chip-color", d.ChipColor, "`colour` of the surface chips reveal, in a <material>_chip copy of each material: auto (the preset's fresh stone, wood or bare metal), #rrggbb, or none to keep the source material")
	fs.StringVar(&opts.MaskAttribute, "mask-attr", d.MaskAttribute, "FLOAT vertex attribute `name` written 1 on chip faces and 0 elsewhere, for dirt in the chips")
	fs.IntVar(&opts.MaxTris, "max-tris", 0, "triangle `budget` of the result, met by dropping the lowest-priority chips (0 for none)")
	fs.Int64Var(&opts.Seed, "seed", d.Seed, "deterministic `seed` for chip placement and shapes")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-chip.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("chip takes one model or scene file, got %d arguments", len(args))
		}
		var err error
		if opts.Preset, err = authorchip.ParsePreset(presetStr); err != nil {
			return clicore.Usagef("-preset: %v", err)
		}
		if s := strings.TrimSpace(sizeStr); s != "auto" {
			lo, hi, ok := strings.Cut(s, ",")
			mn, err1 := strconv.ParseFloat(strings.TrimSpace(lo), 64)
			mx, err2 := strconv.ParseFloat(strings.TrimSpace(hi), 64)
			if !ok || err1 != nil || err2 != nil {
				return clicore.Usagef("-size must be auto or min,max metres, got %q", sizeStr)
			}
			opts.SizeMin, opts.SizeMax = mn, mx
		}
		if opts.Mask, err = authorchip.ParseMask(maskStr); err != nil {
			return clicore.Usagef("-mask: %v", err)
		}
		if opts.Protect, err = authorchip.ParseProtect(protectStr); err != nil {
			return clicore.Usagef("-protect: %v", err)
		}
		opts.MaskAttribute = strings.TrimSpace(opts.MaskAttribute)
		if err := opts.Validate(); err != nil {
			return clicore.Usagef("%v", err)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-chip.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}
		doc := ChipResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "chip"}, Input: inPath, Format: format}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		rep, err := authorchip.ChipBuilt(sc.Built, sc.MaterialNames, opts)
		if err != nil {
			return err
		}
		doc.Report = rep
		if rep.Chips == 0 {
			d := diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeChipNone, Stage: diag.StageMesh, File: inPath, Message: "nothing was chipped, so the output is the input's shape", Fix: "give a smaller -size, a higher -amount or -protect none"}
			if len(rep.Skipped) > 0 {
				d.Object = rep.Skipped[0].Object
				d.Message += fmt.Sprintf(": %s was skipped, %s", rep.Skipped[0].Object, rep.Skipped[0].Reason)
				d.Fix = "make the part one closed mesh first, with kiln remesh or kiln meshclean"
			}
			doc.Diagnostics = append(doc.Diagnostics, d)
		}

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		if format == "glb" {
			var anims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				anims = append(anims, mc.Animation)
			}
			if outBytes, _, err = sceneexportglb.ExportGLB(sc.Built, anims); err != nil {
				return err
			}
		} else {
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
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
		doc.File, doc.Bytes = out, len(outBytes)
		if !asJSON {
			watertight := "watertight"
			if !rep.WatertightAfter {
				watertight = "not watertight"
			}
			fmt.Fprintf(a.Stdout, "%s (%s, %d chips, %d -> %d triangles, %s, mask %s, %d bytes)\n",
				out, rep.Preset, rep.Chips, rep.TrianglesBefore, rep.TrianglesAfter, watertight, rep.MaskAttribute, doc.Bytes)
			for _, s := range rep.Skipped {
				fmt.Fprintf(a.Stdout, "  skipped %s: %s\n", s.Object, s.Reason)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
