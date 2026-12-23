package cmdsp

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spriteframes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// SpriteframesCommand turns a run of frames into a keyed, looped, anchored and scaled sprite flipbook packed as an atlas with frame timing.
var SpriteframesCommand = &clikit.Command{
	Name:    "spriteframes",
	Args:    "<frames-dir|frame.png...|'glob'|anim.gif>",
	Summary: "Turn a run of frames from a video model, a screen capture or a render, as PNG frames or an animated GIF, into a game-ready sprite flipbook, as Aseprite's sequence import, After Effects' Keylight and video-to-sprite pipelines do: key out a green or solid backdrop with despill, pick the smoothest loop, anchor the subject so it does not jitter, trim, scale with nearest-neighbour sampling and merge repeated frames, then pack a timed atlas for NSGo Game, Phaser, Godot and other engines, with a GIF preview, an .aseprite file and loop seam, key residue and anchor drift warnings",
	Define:  spriteframesDefine,
}

type spriteframesFrame struct {
	Name string `json:"name"`
	spriteframes.Frame
}

type spriteframesResult struct {
	clikit.Result
	Inputs []string `json:"inputs"`
	Name   string   `json:"name"`
	spriteframes.Report
	Frames   []spriteframesFrame `json:"frames"`
	Atlas    *spriteframes.Atlas `json:"atlas,omitempty"`
	GIF      string              `json:"gif,omitempty"`
	Aseprite string              `json:"aseprite,omitempty"`
}

func spriteframesDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		outDir, name, key, loop, anchor, format, gifPath, asePath string
		tolerance, softness, despill, scale, fps                  float64
		minLoop, maxLoop, height, maxSize, pad                    int
		trim, dedupe, pow2, asJSON                                bool
	)
	fs.StringVar(&outDir, "o", "", "output `directory` for <name>.png and its metadata (required)")
	fs.StringVar(&name, "name", "flipbook", "base `name` of the atlas files, its frames (<name>_000 on) and its animation")
	fs.StringVar(&key, "key", spriteframes.KeyAuto, "backdrop `color` to key out: auto (median of every frame's border, skipped when it is already transparent), none, green, blue, magenta, black, white or #rrggbb")
	fs.Float64Var(&tolerance, "tolerance", 0.25, "RGB distance from the key, as a `fraction` (0-1) of 255, at or below which pixels become transparent")
	fs.Float64Var(&softness, "softness", 0.1, "width of the alpha ramp above -tolerance, as a `fraction` (0-1) of 255")
	fs.Float64Var(&despill, "despill", 1, "`strength` (0-1) taking the key's colour out of the pixels within 2 of the matte's edge, which become the subject's colour nearby and as transparent as their share of the key")
	fs.StringVar(&loop, "loop", spriteframes.LoopAuto, "`loop`: auto (the most alike start and end frames), none (every frame, played once) or start:end (frames start to end-1, from 0)")
	fs.IntVar(&minLoop, "min-loop", 0, "fewest `frames` an automatic loop keeps (default a quarter of the frames, at least 2)")
	fs.IntVar(&maxLoop, "max-loop", 0, "most `frames` an automatic loop keeps (0 no limit)")
	fs.StringVar(&anchor, "anchor", spriteframes.AnchorBottomCenter, "hold the subject's bounding box in place across frames: `mode` bottom-center (feet planted), center or none")
	fs.BoolVar(&trim, "trim", true, "crop every frame to the union of their opaque bounding boxes")
	fs.IntVar(&height, "height", 0, "scale the frames to this many `pixels` high with nearest-neighbour sampling")
	fs.Float64Var(&scale, "scale", 0, "scale the frames by this `factor` with nearest-neighbour sampling")
	fs.Float64Var(&fps, "fps", 0, "frame `rate` replacing the source's timing (default a GIF's delays, else a manifest.json's fps, else 12)")
	fs.BoolVar(&dedupe, "dedupe", false, "merge identical consecutive frames into one frame shown for their total time")
	fs.StringVar(&format, "atlas-format", mediasprite.SpriteAtlasFormatPhaser, "atlas metadata `format`, as kiln texatlas takes it: phaser (TexturePacker JSON Hash with frame tags, which NSGo Game's sprite.LoadAtlas plays), godot, json, unity, libgdx, spine, starling, cocos2d or nsgo; phaser, godot and json carry the frame times")
	fs.IntVar(&maxSize, "max-size", mediasprite.DefaultSpriteAtlasMaxSize, "maximum atlas width and height in `pixels`")
	fs.BoolVar(&pow2, "pow2", false, "round the atlas's width and height up to powers of two, for engines or GPUs that need them; by default it is the tightest rectangle that holds the frames")
	fs.IntVar(&pad, "pad", 2, "transparent `pixels` between packed frames")
	fs.StringVar(&gifPath, "gif", "", "write a preview `GIF` with the frame times over a checkerboard, enlarged to at least 128 pixels high")
	fs.StringVar(&asePath, "aseprite", "", "write the flipbook as an Aseprite `file` (.aseprite or .ase) with its times and a tag")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		if len(args) == 0 {
			return clikit.Usagef("spriteframes needs a directory, PNG files or a glob of frames, or one GIF")
		}
		if err := report.Validate(asJSON); err != nil {
			return clikit.Usagef("%v", err)
		}
		if strings.TrimSpace(outDir) == "" {
			return clikit.Usagef("spriteframes needs -o <dir>")
		}
		name = strings.TrimSpace(name)
		if name == "" || strings.ContainsAny(name, `/\:`) || name == "." || name == ".." {
			return clikit.Usagef("-name must be a file name without path separators, got %q", name)
		}
		if _, err := mediasprite.ParseSpriteAtlasFormat(format); err != nil {
			return clikit.Usagef("-atlas-format: %v", err)
		}
		if maxSize < mediasprite.MinSpriteAtlasMaxSize || maxSize > mediasprite.MaxSpriteAtlasMaxSize {
			return clikit.Usagef("-max-size must be between %d and %d, got %d", mediasprite.MinSpriteAtlasMaxSize, mediasprite.MaxSpriteAtlasMaxSize, maxSize)
		}
		if pad < 0 {
			return clikit.Usagef("-pad must be >= 0, got %d", pad)
		}
		if gifPath != "" && !strings.EqualFold(filepath.Ext(gifPath), ".gif") {
			return clikit.Usagef("-gif must end in .gif, got %q", gifPath)
		}
		if ext := strings.ToLower(filepath.Ext(asePath)); asePath != "" && ext != ".aseprite" && ext != ".ase" {
			return clikit.Usagef("-aseprite must end in .aseprite or .ase, got %q", asePath)
		}
		opts := spriteframes.Options{
			Key: strings.ToLower(strings.TrimSpace(key)), Tolerance: tolerance, Softness: softness, Despill: despill,
			Loop: strings.ToLower(strings.TrimSpace(loop)), MinLoop: minLoop, MaxLoop: maxLoop,
			Anchor: strings.ToLower(strings.TrimSpace(anchor)), Trim: trim, Height: height, Scale: scale, FPS: fps, Dedupe: dedupe,
		}
		if err := opts.Validate(); err != nil {
			return clikit.Usagef("%v", err)
		}
		seq, err := spriteframes.Load(args)
		if err != nil {
			return err
		}
		res, err := spriteframes.Process(seq, opts)
		if err != nil {
			return err
		}
		looped := res.Report.Loop.Mode != spriteframes.LoopNone
		doc := spriteframesResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "spriteframes", Diagnostics: spriteframesFindings(res, seq.Paths[0])}, Inputs: seq.Paths, Name: name, Report: res.Report}
		for i, f := range res.Frames {
			doc.Frames = append(doc.Frames, spriteframesFrame{Name: spriteframes.FrameName(name, i, len(res.Frames)), Frame: f})
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		if doc.Atlas, err = spriteframes.WriteAtlas(res, outDir, spriteframes.AtlasOptions{Format: format, Name: name, MaxSize: maxSize, Pad: pad, Pow2: pow2, Loop: looped}); err != nil {
			return err
		}
		if gifPath != "" {
			if err := mkParent(gifPath); err != nil {
				return err
			}
			if err := spriteframes.WriteGIF(gifPath, res, looped); err != nil {
				return err
			}
			doc.GIF = gifPath
		}
		if asePath != "" {
			if err := mkParent(asePath); err != nil {
				return err
			}
			if err := spriteframes.WriteAseprite(asePath, res, name, looped); err != nil {
				return err
			}
			doc.Aseprite = asePath
		}
		diag.Sort(doc.Diagnostics)
		run := &clireport.Run{Command: "spriteframes", Inputs: seq.Paths, Findings: clireport.Diagnostics(doc.Diagnostics)}
		stdout := a.Stdout
		if err := report.Write(stdout, run); err != nil {
			return err
		}
		a.Stdout = report.Stdout(stdout, a.Stderr)
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) { spriteframesText(w, &doc) })
	}
}

