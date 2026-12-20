package spawnwaves

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/spawn"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// Defaults for Options.
const (
	DefaultSimSeconds = 300
	DefaultSpeed      = 2
	DefaultLifetime   = 8
	// clearHorizon bounds the run that finds when td and arena's waves clear, so their endless curves begin after them.
	clearHorizon = 3600
)

// Options are what Generate writes and simulates.
type Options struct {
	Preset  Preset
	Enemies []Enemy
	Seed    uint64
	Layout  LayoutOptions
	// SimSeconds is how long the report's run lasts; Speed is how many tiles a second enemies walk a path, and Lifetime how many seconds an enemy off a path lives.
	SimSeconds float64
	Speed      float64
	Lifetime   float64
}

// MapInfo describes the map read.
type MapInfo struct {
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	TileWidth  float64 `json:"tileWidth"`
	TileHeight float64 `json:"tileHeight"`
	Walkable   int     `json:"walkable"`
}

// Result is a generated schedule and its run.
type Result struct {
	Map     MapInfo `json:"map"`
	Preset  Preset  `json:"preset"`
	Enemies []Enemy `json:"enemies"`
	Seed    uint64  `json:"seed"`
	*Layout
	// EndlessAt is when td and arena's endless curves begin: a pause after the waves clear in a run.
	EndlessAt float64 `json:"endlessAt,omitempty"`
	// Sim is the simulated run, and WaveDemand the most enemies from waves alive at once with no live cap.
	Sim        *SimResult `json:"sim,omitempty"`
	WaveDemand int        `json:"waveDemand"`
	// Doc is the schedule, nil when an error diagnostic means none is written.
	Doc   *spawn.Document   `json:"-"`
	Diags []diag.Diagnostic `json:"-"`
}

// Generate lays out m's entrances and goal, writes the starter schedule of opt.Preset and simulates it.
func Generate(m *Map, opt Options) (*Result, error) {
	p := opt.Preset
	lo := opt.Layout
	lo.Paths = p.Name == PresetTD
	lay, ds := Plan(m, lo)
	res := &Result{Preset: p, Enemies: opt.Enemies, Seed: opt.Seed, Layout: lay,
		Map: MapInfo{Width: m.Width, Height: m.Height, TileWidth: m.TileWidth, TileHeight: m.TileHeight}}
	for _, w := range m.Walk {
		if w {
			res.Map.Walkable++
		}
	}
	defer func() { diag.Sort(res.Diags) }()
	if len(lay.Entrances) == 0 && p.Name != PresetSurvivors {
		ds = append(ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSpawnNoEntrance, Stage: diag.StageInspect,
			Message: fmt.Sprintf("the map has no object named or typed %s and no walkable tile on its border, so enemies have nowhere to come in", strings.Join(orDefault(lo.EntranceTypes, DefaultEntranceTypes), ", ")),
			Fix:     "add spawn or entrance objects, or open the map's edge"})
	}
	res.Diags = ds
	for _, d := range ds {
		if d.Severity == diag.Error {
			return res, nil
		}
	}

	w, h := float64(m.Width)*m.TileWidth, float64(m.Height)*m.TileHeight
	sim := SimOptions{Seconds: opt.SimSeconds, Seed: opt.Seed, Speed: opt.Speed * m.TileWidth, Lifetime: opt.Lifetime,
		View: spawn.Rect{Min: spawn.Vec2{X: m.OriginX, Y: m.OriginY}, Max: spawn.Vec2{X: m.OriginX + w, Y: m.OriginY + h}}, Target: spawn.Vec2{X: m.OriginX + w/2, Y: m.OriginY + h/2}}
	if lay.Goal != nil {
		sim.Target = spawn.Vec2{X: lay.Goal.Position[0], Y: lay.Goal.Position[1]}
	}
	so := ScheduleOptions{Preset: p, Enemies: opt.Enemies, Seed: opt.Seed}
	if p.Name != PresetSurvivors {
		waves := Schedule(m, lay, so)
		waves.Curves = nil
		probe := sim
		probe.Seconds = clearHorizon
		run := Simulate(waves, probe)
		so.EndlessAt = clearHorizon
		if run.AllCleared {
			so.EndlessAt = math.Ceil(run.ClearedAt) + p.Pause
		}
		res.EndlessAt = so.EndlessAt
	}
	doc := Schedule(m, lay, so)
	if err := spawn.Validate(doc); err != nil {
		return nil, fmt.Errorf("spawnwaves: the %s schedule does not validate: %w", p.Name, err)
	}
	res.Doc = doc
	res.Sim = Simulate(doc, sim)
	unc := sim
	unc.Uncapped = true
	free := Simulate(doc, unc)
	res.WaveDemand = free.WavePeak
	if free.WavePeak > doc.MaxLive {
		res.Diags = append(res.Diags, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeSpawnOverMaxLive, Stage: diag.StageSweep, Field: "maxLive",
			Message: fmt.Sprintf("with no cap, %d enemies from waves would be alive at once at %gs, more than maxLive %d, so the director holds spawns back and stretches the waves", free.WavePeak, free.WavePeakAt, doc.MaxLive),
			Fix:     fmt.Sprintf("raise -max-live to %d, or lower -count or -ramp", free.WavePeak)})
	}
	for _, e := range lay.Entrances {
		if res.Sim.Used[e.Name] == 0 {
			res.Diags = append(res.Diags, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeSpawnUnusedEntrance, Stage: diag.StageSweep, Field: "points." + e.Name,
				Message: fmt.Sprintf("no enemy came out of entrance %q in the %gs run", e.Name, opt.SimSeconds),
				Fix:     "run longer with -sim-seconds, or add waves with -waves or -count"})
		}
	}
	return res, nil
}

func orDefault(sel, def []string) []string {
	if sel == nil {
		return def
	}
	return sel
}
