package cmdsp

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/spawnwaves"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// SpawnwavesCommand writes an NSGo Game enemy wave schedule from a 2D level's entrances, corridors and goal, and simulates it.
var SpawnwavesCommand = &clikit.Command{
	Name:    "spawnwaves",
	OutExts: []string{".yaml"},
	Args:    "<level.tmx|.tmj|.ldtk>",
	Summary: "Write a starter enemy wave schedule for a tower defence, survivors-like or arena level as an NSGo Game spawn file (*.spawn.yaml), as wave editors in tower defence kits do: spawn points at the map's entrances, door objects or open border, paths along its corridors from each entrance to the goal, waves that ramp up and unlock the enemies in turn with clear modes and rewards, and endless difficulty curves, then a headless run of NSGo Game's spawn director reporting spawns per wave and second, peak live enemies against maxLive and unused entrances, with a preview of the map",
	Define:  spawnwavesDefine,
}

// SpawnwavesResult is spawnwaves' -json document.
type SpawnwavesResult struct {
	clikit.Result
	Input   string `json:"input"`
	Output  string `json:"output,omitempty"`
	Preview string `json:"preview,omitempty"`
	*SpawnwavesFindings
}

// SpawnwavesFindings is the schedule's layout and run, under a name of its own beside clikit.Result.
type SpawnwavesFindings = spawnwaves.Result

func spawnwavesDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		out, presetName, enemies, level, solid, walkable, entranceTypes, goalTypes, goal, preview string
		waves, count, maxLive, zoom                                                               int
		ramp, simSeconds, speed, lifetime                                                         float64
		seed                                                                                      uint64
		asJSON                                                                                    bool
	)
	fs.StringVar(&out, "o", "", "the spawn schedule `file` to write (default the level's path with .spawn.yaml)")
	fs.StringVar(&presetName, "preset", spawnwaves.PresetTD, "starter schedule `kind`: td (waves that wait for the last to clear and walk paths to the goal, then endless curves), survivors (a horde beyond the screen's edge from the start and timed elite waves) or arena (waves out of every door that wait for the room to clear, then endless curves)")
	fs.StringVar(&enemies, "enemies", spawnwaves.DefaultEnemies, "comma-separated enemy `names`, weakest first, each with an optional =weight; later waves unlock later enemies")
	fs.IntVar(&waves, "waves", 0, "how many `waves` (default the preset's: td 10, survivors 10, arena 8)")
	fs.IntVar(&count, "count", 0, "`enemies` in the first wave (default the preset's: td 8, survivors 4, arena 6)")
	fs.Float64Var(&ramp, "ramp", -1, "share more enemies each wave than the one before, such as 0.25 (default the preset's)")
	fs.IntVar(&maxLive, "max-live", 0, "most enemies alive at once, the schedule's maxLive (default the preset's: td 60, survivors 200, arena 40)")
	fs.Uint64Var(&seed, "seed", 1, "random `seed` for the waves' enemy picks and the simulated director; the same input, flags and seed write the same bytes")
	fs.StringVar(&level, "level", "", "the LDtk project's level `name` to read (default the first)")
	fs.StringVar(&solid, "solid", "", "comma-separated `names` that block enemies, as kiln jumpcheck -solid takes them (default solid, with the solid flags NSGo Game's loaders read)")
	fs.StringVar(&walkable, "walkable", "", "comma-separated `names` of the road enemies walk, as -solid takes them; when none is given and no tile matches path, road, lane or walkable, every tile that is not solid is walkable")
	fs.StringVar(&entranceTypes, "entrance-types", strings.Join(spawnwaves.DefaultEntranceTypes, ","), "comma-separated object `names` or types that are entrances; with none on the map, each run of walkable border tiles is one")
	fs.StringVar(&goalTypes, "goal-types", strings.Join(spawnwaves.DefaultGoalTypes, ","), "comma-separated object `names` or types that are the goal enemies walk to")
	fs.StringVar(&goal, "goal", "", "the goal tile `x,y`, columns from the left and rows from the top (default the first goal object; td without one takes the walkable tile nearest the middle)")
	fs.Float64Var(&simSeconds, "sim-seconds", spawnwaves.DefaultSimSeconds, "`seconds` of the headless run the report comes from")
	fs.Float64Var(&speed, "speed", spawnwaves.DefaultSpeed, "`tiles` a second enemies walk a path in the run; one dies on reaching its end")
	fs.Float64Var(&lifetime, "lifetime", spawnwaves.DefaultLifetime, "`seconds` an enemy off a path lives in the run")
	fs.StringVar(&preview, "preview", "", "write a PNG `file` of the map with the entrances, the goal, each path and the run's spawns drawn")
	fs.IntVar(&zoom, "zoom", 0, "-preview pixels a `tile` (default the most from 2 to 16 that keeps it within 1024 pixels)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if err := report.Validate(asJSON); err != nil {
			return clikit.Usagef("%v", err)
		}
		if len(args) != 1 {
			return clikit.Usagef("spawnwaves takes one level, a Tiled .tmx or .tmj map or an LDtk .ldtk project, got %d arguments", len(args))
		}
		input := args[0]
		switch strings.ToLower(filepath.Ext(input)) {
		case ".tmx", ".tmj", ".json", ".ldtk":
		default:
			return clikit.Usagef("spawnwaves reads a Tiled map (.tmx, .tmj) or an LDtk project (.ldtk), such as kiln tilemap and kiln world write, got %q", input)
		}
		if level != "" && !strings.EqualFold(filepath.Ext(input), ".ldtk") {
			return clikit.Usagef("-level picks a level of an LDtk project, not of %q", input)
		}
		p, ok := spawnwaves.DefaultPreset(presetName)
		if !ok {
			return clikit.Usagef("-preset must be one of %s, got %q", strings.Join(spawnwaves.Presets, ", "), presetName)
		}
		if set["waves"] {
			if waves < 1 || waves > 1000 {
				return clikit.Usagef("-waves must lie in 1..1000, got %d", waves)
			}
			p.Waves = waves
		}
		if set["count"] {
			if count < 1 || count > 100000 {
				return clikit.Usagef("-count must lie in 1..100000, got %d", count)
			}
			p.Count = count
		}
		if set["ramp"] {
			if !(ramp >= 0 && ramp <= 10) {
				return clikit.Usagef("-ramp must lie in 0..10, got %g", ramp)
			}
			p.Ramp = ramp
		}
		if set["max-live"] {
			if maxLive < 1 {
				return clikit.Usagef("-max-live must be at least 1, got %d", maxLive)
			}
			p.MaxLive = maxLive
		}
		es, err := spawnwaves.ParseEnemies(enemies)
		if err != nil {
			return clikit.Usagef("-enemies: %v", err)
		}
		if !(simSeconds > 0 && simSeconds <= 36000) {
			return clikit.Usagef("-sim-seconds must lie above 0 and at most 36000, got %g", simSeconds)
		}
		if !(speed > 0 && speed <= 1000) {
			return clikit.Usagef("-speed must lie above 0 and at most 1000 tiles a second, got %g", speed)
		}
		if !(lifetime > 0 && lifetime <= 36000) {
			return clikit.Usagef("-lifetime must lie above 0 and at most 36000 seconds, got %g", lifetime)
		}
		if preview != "" && !strings.EqualFold(filepath.Ext(preview), ".png") {
			return clikit.Usagef("-preview must end in .png, got %q", preview)
		}
		if set["zoom"] && preview == "" {
			return clikit.Usagef("-zoom needs -preview")
		}
		if set["zoom"] && (zoom < 1 || zoom > spawnwaves.MaxZoom) {
			return clikit.Usagef("-zoom must lie in 1..%d, got %d", spawnwaves.MaxZoom, zoom)
		}
		if out == "" {
			out = strings.TrimSuffix(input, filepath.Ext(input)) + ".spawn.yaml"
		}
		if !strings.HasSuffix(strings.ToLower(out), ".yaml") && !strings.HasSuffix(strings.ToLower(out), ".yml") {
			return clikit.Usagef("-o must end in .spawn.yaml, got %q", out)
		}
		opt := spawnwaves.Options{Preset: p, Enemies: es, Seed: seed, SimSeconds: simSeconds, Speed: speed, Lifetime: lifetime,
			Layout: spawnwaves.LayoutOptions{EntranceTypes: names(entranceTypes), GoalTypes: names(goalTypes)}}
		if goal != "" {
			t, err := parseSpawnTile(goal)
			if err != nil {
				return clikit.Usagef("-goal: %v", err)
			}
			opt.Layout.Goal = &t
		}
		sel := spawnwaves.Selectors{}
		if set["solid"] {
			sel.Solid = names(solid)
		}
		if set["walkable"] {
			sel.Walkable = names(walkable)
		}
		m, err := spawnwaves.Load(input, level, sel)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		res, err := spawnwaves.Generate(m, opt)
		if err != nil {
			return err
		}
		doc := SpawnwavesResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "spawnwaves", Diagnostics: res.Diags}, Input: input, SpawnwavesFindings: res}
		if res.Doc != nil {
			data, err := res.Doc.Encode()
			if err != nil {
				return err
			}
			if err := mkdirFor(out); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, data); err != nil {
				return err
			}
			doc.Output = out
		}
		if preview != "" {
			z := zoom
			if z == 0 {
				z = spawnwaves.DefaultZoom(m.Width, m.Height)
			}
			if err := mkdirFor(preview); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(preview, spawnwaves.Preview(m, res.Layout, res.Sim, z)); err != nil {
				return err
			}
			doc.Preview = preview
		}
		run := &clireport.Run{Command: "spawnwaves", Inputs: []string{input}, Findings: clireport.Diagnostics(res.Diags)}
		stdout := a.Stdout
		if err := report.Write(stdout, run); err != nil {
			return err
		}
		a.Stdout = report.Stdout(stdout, a.Stderr)
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) { spawnwavesText(w, &doc) })
	}
}

