package jumpcheck

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/physics"
	"github.com/nsgo-dev/nsgo-game/pkg/platformer"
	"github.com/nsgo-dev/nsgo/core"
)

// The search is a breadth-first search over places: a tile to stand on, or a wall to cling to beside a tile when the controller wall jumps. Each place starts the player from rest in a set position on it with the controller's timers clear and every air jump and dash left, as landing or touching a wall gives them back in platformer.Controller, so a place needs no more state than its tile. From a place it simulates the moves a player makes with the controller stepped as the game steps it: walking a tile, standing and running jumps at each tile along a run-up, jumps off the edge and within coyote time after it, walking off, dropping through a one-way platform with the controller's drop input and dashing in each direction it dashes, each jump held for a short hop, a third, two thirds or all of its rise, with the stick held forward, let go or pulled back after the top; while airborne a move held to the top with the stick forward branches into air jumps and dashes at the top of its arc and once on the way down, unless a nearly identical airborne state branched before. A move ends where the player lands, which is a new place, or dies. Every tile the player's box touches alive is reachable.

type nodeKind uint8

const (
	groundNode nodeKind = iota
	wallNode
)

// node is a place: a ground tile the player stands in, or the tile beside a wall on side -1 (left) or 1 (right).
type node struct {
	kind     nodeKind
	col, row int
	side     int
}

func (n node) tile() Tile { return Tile{n.col, n.row} }

// air is how a jump steers in the air: on holds the stick in the jump's direction, off lets it go, and back pulls it the other way once the jump tops out.
type air uint8

const (
	airOn air = iota
	airOff
	airBack
)

// plan is how one move is played out from a state.
type plan struct {
	dir int
	air air
	// hold is how many more steps the jump button stays down, or -1 for as long as the player rises.
	hold int
	// drop holds down on the move's first step, with a jump press when the controller drops on down and jump, to drop through the one-way platform the player stands on.
	drop bool
	// branch lets the move branch into air jumps and dashes, and depth counts the air moves it already took.
	branch bool
	depth  int
}

type search struct {
	lv  *Level
	cfg platformer.Config
	r   *runner
	res *Result

	tw, th, bw, bh float32
	apex           int   // steps a ground jump rises for
	holds          []int // jump hold lengths
	coyote         int   // steps after leaving the ground a ground jump is still allowed
	runCap         int   // longest run-up
	flightCap      int   // longest flight
	maxDepth       int
	budget, steps  int
	exhausted      bool

	nodes     []node
	index     map[node]int
	queue     []int
	head      int
	out, in   [][]int
	edges     map[[2]int]bool
	exitAt    []bool
	arcs      [][][2]float32
	startNode int
	startErr  string
	lastLand  int

	// cur is the place the moves being simulated start from, -1 while falling from the start.
	cur     int
	reach   []bool
	targets map[int][]int // cell index to the targets in it
	reached []bool
	exitIdx []bool // which targets are exits
	seen    map[flightKey]bool
}

// flightKey is an airborne state rounded to 2 pixels and 8 pixels a second, so branching from nearly the same state twice is skipped.
type flightKey struct {
	x, y, vx, vy int32
	jumps        int
	dashed       bool
}

