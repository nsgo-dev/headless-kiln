package jumpcheck

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/platformer"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// Defaults.
const (
	// DefaultRate is the fixed steps a second the game steps its controller at.
	DefaultRate = 60
	// DefaultBudget is how many controller steps a search simulates at most.
	DefaultBudget = 20_000_000
	// MaxRate bounds Options.Rate.
	MaxRate = 1000
)

// Object names, matched without regard to case against an object's name and type.
var (
	// SpawnTypes mark the player's start.
	SpawnTypes = []string{"player", "spawn", "start", "playerstart", "player_start", "playerspawn"}
	// DefaultExitTypes mark exits, which also count as targets.
	DefaultExitTypes = []string{"exit", "goal", "finish", "stairs"}
	// DefaultTargetTypes mark pickups and other places the player must reach.
	DefaultTargetTypes = []string{"pickup", "coin", "key", "chest", "gem", "collectible", "item"}
)

// Target kinds.
const (
	KindExit   = "exit"
	KindPickup = "pickup"
)

// Options configure Check.
type Options struct {
	// Config is the game's controller config.
	Config platformer.Config
	// Rate is the fixed steps a second the game steps the controller at; zero takes DefaultRate.
	Rate int
	// BodyWidth and BodyHeight are the player's collision box in pixels; zero takes DefaultBody's.
	BodyWidth, BodyHeight float64
	// Start is the start tile; nil takes the first object named as one of SpawnTypes.
	Start *Tile
	// Exits and Targets are tiles to reach besides the level's objects.
	Exits, Targets []Tile
	// ExitTypes and TargetTypes name the objects that are exits and pickups; nil takes the defaults.
	ExitTypes, TargetTypes []string
	// Budget is how many controller steps the search simulates at most; zero takes DefaultBudget.
	Budget int
}

// DefaultBody is the player's box on tiles of tw by th pixels: three quarters of a tile wide and seven eighths tall, so it fits through a one-tile gap.
func DefaultBody(tw, th float64) (w, h float64) {
	return max(1, math.Round(tw*0.75)), max(1, math.Round(th*0.875))
}

// Target is an exit or pickup and whether the player reaches it.
type Target struct {
	Kind string `json:"kind"`
	// Name is the object's name or type, empty for a tile given by coordinates.
	Name    string `json:"name,omitempty"`
	Tile    Tile   `json:"tile"`
	Reached bool   `json:"reached"`
}

// Region is a set of tiles the player stands or clings on, as a trap or softlock reports it.
type Region struct {
	// Tiles are the region's tiles, row by row from the top.
	Tiles []Tile `json:"tiles"`
	Min   Tile   `json:"min"`
	Max   Tile   `json:"max"`
}

// Result is what Check found.
type Result struct {
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	TileWidth  float64 `json:"tileWidth"`
	TileHeight float64 `json:"tileHeight"`
	Rate       int     `json:"rate"`
	// Body is the player's box in pixels.
	Body [2]float64 `json:"body"`
	// Start is the tile the player starts in, and Landing where the player first stands, after falling from the start.
	Start   Tile  `json:"start"`
	Landing *Tile `json:"landing,omitempty"`
	// Ground and Wall count the places the search reached: tiles to stand on, and walls to cling to for a wall jump.
	Ground int `json:"ground"`
	Wall   int `json:"wall"`
	// Moves counts the simulated moves between places, and Steps the controller steps simulated within Budget.
	Moves     int  `json:"moves"`
	Steps     int  `json:"steps"`
	Budget    int  `json:"budget"`
	Exhausted bool `json:"exhausted,omitempty"`
	// Reachable counts the tiles the player's box touches alive on some move.
	Reachable int               `json:"reachableTiles"`
	Targets   []Target          `json:"targets"`
	Traps     []Region          `json:"traps"`
	Softlocks []Region          `json:"softlocks"`
	Arcs      int               `json:"arcs"`
	Diags     []diag.Diagnostic `json:"-"`

	reach []bool
	arcs  [][][2]float32
	trap  []bool
	soft  []bool
}

