package clipose

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewrinkle"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var MorphCommand = &cliassemble2.Command{
	Name:    "morph",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Generate a small set of facial expression or prop and vehicle damage glTF morph targets (blendshapes), and bake wrinkle maps from the strain each target puts on the skin; for the full ARKit or viseme set, use kiln mesh -add-shapes, and to edit existing targets, kiln shape",
	Define:  defineMorph,
}

type MorphResult struct {
	clicore.JSONResult
	Input     string                        `json:"input"`
	File      string                        `json:"file,omitempty"`
	Bytes     int                           `json:"bytes,omitempty"`
	Pack      string                        `json:"pack,omitempty"`
	Strength  float64                       `json:"strength,omitempty"`
	Seed      int64                         `json:"seed,omitempty"`
	Generated []string                      `json:"generated,omitempty"`
	Face      *sceneface.FaceLandmarks      `json:"face,omitempty"`
	Targets   []authormorph.MorphTargetStat `json:"targets,omitempty"`
	Wrinkle   *morphWrinkleResult           `json:"wrinkle,omitempty"`
}

type morphWrinkleResult struct {
	File    string                       `json:"file"`
	Masks   []string                     `json:"masks"`
	Normal  string                       `json:"normal,omitempty"`
	Parts   int                          `json:"parts"`
	Regions []scenewrinkle.WrinkleRegion `json:"regions"`
	Targets []scenewrinkle.WrinkleTarget `json:"targets"`
	Clips   int                          `json:"clips"`
}

func defineMorph(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		pack       string
		targetsStr string
		strength   float64
		seed       int64
		normals    bool
		out        string
		asJSON     bool
		wrinkle    string
		wrinkleOpt scenewrinkle.WrinkleOptions
		wrinkleTgt string
	)
	fs.StringVar(&pack, "pack", "", "preset morph target `pack`: facial (blink_l,blink_r,jaw_open,smile,frown,brow_up,brow_down,mouth_o, moved on the face found on the model's head as kiln mesh -add-shapes arkit moves its 52, the set face capture and engines bind by name) or damage (dent,bend,crushed,bulge,twist)")
	fs.StringVar(&targetsStr, "targets", "", "comma-separated morph target `names` to generate (facial and/or damage targets)")
	fs.Float64Var(&strength, "strength", 1, "displacement strength `multiplier` (> 0)")
	fs.Int64Var(&seed, "seed", 1, "deterministic random `seed` for procedural damage targets")
	fs.BoolVar(&normals, "normals", true, "compute rotated NORMAL deltas alongside POSITION deltas")
	fs.StringVar(&wrinkle, "wrinkle", "", "bake wrinkle maps into this driver table `file` (.json), beside it <name>_mask0.png and <name>_mask1.png (RGBA: forehead, brow, crowsFeet_l, crowsFeet_r; nasolabial_l, nasolabial_r, nose, neck) and <name>_normal.png, with each target's region weights and every clip's region weights per key")
	fs.IntVar(&wrinkleOpt.Size, "wrinkle-size", 512, "wrinkle texture `size` in texels")
	fs.StringVar(&wrinkleTgt, "wrinkle-targets", "", "comma-separated glob `patterns` of the morph targets the wrinkle maps follow (default all)")
	fs.Float64Var(&wrinkleOpt.Threshold, "wrinkle-threshold", 0.02, "`compression` (1 minus the smallest principal stretch) below which skin counts as relaxed")
	fs.Float64Var(&wrinkleOpt.Period, "wrinkle-period", 0.025, "furrow spacing of the wrinkle normal map in UV `units`")
	fs.BoolVar(&wrinkleOpt.Normal, "wrinkle-normal", true, "also bake the procedural wrinkle normal map, furrows across each compression")
	fs.StringVar(&out, "o", "", "output GLB `file` when generating targets (default out/<name>-morph.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("morph takes one model file, got %d arguments", len(args))
		}
		inputPath := args[0]

		var explicitTargets []string
		if strings.TrimSpace(targetsStr) != "" {
			var err error
			explicitTargets, err = climesh.ParseListFlag("-targets", targetsStr)
			if err != nil {
				return err
			}
		}

		generating := strings.TrimSpace(pack) != "" || len(explicitTargets) > 0
		if !generating && wrinkle == "" {
			return clicore.Usagef("specify -pack, -targets or -wrinkle; kiln shape list and check inspect the morph targets a model has")
		}
		if wrinkle != "" {
			if strings.ToLower(filepath.Ext(wrinkle)) != ".json" {
				return clicore.Usagef("-wrinkle %q must end with .json", wrinkle)
			}
			if wrinkleOpt.Size < 8 || wrinkleOpt.Size > 8192 {
				return clicore.Usagef("-wrinkle-size must be 8 to 8192, got %d", wrinkleOpt.Size)
			}
			if !(wrinkleOpt.Threshold > 0 && wrinkleOpt.Threshold < 1) {
				return clicore.Usagef("-wrinkle-threshold must be in (0, 1), got %v", wrinkleOpt.Threshold)
			}
			if !(wrinkleOpt.Period > 0 && wrinkleOpt.Period <= 1) {
				return clicore.Usagef("-wrinkle-period must be in (0, 1], got %v", wrinkleOpt.Period)
			}
			if strings.TrimSpace(wrinkleTgt) != "" {
				var err error
				if wrinkleOpt.Targets, err = climesh.ParseListFlag("-wrinkle-targets", wrinkleTgt); err != nil {
					return err
				}
				for _, pat := range wrinkleOpt.Targets {
					if _, err := path.Match(pat, ""); err != nil {
						return clicore.Usagef("-wrinkle-targets %q: %v", pat, err)
					}
				}
			}
		}
		if generating {
			if _, err := authormorph.ResolveMorphTargets(pack, explicitTargets); err != nil {
				return clicore.Usagef("%v", err)
			}
			if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 {
				return clicore.Usagef("-strength must be finite and > 0, got %v", strength)
			}
			if out == "" {
				stem := clicore.SanitizeFilePart(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
				out = filepath.Join("out", stem+"-morph.glb")
			}
			if strings.ToLower(filepath.Ext(out)) != ".glb" {
				return clicore.Usagef("-o %q must end with .glb", out)
			}
		} else if out != "" {
			return clicore.Usagef("-o requires -pack or -targets")
		}

		doc := MorphResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "morph"},
			Input:      inputPath,
		}

		sc, ds, err := climesh.LoadMeshInput(inputPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		if generating {
			rep, err := authormorph.GenerateMorphTargets(sc.Built, authormorph.MorphGenOptions{
				Pack:     pack,
				Targets:  explicitTargets,
				Strength: strength,
				Seed:     seed,
				Normals:  normals,
			})
			if err != nil {
				return err
			}
			doc.Pack = rep.Pack
			doc.Strength = rep.Strength
			doc.Seed = rep.Seed
			doc.Generated = rep.Generated
			doc.Face = rep.Face
			if rep.Face != nil && rep.Face.Doubt != "" {
				doc.Diagnostics = append(doc.Diagnostics, climesh.FaceDoubtDiagnostic(inputPath, "", rep.Face))
			}
			for _, st := range rep.Targets {
				if st.AffectedVertices == 0 {
					doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
						Severity: diag.Warning, Code: diag.CodeShapeDeltas, Stage: diag.StageInspect, File: inputPath,
						Message: fmt.Sprintf("morph target %q moves no vertex: the model has none where it acts", st.Name),
						Fix:     "give the surface more vertices there first, such as with kiln subdiv, and check with -json where the face was found",
					})
				}
			}
			doc.Targets = rep.Targets

			// Preserve embedded animations when writing the output GLB.
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			outBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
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
		}

		if wrinkle != "" {
			wr, err := bakeMorphWrinkles(sc.Built, wrinkle, wrinkleOpt)
			if err != nil {
				return err
			}
			doc.Wrinkle = wr
		}

		if !asJSON {
			if generating {
				fmt.Fprintf(a.Stdout, "%s (generated %d targets: %s, %d bytes)\n",
					out, len(doc.Generated), strings.Join(doc.Generated, ", "), doc.Bytes)
			}
			if generating {
				tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
				fmt.Fprintln(tw, "NAME\tAFFECTED\tMAX_DELTA\tMEAN_DELTA\tBBOX_RATIO\tNORMALS")
				for _, st := range doc.Targets {
					fmt.Fprintf(tw, "%s\t%d/%d\t%.6g\t%.6g\t%.4g\t%t\n",
						st.Name, st.AffectedVertices, st.TotalVertices, st.MaxDelta, st.MeanDelta, st.BBoxRatio, st.HasNormals)
				}
				_ = tw.Flush()
			}
			if w := doc.Wrinkle; w != nil {
				files := append(slices.Clone(w.Masks), w.File)
				if w.Normal != "" {
					files = append(files, w.Normal)
				}
				fmt.Fprintf(a.Stdout, "%s (wrinkle maps from %d parts, %d clips)\n", strings.Join(files, ", "), w.Parts, w.Clips)
				tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
				fmt.Fprintln(tw, "TARGET\tMAX_COMPRESSION\tMAX_STRETCH\tREGIONS")
				for _, t := range w.Targets {
					var regs []string
					for _, r := range w.Regions {
						if v, ok := t.Regions[r.Name]; ok {
							regs = append(regs, fmt.Sprintf("%s=%.3g", r.Name, v))
						}
					}
					fmt.Fprintf(tw, "%s\t%.4g\t%.4g\t%s\n", t.Name, t.MaxCompression, t.MaxStretch, strings.Join(regs, " "))
				}
				_ = tw.Flush()
			}
		}

		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// bakeMorphWrinkles bakes the wrinkle maps of b's morph targets and writes the textures beside the driver table at file.
