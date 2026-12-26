package cliassemble3

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image/color"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaflash"
)

// FlashcheckCommand checks animated content for flashing that can trigger photosensitive seizures.
var FlashcheckCommand = &cliassemble2.Command{
	Name:    "flashcheck",
	Args:    "<frames-dir|frame.png...|anim.gif|sheet.png|scene.yaml>",
	Summary: "Check animated content for photosensitive seizure risk, as the Harding FPA and PEAT do: the general flash and red flash tests of WCAG 2.3.1 on a PNG sequence, a GIF, a flipbook sheet or a scene's -anim rendered as kiln frames renders it, failing any second with more than three flashes over a quarter of the frame or of a 10 degree field, and the regular high-contrast stripe patterns of ITU-R BT.1702 over as much, with a luminance and flash strip and JUnit or SARIF reports for CI",
	Define:  defineFlashcheck,
}

// Flashcheck defaults.
const (
	// flashcheckFPS is the frame rate of PNG frames and sheets with no -fps and no manifest.json.
	flashcheckFPS = 30
	// flashcheckSize is the size scene frames render at: the analysis averages frames down to mediaflash.MaxGridEdge cells anyway.
	flashcheckSize    = "320x180"
	maxFlashcheckFPS  = 1000
	flashcheckHelpURI = "https://nsgo.dev/kiln/docs/authoring/#flash-safety-check"
)

// Report rules.
const (
	ruleGeneralFlash = "general-flash"
	ruleRedFlash     = "red-flash"
	rulePattern      = "pattern"
)

// FlashcheckResult is kiln flashcheck -json's document.
type FlashcheckResult struct {
	clicore.JSONResult
	// Input is what was checked, and Source what kind of input it is: png, gif, sheet or scene.
	Input  string `json:"input"`
	Source string `json:"source,omitempty"`
	// FPS is the frame rate of a PNG sequence, sheet or scene; a GIF's frames keep their own delays.
	FPS  float64 `json:"fps,omitempty"`
	Plot string  `json:"plot,omitempty"`
	*mediaflash.Result
}

type flashcheckFlags struct {
	fps                        float64
	grid, viewing, bg, plot    string
	anim, size, camera, device string
	frames                     int
	area                       float64
	loop, asJSON, patterns     bool
}

