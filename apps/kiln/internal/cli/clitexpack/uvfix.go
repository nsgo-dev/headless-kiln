package clitexpack

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshuvcopy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var UvfixCommand = &cliassemble2.Command{
	Name:    "uvfix",
	Args:    "<input" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Transform, flip-V, tile, rotate or unit-square normalize a mesh's UV layout, or scale it as a whole to a texel density where kiln texel scales each island, or copy, swap or move its TEXCOORD_0..3 channels; to unwrap or pack, use kiln uv",
	Define:  defineUVFix,
}

type UvfixResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	// Sidecars are the files written beside File, such as an .obj's material library.
	Sidecars []string `json:"sidecars,omitempty"`
	authoruv.UVTransformReport
	// ChannelOp is what a -copy-uv, -swap-uv or -move-uv run without a transform did to the GLB's TEXCOORD attributes.
	ChannelOp *authormeshuvcopy.MeshUVCopyReport `json:"channelOp,omitempty"`
}

// uvSwapFlag is -swap-uv: alone it swaps TEXCOORD_0 and TEXCOORD_1, as kiln uv -swap-uv does, and -swap-uv=a:b swaps channels a and b.
type uvSwapFlag struct {
	set      bool
	from, to int
}

func (f *uvSwapFlag) String() string {
	if f == nil || !f.set {
		return ""
	}
	return fmt.Sprintf("%d:%d", f.from, f.to)
}

func (f *uvSwapFlag) Set(v string) error {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true":
		*f = uvSwapFlag{set: true, from: 0, to: 1}
		return nil
	case "false":
		*f = uvSwapFlag{}
		return nil
	}
	from, to, err := parseUVChannelPair(v)
	if err != nil {
		return err
	}
	*f = uvSwapFlag{set: true, from: min(from, to), to: max(from, to)}
	return nil
}

func (f *uvSwapFlag) IsBoolFlag() bool { return true }

// parseUVChannelPair parses src:dst, two different TEXCOORD channels in 0..3.
func parseUVChannelPair(v string) (int, int, error) {
	a, b, ok := strings.Cut(strings.TrimSpace(v), ":")
	from, errA := strconv.Atoi(strings.TrimSpace(a))
	to, errB := strconv.Atoi(strings.TrimSpace(b))
	if !ok || errA != nil || errB != nil || from < 0 || from > 3 || to < 0 || to > 3 || from == to {
		return 0, 0, fmt.Errorf("want src:dst, two different channels in 0..3, got %q", v)
	}
	return from, to, nil
}