func newSearch(lv *Level, opt Options, r *runner, res *Result) *search {
	cfg := opt.Config
	s := &search{
		lv: lv, cfg: cfg, r: r, res: res,
		tw: float32(lv.TileWidth), th: float32(lv.TileHeight), bw: float32(opt.BodyWidth), bh: float32(opt.BodyHeight),
		budget: opt.Budget, index: map[node]int{}, edges: map[[2]int]bool{}, startNode: -1, cur: -1,
		reach: make([]bool, lv.Width*lv.Height), targets: map[int][]int{}, reached: make([]bool, len(res.Targets)),
		exitIdx: make([]bool, len(res.Targets)), seen: map[flightKey]bool{},
	}
	for i, t := range res.Targets {
		c := t.Tile.Y*lv.Width + t.Tile.X
		s.targets[c] = append(s.targets[c], i)
		s.exitIdx[i] = t.Kind == KindExit
	}
	rate := float64(opt.Rate)
	s.apex = 1
	if cfg.Gravity > 0 {
		s.apex = max(1, int(math.Ceil(float64(cfg.JumpSpeed)/float64(cfg.Gravity)*rate)))
	}
	for _, h := range []int{0, s.apex / 3, 2 * s.apex / 3, -1} {
		if !slices.Contains(s.holds, h) {
			s.holds = append(s.holds, h)
		}
	}
	s.coyote = windowSteps(cfg.CoyoteTime, r.dt)
	s.runCap = 3 * opt.Rate
	s.flightCap = 8 * opt.Rate
	s.maxDepth = cfg.AirJumps + 1
	if cfg.DashSpeed > 0 && cfg.DashTime > 0 {
		s.maxDepth++
	}
	return s
}

// tick takes one step from the budget, reporting false once it is spent.
func (s *search) tick() bool {
	if s.steps >= s.budget {
		s.exhausted = true
		return false
	}
	s.steps++
	return true
}

func (s *search) step(in platformer.Input) (platformer.StepResult, bool) {
	if !s.tick() {
		return platformer.StepResult{}, false
	}
	return s.r.step(in), true
}

// run searches from the start tile: the player falls from rest there to its first place, then every place is expanded in the order it was found.
func (s *search) run(start Tile) {
	x := (float32(start.X)+0.5)*s.tw - s.bw/2
	y := float32(start.Y+1)*s.th - s.bh
	if s.overlaps(x, y, Solid) || s.overlaps(x, y, Hazard) {
		s.startErr = fmt.Sprintf("the player's %gx%g box at the start tile %s overlaps a solid or hazard tile", s.bw, s.bh, start)
		return
	}
	st := s.rest(x, y)
	st.grounded = s.supported(x, y)
	if st.grounded {
		st.normal = core.Point{Y: -1}
	}
	s.cur, s.lastLand = -1, -1
	s.fly(st, plan{}, nil)
	if s.exhausted {
		return
	}
	if s.lastLand < 0 {
		s.startErr = fmt.Sprintf("the player falls from the start tile %s to a hazard or out of the level, never landing", start)
		return
	}
	s.startNode = s.lastLand
	for s.head < len(s.queue) && !s.exhausted {
		s.cur = s.queue[s.head]
		s.head++
		n := s.nodes[s.cur]
		if n.kind == groundNode {
			s.expandGround(n)
		} else {
			s.expandWall(n)
		}
	}
}

// rest is the player at rest with its box at (x, y) and a fresh controller.
func (s *search) rest(x, y float32) state {
	return state{body: physics.Body{Shape: physics.BoxShape(physics.Box{X: x, Y: y, W: s.bw, H: s.bh})}, snap: s.r.fresh}
}

// groundState is the player standing in the middle of tile (col, row), or false when it does not fit there or nothing holds it up.
func (s *search) groundState(col, row int) (state, bool) {
	x := (float32(col)+0.5)*s.tw - s.bw/2
	y := float32(row+1)*s.th - s.bh
	c := s.lv.At(col, row+1)
	if row < 0 || row+1 >= s.lv.Height || (c != Solid && c != OneWay) || s.overlaps(x, y, Solid) || s.overlaps(x, y, Hazard) {
		return state{}, false
	}
	st := s.rest(x, y)
	st.grounded, st.normal = true, core.Point{Y: -1}
	st.body.Grounded = true
	return st, true
}