func mkParent(path string) error {
	if dir := filepath.Dir(path); dir != "." {
		return os.MkdirAll(dir, 0o755)
	}
	return nil
}

func spriteframesText(w io.Writer, doc *spriteframesResult) {
	r := doc.Report
	fmt.Fprintf(w, "%d %s frames of %dx%d -> %d frames of %dx%d, %d ms\n", r.FramesIn, r.Source, r.Width, r.Height, r.FramesOut, r.Size[0], r.Size[1], r.DurationMs)
	if r.Key.Color != "" {
		fmt.Fprintf(w, "key %s (%s), residue %g\n", r.Key.Color, r.Key.Mode, r.Key.Residue)
	} else {
		fmt.Fprintf(w, "key %s\n", r.Key.Mode)
	}
	fmt.Fprintf(w, "loop %s: frames %d-%d, seam %g (%g x the source's step)\n", r.Loop.Mode, r.Loop.Start, r.Loop.End-1, r.Loop.SeamScore, r.Loop.SeamRatio)
	fmt.Fprintf(w, "anchor %s: drift %g px\n", r.Anchor.Mode, r.Anchor.Drift)
	if at := doc.Atlas; at != nil {
		fmt.Fprintf(w, "atlas %dx%d (%s) -> %s, %s\n", at.Width, at.Height, at.Format, at.Image, at.MetaFile)
	}
	for _, f := range []struct{ what, path string }{{"gif", doc.GIF}, {"aseprite", doc.Aseprite}} {
		if f.path != "" {
			fmt.Fprintf(w, "%s: %s\n", f.what, f.path)
		}
	}
}

// spriteframesFindings returns warnings for a loop whose jump back shows, edges that keep the key's tint and a subject that still wanders, with 1-based input frames.
func spriteframesFindings(res *spriteframes.Result, file string) []diag.Diagnostic {
	ds := []diag.Diagnostic{}
	r := res.Report
	one := func(frames []int) [][2]int {
		out := make([]int, len(frames))
		for i, f := range frames {
			out[i] = f + 1
		}
		return diag.Ranges(out)
	}
	if r.Loop.Mode != spriteframes.LoopNone && r.Loop.PoorSeam() {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeSpriteframesLoopSeam, Stage: diag.StageInspect, File: file,
			Frames:  one([]int{r.Loop.Start, r.Loop.End - 1}),
			Message: fmt.Sprintf("the loop jumps from frame %d back to frame %d with a change of %g, %g times the source's own step of %g there, so the seam shows", r.Loop.End, r.Loop.Start+1, r.Loop.SeamScore, r.Loop.SeamRatio, r.Loop.SeamStep),
			Fix:     "give the source a cycle that returns to its first pose, try -loop auto with other -min-loop and -max-loop, or -loop none to play it once",
		})
	}
	if len(r.Key.ResidueFrames) > 0 {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeSpriteframesKeyResidue, Stage: diag.StageInspect, File: file,
			Frames:  one(r.Key.ResidueFrames),
			Message: fmt.Sprintf("up to %g of the pixels within 2 of a frame's edge, partly transparent ones included, keep the %s key's tint, which shows as a fringe in game", r.Key.Residue, r.Key.Color),
			Fix:     "raise -despill, or -tolerance and -softness, or give the exact backdrop with -key #rrggbb",
		})
	}
	if r.Anchor.Drifts(r.Cell[0]) {
		d := diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeSpriteframesAnchorDrift, Stage: diag.StageInspect, File: file,
			Frames:  one(r.Anchor.DriftFrames),
			Message: fmt.Sprintf("the subject's centre of mass wanders %g pixels across the %d-pixel-wide cell after -anchor %s, so it jitters in place: something reaching out to one side, such as a weapon or an effect, moves its bounding box", r.Anchor.Drift, r.Cell[0], r.Anchor.Mode),
			Fix:     "key out what is not the character, try the other -anchor mode, or anchor the source render itself",
		}
		if r.Anchor.Mode == spriteframes.AnchorNone {
			d.Message = fmt.Sprintf("the subject's bounding box moves %g pixels across the %d-pixel-wide frame, so it jitters in place", r.Anchor.Drift, r.Cell[0])
			d.Fix = "use -anchor bottom-center or center to hold it in place"
		}
		ds = append(ds, d)
	}
	return ds
}