func defineUVFix(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		channel        int
		flipV          bool
		flipU          bool
		scaleStr       string
		texelDensity   float64
		texSize        int
		offsetStr      string
		rotateDeg      float64
		pivotStr       string
		normalize      bool
		margin         float64
		keepAspect     bool
		material       int
		clamp          bool
		swapUV         uvSwapFlag
		copyUV         string
		moveUV         string
		onlyMissing    bool
		match          string
		recalcTangents bool
		out            string
		asJSON         bool
	)

	fs.IntVar(&channel, "channel", 0, "target UV `channel`: 0 (TEXCOORD_0) or 1 (TEXCOORD_1)")
	fs.BoolVar(&flipV, "flip-v", false, "mirror V coordinates (v' = 1 - v) for OpenGL/DirectX/glTF/OBJ conversion")
	fs.BoolVar(&flipU, "flip-u", false, "mirror U coordinates (u' = 1 - u)")
	fs.StringVar(&scaleStr, "scale", "1,1", "UV scale as `s` or su,sv around -pivot: 2,2 tiles the texture twice each way; it multiplies a -texel-density scale")
	fs.Float64Var(&texelDensity, "texel-density", 0, "scale the whole layout around -pivot by one factor to this area-weighted texel density in `px/m` (0 keeps it); kiln texel -mode set brings each island to it on its own")
	fs.IntVar(&texSize, "tex-size", 1024, "side of the square texture in `pixels` -texel-density counts, at least 16")
	fs.StringVar(&offsetStr, "offset", "0,0", "UV translation as `du,dv`, after the scale and rotation: UDIM tile N is (N-1001)%10,(N-1001)/10, so 1,0 for 1002 and 0,1 for 1011")
	fs.Float64Var(&rotateDeg, "rotate", 0, "UV rotation in `degrees` counter-clockwise around -pivot")
	fs.StringVar(&pivotStr, "pivot", "", "`u,v` pivot for -scale, -texel-density and -rotate (default 0.5,0.5, the UV centre, as kiln uv scales and rotates)")
	fs.BoolVar(&normalize, "normalize", false, "uniformly remap UV bounds into [margin, 1-margin] preserving aspect ratio")
	fs.Float64Var(&margin, "margin", 0, "uniform border `inset` in [0, 0.5) used with -normalize")
	fs.BoolVar(&keepAspect, "keep-aspect", true, "preserve the UV aspect ratio with -normalize (false fills [margin, 1-margin] on each axis)")
	fs.IntVar(&material, "material", -1, "transform only the primitives with this material `index` (-1 transforms all)")
	fs.BoolVar(&clamp, "clamp", false, "clamp all target UVs into [0, 1]")
	fs.Var(&swapUV, "swap-uv", "swap TEXCOORD_0 and TEXCOORD_1 on every mesh primitive before the transform (formerly -swap-channels); -swap-uv=a:b swaps channels a and b in 0..3 without a transform")
	fs.StringVar(&copyUV, "copy-uv", "", "copy UV channel `src:dst`, channels 0..3: 0:1 copies the transformed TEXCOORD_0 into TEXCOORD_1 (formerly -copy-to-uv2); any other pair, or 0:1 with -only-missing or -match, runs without a transform")
	fs.StringVar(&moveUV, "move-uv", "", "move UV channel `src:dst`, channels 0..3, removing src, without a transform")
	fs.BoolVar(&onlyMissing, "only-missing", false, "with -copy-uv, only fill the primitives that lack the destination channel")
	fs.StringVar(&match, "match", "", "only change the primitives whose material name contains this case-insensitive `text`; with -copy-uv, -swap-uv or -move-uv it runs without a transform")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true, "recompute glTF tangents whenever TEXCOORD_0 is modified")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+", or .glb alone for a channel op without a transform (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("uvfix takes one input model file, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("uvfix requires -o <output.glb>")
		}
		if channel != 0 && channel != 1 {
			return clicore.Usagef("-channel must be 0 or 1, got %d", channel)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		var (
			copyFrom, copyTo, moveFrom, moveTo int
			err                                error
		)
		if set["copy-uv"] {
			if copyFrom, copyTo, err = parseUVChannelPair(copyUV); err != nil {
				return clicore.Usagef("-copy-uv: %v", err)
			}
		}
		if set["move-uv"] {
			if moveFrom, moveTo, err = parseUVChannelPair(moveUV); err != nil {
				return clicore.Usagef("-move-uv: %v", err)
			}
		}
		if onlyMissing && !set["copy-uv"] {
			return clicore.Usagef("-only-missing needs -copy-uv")
		}
		// A channel op runs in the transform when it is one the transform does, -swap-uv and -copy-uv 0:1; any other runs alone on the GLB's TEXCOORD attributes, leaving its buffers as they are.
		swapInTransform := !swapUV.set || (swapUV.from == 0 && swapUV.to == 1)
		copyInTransform := !set["copy-uv"] || (copyFrom == 0 && copyTo == 1)
		channelOp := swapUV.set || set["copy-uv"] || set["move-uv"]
		if !swapInTransform || !copyInTransform || set["move-uv"] || onlyMissing || channelOp && set["match"] {
			ops := 0
			for _, on := range []bool{swapUV.set, set["copy-uv"], set["move-uv"]} {
				if on {
					ops++
				}
			}
			if ops != 1 {
				return clicore.Usagef("-copy-uv, -swap-uv and -move-uv run one at a time outside -swap-uv and -copy-uv 0:1, which run in the transform")
			}
			for _, name := range []string{"channel", "flip-v", "flip-u", "scale", "texel-density", "tex-size", "offset", "rotate", "pivot", "normalize", "margin", "keep-aspect", "material", "clamp", "recalc-tangents"} {
				if set[name] {
					return clicore.Usagef("-%s cannot be combined with -move-uv, -only-missing, a channel pair other than 0:1 or -match with a channel op; run kiln uvfix twice", name)
				}
			}
			opts := authormeshuvcopy.MeshUVCopyOptions{Mode: "copy", From: copyFrom, To: copyTo, OnlyMissing: onlyMissing, Match: match}
			switch {
			case swapUV.set:
				opts.Mode, opts.From, opts.To = "swap", swapUV.from, swapUV.to
			case set["move-uv"]:
				opts.Mode, opts.From, opts.To = "move", moveFrom, moveTo
			}
			if err := clikit.NeedGLB(out, "a channel op without a transform edits the .glb's own TEXCOORD attributes"); err != nil {
				return err
			}
			return runUVChannelOp(a, args[0], out, opts, asJSON)
		}
		scale, err := authoruv.ParseUVScale(scaleStr)
		if err != nil {
			return clicore.Usagef("-scale: %v", err)
		}
		offset, err := authoruv.ParseUVVec2(offsetStr)
		if err != nil {
			return clicore.Usagef("-offset: %v", err)
		}
		if math.IsNaN(rotateDeg) || math.IsInf(rotateDeg, 0) {
			return clicore.Usagef("-rotate must be finite, got %v", rotateDeg)
		}
		var pivot [2]float64
		hasPivot := strings.TrimSpace(pivotStr) != ""
		if hasPivot {
			pivot, err = authoruv.ParseUVVec2(pivotStr)
			if err != nil {
				return clicore.Usagef("-pivot: %v", err)
			}
		}
		if math.IsNaN(margin) || math.IsInf(margin, 0) || margin < 0 || margin >= 0.5 {
			return clicore.Usagef("-margin must be in [0, 0.5), got %v", margin)
		}
		if material < -1 {
			return clicore.Usagef("-material must be >= -1, got %d", material)
		}
		if math.IsNaN(texelDensity) || math.IsInf(texelDensity, 0) || texelDensity < 0 {
			return clicore.Usagef("-texel-density must be finite and >= 0, got %v", texelDensity)
		}
		if texSize < authoruv.MinUVTexSize {
			return clicore.Usagef("-tex-size must be >= %d, got %d", authoruv.MinUVTexSize, texSize)
		}
		if set["tex-size"] && texelDensity == 0 {
			return clicore.Usagef("-tex-size needs -texel-density")
		}
		if texelDensity > 0 && normalize {
			return clicore.Usagef("-texel-density and -normalize each set the layout's scale; give one")
		}
		model, err := a.KitIO().ModelOut(out)
		if err != nil {
			return err
		}
		defer model.Close()

		inputPath := args[0]
		sc, ds, err := climesh.LoadMeshInput(inputPath)
		if err != nil && sc == nil {
			return err
		}
		doc := UvfixResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "uvfix", Diagnostics: ds},
			Input:      inputPath,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		if match != "" {
			scenelod.NameMaterials(sc.Built, sc.MaterialNames)
		}
		opts := authoruv.UVTransformOptions{
			Channel:        channel,
			FlipV:          flipV,
			FlipU:          flipU,
			Scale:          scale,
			HasScale:       true,
			Offset:         offset,
			RotateDeg:      rotateDeg,
			Pivot:          pivot,
			HasPivot:       hasPivot,
			Normalize:      normalize,
			Margin:         margin,
			Stretch:        !keepAspect,
			HasMaterial:    material >= 0,
			MaterialIndex:  max(material, 0),
			Match:          match,
			TexelDensity:   texelDensity,
			TexSize:        texSize,
			Clamp:          clamp,
			SwapChannels:   swapUV.set,
			CopyToUV2:      set["copy-uv"],
			RecalcTangents: recalcTangents,
		}
		rep, err := authoruv.TransformBuiltUV(sc.Built, opts)
		if err != nil {
			return err
		}

		var modelAnims []scenemodel.GLBAnimation
		if modelClips, err := scenefbx.ModelClips(sc.Built, 30); err == nil {
			for _, mc := range modelClips {
				modelAnims = append(modelAnims, mc.Animation)
			}
		}

		outBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
		if err != nil {
			return fmt.Errorf("uvfix export: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(model.GLB), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(model.GLB, outBytes); err != nil {
			return err
		}
		if err := doc.save(model); err != nil {
			return err
		}
		doc.UVTransformReport = rep

		if !asJSON {
			fmt.Fprintf(a.Stdout,
				"%s (ch=%d verts=%d bounds=[%.4f,%.4f..%.4f,%.4f]->[%.4f,%.4f..%.4f,%.4f] outOfUnit=%d->%d, %d bytes)\n",
				out,
				rep.Channel, rep.VerticesUpdated,
				rep.BoundsBeforeMin[0], rep.BoundsBeforeMin[1], rep.BoundsBeforeMax[0], rep.BoundsBeforeMax[1],
				rep.BoundsAfterMin[0], rep.BoundsAfterMin[1], rep.BoundsAfterMax[0], rep.BoundsAfterMax[1],
				rep.OutOfUnitBefore, rep.OutOfUnitAfter,
				doc.Bytes,
			)
			if rep.DensityScale != 0 {
				fmt.Fprintf(a.Stdout, "texel density: %.4g -> %.4g px/m at %d px (scale %.4g)\n", rep.TexelDensityBefore, rep.TexelDensityAfter, texSize, rep.DensityScale)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// save writes the -o file from the .glb the command wrote to model.GLB and records what it wrote.
func (r *UvfixResult) save(model *clikit.ModelOut) error {
	if err := model.Save(&r.JSONResult); err != nil {
		return err
	}
	r.File, r.Sidecars = model.Path, model.Sidecars
	if info, err := os.Stat(model.Path); err == nil {
		r.Bytes = int(info.Size())
	}
	return nil
}

// runUVChannelOp copies, swaps or moves a TEXCOORD channel of the GLB in at the JSON level, as the former kiln meshuvcopy did: the binary buffers and every other part of the file stay as they are.
func runUVChannelOp(a *cliassemble2.App, in, out string, opts authormeshuvcopy.MeshUVCopyOptions, asJSON bool) error {
	if !strings.EqualFold(filepath.Ext(in), ".glb") {
		return clicore.Usagef("-move-uv, -only-missing, -match and channel pairs other than 0:1 edit a .glb's TEXCOORD attributes, got %q; kiln convert makes a .glb", in)
	}
	doc := UvfixResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "uvfix"}, Input: in}
	rep, err := authormeshuvcopy.CopyMeshUVGLB(in, out, opts)
	if err != nil {
		return a.Fail(asJSON, &doc, &doc.JSONResult, err)
	}
	if info, err := os.Stat(out); err == nil {
		doc.Bytes = int(info.Size())
	}
	doc.File, doc.ChannelOp = out, &rep
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (%s TEXCOORD_%d -> TEXCOORD_%d: %d/%d primitives modified, %d skipped)\n", out, rep.Mode, rep.From, rep.To, rep.ModifiedPrimitives, rep.TotalPrimitives, rep.SkippedPrimitives)
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}