// Check finds what of lv the player reaches from the start with opt's controller, and returns the result with its diagnostics.
func Check(lv *Level, opt Options) (*Result, error) {
	if opt.Rate == 0 {
		opt.Rate = DefaultRate
	}
	if opt.Rate < 1 || opt.Rate > MaxRate {
		return nil, fmt.Errorf("rate %d: want 1 to %d steps a second", opt.Rate, MaxRate)
	}
	if opt.Budget == 0 {
		opt.Budget = DefaultBudget
	}
	if opt.Budget < 0 {
		return nil, fmt.Errorf("budget %d: want a positive number of steps", opt.Budget)
	}
	if opt.BodyWidth == 0 && opt.BodyHeight == 0 {
		opt.BodyWidth, opt.BodyHeight = DefaultBody(lv.TileWidth, lv.TileHeight)
	}
	if !(opt.BodyWidth > 0 && opt.BodyHeight > 0) || opt.BodyWidth > float64(lv.Width)*lv.TileWidth || opt.BodyHeight > float64(lv.Height)*lv.TileHeight {
		return nil, fmt.Errorf("a %gx%g player: want a positive size that fits the level", opt.BodyWidth, opt.BodyHeight)
	}
	if lv.Count(Solid)+lv.Count(OneWay) == 0 {
		return nil, errors.New("the level has no solid or one-way tiles to stand on: give its tiles a solid property, or name them with -solid")
	}
	start, err := findStart(lv, opt.Start)
	if err != nil {
		return nil, err
	}
	targets, err := findTargets(lv, opt)
	if err != nil {
		return nil, err
	}
	r, err := newRunner(lv, opt.Config, opt.Rate)
	if err != nil {
		return nil, err
	}
	res := &Result{
		Width: lv.Width, Height: lv.Height, TileWidth: lv.TileWidth, TileHeight: lv.TileHeight, Rate: opt.Rate,
		Body: [2]float64{opt.BodyWidth, opt.BodyHeight}, Start: start, Budget: opt.Budget,
		Targets: targets, Traps: []Region{}, Softlocks: []Region{},
	}
	s := newSearch(lv, opt, r, res)
	s.run(start)
	s.finish()
	return res, nil
}

// findStart is opt's start, else the first spawn object's tile.
func findStart(lv *Level, opt *Tile) (Tile, error) {
	if opt != nil {
		if opt.X < 0 || opt.Y < 0 || opt.X >= lv.Width || opt.Y >= lv.Height {
			return Tile{}, fmt.Errorf("start %s lies outside the %dx%d level", opt, lv.Width, lv.Height)
		}
		return *opt, nil
	}
	for _, o := range lv.Objects {
		if isType(o, SpawnTypes) {
			t := lv.TileOf(o.X, o.Y)
			if t.X < 0 || t.Y < 0 || t.X >= lv.Width || t.Y >= lv.Height {
				return Tile{}, fmt.Errorf("the %s object at %g,%g lies outside the level", objectName(o), o.X, o.Y)
			}
			return t, nil
		}
	}
	return Tile{}, fmt.Errorf("the level has no %s object to start from: give -start x,y", strings.Join(SpawnTypes[:3], ", "))
}

func isType(o Object, types []string) bool {
	return matches(types, []string{o.Name, o.Type})
}

func objectName(o Object) string {
	return cmp.Or(o.Name, o.Type)
}

// findTargets lists the exits, then the pickups: the level's objects in order, then the tiles opt gives.
func findTargets(lv *Level, opt Options) ([]Target, error) {
	exitTypes, targetTypes := orDefault(opt.ExitTypes, DefaultExitTypes), orDefault(opt.TargetTypes, DefaultTargetTypes)
	var exits, pickups []Target
	for _, o := range lv.Objects {
		kind := ""
		switch {
		case isType(o, exitTypes):
			kind = KindExit
		case isType(o, targetTypes):
			kind = KindPickup
		default:
			continue
		}
		t := lv.TileOf(o.X, o.Y)
		if t.X < 0 || t.Y < 0 || t.X >= lv.Width || t.Y >= lv.Height {
			continue
		}
		tg := Target{Kind: kind, Name: objectName(o), Tile: t}
		if kind == KindExit {
			exits = append(exits, tg)
		} else {
			pickups = append(pickups, tg)
		}
	}
	for _, list := range []struct {
		kind  string
		tiles []Tile
		out   *[]Target
	}{{KindExit, opt.Exits, &exits}, {KindPickup, opt.Targets, &pickups}} {
		for _, t := range list.tiles {
			if t.X < 0 || t.Y < 0 || t.X >= lv.Width || t.Y >= lv.Height {
				return nil, fmt.Errorf("%s %s lies outside the %dx%d level", list.kind, t, lv.Width, lv.Height)
			}
			*list.out = append(*list.out, Target{Kind: list.kind, Tile: t})
		}
	}
	return append(append([]Target{}, exits...), pickups...), nil
}