// wallState is the player at rest against the wall on side of tile (col, row), its box's middle at the tile's, or false when it does not fit, there is no wall, or the tile has ground under it.
func (s *search) wallState(col, row, side int) (state, bool) {
	if row < 0 || row >= s.lv.Height || col < 0 || col >= s.lv.Width {
		return state{}, false
	}
	if s.lv.At(col+side, row) != Solid && (col+side >= 0 && col+side < s.lv.Width) {
		return state{}, false
	}
	if c := s.lv.At(col, row+1); c == Solid || c == OneWay {
		return state{}, false
	}
	x := float32(col) * s.tw
	if side > 0 {
		x = float32(col+1)*s.tw - s.bw
	}
	y := (float32(row)+0.5)*s.th - s.bh/2
	if s.overlaps(x, y, Solid) || s.overlaps(x, y, Hazard) {
		return state{}, false
	}
	st := s.rest(x, y)
	st.body.OnLeftWall, st.body.OnRightWall = side < 0, side > 0
	return st, true
}

const eps = 1e-3

// cells calls f with the tiles a box at (x, y) overlaps, inside the level.
func (s *search) cells(x, y float32, f func(c, r int) bool) {
	c0 := int(math.Floor(float64((x + eps) / s.tw)))
	c1 := int(math.Floor(float64((x + s.bw - eps) / s.tw)))
	r0 := int(math.Floor(float64((y + eps) / s.th)))
	r1 := int(math.Floor(float64((y + s.bh - eps) / s.th)))
	for r := max(0, r0); r <= min(s.lv.Height-1, r1); r++ {
		for c := max(0, c0); c <= min(s.lv.Width-1, c1); c++ {
			if !f(c, r) {
				return
			}
		}
	}
}

// overlaps reports whether a box at (x, y) overlaps a tile of kind k.
func (s *search) overlaps(x, y float32, k Cell) bool {
	hit := false
	s.cells(x, y, func(c, r int) bool {
		hit = s.lv.At(c, r) == k
		return !hit
	})
	return hit
}

// supported reports whether a box at (x, y) stands on a solid or one-way tile.
func (s *search) supported(x, y float32) bool {
	bottom := y + s.bh
	row := int(math.Round(float64(bottom / s.th)))
	if math.Abs(float64(bottom-float32(row)*s.th)) > 0.01 {
		return false
	}
	c0 := int(math.Floor(float64((x + eps) / s.tw)))
	c1 := int(math.Floor(float64((x + s.bw - eps) / s.tw)))
	for c := c0; c <= c1; c++ {
		if k := s.lv.At(c, row); k == Solid || k == OneWay {
			return true
		}
	}
	return false
}

// alive marks what the box touches after a step and reports whether the player lives: it dies on a hazard and once it has fallen out of the level.
func (s *search) alive() bool {
	b := s.r.box()
	if b.Y > float32(s.lv.Height)*s.th || s.overlaps(b.X, b.Y, Hazard) {
		return false
	}
	s.cells(b.X, b.Y, func(c, r int) bool {
		i := r*s.lv.Width + c
		s.reach[i] = true
		for _, t := range s.targets[i] {
			s.reached[t] = true
			if s.exitIdx[t] && s.cur >= 0 {
				s.exitAt[s.cur] = true
			}
		}
		return true
	})
	return true
}

// visit records a move from the current place to place n, found along path.
func (s *search) visit(n node, path [][2]float32) {
	id, ok := s.index[n]
	if !ok {
		id = len(s.nodes)
		s.index[n] = id
		s.nodes = append(s.nodes, n)
		s.queue = append(s.queue, id)
		s.out = append(s.out, nil)
		s.in = append(s.in, nil)
		s.exitAt = append(s.exitAt, false)
		s.arcs = append(s.arcs, slices.Clone(path))
	}
	if n.kind == groundNode {
		s.lastLand = id
	}
	if s.cur < 0 || s.edges[[2]int{s.cur, id}] {
		return
	}
	s.edges[[2]int{s.cur, id}] = true
	s.res.Moves++
	s.out[s.cur] = append(s.out[s.cur], id)
	s.in[id] = append(s.in[id], s.cur)
}

