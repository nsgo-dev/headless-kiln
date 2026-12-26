package cmdb

import (
	"flag"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/danmaku"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/nsgo-game/pkg/bullets"
)

// BulletsCommand authors, previews and checks bullet-hell patterns in NSGo Game's pattern format.
var BulletsCommand = &clikit.Command{
	Name:    "bullets",
	OutExts: []string{".yaml"},
	Args:    "[patterns.yaml]",
	Summary: "Author, preview and check bullet-hell patterns for shoot 'em ups and survivor-likes, as BulletML, the Danmakufu previewer and the BulletPro editor do: write ring, spiral, aimed, flower, wave and spray presets as NSGo Game pattern YAML, step them with NSGo Game's own bullet runtime, draw a time-lapse GIF with trails, a strip of fixed times, a clearance heatmap and glowing orb, needle and star bullet sprites, and report the bullets on screen against a budget, the largest gap the player's hitbox fits in and undodgeable windows, with JUnit or SARIF reports for CI",
	Define:  bulletsDefine,
}

// bulletsGIFFPS is the preview GIF's frame rate.
const bulletsGIFFPS = 25

// bulletsCommon are the flags every preset reads.
var bulletsCommon = []string{"name", "duration", "radius", "frame"}

// bulletsPresetOnly are the flags only a preset reads.
var bulletsPresetOnly = []string{"name", "count", "arms", "speed", "rate", "spin", "spread", "angle", "burst", "period", "radius", "frame", "o"}

type bulletsPattern struct {
	Name   string  `json:"name"`
	Kind   string  `json:"kind"`
	Frame  string  `json:"frame,omitempty"`
	Count  int     `json:"count"`
	Shots  int     `json:"shots"`
	Radius float64 `json:"radius"`
	Seed   uint64  `json:"seed"`
	Line   int     `json:"line,omitempty"`
}

type bulletsSample struct {
	T       float64 `json:"t"`
	Count   int     `json:"count"`
	Density float64 `json:"density"`
	Gap     float64 `json:"gap"`
	Safe    float64 `json:"safe"`
}

type bulletsSprite struct {
	Frame string `json:"frame"`
	Size  int    `json:"size"`
	File  string `json:"file"`
}

type bulletsResult struct {
	clikit.Result
	File        string           `json:"file"`
	Preset      string           `json:"preset,omitempty"`
	Runtime     string           `json:"runtime"`
	Area        [2]float64       `json:"area"`
	Emitter     [2]float64       `json:"emitter"`
	Player      [2]float64       `json:"player"`
	FPS         int              `json:"fps"`
	Steps       int              `json:"steps"`
	Seconds     float64          `json:"seconds"`
	Hitbox      float64          `json:"hitbox"`
	PlayerSpeed float64          `json:"playerSpeed"`
	Near        float64          `json:"near,omitempty"`
	Cell        float64          `json:"cell"`
	Budget      int              `json:"budget,omitempty"`
	Patterns    []bulletsPattern `json:"patterns"`
	QA          *danmaku.Report  `json:"qa"`
	Timeline    []bulletsSample  `json:"timeline"`
	Preview     string           `json:"preview,omitempty"`
	Strip       string           `json:"strip,omitempty"`
	StripTimes  []float64        `json:"stripTimes,omitempty"`
	Heatmap     string           `json:"heatmap,omitempty"`
	HeatmapT    float64          `json:"heatmapT,omitempty"`
	Sprites     []bulletsSprite  `json:"sprites,omitempty"`
	Atlas       string           `json:"atlas,omitempty"`
}

func bulletsDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		preset, out, pattern, frame, areaArg, emitterArg, playerArg string
		preview, strip, stripTimes, heatmap, spritesDir, name       string
		count, arms, burst, fps, budget                             int
		speed, rate, spin, spread, angle, radius                    float64
		hitbox, playerSpeed, near, cell, scale                      float64
		duration, period                                            time.Duration
		seed                                                        uint64
		asJSON                                                      bool
	)
	fs.StringVar(&preset, "style", "", "write a pattern from a `style`: "+strings.Join(danmaku.Presets(), ", "))
	fs.StringVar(&out, "o", "", "with -style, the pattern `file` to write (default <name>.bullets.yaml)")
	fs.StringVar(&name, "name", "", "with -style, the pattern's `name`, or the stem of its numbered patterns (default the style)")
	fs.StringVar(&pattern, "pattern", "", "with a pattern file, check only the pattern of this `name`")
	fs.IntVar(&count, "count", 0, "bullets a shot: a ring's, an aimed fan's or a spray's, or a flower's bullets a bloom (default the style's)")
	fs.IntVar(&arms, "arms", 0, "a spiral's arms, a flower's petals or a wave's streams (default the style's)")
	fs.Float64Var(&speed, "speed", 0, "bullet `speed` in points a second (default the style's)")
	fs.Float64Var(&rate, "rate", 0, "`shots` (aimed: volleys) a second (default the style's)")
	fs.Float64Var(&spin, "spin", 0, "`degrees` each shot turns more than the one before (default the style's)")
	fs.Float64Var(&spread, "spread", 0, "an aimed fan's or a spray's arc, or a wave's sweep, in `degrees` (default the style's)")
	fs.Float64Var(&angle, "angle", 0, "first bullet's direction in `degrees` clockwise from +X, 90 down the screen; aimed and spray turn away from the player by it (default the style's)")
	fs.IntVar(&burst, "burst", 0, "an aimed volley's `shots`, 80ms apart (default 3)")
	fs.DurationVar(&period, "period", 0, "the `time` a wave takes to sweep there and back (default 1.2s)")
	fs.Float64Var(&radius, "radius", 0, "bullet hit radius in `points` (default the style's)")
	fs.StringVar(&frame, "frame", "", "atlas `frame` the bullets draw with: orb, needle, star, or a name of the game's atlas (default the style's)")
	fs.DurationVar(&duration, "duration", 4*time.Second, "how long the pattern fires and the check runs")
	fs.Uint64Var(&seed, "seed", 1, "random `seed` of the first pattern's emitter, the i-th pattern's being seed+i; the same input, flags and seed write the same bytes")
	fs.StringVar(&areaArg, "area", "384x448", "play area `WxH` in points, y down")
	fs.StringVar(&emitterArg, "emitter", "", "emitter position `X,Y` (default the top quarter's centre)")
	fs.StringVar(&playerArg, "player", "", "player position `X,Y`, which aimed patterns aim at and -near is around (default centred, 85% down)")
	fs.IntVar(&fps, "fps", 60, "simulation steps a `second`")
	fs.Float64Var(&hitbox, "hitbox", 3, "player hit radius in `points`")
	fs.Float64Var(&playerSpeed, "player-speed", 150, "player speed in `points` a second that dodging may need; 0 checks only that a safe spot exists")
	fs.IntVar(&budget, "budget", 0, "most `bullets` that may be on screen at once; 0 checks none")
	fs.Float64Var(&near, "near", 0, "check only the disc of this `radius` in points around -player; 0 checks the whole area")
	fs.Float64Var(&cell, "cell", 2, "clearance grid cell `size` in points")
	fs.StringVar(&preview, "preview", "", "write a time-lapse `GIF` with trails")
	fs.StringVar(&strip, "strip", "", "write a `PNG` strip of frames at -strip-times")
	fs.StringVar(&stripTimes, "strip-times", "", "comma-separated `seconds` of the strip's frames (default four evenly spaced)")
	fs.StringVar(&heatmap, "heatmap", "", "write a `PNG` of the clearance at the tightest moment of the first undodgeable window, or of the whole run")
	fs.StringVar(&spritesDir, "sprites", "", "write the bullet sprites the patterns' frames use, at the sizes their radii need, and a TexturePacker atlas bullets.png and bullets.json, to `dir`")
	fs.Float64Var(&scale, "scale", 1, "pixels a point of -preview, -strip and -heatmap")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(args) > 1 || (len(args) == 1) == (preset != "") {
			return clikit.Usagef("bullets takes either -style or one pattern file")
		}
		if err := report.Validate(asJSON); err != nil {
			return clikit.Usagef("%v", err)
		}
		w, h, err := parseBulletsPair(areaArg, "x")
		if err != nil || !(w > 0 && h > 0) {
			return clikit.Usagef("-area must be WxH points above 0, such as 384x448, got %q", areaArg)
		}
		ex, ey, px, py := w/2, h/4, w/2, h*0.85
		if emitterArg != "" {
			if ex, ey, err = parseBulletsPair(emitterArg, ","); err != nil {
				return clikit.Usagef("-emitter must be X,Y points, got %q", emitterArg)
			}
		}
		if playerArg != "" {
			if px, py, err = parseBulletsPair(playerArg, ","); err != nil {
				return clikit.Usagef("-player must be X,Y points, got %q", playerArg)
			}
		}
		for _, o := range []struct{ flag, path, ext string }{{"preview", preview, ".gif"}, {"strip", strip, ".png"}, {"heatmap", heatmap, ".png"}} {
			if o.path != "" && !strings.EqualFold(filepath.Ext(o.path), o.ext) {
				return clikit.Usagef("-%s must end in %s, got %q", o.flag, o.ext, o.path)
			}
		}
		if set["strip-times"] && strip == "" {
			return clikit.Usagef("-strip-times needs -strip")
		}

		var (
			file *bullets.File
			data []byte
			path string
			// index maps a checked pattern to its index in the file, for locating findings.
			index []int
		)
		doc := bulletsResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "bullets", Diagnostics: []diag.Diagnostic{}}, Preset: preset, Patterns: []bulletsPattern{}, Timeline: []bulletsSample{}}
		if preset != "" {
			if set["pattern"] {
				return clikit.Usagef("-pattern picks a pattern of a file; -style writes its own")
			}
			p, ok := danmaku.DefaultParams(preset)
			if !ok {
				return clikit.Usagef("-style must be one of %s, got %q", strings.Join(danmaku.Presets(), ", "), preset)
			}
			allowed := append(slices.Clone(bulletsCommon), danmaku.PresetFields(preset)...)
			for _, f := range bulletsPresetOnly {
				if set[f] && f != "o" && !slices.Contains(allowed, f) {
					return clikit.Usagef("-%s does not apply to the %s preset, which reads -%s", f, preset, strings.Join(danmaku.PresetFields(preset), ", -"))
				}
			}
			if set["name"] {
				p.Name = name
			}
			if set["count"] {
				p.Count = count
			}
			if set["arms"] {
				p.Arms = arms
			}
			if set["speed"] {
				p.Speed = speed
			}
			if set["rate"] {
				p.Rate = rate
			}
			if set["spin"] {
				p.Spin = spin
			}
			if set["spread"] {
				p.Spread = spread
			}
			if set["angle"] {
				p.Angle = angle
			}
			if set["burst"] {
				p.Burst = burst
			}
			if set["period"] {
				p.Period = period
			}
			if set["radius"] {
				p.Radius = radius
			}
			if set["frame"] {
				p.Frame = frame
			}
			p.Duration = duration
			if file, err = danmaku.Generate(preset, p); err != nil {
				return clikit.Usagef("-style %s: %v", preset, err)
			}
			if data, err = bullets.Encode(file); err != nil {
				return err
			}
			path = out
			if path == "" {
				path = p.Name + ".bullets.yaml"
			}
			if dir := filepath.Dir(path); dir != "." {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return err
				}
			}
			if err := mediaexr.WriteFile(path, data); err != nil {
				return err
			}
		} else {
			for _, f := range bulletsPresetOnly {
				if set[f] {
					return clikit.Usagef("-%s applies to -style only", f)
				}
			}
			path = args[0]
			if data, err = os.ReadFile(path); err != nil {
				return err
			}
			if file, err = bullets.Parse(data); err != nil {
				d, ok := diag.FromLoadErr(err, diag.StageParse)
				if !ok {
					d = diag.Diagnostic{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, Message: err.Error()}
				}
				d.File = path
				doc.File = path
				doc.Diagnostics = append(doc.Diagnostics, d)
				return finishBullets(a, report, asJSON, &doc)
			}
		}
		doc.File = path
		for i := range file.Patterns {
			index = append(index, i)
		}
		if pattern != "" {
			i := slices.IndexFunc(file.Patterns, func(p bullets.Pattern) bool { return p.Name == pattern })
			if i < 0 {
				return clikit.Usagef("-pattern: %s has no pattern %q", path, pattern)
			}
			file = &bullets.File{Version: file.Version, Patterns: []bullets.Pattern{file.Patterns[i]}}
			index = []int{i}
		}

		setup := danmaku.Setup{W: w, H: h, EmitterX: ex, EmitterY: ey, PlayerX: px, PlayerY: py, FPS: fps, Duration: duration, Seed: seed}
		run, err := danmaku.Simulate(file, setup)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		qo := danmaku.QAOptions{Hitbox: hitbox, PlayerSpeed: playerSpeed, Budget: budget, Near: near, Cell: cell}
		rep, err := danmaku.Analyze(run, qo)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		grid, err := danmaku.NewGrid(setup, qo)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		doc.Runtime = "NSGo Game pkg/bullets (bullets.Field and bullets.Emitter)"
		doc.Area, doc.Emitter, doc.Player = [2]float64{w, h}, [2]float64{ex, ey}, [2]float64{px, py}
		doc.FPS, doc.Steps, doc.Seconds = fps, len(run.Steps), round6(run.Times[len(run.Times)-1])
		doc.Hitbox, doc.PlayerSpeed, doc.Near, doc.Cell, doc.Budget = hitbox, playerSpeed, near, cell, budget
		roundReport(rep)
		doc.QA = rep
		for i, p := range file.Patterns {
			line, _ := locateBulletsPattern(data, index[i])
			doc.Patterns = append(doc.Patterns, bulletsPattern{Name: p.Name, Kind: string(p.Kind), Frame: p.Frame, Count: p.Count, Shots: p.Shots, Radius: float64(p.Radius), Seed: seed + uint64(i), Line: line})
		}
		// The timeline keeps the step of each tenth of a second that is fullest, at its tightest gap.
		bin := -1
		for _, s := range rep.Samples {
			b := int(math.Floor(s.T*10 - 1e-9))
			if b != bin {
				doc.Timeline = append(doc.Timeline, bulletsSample{T: round6(s.T), Count: s.Count, Density: round6(s.Density), Gap: round6(s.Gap), Safe: round6(s.Safe)})
				bin = b
				continue
			}
			last := &doc.Timeline[len(doc.Timeline)-1]
			last.Count = max(last.Count, s.Count)
			last.Density = max(last.Density, round6(s.Density))
			last.Gap = min(last.Gap, round6(s.Gap))
			last.Safe = min(last.Safe, round6(s.Safe))
		}

		ds := bulletsFindings(run, rep, qo, path, data, index)
		doc.Diagnostics = append(doc.Diagnostics, ds...)

		if preview != "" || strip != "" {
			times, err := bulletsStripTimes(stripTimes, run.Times[len(run.Times)-1])
			if err != nil {
				return clikit.Usagef("%v", err)
			}
			if err := writeBulletsFrames(run, scale, hitbox, preview, strip, times); err != nil {
				return err
			}
			doc.Preview = preview
			if strip != "" {
				doc.Strip = strip
				for _, t := range times {
					doc.StripTimes = append(doc.StripTimes, round6(run.Times[run.StepAt(t)]))
				}
			}
		}
		if heatmap != "" {
			at := rep.MinGapFrame - 1
			if len(rep.Windows) > 0 {
				win := rep.Windows[0]
				at = win.FirstFrame - 1
				for f := win.FirstFrame - 1; f < win.LastFrame; f++ {
					if rep.Samples[f].Gap < rep.Samples[at].Gap {
						at = f
					}
				}
			}
			img, err := danmaku.Heatmap(run, grid, at, qo, scale)
			if err != nil {
				return clikit.Usagef("%v", err)
			}
			if err := mkParent(heatmap); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(heatmap, img); err != nil {
				return err
			}
			doc.Heatmap, doc.HeatmapT = heatmap, round6(run.Times[at])
		}
		if spritesDir != "" {
			sprites, atlas, err := writeBulletsSprites(run, spritesDir)
			if err != nil {
				return err
			}
			doc.Sprites, doc.Atlas = sprites, atlas
		}
		return finishBullets(a, report, asJSON, &doc)
	}
}