// Diagnostic codes jumpcheck reports.
const (
	codeUnreachable = diag.CodeJumpUnreachable
	codeTrap        = diag.CodeJumpTrap
	codeSoftlock    = diag.CodeJumpSoftlock
	codeStart       = diag.CodeJumpStartInvalid
	codeBudget      = diag.CodeJumpBudget
)

// finish sorts out the regions and writes the diagnostics.
func (s *search) finish() {
	res := s.res
	res.Ground, res.Wall = 0, 0
	for _, n := range s.nodes {
		if n.kind == groundNode {
			res.Ground++
		} else {
			res.Wall++
		}
	}
	res.Steps = s.steps
	res.Exhausted = s.exhausted
	res.reach = s.reach
	for _, v := range s.reach {
		if v {
			res.Reachable++
		}
	}
	for i := range res.Targets {
		res.Targets[i].Reached = s.reached[i]
	}
	res.arcs = s.arcs
	for _, a := range s.arcs {
		if len(a) > 1 {
			res.Arcs++
		}
	}
	res.trap = make([]bool, s.lv.Width*s.lv.Height)
	res.soft = make([]bool, s.lv.Width*s.lv.Height)
	file := s.lv.File
	defer func() { diag.Sort(res.Diags) }()
	add := func(d diag.Diagnostic) {
		d.Stage, d.File = diag.StageInspect, file
		res.Diags = append(res.Diags, d)
	}
	if s.startErr != "" {
		add(diag.Diagnostic{Severity: diag.Error, Code: codeStart, Field: tileField(res.Start), Message: s.startErr,
			Fix: "move the spawn to an open tile above ground, or give -start an open tile"})
		return
	}
	if s.exhausted {
		add(diag.Diagnostic{Severity: diag.Warning, Code: codeBudget,
			Message: fmt.Sprintf("the search stopped after %d simulated steps with %d places left to explore, so what it did not reach may still be reachable; traps and softlocks are not reported", s.steps, len(s.queue)-s.head),
			Fix:     "raise -budget"})
	}
	startTile := res.Start
	if s.startNode >= 0 {
		t := s.nodes[s.startNode].tile()
		res.Landing = &t
	}
	for _, t := range res.Targets {
		if t.Reached {
			continue
		}
		sev, how := diag.Error, "no simulated move reaches it"
		if s.exhausted {
			sev, how = diag.Warning, "no move simulated within -budget reaches it"
		}
		name := t.Kind
		if t.Name != "" {
			name = fmt.Sprintf("%s %q", t.Kind, t.Name)
		}
		add(diag.Diagnostic{Severity: sev, Code: codeUnreachable, Field: tileField(t.Tile), Object: t.Name,
			Message: fmt.Sprintf("%s at tile %s cannot be reached from the start at tile %s: %s", name, t.Tile, startTile, how),
			Fix:     "lower the ledge or narrow the gap before it, add a platform on the way, or check the controller config the game uses"})
	}
	if s.exhausted || s.startNode < 0 {
		return
	}
	exits := 0
	for _, t := range res.Targets {
		if t.Kind == KindExit {
			exits++
		}
	}
	traps, softlocks := s.regions()
	for _, members := range traps {
		reg := s.region(members, res.trap)
		res.Traps = append(res.Traps, reg)
		sev, what := diag.Warning, "back toward the start"
		if exits > 0 {
			sev, what = diag.Error, "back toward the start or on to an exit"
		}
		add(diag.Diagnostic{Severity: sev, Code: codeTrap, Field: tileField(reg.Tiles[0]),
			Message: fmt.Sprintf("a one-way trap of %s from tile %s to %s: the player can get in from the start but no move leads out %s", plural(len(reg.Tiles), "tile"), reg.Min, reg.Max, what),
			Fix:     "add a way out within jump height, such as a ledge or a platform, or make the way in a hazard so the player respawns"})
	}
	for _, members := range softlocks {
		reg := s.region(members, res.soft)
		res.Softlocks = append(res.Softlocks, reg)
		add(diag.Diagnostic{Severity: diag.Error, Code: codeSoftlock, Field: tileField(reg.Tiles[0]),
			Message: fmt.Sprintf("a softlock of %s from tile %s to %s: the player can get there from the start, but no path from it reaches an exit", plural(len(reg.Tiles), "tile"), reg.Min, reg.Max),
			Fix:     "connect the region to an exit, or make the way in a hazard so the player respawns"})
	}
}