// land records the place the player stands on now: of the tiles under its box that hold it up, the one nearest its middle where it fits.
func (s *search) land(path [][2]float32) {
	b := s.r.box()
	row := int(math.Round(float64((b.Y+b.H)/s.th))) - 1
	mid := (b.X + b.W/2) / s.tw
	c0 := int(math.Floor(float64((b.X + eps) / s.tw)))
	c1 := int(math.Floor(float64((b.X + b.W - eps) / s.tw)))
	cols := make([]int, 0, c1-c0+1)
	for c := c0; c <= c1; c++ {
		cols = append(cols, c)
	}
	slices.SortStableFunc(cols, func(a, b int) int {
		da, db := math.Abs(float64(float32(a)+0.5-mid)), math.Abs(float64(float32(b)+0.5-mid))
		switch {
		case da < db:
			return -1
		case da > db:
			return 1
		}
		return 0
	})
	for _, c := range cols {
		if _, ok := s.groundState(c, row); ok {
			s.visit(node{kind: groundNode, col: c, row: row}, path)
			return
		}
	}
}

// touchWall records the wall the airborne player touches as a place, when the controller wall jumps.
func (s *search) touchWall(path [][2]float32) {
	if s.cfg.WallJumpSpeedY <= 0 || s.cur < 0 {
		return
	}
	b := &s.r.body
	side := 0
	switch {
	case b.OnLeftWall:
		side = -1
	case b.OnRightWall:
		side = 1
	default:
		return
	}
	box := b.Shape.Box
	col := int(math.Floor(float64((box.X + box.W/2) / s.tw)))
	row := int(math.Floor(float64((box.Y + box.H/2) / s.th)))
	n := node{kind: wallNode, col: col, row: row, side: side}
	if _, ok := s.index[n]; !ok {
		if _, ok := s.wallState(col, row, side); !ok {
			return
		}
	}
	s.visit(n, path)
}

func (s *search) center() [2]float32 {
	b := s.r.box()
	return [2]float32{b.X + b.W/2, b.Y + b.H/2}
}

// fly plays a move out from st until the player lands, dies or runs out of time, recording each wall it touches on the way and branching into air jumps and dashes when p allows.
func (s *search) fly(st state, p plan, path [][2]float32) {
	s.r.load(&st)
	path = slices.Clip(path)
	airborne := !st.grounded
	apexAt := -1
	events := 0
	for i := 0; i < s.flightCap; i++ {
		b := &s.r.body
		vy := b.VY
		move := float32(p.dir)
		switch {
		case p.air == airOff:
			move = 0
		case p.air == airBack && vy >= 0:
			move = -move
		}
		held := p.hold > 0 || (p.hold < 0 && vy < 0)
		if p.hold > 0 {
			p.hold--
		}
		in := platformer.Input{Move: move, JumpHeld: held}
		if p.drop {
			in.MoveY, in.JumpPressed = 1, s.cfg.DropThrough == platformer.DropDownJump
			p.drop = false
		}
		res, ok := s.step(in)
		if !ok || !s.alive() {
			return
		}
		path = append(path, s.center())
		if s.r.cb.Grounded {
			if airborne || (i >= 2 && !res.Dashing) {
				s.land(path)
				return
			}
			continue
		}
		airborne = true
		s.touchWall(path)
		if !p.branch || p.depth >= s.maxDepth {
			continue
		}
		if apexAt < 0 && b.VY >= 0 {
			apexAt = i
		}
		if apexAt >= 0 && events < 2 && (i-apexAt)%max(1, s.apex/2) == 0 {
			events++
			saved := s.r.save()
			s.airMoves(saved, p, path)
			if s.exhausted {
				return
			}
			s.r.load(&saved)
		}
	}
}

