// Package partnodes gives the .glb of a model that is made of many parts the nodes its file speaks of: one for each group, named and with its origin on its hinge, with one primitive a material, and the clips that move them.
package partnodes

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/ease"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadwarp"
)

const (
	// planKey is the key of the node extras that carry a Plan from the file of single parts to Group.
	planKey = "kiln_nodes"
	// PartsKey is the key of the node extras that name the parts a node was made of, each with its bounds in the space of the node.
	PartsKey = "kiln_parts"
	// WarpKey is the key of the node extras that carry the warps on what the node draws, in the space of the node, so that wood grain and courses can be laid on it as it was straight.
	WarpKey = "kiln_warp"
)

// Plan says which nodes a model has and how they move, in metres and in the space of the model.
type Plan struct {
	Nodes []Node `json:"nodes"`
	Clips []Clip `json:"clips,omitempty"`
}

// Node is a node to make. Its parent, by number, comes before it, or is -1.
type Node struct {
	Name   string     `json:"name"`
	Parent int        `json:"parent"`
	Origin [3]float64 `json:"origin"`
	// Parts are the names of the parts it draws.
	Parts []string `json:"parts,omitempty"`
	// Warp is what bent them.
	Warp cadwarp.Path `json:"warp,omitempty"`
}

// Part is a part inside a node, with its bounds in the space of the node.
type Part struct {
	Name string     `json:"name"`
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
}

// Clip is an animation of nodes.
type Clip struct {
	Name    string  `json:"name"`
	Seconds float64 `json:"seconds"`
	// Loop says that the clip ends as it began, so what turns or slides to a place goes back in time.
	Loop   bool    `json:"loop,omitempty"`
	Tracks []Track `json:"tracks"`
}

// The ways a node moves: Spin turns on and on, Swing and Bob go to and fro about the rest pose, Turn and Slide go to a place.
const (
	Spin  = "spin"
	Swing = "swing"
	Bob   = "bob"
	Turn  = "turn"
	Slide = "slide"
)

// Kinds are the ways a node moves.
var Kinds = []string{Spin, Swing, Bob, Turn, Slide}

// Track moves one node about or along an axis through its origin.
type Track struct {
	Node string     `json:"node"`
	Kind string     `json:"kind"`
	Axis [3]float64 `json:"axis"`
	// By is how far: turns of a spin, degrees of a swing or a turn, metres of a bob or a slide.
	By float64 `json:"by"`
	// Times is how often a swing or a bob goes to and fro in the clip, and Phase how far into its course it starts, from 0 to 1.
	Times float64 `json:"times,omitempty"`
	Phase float64 `json:"phase,omitempty"`
	// From and To are when a turn or a slide goes, in seconds. Both 0 leave it to the clip.
	From float64 `json:"from,omitempty"`
	To   float64 `json:"to,omitempty"`
	// Ease is the curve of a turn or a slide, as kiln clip tween takes it.
	Ease string `json:"ease,omitempty"`
}

// Rotates reports whether the track turns its node; the others move it.
func (t *Track) Rotates() bool { return t.Kind == Spin || t.Kind == Swing || t.Kind == Turn }

// Check returns what is wrong with c, or nil.
func (c *Clip) Check() error {
	if !(c.Seconds > 0) || c.Seconds > 3600 {
		return fmt.Errorf("seconds must be above 0 and at most 3600, got %g", c.Seconds)
	}
	type channel struct {
		node    string
		rotates bool
	}
	seen := map[channel]bool{}
	for i := range c.Tracks {
		t := &c.Tracks[i]
		for _, v := range []float64{t.By, t.Times, t.Phase, t.From, t.To} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("the %s of %s holds a number that is not finite", t.Kind, t.Node)
			}
		}
		if math.Abs(t.By) > 1000 && t.Kind == Spin || t.Times < 0 || t.Times > 1000 {
			return fmt.Errorf("the %s of %s goes round or to and fro more than 1000 times", t.Kind, t.Node)
		}
		if k := (channel{t.Node, t.Rotates()}); seen[k] {
			what := "moved"
			if t.Rotates() {
				what = "turned"
			}
			return fmt.Errorf("%s is %s by two tracks of one clip: put one of them on a group around it", t.Node, what)
		} else {
			seen[k] = true
		}
		if t.Kind != Turn && t.Kind != Slide {
			continue
		}
		if _, _, err := ease.Parse(t.Ease); err != nil {
			return err
		}
		from, to := c.span(t)
		end := to
		if c.Loop {
			end += to - from
		}
		if from < 0 || to <= from || end > c.Seconds*(1+1e-9) {
			if c.Loop {
				return fmt.Errorf("the %s of %s goes from %g to %g s and needs as long to come back, which does not fit %g s: shorten it, or set loop: false", t.Kind, t.Node, from, to, c.Seconds)
			}
			return fmt.Errorf("the %s of %s goes from %g to %g s, which does not fit %g s", t.Kind, t.Node, from, to, c.Seconds)
		}
	}
	return nil
}

