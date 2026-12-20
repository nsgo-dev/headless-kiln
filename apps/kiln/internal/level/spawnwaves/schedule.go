package spawnwaves

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/random"
	"github.com/nsgo-dev/nsgo-game/pkg/spawn"
)

// Presets.
const (
	PresetTD        = "td"
	PresetSurvivors = "survivors"
	PresetArena     = "arena"
)

// Presets lists the presets in the order kiln help shows them.
var Presets = []string{PresetTD, PresetSurvivors, PresetArena}

// Preset is the starter schedule of one kind of game.
type Preset struct {
	Name string `json:"name"`
	// Waves is how many waves the schedule has, and Count how many enemies its first wave spawns, Ramp the share more each wave after.
	Waves int     `json:"waves"`
	Count int     `json:"count"`
	Ramp  float64 `json:"ramp"`
	// Interval is the first wave's seconds between one group's spawns, shrinking by a twentieth a wave down to MinInterval.
	Interval    float64 `json:"interval"`
	MinInterval float64 `json:"minInterval"`
	// Pause is the seconds before each wave: after the one before it clears for td and arena, between timed waves for survivors.
	Pause   float64 `json:"pause"`
	MaxLive int     `json:"maxLive"`
	// Rates are the endless curves' spawns a second at their keyframes, Times the keyframes' seconds after the curves begin.
	Rates []float64 `json:"rates"`
	Times []float64 `json:"times"`
}

// DefaultPreset returns preset name's defaults.
func DefaultPreset(name string) (Preset, bool) {
	switch name {
	case PresetTD:
		// Waves wait for the last to clear, with a build break, and walk the paths; endless mode follows the last wave.
		return Preset{Name: name, Waves: 10, Count: 8, Ramp: 0.25, Interval: 1, MinInterval: 0.35, Pause: 8, MaxLive: 60,
			Rates: []float64{0.5, 2, 4}, Times: []float64{0, 180, 600}}, true
	case PresetSurvivors:
		// A horde streams in from beyond the screen's edge from the start, and a timed elite wave arrives every Pause seconds.
		return Preset{Name: name, Waves: 10, Count: 4, Ramp: 0.25, Interval: 0.5, MinInterval: 0.2, Pause: 45, MaxLive: 200,
			Rates: []float64{1, 2.5, 5, 8, 12}, Times: []float64{0, 60, 180, 300, 600}}, true
	case PresetArena:
		// Waves pour out of every door at once and wait for the room to be cleared; endless mode follows the last wave.
		return Preset{Name: name, Waves: 8, Count: 6, Ramp: 0.3, Interval: 0.5, MinInterval: 0.2, Pause: 3, MaxLive: 40,
			Rates: []float64{0.4, 1.5, 3}, Times: []float64{0, 180, 600}}, true
	}
	return Preset{}, false
}

// Enemy is an enemy kind and its share of the picks.
type Enemy struct {
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
}

// DefaultEnemies are the enemies when none are given: a common one, a fast one and a heavy one.
const DefaultEnemies = "grunt=3,runner=2,brute=1"

// ParseEnemies reads name[=weight],... in order of appearance, weaker first; a weight defaults to 1.
func ParseEnemies(s string) ([]Enemy, error) {
	var out []Enemy
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, w, hasW := strings.Cut(part, "=")
		name = strings.TrimSpace(name)
		e := Enemy{Name: name, Weight: 1}
		if hasW {
			v, err := strconv.ParseFloat(strings.TrimSpace(w), 64)
			if err != nil || !(v > 0) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("enemy %q: want a weight above 0, got %q", name, w)
			}
			e.Weight = v
		}
		if name == "" {
			return nil, fmt.Errorf("an enemy needs a name, got %q", part)
		}
		if slices.ContainsFunc(out, func(o Enemy) bool { return o.Name == name }) {
			return nil, fmt.Errorf("enemy %q is listed twice", name)
		}
		out = append(out, e)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("list at least one enemy")
	}
	return out, nil
}

// ScheduleOptions are what Schedule writes.
type ScheduleOptions struct {
	Preset  Preset
	Enemies []Enemy
	Seed    uint64
	// EndlessAt is when td and arena's endless curves begin, in run seconds; Generate sets it to when the waves clear.
	EndlessAt float64
}