// airMoves branches an airborne state into the air jumps and dashes the controller still allows.
func (s *search) airMoves(st state, p plan, path [][2]float32) {
	path = slices.Clip(path)
	b := st.body.Shape.Box
	k := flightKey{x: int32(math.Round(float64(b.X) / 2)), y: int32(math.Round(float64(b.Y) / 2)), vx: int32(math.Round(float64(st.body.VX) / 8)), vy: int32(math.Round(float64(st.body.VY) / 8)), jumps: st.snap.AirJumpsLeft, dashed: st.snap.AirDashed}
	if s.seen[k] {
		return
	}
	s.seen[k] = true
	dirs := []int{p.dir, -p.dir}
	if p.dir == 0 {
		dirs = []int{-1, 1}
	}
	if st.snap.AirJumpsLeft > 0 {
		for _, sub := range []plan{{dir: dirs[0], air: airOn}, {dir: dirs[1], air: airOn}} {
			s.r.load(&st)
			res, ok := s.step(platformer.Input{Move: float32(sub.dir), JumpPressed: true, JumpHeld: true})
			if !ok {
				return
			}
			if res.Jump == platformer.JumpNone || !s.alive() {
				continue
			}
			sub.hold, sub.branch, sub.depth = -1, true, p.depth+1
			s.fly(s.r.save(), sub, append(path, s.center()))
		}
	}
	if s.cfg.DashSpeed > 0 && s.cfg.DashTime > 0 && !st.snap.AirDashed && !st.snap.Dash.On && !st.snap.DashCooldown.On {
		for _, d := range s.dashes(false) {
			s.r.load(&st)
			res, ok := s.step(platformer.Input{Move: float32(d[0]), MoveY: float32(d[1]), DashPressed: true})
			if !ok {
				return
			}
			if !res.DashStarted || !s.alive() {
				continue
			}
			s.fly(s.r.save(), plan{dir: d[0], branch: true, depth: p.depth + 1}, append(path, s.center()))
		}
	}
}

// dashes lists the directions the controller dashes in, as stick positions: left and right, with Config.DashDirections up and down too, and the diagonals. A dash from the ground leaves out those pointing down.
func (s *search) dashes(ground bool) [][2]int {
	out := [][2]int{{-1, 0}, {1, 0}}
	switch s.cfg.DashDirections {
	case platformer.DashFour:
		out = append(out, [2]int{0, -1}, [2]int{0, 1})
	case platformer.DashEight:
		out = append(out, [2]int{0, -1}, [2]int{0, 1}, [2]int{-1, -1}, [2]int{1, -1}, [2]int{-1, 1}, [2]int{1, 1})
	}
	if ground {
		out = slices.DeleteFunc(out, func(d [2]int) bool { return d[1] > 0 })
	}
	return out
}

// jumps tries ground or wall jumps from st toward dir: every hold and steering when full, else only the longest, stick forward.
func (s *search) jumps(st state, dir int, full bool, kind platformer.JumpKind, path [][2]float32) {
	path = slices.Clip(path)
	holds, airs := s.holds, []air{airOn, airOff, airBack}
	if !full {
		holds, airs = []int{-1}, []air{airOn}
	}
	for _, h := range holds {
		for _, a := range airs {
			s.r.load(&st)
			res, ok := s.step(platformer.Input{Move: float32(dir), JumpPressed: true, JumpHeld: h != 0})
			if !ok {
				return
			}
			if res.Jump != kind {
				return
			}
			if !s.alive() {
				continue
			}
			hold := h
			if hold > 0 {
				hold--
			}
			s.fly(s.r.save(), plan{dir: dir, air: a, hold: hold, branch: h < 0 && a == airOn}, append(path, s.center()))
			if s.exhausted {
				return
			}
		}
	}
}

// expandGround simulates every move from a tile the player stands on.
func (s *search) expandGround(n node) {
	st, ok := s.groundState(n.col, n.row)
	if !ok {
		return
	}
	for _, d := range []int{-1, 1} {
		s.runUp(st, n, d)
		if s.exhausted {
			return
		}
	}
	if s.lv.At(n.col, n.row+1) == OneWay && s.cfg.DropThrough != platformer.DropNone {
		for _, d := range []int{0, -1, 1} {
			s.fly(st, plan{dir: d, drop: true, branch: true}, nil)
		}
	}
	if s.cfg.DashSpeed > 0 && s.cfg.DashTime > 0 {
		for _, d := range s.dashes(true) {
			s.r.load(&st)
			res, ok := s.step(platformer.Input{Move: float32(d[0]), MoveY: float32(d[1]), DashPressed: true})
			if !ok {
				return
			}
			if res.DashStarted && s.alive() {
				s.fly(s.r.save(), plan{dir: d[0], branch: true}, [][2]float32{s.center()})
			}
		}
	}
}