func defineFlashcheck(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var f flashcheckFlags
	fs.Float64Var(&f.fps, "fps", 0, fmt.Sprintf("frames per second `N` of PNG frames, a sheet or -anim (default the manifest.json beside kiln frames' output, else %d; a GIF keeps its delays)", flashcheckFPS))
	fs.StringVar(&f.grid, "grid", "", "read the one PNG as a flipbook sheet of `CxR` equal cells, left to right and top to bottom")
	fs.IntVar(&f.frames, "frames", 0, "with -grid, use the first `N` cells only (default all)")
	fs.BoolVar(&f.loop, "loop", false, "the animation repeats, so flashes across the seam count (default a GIF's own loop setting, or the manifest's)")
	fs.Float64Var(&f.area, "area", mediaflash.DefaultArea, "area limit: the `share` of the frame (or of a 10 degree field with -viewing desktop) that may flash more than three times a second, in (0, 1]")
	fs.StringVar(&f.viewing, "viewing", string(mediaflash.ViewingTV), "`preset` -area is a share of: tv, the whole frame as ITU-R BT.1702 measures a screen, or desktop, any 10 degree field, a third of the frame across as WCAG's 341x256 of 1024x768")
	fs.BoolVar(&f.patterns, "patterns", true, "test for regular high-contrast stripe patterns over -area that do not flow smoothly in one direction (-patterns=false skips)")
	fs.StringVar(&f.bg, "bg-color", "000000", "`RRGGBB` colour transparent pixels show over")
	fs.StringVar(&f.plot, "plot", "", "write a PNG `file` strip of each frame's colour, mean luminance, flashing area and failing windows")
	fs.StringVar(&f.anim, "anim", "", "timeline cutscene `file` that animates the scene argument, rendered as kiln frames renders it")
	fs.StringVar(&f.size, "size", "", "with -anim, render size `N|WxH` (default "+flashcheckSize+")")
	fs.StringVar(&f.camera, "camera", "", "with -anim, render through the camera with this `id`")
	fs.StringVar(&f.device, "device", "", "with -anim, the render `device` kiln frames takes: cpu, gpu or auto")
	fs.BoolVar(&f.asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(fl *flag.Flag) { set[fl.Name] = true })
		if err := report.Validate(f.asJSON); err != nil {
			return clicore.Usagef("%v", err)
		}
		if len(args) == 0 {
			return clicore.Usagef("flashcheck takes a directory of PNG frames, PNG files, a GIF, a sheet with -grid or a scene with -anim")
		}
		viewing, err := mediaflash.ParseViewing(f.viewing)
		if err != nil {
			return clicore.Usagef("-viewing: %v", err)
		}
		opt := mediaflash.Options{Area: f.area, Viewing: viewing, SkipPatterns: !f.patterns}
		if set["area"] && f.area == 0 || opt.Validate() != nil {
			return clicore.Usagef("-area must lie in (0, 1], got %g", f.area)
		}
		if set["fps"] && !(f.fps > 0 && f.fps <= maxFlashcheckFPS) {
			return clicore.Usagef("-fps must lie in (0, %d], got %g", maxFlashcheckFPS, f.fps)
		}
		bg, err := mediaflash.ParseBackground(f.bg)
		if err != nil {
			return clicore.Usagef("-bg-color: %v", err)
		}
		if f.plot != "" && !strings.EqualFold(filepath.Ext(f.plot), ".png") {
			return clicore.Usagef("-plot must end in .png, got %q", f.plot)
		}
		if f.anim == "" {
			for _, n := range []string{"size", "camera", "device"} {
				if set[n] {
					return clicore.Usagef("-%s needs -anim", n)
				}
			}
		}
		if set["frames"] && f.grid == "" {
			return clicore.Usagef("-frames needs -grid")
		}

		doc := FlashcheckResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "flashcheck", Diagnostics: []diag.Diagnostic{}}, Input: args[0]}
		var seq *mediaflash.Sequence
		var files []string // a PNG sequence's frames, for the report
		loop := f.loop
		fps := f.fps
		if fps == 0 {
			fps = flashcheckFPS
		}
		single := len(args) == 1
		ext := strings.ToLower(filepath.Ext(args[0]))
		info, statErr := os.Stat(args[0])
		switch {
		case f.anim != "":
			if !single {
				return clicore.Usagef("-anim renders one scene, got %d arguments", len(args))
			}
			if f.grid != "" {
				return clicore.Usagef("-grid reads a sheet, not a scene with -anim")
			}
			if set["fps"] && f.fps != math.Trunc(f.fps) {
				return clicore.Usagef("-fps of -anim must be a whole number, got %g", f.fps)
			}
			var ds []diag.Diagnostic
			var dirFPS int
			tmp, err := os.MkdirTemp("", "kiln-flashcheck-")
			if err != nil {
				return err
			}
			defer os.RemoveAll(tmp)
			seq, dirFPS, ds, err = flashcheckRender(a, args[0], tmp, f, set, bg)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if err != nil {
				if errors.Is(err, clikit.ErrReported) {
					return a.FinishReport(f.asJSON, &doc, &doc.JSONResult, nil)
				}
				return err
			}
			fps = float64(dirFPS)
			doc.FPS = fps
		case set["fps"] && single && ext == ".gif":
			return clicore.Usagef("-fps does not apply to a GIF, whose frames keep their own delays")
		case f.grid != "":
			if !single || ext != ".png" {
				return clicore.Usagef("-grid reads one .png sheet, got %q", strings.Join(args, " "))
			}
			cols, rows, ok := parseGrid(f.grid)
			if !ok {
				return clicore.Usagef("-grid must be CxR cells, such as 4x4, got %q", f.grid)
			}
			if f.frames < 0 {
				return clicore.Usagef("-frames must be 1 or more, got %d", f.frames)
			}
			if seq, err = mediaflash.LoadSheet(args[0], cols, rows, f.frames, fps, bg); err != nil {
				return clicore.Usagef("%v", err)
			}
			doc.FPS = fps
		case single && statErr == nil && info.IsDir():
			paths, m, err := mediaflash.ListDir(args[0])
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			if m != nil {
				if !set["fps"] && m.FPS > 0 {
					fps = float64(m.FPS)
				}
				if !set["loop"] {
					loop = m.Loop
				}
			}
			if seq, err = mediaflash.LoadPNGs(paths, fps, bg); err != nil {
				return clicore.Usagef("%v", err)
			}
			files = paths
			doc.FPS = fps
		case single && ext == ".gif":
			if seq, err = mediaflash.LoadGIF(args[0], bg); err != nil {
				return clicore.Usagef("%v", err)
			}
			if !set["loop"] {
				loop = seq.Loop
			}
		default:
			if single && strings.ContainsAny(args[0], "*?[") {
				matches, err := filepath.Glob(args[0])
				if err != nil || len(matches) == 0 {
					return clicore.Usagef("%q matches no files", args[0])
				}
				args = matches
				mediaflash.SortNatural(args)
			}
			for _, p := range args {
				if !strings.EqualFold(filepath.Ext(p), ".png") {
					if len(args) == 1 {
						return clicore.Usagef("flashcheck reads a directory of PNG frames, PNG files, a .gif or a sheet with -grid; a scene needs -anim, got %q", p)
					}
					return clicore.Usagef("frames must be .png files, got %q", p)
				}
			}
			if len(args) == 1 {
				return clicore.Usagef("one PNG is one frame: give the frames, their directory, or -grid for a sheet")
			}
			if seq, err = mediaflash.LoadPNGs(args, fps, bg); err != nil {
				return clicore.Usagef("%v", err)
			}
			files = args
			doc.FPS = fps
		}
		doc.Source = seq.Source

		opt.Loop = loop
		res, err := mediaflash.Analyze(seq, opt)
		if err != nil {
			return err
		}
		doc.Result = res
		if f.plot != "" {
			if dir := filepath.Dir(f.plot); dir != "." {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return err
				}
			}
			if err := mediaexr.WritePNG(f.plot, mediaflash.Plot(res, mediaflash.PlotOptions{})); err != nil {
				return err
			}
			doc.Plot = f.plot
		}
		if !res.Pass {
			doc.Error = fmt.Sprintf("hazardous flashing or patterns in %s", plural(len(res.Windows), "window"))
		}
		stdout := a.Stdout
		if err := report.Write(stdout, flashcheckRun(&doc, files)); err != nil {
			return err
		}
		a.Stdout = report.Stdout(stdout, a.Stderr)
		return a.FinishReport(f.asJSON, &doc, &doc.JSONResult, func(w io.Writer) { flashcheckText(w, &doc) })
	}
}

