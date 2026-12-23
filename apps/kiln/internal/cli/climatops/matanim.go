package climatops

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
)

var MatanimCommand = &cliassemble2.Command{
	Name:    "matanim",
	Args:    "<model.glb>",
	Summary: "Key material, light and camera properties into a .glb clip as Blender's glTF exporter does, with KHR_animation_pointer and KHR_texture_transform",
	Define:  matanimDefine,
}

type matanimResult struct {
	clicore.JSONResult
	*animrootmotion.MatAnimReport
}

func matanimDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		file   string
		keys   clispatial.ConstraintRuleFlags
		clip   string
		fps    float64
		end    float64
		seed   int64
		out    string
		asJSON bool
	)
	fs.StringVar(&file, "spec", "", "YAML `file`: {clip, fps, curves: [{target, keys: [{t, value, ease}], modifiers: [...]}]}, or a bare list of curves")
	fs.Var(&keys, "key", "keyed `curve` (repeatable, after the -spec curves): '<target> = <t>:<value>[@<ease>]; ... [| <modifier>]...', a vector's components separated by commas, e.g. 'material:Rune.emissiveStrength = 0:1; 0.5:6@sine-in-out; 1:1 | cycles'. Targets are material:<name>.<property> (emissiveFactor, emissiveStrength, baseColorFactor, metallicFactor, roughnessFactor, alphaCutoff, ior, transmissionFactor, clearcoatFactor, clearcoatRoughnessFactor, sheenColorFactor, sheenRoughnessFactor, specularFactor, specularColorFactor, anisotropyStrength, anisotropyRotation, iridescenceFactor, iridescenceIor, iridescenceThicknessMinimum, iridescenceThicknessMaximum, or <texture>.offset|scale|rotation of baseColorTexture, metallicRoughnessTexture, normalTexture, occlusionTexture, emissiveTexture), light:<node>.<property> (intensity, color, range, spot.innerConeAngle, spot.outerConeAngle) and camera:<node>.<property> (yfov, znear, zfar, xmag, ymag), in glTF units (radians for angles); #N names a material or node by index. Eases are linear (default), constant, bezier (Blender's auto-clamped) or an easing such as sine-in-out; modifiers are fcurve's stepped, noise, cycles and generator")
	fs.StringVar(&clip, "clip", "", "clip `name` to write into, created when the file has none by that name (default the spec's clip, else "+animrootmotion.DefaultMatAnimClip+")")
	fs.Float64Var(&fps, "fps", 0, "bake `rate` for curves with eases or modifiers glTF cannot carry, also the frame unit of modifier parameters (0 uses the spec's, else 30)")
	fs.Float64Var(&end, "end", 0, "bake curves to this time in `seconds`, so cycles and noise run past the last key")
	fs.Int64Var(&seed, "seed", 0, "noise `seed`")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("matanim takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("matanim input %q must be a .glb file", in)
		}
		if out == "" || !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("matanim requires -o <output.glb>")
		}
		if fps != 0 && (math.IsNaN(fps) || fps < 1 || fps > 240) {
			return clicore.Usagef("-fps must be 0 or between 1 and 240, got %v", fps)
		}
		if math.IsNaN(end) || math.IsInf(end, 0) || end < 0 {
			return clicore.Usagef("-end must be a time >= 0, got %v", end)
		}
		if file == "" && len(keys) == 0 {
			return clicore.Usagef("matanim needs -spec <file> or at least one -key")
		}
		var spec animrootmotion.MatAnimSpec
		if file != "" {
			data, err := os.ReadFile(file)
			if err != nil {
				return clicore.Usagef("-spec: %v", err)
			}
			if spec, err = animrootmotion.ParseMatAnimYAML(data); err != nil {
				return clicore.Usagef("%s: %v", file, err)
			}
		}
		for _, k := range keys {
			c, err := animrootmotion.ParseMatAnimKey(k)
			if err != nil {
				return clicore.Usagef("-key: %v", err)
			}
			spec.Curves = append(spec.Curves, c)
		}
		if clip == "" {
			clip = spec.Clip
		}
		if fps == 0 {
			fps = spec.FPS
		}

		doc := matanimResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "matanim"}}
		rep, err := animrootmotion.ApplyMatAnimFile(in, out, animrootmotion.MatAnimOptions{Clip: clip, FPS: fps, End: end, Seed: seed, Curves: spec.Curves})
		doc.MatAnimReport = &rep
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if !asJSON {
			verb := "updated"
			if rep.Created {
				verb = "created"
			}
			fmt.Fprintf(a.Stdout, "matanim: %s clip %q, %d channel(s)\n", verb, rep.Clip, len(rep.Channels))
			for _, c := range rep.Channels {
				fmt.Fprintf(a.Stdout, "  %s -> %s %s keys=%d %s\n", c.Target, c.Pointer, c.Accessor, c.Keys, c.Interpolation)
			}
			for _, w := range rep.Warnings {
				fmt.Fprintf(a.Stderr, "warning: %s\n", w)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