// runUp runs from st toward dir: it jumps standing, at each tile it crosses and at a wall, walks to the next tile, and where the ground ends jumps off the edge, within coyote time and walks off. It stops two tiles on once at full speed.
func (s *search) runUp(st state, n node, dir int) {
	s.jumps(st, dir, true, platformer.JumpGround, nil)
	if s.exhausted {
		return
	}
	s.r.load(&st)
	col, crossed := n.col, 0
	path := [][2]float32{s.center()}
	for i := 0; i < s.runCap; i++ {
		prev := s.r.save()
		res, ok := s.step(platformer.Input{Move: float32(dir)})
		if !ok || !s.alive() {
			return
		}
		path = append(path, s.center())
		if !s.r.cb.Grounded {
			s.offEdge(prev, s.r.save(), dir, path)
			return
		}
		b := s.r.box()
		if c := int(math.Floor(float64((b.X + b.W/2) / s.tw))); c != col {
			col = c
			crossed++
			here := s.r.save()
			if crossed == 1 {
				s.land(path)
			}
			s.jumps(here, dir, true, platformer.JumpGround, path)
			if s.exhausted {
				return
			}
			s.r.load(&here)
		}
		if (dir < 0 && res.Move.OnLeftWall) || (dir > 0 && res.Move.OnRightWall) {
			return
		}
		if crossed >= 2 && float32(math.Abs(float64(s.r.body.VX))) >= s.cfg.RunSpeed*0.999 {
			return
		}
	}
}

// offEdge branches where the run leaves the ground: a jump from the last step on it, jumps within coyote time, and walking off.
func (s *search) offEdge(last, off state, dir int, path [][2]float32) {
	s.jumps(last, dir, true, platformer.JumpGround, path[:len(path)-1])
	if s.exhausted {
		return
	}
	cur := off
	cpath := slices.Clone(path)
	for k := 0; k <= s.coyote; k++ {
		s.jumps(cur, dir, false, platformer.JumpGround, cpath)
		if s.exhausted {
			return
		}
		s.r.load(&cur)
		if _, ok := s.step(platformer.Input{Move: float32(dir)}); !ok || !s.alive() || s.r.cb.Grounded {
			break
		}
		cpath = append(cpath, s.center())
		cur = s.r.save()
	}
	for _, a := range []air{airOn, airOff, airBack} {
		s.fly(off, plan{dir: dir, air: a, branch: true}, path)
		if s.exhausted {
			return
		}
	}
}

// expandWall simulates every move from a wall the player clings to: wall jumps of every hold steering away, back toward the wall and let go, sliding down and letting go.
func (s *search) expandWall(n node) {
	st, ok := s.wallState(n.col, n.row, n.side)
	if !ok {
		return
	}
	for _, h := range s.holds {
		for _, sub := range []plan{{dir: -n.side, air: airOn}, {dir: n.side, air: airOn}, {dir: -n.side, air: airOff}} {
			s.r.load(&st)
			res, ok := s.step(platformer.Input{Move: float32(sub.dir), JumpPressed: true, JumpHeld: h != 0})
			if !ok {
				return
			}
			if res.Jump != platformer.JumpWall || !s.alive() {
				continue
			}
			sub.hold = h
			if sub.hold > 0 {
				sub.hold--
			}
			sub.branch = h < 0 && sub.air == airOn
			s.fly(s.r.save(), sub, [][2]float32{s.center()})
			if s.exhausted {
				return
			}
		}
	}
	for _, d := range []int{n.side, -n.side} {
		s.fly(st, plan{dir: d, branch: true}, nil)
	}
}
