package jumpcheck

import (
	"fmt"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/physics"
	"github.com/nsgo-dev/nsgo-game/pkg/platformer"
	"github.com/nsgo-dev/nsgo/core"
)

// grid is a level as the physics.TileGrid the controller moves against: the level framed by a solid column on each side, so the player cannot leave it sideways, and open above and below, so a jump may rise over the top and falling out of the bottom is falling out of the level. Hazards are not solid; the search kills the player on touching one.
type grid struct {
	lv     *Level
	tw, th float32
}

func (g grid) TileSize() (float32, float32) { return g.tw, g.th }

func (g grid) GridSize() (int, int) { return g.lv.Width + 2, 2 * g.lv.Height }

// GridOrigin puts the frame's cell (0, 0) one tile left of the level's and a level's height above it, so the side columns stand that high over the level.
func (g grid) GridOrigin() (float32, float32) { return -g.tw, -float32(g.lv.Height) * g.th }

func (g grid) TileFlagsAt(col, row int) physics.TileFlags {
	x, y := col-1, row-g.lv.Height
	if x < 0 || x >= g.lv.Width {
		return physics.TileSolid
	}
	switch g.lv.At(x, y) {
	case Solid:
		return physics.TileSolid
	case OneWay:
		return physics.TileOneWay
	}
	return 0
}

// state is everything one moment of the player holds: the body with its contacts from the last move, the character's ground contact and the controller's timers.
type state struct {
	body     physics.Body
	grounded bool
	normal   core.Point
	snap     platformer.ControllerSnapshot
}

// runner steps one body with one controller, loading and saving states so a search can branch.
type runner struct {
	body physics.Body
	cb   *physics.CharacterBody
	ctl  *platformer.Controller
	grid grid
	dt   time.Duration
	// fresh is a controller's state with no timer running and every air move left.
	fresh platformer.ControllerSnapshot
}

func newRunner(lv *Level, cfg platformer.Config, rate int) (*runner, error) {
	r := &runner{grid: grid{lv: lv, tw: float32(lv.TileWidth), th: float32(lv.TileHeight)}, dt: time.Second / time.Duration(rate)}
	r.cb = physics.NewCharacterBody(&r.body)
	ctl, err := platformer.NewController(r.cb, cfg)
	if err != nil {
		return nil, err
	}
	r.ctl = ctl
	r.fresh = ctl.Snapshot()
	return r, nil
}

func (r *runner) load(s *state) {
	r.body = s.body
	r.cb.Grounded = s.grounded
	r.cb.GroundNormal = s.normal
	r.cb.Riding = nil
	if err := r.ctl.Restore(s.snap); err != nil {
		panic(fmt.Sprintf("jumpcheck: restoring a snapshot the controller took: %v", err))
	}
}

func (r *runner) save() state {
	return state{body: r.body, grounded: r.cb.Grounded, normal: r.cb.GroundNormal, snap: r.ctl.Snapshot()}
}

func (r *runner) step(in platformer.Input) platformer.StepResult {
	return r.ctl.Step(in, r.grid, nil, nil, r.dt)
}

// box is the body's collision box.
func (r *runner) box() physics.Box { return r.body.Shape.Box }

// windowSteps is how many steps after the one that opens it a controller window of d stays open at step dt, as platformer's windows count them with their 1ns of slack a step.
func windowSteps(d, dt time.Duration) int {
	if d <= 0 {
		return 0
	}
	return int(math.Ceil(float64(d)/float64(dt+1))) - 1
}