// spawnwavesText writes the summary, each entrance, each wave and the run.
func spawnwavesText(w io.Writer, doc *SpawnwavesResult) {
	r := doc.SpawnwavesFindings
	goal := "no goal"
	if g := r.Goal; g != nil {
		goal = "goal at " + g.Tile.String()
		if g.Name != "" {
			goal = "goal " + strconv.Quote(g.Name) + " at " + g.Tile.String()
		}
	}
	fmt.Fprintf(w, "spawnwaves: %s: %dx%d tiles, %s preset, %s, %s\n", doc.Input, r.Map.Width, r.Map.Height, r.Preset.Name, spawnPlural(len(r.Entrances), "entrance"), goal)
	for _, e := range r.Entrances {
		path := ""
		switch {
		case !e.Reachable:
			path = ", goal unreachable"
		case len(e.Path) > 0:
			path = fmt.Sprintf(", path of %s, %.0f px", spawnPlural(len(e.Path), "waypoint"), e.PathLength)
		}
		fmt.Fprintf(w, "  entrance %q at %s (%s)%s\n", e.Name, e.Tile, e.Source, path)
	}
	if s := r.Sim; s != nil {
		for _, ws := range s.Waves {
			state := "not started"
			if ws.Start != nil {
				state = fmt.Sprintf("started %gs", *ws.Start)
				if ws.Cleared != nil {
					state += fmt.Sprintf(", cleared %gs", *ws.Cleared)
				}
			}
			fmt.Fprintf(w, "  %s: %d of %d spawned, peak %d live, %s\n", ws.Name, ws.Spawns, ws.Planned, ws.PeakLive, state)
		}
		for _, c := range s.Curves {
			fmt.Fprintf(w, "  curve %s: %s\n", c.Name, spawnPlural(c.Spawns, "spawn"))
		}
		fmt.Fprintf(w, "run of %gs: %s, peak %d live at %gs of maxLive %d, waves alone %d uncapped\n", s.Seconds, spawnPlural(s.Spawns, "spawn"), s.PeakLive, s.PeakAt, r.Preset.MaxLive, r.WaveDemand)
	}
	if doc.Output != "" {
		fmt.Fprintf(w, "schedule -> %s\n", doc.Output)
	}
	if doc.Preview != "" {
		fmt.Fprintf(w, "preview -> %s\n", doc.Preview)
	}
}

// parseSpawnTile reads x,y.
func parseSpawnTile(s string) (spawnwaves.Tile, error) {
	xs, ys, ok := strings.Cut(strings.TrimSpace(s), ",")
	x, errX := strconv.Atoi(strings.TrimSpace(xs))
	y, errY := strconv.Atoi(strings.TrimSpace(ys))
	if !ok || errX != nil || errY != nil {
		return spawnwaves.Tile{}, fmt.Errorf("want a tile x,y, such as 3,12, got %q", s)
	}
	return spawnwaves.Tile{X: x, Y: y}, nil
}

// names reads a comma-separated list.
func names(s string) []string {
	out := []string{}
	for part := range strings.SplitSeq(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func mkdirFor(path string) error {
	if dir := filepath.Dir(path); dir != "." {
		return os.MkdirAll(dir, 0o755)
	}
	return nil
}

func spawnPlural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