func finishBullets(a *clikit.IO, report *clireport.Flags, asJSON bool, doc *bulletsResult) error {
	diag.Sort(doc.Diagnostics)
	run := &clireport.Run{Command: "bullets", Inputs: []string{doc.File}, Findings: clireport.Diagnostics(doc.Diagnostics)}
	stdout := a.Stdout
	if err := report.Write(stdout, run); err != nil {
		return err
	}
	a.Stdout = report.Stdout(stdout, a.Stderr)
	return a.FinishReport(asJSON, doc, &doc.Result, func(w io.Writer) { bulletsText(w, doc) })
}

func bulletsText(w io.Writer, doc *bulletsResult) {
	if doc.QA == nil {
		return
	}
	q := doc.QA
	fmt.Fprintf(w, "%s: %d patterns, %g s at %d fps in %gx%g points, stepped by %s\n", doc.File, len(doc.Patterns), doc.Seconds, doc.FPS, doc.Area[0], doc.Area[1], doc.Runtime)
	budget := ""
	if doc.Budget > 0 {
		budget = fmt.Sprintf(" (budget %d)", doc.Budget)
	}
	fmt.Fprintf(w, "peak %d bullets on screen at %g s, frame %d%s\n", q.PeakCount, q.PeakT, q.PeakFrame, budget)
	fmt.Fprintf(w, "tightest gap %g points at %g s, frame %d, around %g,%g, for a %g-point hitbox\n", q.MinGap, q.MinGapT, q.MinGapFrame, q.MinGapX, q.MinGapY, doc.Hitbox)
	for _, win := range q.Windows {
		fmt.Fprintf(w, "%s %g-%g s, frames %d-%d, by %s\n", win.Kind, win.Start, win.End, win.FirstFrame, win.LastFrame, doc.Patterns[win.Pattern].Name)
	}
	for _, f := range []struct{ what, path string }{{"preview", doc.Preview}, {"strip", doc.Strip}, {"heatmap", doc.Heatmap}, {"atlas", doc.Atlas}} {
		if f.path != "" {
			fmt.Fprintf(w, "%s: %s\n", f.what, f.path)
		}
	}
}

