package spawnwaves

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/random"
	"github.com/nsgo-dev/nsgo-game/pkg/spawn"
)

// SimStep is the seconds the simulation steps the director by, as a game at 20 updates a second would.
const SimStep = 0.05

// SimOptions set up a simulated run.
type SimOptions struct {
	// Seconds is how long the run lasts.
	Seconds float64
	// Seed seeds the director's random stream, as the game seeds it.
	Seed uint64
	// View is the screen rectangle the director places ring and rectEdge spawns around, and Target the player or base it rings.
	View   spawn.Rect
	Target spawn.Vec2
	// Speed is how fast enemies walk a path, in pixels a second; an enemy on a path dies on reaching its end.
	Speed float64
	// Lifetime is how many seconds an enemy off a path lives.
	Lifetime float64
	// Uncapped lifts maxLive and every curve's live cap, to measure what the waves would put on screen.
	Uncapped bool
}

// WaveStat is what one wave did in a run.
type WaveStat struct {
	Name string `json:"name"`
	// Planned is how many enemies its groups list, Spawns how many the run emitted.
	Planned int `json:"planned"`
	Spawns  int `json:"spawns"`
	// Start and Cleared are run seconds, Cleared absent when the wave had not cleared by the run's end; First and Last are its first and last spawn's.
	Start   *float64 `json:"start,omitempty"`
	Cleared *float64 `json:"cleared,omitempty"`
	First   *float64 `json:"first,omitempty"`
	Last    *float64 `json:"last,omitempty"`
	// PeakLive is the most of the wave's enemies alive at once.
	PeakLive int `json:"peakLive"`
}

// CurveStat is what one curve did in a run.
type CurveStat struct {
	Name   string `json:"name"`
	Spawns int    `json:"spawns"`
}

// Marker is a place the run spawned enemies at, and how many.
type Marker struct {
	Position [2]float64 `json:"position"`
	Count    int        `json:"count"`
}

// SimResult is what a simulated run spawned.
type SimResult struct {
	Seconds float64 `json:"seconds"`
	Spawns  int     `json:"spawns"`
	// PerSecond counts the spawns of each second of the run.
	PerSecond []int       `json:"perSecond"`
	Waves     []WaveStat  `json:"waves"`
	Curves    []CurveStat `json:"curves"`
	// PeakLive is the most enemies alive at once and PeakAt when; WavePeak the most from waves alone and WavePeakAt when.
	PeakLive   int     `json:"peakLive"`
	PeakAt     float64 `json:"peakAt"`
	WavePeak   int     `json:"wavePeak"`
	WavePeakAt float64 `json:"wavePeakAt"`
	// AllCleared says whether every wave cleared, and ClearedAt when the last did.
	AllCleared bool    `json:"allCleared"`
	ClearedAt  float64 `json:"clearedAt,omitempty"`
	// Used counts the spawns at each named point or path.
	Used map[string]int `json:"used"`
	// Markers are the distinct places enemies spawned, most first.
	Markers []Marker `json:"-"`
}

// alive is one live enemy of a run.
type alive struct {
	dies  float64
	wave  int
	enemy string
}