// parseGrid reads CxR.
func parseGrid(s string) (int, int, bool) {
	cs, rs, ok := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "x")
	c, errC := strconv.Atoi(cs)
	r, errR := strconv.Atoi(rs)
	return c, r, ok && errC == nil && errR == nil && c >= 1 && r >= 1 && c*r <= mediaflash.MaxFrames
}

// flashcheckRender renders scene's -anim with kiln frames into tmp, which must outlive the analysis since the sequence reads its PNG frames then; it returns the frame rate and the diagnostics kiln frames reported, and clikit.ErrReported when they hold an error.
func flashcheckRender(a *cliassemble2.App, scene, tmp string, f flashcheckFlags, set map[string]bool, bg color.NRGBA) (*mediaflash.Sequence, int, []diag.Diagnostic, error) {
	size := f.size
	if size == "" {
		size = flashcheckSize
	}
	flags := []string{"-anim", f.anim, "-o", tmp, "-sheet=false", "-json", "-size", size}
	if set["fps"] {
		flags = append(flags, "-fps", strconv.Itoa(int(f.fps)))
	}
	if f.loop {
		flags = append(flags, "-loop")
	}
	if f.camera != "" {
		flags = append(flags, "-camera", f.camera)
	}
	if f.device != "" {
		flags = append(flags, "-device", f.device)
	}
	var out, errOut bytes.Buffer
	sub := *a
	sub.Stdout, sub.Stderr, sub.OnResult = &out, &errOut, nil
	fs := cliassemble2.NewFlagSet(FramesCommand, io.Discard)
	run := FramesCommand.Define(&sub, fs)
	if err := fs.Parse(flags); err != nil {
		return nil, 0, nil, clicore.Usagef("%v", err)
	}
	runErr := run([]string{scene})
	var doc FramesResult
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			return nil, 0, nil, fmt.Errorf("kiln frames wrote an unreadable document: %w", err)
		}
	}
	if runErr != nil {
		return nil, 0, doc.Diagnostics, runErr
	}
	paths, m, err := mediaflash.ListDir(tmp)
	if err != nil {
		return nil, 0, doc.Diagnostics, err
	}
	fps := 0
	if m != nil {
		fps = m.FPS
	}
	if fps <= 0 {
		return nil, 0, doc.Diagnostics, errors.New("kiln frames wrote no frame rate in manifest.json")
	}
	seq, err := mediaflash.LoadPNGs(paths, float64(fps), bg)
	if err != nil {
		return nil, 0, doc.Diagnostics, err
	}
	seq.Source = mediaflash.SourceScene
	return seq, fps, doc.Diagnostics, nil
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// flashcheckField names what the area is a share of.
func flashcheckField(v mediaflash.Viewing) string {
	if v == mediaflash.ViewingDesktop {
		return "a 10 degree field"
	}
	return "the frame"
}

func flashcheckRule(kind string) string {
	switch kind {
	case mediaflash.KindRed:
		return ruleRedFlash
	case mediaflash.KindPattern:
		return rulePattern
	}
	return ruleGeneralFlash
}