// bulletsFindings returns the run's undodgeable windows and any over-budget steps as diagnostics located at the pattern with the most bullets there.
func bulletsFindings(run *danmaku.Run, rep *danmaku.Report, o danmaku.QAOptions, path string, data []byte, index []int) []diag.Diagnostic {
	var ds []diag.Diagnostic
	where := "in the play area"
	if o.Near > 0 {
		where = fmt.Sprintf("within %g points of the player", o.Near)
	}
	at := func(d diag.Diagnostic, pattern int) diag.Diagnostic {
		d.File, d.Stage = path, diag.StageSweep
		d.Field = fmt.Sprintf("patterns[%d]", index[pattern])
		d.Object = run.Patterns[pattern].Name
		d.Locate(data)
		return d
	}
	for _, win := range rep.Windows {
		name := run.Patterns[win.Pattern].Name
		d := diag.Diagnostic{Severity: diag.Error, Frames: [][2]int{{win.FirstFrame, win.LastFrame}}}
		switch win.Kind {
		case danmaku.NoSafeSpot:
			d.Code = diag.CodeBulletsUndodgeable
			d.Message = fmt.Sprintf("a %g-point hitbox fits nowhere %s from %g s to %g s: the largest gap is %g points; pattern %q has the most bullets there", o.Hitbox, where, win.Start, win.End, win.MinGap, name)
			d.Fix = fmt.Sprintf("open gaps wider than the hitbox's %g-point diameter: lower count or rate, or raise speed or spin", 2*o.Hitbox)
		case danmaku.OutOfReach:
			d.Code = diag.CodeBulletsOutOfReach
			d.Message = fmt.Sprintf("from %g s to %g s the only safe spots %s are farther than a %g points/s player can move in a step from where it was safe: it would need %g points/s; pattern %q has the most bullets there", win.Start, win.End, where, o.PlayerSpeed, win.RequiredSpeed, name)
			d.Fix = "slow the bullets or the pattern's turn, or leave a lane open for longer"
		}
		ds = append(ds, at(d, win.Pattern))
	}
	if o.Budget > 0 && rep.PeakCount > o.Budget {
		var frames []int
		for _, s := range rep.Samples {
			if s.Count > o.Budget {
				frames = append(frames, s.Frame)
			}
		}
		d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeBulletsOverBudget, Frames: diag.Ranges(frames)}
		d.Message = fmt.Sprintf("%d bullets are on screen at %g s, over the budget of %d; pattern %q fired the most of them", rep.PeakCount, rep.PeakT, o.Budget, run.Patterns[rep.PeakPattern].Name)
		d.Fix = "lower count or rate, give the bullets a lifetime, or raise -budget"
		ds = append(ds, at(d, rep.PeakPattern))
	}
	return ds
}