// Simulate steps doc with NSGo Game's spawn.Director for opt.Seconds: every spawn lives until it walks its path's end at opt.Speed or for opt.Lifetime seconds, and the director is told the live counts as they die, so allDead waves clear and the caps refill as a game's would.
func Simulate(doc *spawn.Document, opt SimOptions) *SimResult {
	dir := spawn.NewDirector(doc, random.New(opt.Seed))
	if opt.Uncapped {
		dir.SetMaxLive(math.MaxInt32)
	}
	steps := int(math.Ceil(opt.Seconds/SimStep - 1e-9))
	res := &SimResult{Seconds: opt.Seconds, PerSecond: make([]int, int(math.Ceil(opt.Seconds-1e-9))), Used: map[string]int{}}
	for _, w := range doc.Waves {
		ws := WaveStat{Name: w.Name}
		for _, g := range w.Groups {
			ws.Planned += g.Count
		}
		res.Waves = append(res.Waves, ws)
	}
	for _, c := range doc.Curves {
		res.Curves = append(res.Curves, CurveStat{Name: c.Name})
	}
	var kinds []string
	for _, c := range doc.Curves {
		for k := range c.Budgets {
			if !slices.Contains(kinds, k) {
				kinds = append(kinds, k)
			}
		}
	}
	slices.Sort(kinds)
	markers := map[[2]float64]int{}
	var live []alive
	var buf []spawn.Spawn
	waveLive := make([]int, len(doc.Waves))
	for k := range steps {
		t := float64(k) * SimStep
		// Enemies whose time is up die before the step, and the director hears the counts that are left.
		if n := len(live); n > 0 {
			live = slices.DeleteFunc(live, func(a alive) bool { return a.dies <= t+1e-9 })
			if len(live) != n {
				clear(waveLive)
				byKind := map[string]int{}
				for _, a := range live {
					if a.wave >= 0 {
						waveLive[a.wave]++
					}
					byKind[a.enemy]++
				}
				for wi := range waveLive {
					dir.SetWaveLive(wi, waveLive[wi])
				}
				for _, kind := range kinds {
					dir.SetLiveKind(kind, byKind[kind])
				}
				dir.SetLive(len(live))
			}
		}
		now := float64(k+1) * SimStep
		buf = dir.AppendStep(buf[:0], SimStep, opt.View, opt.Target)
		for _, s := range buf {
			life := opt.Lifetime
			// A spawn on a path walks the waypoints NSGo Game hands it.
			if l := pathLength(s.Path); l > 0 && opt.Speed > 0 {
				life = l / opt.Speed
			}
			live = append(live, alive{dies: now + max(life, SimStep), wave: s.Wave, enemy: s.Enemy})
			res.Spawns++
			res.PerSecond[min(len(res.PerSecond)-1, int(math.Floor(now-1e-9)))]++
			if s.SpawnPoint != "" {
				res.Used[s.SpawnPoint]++
			}
			markers[[2]float64{round3(s.Position.X), round3(s.Position.Y)}]++
			if s.Wave >= 0 {
				ws := &res.Waves[s.Wave]
				ws.Spawns++
				waveLive[s.Wave]++
				if ws.First == nil {
					ws.First = ptr(round3(now))
				}
				ws.Last = ptr(round3(now))
			} else if s.Curve >= 0 {
				res.Curves[s.Curve].Spawns++
			}
		}
		fromWaves := 0
		for wi, n := range waveLive {
			fromWaves += n
			res.Waves[wi].PeakLive = max(res.Waves[wi].PeakLive, n)
		}
		if len(live) > res.PeakLive {
			res.PeakLive, res.PeakAt = len(live), round3(now)
		}
		if fromWaves > res.WavePeak {
			res.WavePeak, res.WavePeakAt = fromWaves, round3(now)
		}
		for wi := range res.Waves {
			ws := &res.Waves[wi]
			if ws.Start == nil && (dir.WaveActive(wi) || dir.WaveCleared(wi)) {
				ws.Start = ptr(round3(now))
			}
			if ws.Cleared == nil && dir.WaveCleared(wi) {
				ws.Cleared = ptr(round3(now))
			}
		}
	}
	res.AllCleared = len(doc.Waves) > 0 && dir.AllWavesCleared()
	if res.AllCleared {
		for _, ws := range res.Waves {
			res.ClearedAt = max(res.ClearedAt, *ws.Cleared)
		}
	}
	for p, n := range markers {
		res.Markers = append(res.Markers, Marker{Position: p, Count: n})
	}
	slices.SortFunc(res.Markers, func(a, b Marker) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		if a.Position[1] != b.Position[1] {
			return cmpFloat(a.Position[1], b.Position[1])
		}
		return cmpFloat(a.Position[0], b.Position[0])
	})
	return res
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func ptr(v float64) *float64 { return &v }

// pathLength is the length of the polyline through pts, 0 for fewer than two.
func pathLength(pts []spawn.Vec2) float64 {
	l := 0.0
	for k := 1; k < len(pts); k++ {
		l += math.Hypot(pts[k].X-pts[k-1].X, pts[k].Y-pts[k-1].Y)
	}
	return l
}
