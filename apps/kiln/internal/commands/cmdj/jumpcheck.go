package cmdj

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/platformer"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/jumpcheck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// JumpcheckCommand proves which parts of a 2D platformer level the player reaches with the game's own controller.
var JumpcheckCommand = &clikit.Command{
	Name:    "jumpcheck",
	Args:    "<level.tmx|.tmj|.ldtk>",
	Summary: "Prove which exits and pickups of a 2D platformer level the player reaches before playtesting, as jump-arc and reachability gizmos do in platformer level editors: a search over the level that steps NSGo Game's platformer controller with the game's config through walks, runs, jumps of every height, coyote time, air jumps, dashes, wall jumps and drops through one-way platforms, reporting unreachable targets, one-way traps and softlocks by tile, with an overlay of the reachable tiles and jump arcs and JUnit or SARIF reports for CI",
	Define:  jumpcheckDefine,
}

// maxJumpcheckZoom bounds -zoom.
const maxJumpcheckZoom = 64

// JumpcheckResult is jumpcheck's -json document.
type JumpcheckResult struct {
	clikit.Result
	Input string `json:"input"`
	// Controller is the controller config file, empty for NSGo Game's default.
	Controller string `json:"controller,omitempty"`
	Overlay    string `json:"overlay,omitempty"`
	*JumpcheckFindings
}

// JumpcheckFindings is what the search found, under a name of its own beside clikit.Result.
type JumpcheckFindings = jumpcheck.Result

// parseTile reads x,y.
func parseTile(s string) (jumpcheck.Tile, error) {
	xs, ys, ok := strings.Cut(strings.TrimSpace(s), ",")
	x, errX := strconv.Atoi(strings.TrimSpace(xs))
	y, errY := strconv.Atoi(strings.TrimSpace(ys))
	if !ok || errX != nil || errY != nil {
		return jumpcheck.Tile{}, fmt.Errorf("want a tile x,y, such as 3,12, got %q", s)
	}
	return jumpcheck.Tile{X: x, Y: y}, nil
}