// locateBulletsPattern returns the line of patterns[i] in data.
func locateBulletsPattern(data []byte, i int) (line, col int) {
	d := diag.Diagnostic{Field: fmt.Sprintf("patterns[%d]", i)}
	d.Locate(data)
	return d.Line, d.Column
}

// bulletsStripTimes reads -strip-times, defaulting to four times evenly spaced through end seconds.
func bulletsStripTimes(arg string, end float64) ([]float64, error) {
	if arg == "" {
		return []float64{end / 5, end * 2 / 5, end * 3 / 5, end * 4 / 5}, nil
	}
	var out []float64
	for f := range strings.SplitSeq(arg, ",") {
		t, err := strconv.ParseFloat(strings.TrimSpace(f), 64)
		if err != nil || t < 0 || t > end+1e-9 {
			return nil, fmt.Errorf("-strip-times must be comma-separated seconds from 0 to %g, got %q", end, arg)
		}
		out = append(out, t)
	}
	if len(out) > 16 {
		return nil, fmt.Errorf("-strip-times takes at most 16 times, got %d", len(out))
	}
	return out, nil
}

// writeBulletsFrames steps a canvas through the run once, keeping a GIF frame every 1/bulletsGIFFPS seconds and the strip's tiles at their times.
func writeBulletsFrames(run *danmaku.Run, scale, hitbox float64, preview, strip string, times []float64) error {
	c, err := danmaku.NewCanvas(run, scale)
	if err != nil {
		return clikit.Usagef("%v", err)
	}
	want := map[int][]int{}
	if strip != "" {
		for k, t := range times {
			i := run.StepAt(t)
			want[i] = append(want[i], k)
		}
	}
	var frames []*image.RGBA
	tiles := make([]*image.RGBA, len(times))
	next := 0
	for i := range run.Steps {
		c.Advance(i)
		if preview != "" && run.Times[i] >= float64(next)/bulletsGIFFPS-1e-9 {
			frames = append(frames, c.Frame(i, hitbox))
			for run.Times[i] >= float64(next)/bulletsGIFFPS-1e-9 {
				next++
			}
		}
		if ks, ok := want[i]; ok {
			img := c.Frame(i, hitbox)
			for _, k := range ks {
				tiles[k] = img
			}
		}
	}
	if preview != "" {
		if err := mkParent(preview); err != nil {
			return err
		}
		if err := mediacore.WriteGIF(preview, frames, bulletsGIFFPS, true, danmaku.Background); err != nil {
			return err
		}
	}
	if strip != "" {
		if err := mkParent(strip); err != nil {
			return err
		}
		if err := mediaexr.WritePNG(strip, danmaku.Strip(tiles, 2)); err != nil {
			return err
		}
	}
	return nil
}