// Jumps are the tracks of a looping clip that do not end where they began.
func (c *Clip) Jumps() []*Track {
	var out []*Track
	for i := range c.Tracks {
		t := &c.Tracks[i]
		n := t.Times
		if t.Kind == Spin {
			n = t.By
		}
		if c.Loop && t.Kind != Turn && t.Kind != Slide && math.Abs(n-math.Round(n)) > 1e-6 {
			out = append(out, t)
		}
	}
	return out
}

// span is when a turn or a slide goes: the first third of a clip that has to bring it back, else the whole.
func (c *Clip) span(t *Track) (from, to float64) {
	switch {
	case t.From != 0 || t.To != 0:
		return t.From, t.To
	case c.Loop:
		return 0, c.Seconds / 3
	}
	return 0, c.Seconds
}

const (
	// spinKeys are the keys of one turn: between two of them every reader turns the same way.
	spinKeys = 12
	// waveKeys are the keys of one going to and fro, and easeKeys those of one going there.
	waveKeys = 24
	easeKeys = 16
)

// course is how far the track has gone at each of its key times.
func (c *Clip) course(t *Track) (times, by []float64) {
	add := func(at, v float64) {
		if k := len(times); k > 0 && float32(at) <= float32(times[k-1]) {
			by[k-1] = v
			return
		}
		times, by = append(times, at), append(by, v)
	}
	switch t.Kind {
	case Spin:
		n := max(1, int(math.Ceil(math.Abs(t.By)*spinKeys-1e-9)))
		for i := range n + 1 {
			s := float64(i) / float64(n)
			add(c.Seconds*s, 360*(t.By*s+t.Phase))
		}
	case Swing, Bob:
		n := max(waveKeys, int(math.Ceil(t.Times*waveKeys-1e-9)))
		for i := range n + 1 {
			s := float64(i) / float64(n)
			add(c.Seconds*s, t.By*math.Sin(2*math.Pi*(t.Times*s+t.Phase)))
		}
	default:
		from, to := c.span(t)
		curve := t.Ease
		if curve == "" {
			curve = "sine"
		}
		eased := func(i int) float64 {
			v, _ := ease.Eval(curve, float64(i)/easeKeys)
			return t.By * v
		}
		add(0, 0)
		for i := range easeKeys + 1 {
			add(from+(to-from)*float64(i)/easeKeys, eased(i))
		}
		if c.Loop {
			for i := range easeKeys + 1 {
				add(c.Seconds-(to-from)*(1-float64(i)/easeKeys), eased(easeKeys-i))
			}
		}
		add(c.Seconds, by[len(by)-1])
	}
	return times, by
}

// planOf is the plan among the extras of nodes, if there is one.
func planOf(nodes []node) (*Plan, bool) {
	for i := range nodes {
		var extras map[string]json.RawMessage
		if len(nodes[i].Extras) == 0 || json.Unmarshal(nodes[i].Extras, &extras) != nil || extras[planKey] == nil {
			continue
		}
		p := &Plan{}
		if json.Unmarshal(extras[planKey], p) != nil || !p.sound() {
			return nil, false
		}
		return p, true
	}
	return nil, false
}

func (p *Plan) sound() bool {
	for i, n := range p.Nodes {
		if n.Parent < -1 || n.Parent >= i {
			return false
		}
	}
	return len(p.Nodes) > 0
}

// moving marks the nodes that a clip moves.
func (p *Plan) moving() []bool {
	out := make([]bool, len(p.Nodes))
	for _, c := range p.Clips {
		for _, t := range c.Tracks {
			if i := slices.IndexFunc(p.Nodes, func(n Node) bool { return n.Name == t.Node }); i >= 0 {
				out[i] = true
			}
		}
	}
	return out
}

// Shift moves the whole model by d.
func (p *Plan) Shift(d [3]float64) {
	for i := range p.Nodes {
		for a := range d {
			p.Nodes[i].Origin[a] += d[a]
		}
		p.Nodes[i].Warp = p.Nodes[i].Warp.Moved(1, cadcore.Vec3{X: d[0], Y: d[1], Z: d[2]})
	}
}

// PartsOf are the parts the extras of a node name.
func PartsOf(extras json.RawMessage) []Part {
	var has struct {
		Parts []Part `json:"kiln_parts"`
	}
	if len(extras) == 0 || json.Unmarshal(extras, &has) != nil {
		return nil
	}
	return has.Parts
}

// Warps are the warps of a plan in the extras of a node, by the names of the parts, each of which is still a node of its own in the space of the model.
func Warps(extras json.RawMessage) map[string]cadwarp.Path {
	var has struct {
		Plan *Plan `json:"kiln_nodes"`
	}
	if len(extras) == 0 || json.Unmarshal(extras, &has) != nil || has.Plan == nil {
		return nil
	}
	out := map[string]cadwarp.Path{}
	for _, n := range has.Plan.Nodes {
		if len(n.Warp) > 0 {
			for _, p := range n.Parts {
				out[p] = n.Warp
			}
		}
	}
	return out
}

// WarpOf is the warps that the extras of a node carry, or nil.
func WarpOf(extras json.RawMessage) cadwarp.Path {
	var has struct {
		Warp cadwarp.Path `json:"kiln_warp"`
	}
	if len(extras) == 0 || json.Unmarshal(extras, &has) != nil {
		return nil
	}
	return has.Warp
}