func bakeMorphWrinkles(b *scenemodel.Built, file string, opts scenewrinkle.WrinkleOptions) (*morphWrinkleResult, error) {
	wm, err := scenewrinkle.BakeWrinkleMaps(b, opts)
	if err != nil {
		return nil, err
	}
	base := strings.TrimSuffix(file, filepath.Ext(file))
	res := &morphWrinkleResult{File: file, Parts: wm.Parts, Regions: wm.Regions, Targets: wm.Targets}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return nil, err
	}
	for i, img := range wm.Masks {
		p := fmt.Sprintf("%s_mask%d.png", base, i)
		if err := mediaexr.WritePNG(p, img); err != nil {
			return nil, err
		}
		res.Masks = append(res.Masks, p)
	}
	if wm.Normal != nil {
		res.Normal = base + "_normal.png"
		if err := mediaexr.WritePNG(res.Normal, wm.Normal); err != nil {
			return nil, err
		}
	}
	var anims []scenemodel.GLBAnimation
	mcs, _ := scenefbx.ModelClips(b, 30)
	for _, mc := range mcs {
		anims = append(anims, mc.Animation)
	}
	clips := wm.BakeWrinkleClips(anims)
	res.Clips = len(clips)
	// The sidecar names its textures relative to itself, so the set can move together.
	rel := func(p string) string {
		if p == "" {
			return ""
		}
		return filepath.Base(p)
	}
	masks := make([]string, len(res.Masks))
	for i, m := range res.Masks {
		masks[i] = rel(m)
	}
	if err := climesh.WriteJSONFile(file, wm.Driver(masks, rel(res.Normal), clips)); err != nil {
		return nil, err
	}
	return res, nil
}