// writeBulletsSprites writes a sprite per frame the run's patterns use, and the frames packed into a TexturePacker JSON (Hash) atlas, which NSGo Game's sprite.LoadAtlas reads.
func writeBulletsSprites(run *danmaku.Run, dir string) ([]bulletsSprite, string, error) {
	names, radius := danmaku.FramesUsed(run)
	if len(names) == 0 {
		return nil, "", clikit.Usagef("-sprites: the patterns name no frame")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, "", err
	}
	var out []bulletsSprite
	var inputs []mediasprite.SpriteAtlasInput
	for _, n := range names {
		if n != filepath.Base(n) || strings.ContainsAny(n, `/\:`) || n == "." || n == ".." || n == "bullets" {
			return nil, "", clikit.Usagef("-sprites: frame %q is not a plain file name other than bullets", n)
		}
		size := danmaku.SpriteSize(radius[n])
		img, err := danmaku.DrawSprite(n, size)
		if err != nil {
			return nil, "", err
		}
		p := filepath.Join(dir, n+".png")
		if err := mediaexr.WritePNG(p, img); err != nil {
			return nil, "", err
		}
		out = append(out, bulletsSprite{Frame: n, Size: size, File: p})
		inputs = append(inputs, mediasprite.SpriteAtlasInput{Name: n, Image: img})
	}
	opts := mediasprite.DefaultSpriteAtlasOptions()
	opts.Trim, opts.Pad, opts.Extrude = false, 2, 0
	res, err := mediasprite.PackSpriteAtlas(inputs, opts)
	if err != nil {
		return nil, "", err
	}
	meta, _, err := mediasprite.EncodeSpriteAtlasMetadata(res, mediasprite.SpriteAtlasFormatPhaser, "bullets.png")
	if err != nil {
		return nil, "", err
	}
	if err := mediaexr.WritePNG(filepath.Join(dir, "bullets.png"), res.Image); err != nil {
		return nil, "", err
	}
	atlas := filepath.Join(dir, "bullets.json")
	if err := mediaexr.WriteFile(atlas, meta); err != nil {
		return nil, "", err
	}
	return out, atlas, nil
}

