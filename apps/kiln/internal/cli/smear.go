package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/smear"
)

var smearCommand = &command{
	name:    "smear",
	args:    "<rig.glb|.gltf|scene.yaml>",
	summary: "Bake smear frames into a fast clip: on frames where a limb or weapon moves faster than a threshold, stretch its trailing side back along its path or trail it with fading ghost copies, as per-frame morph targets the clip's weights play in any engine and kiln sprite",
	define:  defineSmear,
}

type smearResult struct {
	result
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	smear.Report
}

func defineSmear(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clip, style, bones, out string
		fps, ghosts             int
		threshold, length, opac float64
		asJSON                  bool
	)
	fs.StringVar(&clip, "clip", "", "embedded glTF `clip` to smear (default the model's only clip)")
	fs.StringVar(&style, "style", string(smear.StyleStretch), "smear `style`: stretch pulls the trailing side of fast vertices back along their path; ghosts trails fast triangles with fading translucent copies of where they were")
	fs.Float64Var(&threshold, "threshold", smear.DefaultThreshold, "`speed` in metres per second above which a vertex smears; the smear is full at twice it")
	fs.Float64Var(&length, "length", smear.DefaultLength, fmt.Sprintf("how far back a full smear reaches, in `frames` of -fps (above 0, at most %g)", smear.MaxLength))
	fs.IntVar(&fps, "fps", smear.DefaultFPS, "frame `rate` velocities are measured and smear targets baked at, 1 to 240; match the sprite sheet's or the game's animation rate")
	fs.IntVar(&ghosts, "ghosts", smear.DefaultGhosts, fmt.Sprintf("-style ghosts: number of `copies`, 1 to %d, spread evenly over -length", smear.MaxGhosts))
	fs.Float64Var(&opac, "ghost-opacity", smear.DefaultGhostOpacity, "-style ghosts: `opacity` of the nearest copy, in (0, 1]; each further copy fades by 1/-ghosts of it")
	fs.StringVar(&bones, "bones", "", "comma-separated bone or node `names` whose vertices may smear, with their descendants (default every vertex)")
	fs.StringVar(&out, "o", "", "output `.glb` file (default out/<name>-smear.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("smear takes one model or scene file, got %d arguments", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		st := smear.Style(strings.ToLower(strings.TrimSpace(style)))
		if !slices.Contains(smear.Styles, st) {
			return usagef("-style must be stretch or ghosts, got %q", style)
		}
		if st != smear.StyleGhosts && (set["ghosts"] || set["ghost-opacity"]) {
			return usagef("-ghosts and -ghost-opacity apply to -style ghosts")
		}
		switch {
		case fps < 1 || fps > 240:
			return usagef("-fps must be 1 to 240, got %d", fps)
		case !(threshold > 0) || math.IsInf(threshold, 0):
			return usagef("-threshold must be a positive speed, got %v", threshold)
		case !(length > 0) || length > smear.MaxLength:
			return usagef("-length must be above 0 and at most %g frames, got %v", smear.MaxLength, length)
		case ghosts < 1 || ghosts > smear.MaxGhosts:
			return usagef("-ghosts must be 1 to %d, got %d", smear.MaxGhosts, ghosts)
		case !(opac > 0) || opac > 1:
			return usagef("-ghost-opacity must be above 0 and at most 1, got %v", opac)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", sanitizeFilePart(stem)+"-smear.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		doc := smearResult{result: result{Version: jsonVersion, Command: "smear", Diagnostics: []diag.Diagnostic{}}, Input: inPath}
		sc, ds, err := loadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}
		rep, anims, err := smear.Apply(sc.Built, smear.Options{Clip: clip, FPS: fps, Threshold: threshold, Length: length, Style: st, Ghosts: ghosts, GhostOpacity: opac, Bones: splitClipList(bones)})
		doc.Report = rep
		if err != nil {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		data, _, err := sceneexportglb.ExportGLB(sc.Built, anims)
		if err != nil {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, data); err != nil {
			return err
		}
		doc.File, doc.Bytes = out, len(data)
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%s, clip %s: %d/%d frames smeared, %d morph targets, fastest %.3g m/s, %d bytes)\n", out, rep.Style, rep.Clip, len(rep.Smeared), rep.Frames, rep.Morphs, rep.MaxSpeed, doc.Bytes)
			for _, w := range rep.Warnings {
				fmt.Fprintf(a.stdout, "warning: %s\n", w)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