// parseTiles reads x,y;x,y...
func parseTiles(s string) ([]jumpcheck.Tile, error) {
	var out []jumpcheck.Tile
	for part := range strings.SplitSeq(s, ";") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		t, err := parseTile(part)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// parseNames reads a comma-separated list, nil when not given.
func parseNames(s string, set bool) []string {
	if !set {
		return nil
	}
	out := []string{}
	for part := range strings.SplitSeq(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseBody reads WxH pixels.
func parseBody(s string) (float64, float64, error) {
	ws, hs, ok := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "x")
	w, errW := strconv.ParseFloat(ws, 64)
	h, errH := strconv.ParseFloat(hs, 64)
	if !ok || errW != nil || errH != nil || !(w > 0 && h > 0) {
		return 0, 0, fmt.Errorf("-body must be WxH pixels, such as 12x14, got %q", s)
	}
	return w, h, nil
}

func jumpcheckDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		controller, level, start, exits, targets, exitTypes, targetTypes string
		solid, oneWay, hazard, body, overlay                             string
		rate, budget, zoom                                               int
		asJSON                                                           bool
	)
	fs.StringVar(&controller, "controller", "", "the game's platformer controller config `file`, version 1 YAML as NSGo Game's platformer.ParseConfig reads it (default NSGo Game's DefaultConfig)")
	fs.IntVar(&rate, "rate", jumpcheck.DefaultRate, fmt.Sprintf("fixed `steps` a second the game steps its controller at, 1-%d", jumpcheck.MaxRate))
	fs.StringVar(&body, "body", "", "the player's collision box `WxH` in pixels (default three quarters of a tile wide and seven eighths tall)")
	fs.StringVar(&level, "level", "", "the LDtk project's level `name` to check (default the first)")
	fs.StringVar(&start, "start", "", "the start tile `x,y`, columns from the left and rows from the top (default the first player, spawn or start object)")
	fs.StringVar(&exits, "exits", "", "more exits to reach, as tiles `x,y;x,y`")
	fs.StringVar(&targets, "targets", "", "more pickups to reach, as tiles `x,y;x,y`")
	fs.StringVar(&exitTypes, "exit-types", strings.Join(jumpcheck.DefaultExitTypes, ","), "comma-separated object `names` or types that are exits")
	fs.StringVar(&targetTypes, "target-types", strings.Join(jumpcheck.DefaultTargetTypes, ","), "comma-separated object `names` or types that are pickups to reach")
	fs.StringVar(&solid, "solid", "", "comma-separated `names` that make tiles solid: a tile or IntGrid layer, layer=value of an IntGrid layer, a tile class or LDtk enum tag, a true boolean tile property, or an object's name, type or layer (default solid, with the solid flags NSGo Game's loaders read)")
	fs.StringVar(&oneWay, "oneway", "", "comma-separated `names` that make tiles one-way platforms, as -solid takes them (default oneway, one-way, one_way and platform, with NSGo Game's one-way flags)")
	fs.StringVar(&hazard, "hazard", "", "comma-separated `names` that make tiles kill on touch, as -solid takes them (default hazard, hazards, spike, spikes and kill)")
	fs.IntVar(&budget, "budget", jumpcheck.DefaultBudget, "simulate at most `N` controller steps; past it, what the search did not reach is reported as a warning")
	fs.StringVar(&overlay, "overlay", "", "write a PNG `file` of the level with the reachable tiles tinted, the jump arcs that first reached each place, traps, softlocks and each target marked")
	fs.IntVar(&zoom, "zoom", 0, "-overlay pixels a `tile` (default the most from 2 to 16 that keeps it within 1024 pixels)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if err := report.Validate(asJSON); err != nil {
			return clikit.Usagef("%v", err)
		}
		if len(args) != 1 {
			return clikit.Usagef("jumpcheck takes one level, a Tiled .tmx or .tmj map or an LDtk .ldtk project, got %d arguments", len(args))
		}
		input := args[0]
		switch strings.ToLower(filepath.Ext(input)) {
		case ".tmx", ".tmj", ".json", ".ldtk":
		default:
			return clikit.Usagef("jumpcheck reads a Tiled map (.tmx, .tmj) or an LDtk project (.ldtk), such as kiln tilemap writes, got %q", input)
		}
		if level != "" && !strings.EqualFold(filepath.Ext(input), ".ldtk") {
			return clikit.Usagef("-level picks a level of an LDtk project, not of %q", input)
		}
		if rate < 1 || rate > jumpcheck.MaxRate {
			return clikit.Usagef("-rate must lie in 1..%d, got %d", jumpcheck.MaxRate, rate)
		}
		if budget < 1 {
			return clikit.Usagef("-budget must be at least 1 step, got %d", budget)
		}
		if overlay != "" && !strings.EqualFold(filepath.Ext(overlay), ".png") {
			return clikit.Usagef("-overlay must end in .png, got %q", overlay)
		}
		if set["zoom"] && overlay == "" {
			return clikit.Usagef("-zoom needs -overlay")
		}
		if set["zoom"] && (zoom < 1 || zoom > maxJumpcheckZoom) {
			return clikit.Usagef("-zoom must lie in 1..%d, got %d", maxJumpcheckZoom, zoom)
		}
		opt := jumpcheck.Options{Config: platformer.DefaultConfig(), Rate: rate, Budget: budget,
			ExitTypes: parseNames(exitTypes, true), TargetTypes: parseNames(targetTypes, true)}
		var err error
		if body != "" {
			if opt.BodyWidth, opt.BodyHeight, err = parseBody(body); err != nil {
				return clikit.Usagef("%v", err)
			}
		}
		if start != "" {
			t, err := parseTile(start)
			if err != nil {
				return clikit.Usagef("-start: %v", err)
			}
			opt.Start = &t
		}
		if opt.Exits, err = parseTiles(exits); err != nil {
			return clikit.Usagef("-exits: %v", err)
		}
		if opt.Targets, err = parseTiles(targets); err != nil {
			return clikit.Usagef("-targets: %v", err)
		}
		if controller != "" {
			data, err := os.ReadFile(controller)
			if err != nil {
				return clikit.Usagef("-controller: %v", err)
			}
			if opt.Config, err = platformer.ParseConfig(data); err != nil {
				return clikit.Usagef("-controller %s: %v", controller, err)
			}
		}
		sel := jumpcheck.Selectors{Solid: parseNames(solid, set["solid"]), OneWay: parseNames(oneWay, set["oneway"]), Hazard: parseNames(hazard, set["hazard"])}
		lv, err := jumpcheck.Load(input, level, sel)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		res, err := jumpcheck.Check(lv, opt)
		if err != nil {
			return clikit.Usagef("%s: %v", input, err)
		}
		doc := JumpcheckResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "jumpcheck", Diagnostics: res.Diags},
			Input:  input, Controller: controller, JumpcheckFindings: res,
		}
		if overlay != "" {
			z := zoom
			if z == 0 {
				z = jumpcheck.DefaultZoom(lv.Width, lv.Height)
			}
			if err := os.MkdirAll(filepath.Dir(overlay), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(overlay, jumpcheck.Overlay(lv, res, z)); err != nil {
				return err
			}
			doc.Overlay = overlay
		}
		run := &clireport.Run{Command: "jumpcheck", Inputs: []string{input}, Findings: clireport.Diagnostics(res.Diags)}
		stdout := a.Stdout
		if err := report.Write(stdout, run); err != nil {
			return err
		}
		a.Stdout = report.Stdout(stdout, a.Stderr)
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) { jumpcheckText(w, &doc) })
	}
}

// jumpcheckText writes the summary and each target.
func jumpcheckText(w io.Writer, doc *JumpcheckResult) {
	r := doc.JumpcheckFindings
	if r == nil {
		return
	}
	hit := 0
	for _, t := range r.Targets {
		if t.Reached {
			hit++
		}
	}
	fmt.Fprintf(w, "jumpcheck: %s: %dx%d tiles, start %s, %s and %s reached by %s, %d of %d targets reached, %s, %s (%d steps)\n",
		doc.Input, r.Width, r.Height, r.Start, plural(r.Ground, "place"), plural(r.Wall, "wall"), plural(r.Moves, "move"), hit, len(r.Targets),
		plural(len(r.Traps), "trap"), plural(len(r.Softlocks), "softlock"), r.Steps)
	for _, t := range r.Targets {
		state := "reached"
		if !t.Reached {
			state = "not reached"
		}
		name := ""
		if t.Name != "" {
			name = " " + strconv.Quote(t.Name)
		}
		fmt.Fprintf(w, "  %s%s at %s: %s\n", t.Kind, name, t.Tile, state)
	}
	if doc.Overlay != "" {
		fmt.Fprintf(w, "overlay -> %s\n", doc.Overlay)
	}
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