func mkParent(path string) error {
	if dir := filepath.Dir(path); dir != "." {
		return os.MkdirAll(dir, 0o755)
	}
	return nil
}

// parseBulletsPair reads two finite numbers split by sep.
func parseBulletsPair(s, sep string) (float64, float64, error) {
	as, bs, ok := strings.Cut(strings.ToLower(strings.TrimSpace(s)), sep)
	if !ok {
		return 0, 0, fmt.Errorf("want two numbers split by %q", sep)
	}
	a, errA := strconv.ParseFloat(strings.TrimSpace(as), 64)
	b, errB := strconv.ParseFloat(strings.TrimSpace(bs), 64)
	if errA != nil || errB != nil || math.IsNaN(a) || math.IsNaN(b) || math.IsInf(a, 0) || math.IsInf(b, 0) {
		return 0, 0, fmt.Errorf("want two finite numbers")
	}
	return a, b, nil
}

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

// roundReport rounds the report's measures to 6 decimals, so the JSON does not carry float noise.
func roundReport(r *danmaku.Report) {
	r.PeakT, r.MinGap, r.MinGapT, r.MinGapX, r.MinGapY = round6(r.PeakT), round6(r.MinGap), round6(r.MinGapT), round6(r.MinGapX), round6(r.MinGapY)
	for i := range r.Windows {
		w := &r.Windows[i]
		w.Start, w.End, w.MinGap, w.RequiredSpeed = round6(w.Start), round6(w.End), round6(w.MinGap), round6(w.RequiredSpeed)
	}
}