func tileField(t Tile) string { return "tiles[" + t.String() + "]" }

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// region describes nodes as their tiles, marking them in mark.
func (s *search) region(members []int, mark []bool) Region {
	seen := map[Tile]bool{}
	var reg Region
	for _, id := range members {
		t := s.nodes[id].tile()
		if seen[t] {
			continue
		}
		seen[t] = true
		reg.Tiles = append(reg.Tiles, t)
		mark[t.Y*s.lv.Width+t.X] = true
	}
	slices.SortFunc(reg.Tiles, func(a, b Tile) int { return cmp.Or(cmp.Compare(a.Y, b.Y), cmp.Compare(a.X, b.X)) })
	reg.Min, reg.Max = reg.Tiles[0], reg.Tiles[0]
	for _, t := range reg.Tiles {
		reg.Min = Tile{min(reg.Min.X, t.X), min(reg.Min.Y, t.Y)}
		reg.Max = Tile{max(reg.Max.X, t.X), max(reg.Max.Y, t.Y)}
	}
	return reg
}

// regions returns the traps, the closed groups of places other than the start's that the player can enter and never leave and that touch no exit, and, when the player reaches an exit, the softlocks: the other connected groups of places with no path to an exit. Each is a list of node ids in discovery order, the lists ordered by their first node.
func (s *search) regions() (traps, softlocks [][]int) {
	n := len(s.nodes)
	comp := s.scc()
	nc := 0
	for _, c := range comp {
		nc = max(nc, c+1)
	}
	leaves := make([]bool, nc)
	exit := make([]bool, nc)
	for u := range n {
		if s.exitAt[u] {
			exit[comp[u]] = true
		}
		for _, v := range s.out[u] {
			if comp[v] != comp[u] {
				leaves[comp[u]] = true
			}
		}
	}
	startComp := comp[s.startNode]
	inTrap := make([]bool, n)
	byComp := map[int][]int{}
	var order []int
	for u := range n {
		c := comp[u]
		if c == startComp || leaves[c] || exit[c] {
			continue
		}
		if _, ok := byComp[c]; !ok {
			order = append(order, c)
		}
		byComp[c] = append(byComp[c], u)
		inTrap[u] = true
	}
	for _, c := range order {
		traps = append(traps, byComp[c])
	}
	// Softlocks: with an exit reached, the places with no path to one, outside the traps, grouped by the moves between them. Without an exit reached every place is stuck, which the unreachable exits already say.
	canExit := make([]bool, n)
	var stack []int
	for u := range n {
		if s.exitAt[u] {
			canExit[u] = true
			stack = append(stack, u)
		}
	}
	if len(stack) == 0 {
		return traps, nil
	}
	for len(stack) > 0 {
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, u := range s.in[v] {
			if !canExit[u] {
				canExit[u] = true
				stack = append(stack, u)
			}
		}
	}
	done := make([]bool, n)
	for u := range n {
		if canExit[u] || inTrap[u] || done[u] {
			continue
		}
		var group []int
		stack = append(stack[:0], u)
		done[u] = true
		for len(stack) > 0 {
			v := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			group = append(group, v)
			for _, list := range [][]int{s.out[v], s.in[v]} {
				for _, w := range list {
					if !canExit[w] && !inTrap[w] && !done[w] {
						done[w] = true
						stack = append(stack, w)
					}
				}
			}
		}
		slices.Sort(group)
		softlocks = append(softlocks, group)
	}
	return traps, softlocks
}

// scc numbers the strongly connected components of the move graph with Tarjan's algorithm.
func (s *search) scc() []int {
	n := len(s.nodes)
	index := make([]int, n)
	low := make([]int, n)
	onStack := make([]bool, n)
	comp := make([]int, n)
	for i := range index {
		index[i] = -1
	}
	var stack []int
	next, nc := 0, 0
	var visit func(u int)
	visit = func(u int) {
		index[u], low[u] = next, next
		next++
		stack = append(stack, u)
		onStack[u] = true
		for _, v := range s.out[u] {
			if index[v] < 0 {
				visit(v)
				low[u] = min(low[u], low[v])
			} else if onStack[v] {
				low[u] = min(low[u], index[v])
			}
		}
		if low[u] == index[u] {
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				comp[w] = nc
				if w == u {
					break
				}
			}
			nc++
		}
	}
	for u := range n {
		if index[u] < 0 {
			visit(u)
		}
	}
	return comp
}