func flashcheckWindowText(w mediaflash.Window, v mediaflash.Viewing) string {
	if w.Kind == mediaflash.KindPattern {
		return fmt.Sprintf("pattern: frames %d-%d (%.3f-%.3f s): %d stripe pairs, %s, over %.1f%% of %s", w.StartFrame, w.EndFrame, w.StartTime, w.EndTime, w.Pairs, w.Motion, 100*w.Area, flashcheckField(v))
	}
	return fmt.Sprintf("%s flash: frames %d-%d (%.3f-%.3f s): %g flashes a second over %.1f%% of %s", w.Kind, w.StartFrame, w.EndFrame, w.StartTime, w.EndTime, w.Flashes, 100*w.Area, flashcheckField(v))
}

// flashcheckText writes the verdict, each test's worst second and the failing windows.
func flashcheckText(w io.Writer, doc *FlashcheckResult) {
	r := doc.Result
	if r == nil {
		return
	}
	verdict := "pass"
	if !r.Pass {
		verdict = "FAIL"
	}
	loop := ""
	if r.Loop {
		loop = ", looping"
	}
	fmt.Fprintf(w, "flashcheck: %s (%s, %s, %.3f s%s): %s\n", doc.Input, doc.Source, plural(r.Frames, "frame"), r.Duration, loop, verdict)
	for _, t := range []struct {
		name string
		s    mediaflash.Summary
	}{{"general flash", r.General}, {"red flash", r.Red}} {
		v := "pass"
		if !t.s.Pass {
			v = "fail"
		}
		fmt.Fprintf(w, "  %s: %s, at most %g flashes a second, %.1f%% of %s flashing more than three (limit %.1f%%)\n", t.name, v, t.s.MaxFlashes, 100*t.s.MaxArea, flashcheckField(r.Viewing), 100*r.AreaLimit)
	}
	if p := r.Pattern; p != nil {
		v := "pass"
		if !p.Pass {
			v = "fail"
		}
		drift := ""
		if p.DriftFrames > 0 {
			drift = fmt.Sprintf(", %s drifting smoothly and exempt", plural(p.DriftFrames, "frame"))
		}
		fmt.Fprintf(w, "  pattern: %s, at most %d stripe pairs, %.1f%% of %s in a pattern (limit %.1f%%)%s\n", v, p.MaxPairs, 100*p.MaxArea, flashcheckField(r.Viewing), 100*r.AreaLimit, drift)
	}
	for _, win := range r.Windows {
		fmt.Fprintf(w, "  %s\n", flashcheckWindowText(win, r.Viewing))
	}
	if doc.Plot != "" {
		fmt.Fprintf(w, "plot -> %s\n", doc.Plot)
	}
}

// flashcheckRun is the report: one finding per failing window, on the frame file it starts at when the frames are files.
func flashcheckRun(doc *FlashcheckResult, files []string) *clireport.Run {
	run := &clireport.Run{Command: "flashcheck", Inputs: []string{doc.Input}, Describe: describeFlashcheck}
	for _, win := range doc.Windows {
		file := doc.Input
		if len(files) >= win.StartFrame {
			file = files[win.StartFrame-1]
		}
		name := fmt.Sprintf("frames %d-%d", win.StartFrame, win.EndFrame)
		run.Findings = append(run.Findings, clireport.Finding{
			Rule: flashcheckRule(win.Kind), Severity: diag.Error, Message: flashcheckWindowText(win, doc.Viewing), File: file, Category: "photosensitivity",
			Logical: []clireport.Logical{{Name: name, FullyQualifiedName: fmt.Sprintf("%s/%s", filepath.Base(doc.Input), name), Kind: "element"}},
		})
	}
	return run
}

func describeFlashcheck(rule string) clireport.Rule {
	if rule == rulePattern {
		return clireport.Rule{Short: "Regular pattern", Full: "A regular pattern of more than five light-dark stripe pairs whose bars differ in relative luminance by 0.1 or more with the darker below 0.80, stationary or changing, over the area limit; patterns flowing smoothly in one direction are exempt (ITU-R BT.1702 Annex 1, XAG 118).", HelpURI: flashcheckHelpURI}
	}
	if rule == ruleRedFlash {
		return clireport.Rule{Short: "Red flash", Full: "More than three red flashes in one second over the area limit: opposing transitions to or from a saturated red, R/(R+G+B) of 0.8 or more, that move more than 0.2 in CIE 1976 u'v' (WCAG 2.2 SC 2.3.1).", HelpURI: flashcheckHelpURI}
	}
	return clireport.Rule{Short: "General flash", Full: "More than three general flashes in one second over the area limit: opposing changes in relative luminance of 10% or more whose darker state is below 0.80 (WCAG 2.2 SC 2.3.1).", HelpURI: flashcheckHelpURI}
}