// Schedule writes lay's starter schedule: every entrance a named point, and for td every reachable entrance's path; waves whose groups share each wave's enemies among the entrances, taking turns with the remainder, and unlock the enemies in order; and endless curves.
func Schedule(m *Map, lay *Layout, opt ScheduleOptions) *spawn.Document {
	p := opt.Preset
	doc := &spawn.Document{Version: spawn.CurrentVersion, MaxLive: p.MaxLive}
	var sources []*spawn.SpawnAt
	for _, e := range lay.Entrances {
		if doc.Points == nil {
			doc.Points = map[string]spawn.Vec2{}
		}
		doc.Points[e.Name] = spawn.Vec2{X: e.Position[0], Y: e.Position[1]}
		if p.Name == PresetTD {
			if !e.Reachable || len(e.Path) == 0 {
				continue
			}
			if doc.Paths == nil {
				doc.Paths = map[string][]spawn.Vec2{}
			}
			for _, w := range e.Path {
				doc.Paths[e.Name] = append(doc.Paths[e.Name], spawn.Vec2{X: w[0], Y: w[1]})
			}
			sources = append(sources, &spawn.SpawnAt{Kind: spawn.ShapePath, Name: e.Name})
			continue
		}
		sources = append(sources, &spawn.SpawnAt{Kind: spawn.ShapePoint, Name: e.Name})
	}
	tile := min(m.TileWidth, m.TileHeight)
	elite := p.Name == PresetSurvivors
	if elite && len(sources) == 0 {
		sources = []*spawn.SpawnAt{{Kind: spawn.ShapeRing, Margin: tile}}
	}
	if len(sources) == 0 {
		return doc
	}
	rng := random.New(opt.Seed)
	n := len(opt.Enemies)
	for i := range p.Waves {
		unlocked := min(n, 1+i*n/max(1, p.Waves))
		count := max(1, int(math.Round(float64(p.Count)*math.Pow(1+p.Ramp, float64(i)))))
		interval := round3(max(p.MinInterval, p.Interval*math.Pow(0.95, float64(i))))
		w := spawn.Wave{Name: "wave-" + strconv.Itoa(i+1)}
		switch p.Name {
		case PresetTD:
			w.Clear, w.At, w.Reward = spawn.ClearAllDead, p.Pause, "gold:"+strconv.Itoa(20+5*i)
			if i == 0 {
				w.At = round3(p.Pause / 2)
			}
		case PresetArena:
			w.Clear, w.At, w.Reward = spawn.ClearAllDead, p.Pause, "score:"+strconv.Itoa(100*(i+1))
		case PresetSurvivors:
			w.Name = "elite-" + strconv.Itoa(i+1)
			w.At, w.Duration, w.Reward = p.Pause*float64(i+1), round3(p.Pause/2), "chest:"+strconv.Itoa(i+1)
		}
		share, extra := count/len(sources), count%len(sources)
		for k := range sources {
			// The remainder goes to the entrances in turn, so every one sees enemies over the waves.
			j := (k + i) % len(sources)
			c := share
			if k < extra {
				c++
			}
			if c == 0 {
				continue
			}
			enemy := opt.Enemies[unlocked-1].Name
			if !elite {
				enemy = pick(rng, opt.Enemies[:unlocked])
			}
			at := *sources[j]
			w.Groups = append(w.Groups, spawn.Group{Enemy: enemy, Count: c, Delay: round3(float64(k) * interval / float64(len(sources))), Interval: interval, SpawnAt: &at})
		}
		doc.Waves = append(doc.Waves, w)
	}
	doc.Curves = curves(p, opt, sources, tile)
	return doc
}

// curves are the endless streams: for survivors one horde beyond the view's edge from the start, unlocking the enemies keyframe by keyframe with a rising live cap and the heaviest enemy budgeted; for td and arena one per entrance from EndlessAt, sharing the rate. A curve per entrance because NSGo Game spawns each curve from one location: https://github.com/nsgo-dev/nsgo-game/issues/4159.
func curves(p Preset, opt ScheduleOptions, sources []*spawn.SpawnAt, tile float64) []spawn.Curve {
	n := len(opt.Enemies)
	mix := func(unlocked int) map[string]float64 {
		m := map[string]float64{}
		for i, e := range opt.Enemies {
			m[e.Name] = 0
			if i < unlocked {
				m[e.Name] = e.Weight
			}
		}
		return m
	}
	var budgets map[string]int
	if n > 1 {
		budgets = map[string]int{opt.Enemies[n-1].Name: max(1, p.MaxLive/8)}
	}
	if p.Name == PresetSurvivors {
		c := spawn.Curve{Name: "horde", Budgets: budgets, SpawnAt: &spawn.SpawnAt{Kind: spawn.ShapeRectEdge, Margin: tile}}
		for k, t := range p.Times {
			unlocked := min(n, 1+k*n/max(1, len(p.Times)-1))
			limit := max(1, p.MaxLive*(k+1)/len(p.Times))
			c.Keyframes = append(c.Keyframes, spawn.Keyframe{At: t, Rate: p.Rates[k], Mix: mix(unlocked), MaxLive: limit})
		}
		return []spawn.Curve{c}
	}
	var out []spawn.Curve
	share := float64(len(sources))
	for _, src := range sources {
		at := *src
		c := spawn.Curve{Name: "endless-" + src.Name, Budgets: budgets, SpawnAt: &at}
		for k, t := range p.Times {
			c.Keyframes = append(c.Keyframes, spawn.Keyframe{At: round3(opt.EndlessAt + t), Rate: round3(p.Rates[k] / share), Mix: mix(n)})
		}
		out = append(out, c)
	}
	return out
}

// pick draws an enemy by weight.
func pick(rng *random.Stream, es []Enemy) string {
	ws := make([]float64, len(es))
	for i, e := range es {
		ws[i] = e.Weight
	}
	return es[rng.WeightedIndex(ws)].Name
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
