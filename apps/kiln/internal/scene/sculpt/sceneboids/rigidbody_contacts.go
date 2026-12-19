package sceneboids

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Contact event defaults and names.
const (
	DefaultRigidContactMinSpeed    = 0.5
	DefaultRigidContactWindow      = 0.1
	DefaultRigidContactMaxPerFrame = 8
	// RigidContactEventName names the clip event of every contact begin.
	RigidContactEventName = "contact"
	// rigidSurfaceDefault is author.SurfaceDefault, the surface of a body nothing identifies; author imports scene, so the name is repeated here.
	rigidSurfaceDefault = "default"
	// rigidGroundName names the -ground plane in contact events.
	rigidGroundName = "ground"
)

// rigidSurfaceName is the form of author's surface type names, which kiln surfacetype -types accepts.
var rigidSurfaceName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// ValidateRigidSurface checks a surface type name as kiln surfacetype forms them: lowercase letters, digits and underscores, starting with a letter.
func ValidateRigidSurface(name string) error {
	if !rigidSurfaceName.MatchString(name) {
		return fmt.Errorf("surface must be a lowercase name such as wood or metal_sheet, got %q", name)
	}
	return nil
}

// RigidContactOptions configures the contact events of a bake: which contact begins become events, so that a resting stack or a rattling shard does not fire one every substep.
type RigidContactOptions struct {
	// MinSpeed is the slowest approach speed, in m/s along the contact normal, that makes an event.
	MinSpeed float64
	// Window, in seconds, folds a pair's begin into the pair's event before it while each begin follows the last within it, so a body that rattles, bounces in place or rolls over seams fires once; begins of a pair in the same substep always fold.
	Window float64
	// MaxPerFrame keeps the fastest new events of each frame; 0 keeps them all.
	MaxPerFrame int
	// GroundSurface is the -ground plane's surface type; empty is default.
	GroundSurface string
}

func (o RigidContactOptions) Validate() error {
	switch {
	case math.IsNaN(o.MinSpeed) || math.IsInf(o.MinSpeed, 0) || o.MinSpeed < 0:
		return fmt.Errorf("minimum speed must be >= 0, got %v", o.MinSpeed)
	case math.IsNaN(o.Window) || math.IsInf(o.Window, 0) || o.Window < 0:
		return fmt.Errorf("window must be >= 0, got %v", o.Window)
	case o.MaxPerFrame < 0:
		return fmt.Errorf("max per frame must be >= 0, got %d", o.MaxPerFrame)
	case o.GroundSurface != "":
		if err := ValidateRigidSurface(o.GroundSurface); err != nil {
			return fmt.Errorf("ground %w", err)
		}
	}
	return nil
}

// RigidContact is one contact begin kept as a clip event. A is the active body (the earlier one in draw order when both are), B what it struck, and Normal points from B toward A.
type RigidContact struct {
	Time     float64    `json:"time"`
	Frame    int        `json:"frame"`
	A        string     `json:"a"`
	B        string     `json:"b"`
	SurfaceA string     `json:"surfaceA"`
	SurfaceB string     `json:"surfaceB"`
	Point    [3]float64 `json:"point"`
	Normal   [3]float64 `json:"normal"`
	// Speed is how fast the two surfaces closed along the normal at the contact point in the substep before it began, in m/s.
	Speed float64 `json:"speed"`
	// Impulse is the momentum the bodies gained along the normal over that substep, gravity aside, in N*s; other contacts that began in the same substep share it, an estimate until NSGo Game reports the solver's impulse (https://github.com/nsgo-dev/nsgo-game/issues/4108).
	Impulse float64 `json:"impulse"`
	// Coalesced counts the later begins of the pair folded into this event; Speed and Impulse are the hardest of them.
	Coalesced int `json:"coalesced,omitempty"`
}

// RigidContactReport is the contact events of a bake and the begins left out of them.
type RigidContactReport struct {
	Events []RigidContact `json:"events"`
	// Slow counts begins under the minimum speed, Coalesced those folded into an earlier event and Dropped the events past the per-frame cap.
	Slow      int `json:"slow"`
	Coalesced int `json:"coalesced"`
	Dropped   int `json:"dropped"`
}

// rigidContactBody is a body contact events can name, with its velocity before the current substep.
type rigidContactBody struct {
	body    *physics3d.Body
	name    string
	surface string
	dynamic bool
	vel     physics3d.Vec3
	angVel  physics3d.Vec3
	com     physics3d.Vec3
}

type rigidPairState struct {
	at float64
	// event is the index of the pair's event, or -1 when the per-frame cap dropped it, so the rest of its burst is dropped too.
	event int
}

// rigidContacts turns physics3d's contact begins into events: physics3d reports where and along which normal two bodies began touching, and the approach speed and impulse come from each body's velocity before and after that substep.
type rigidContacts struct {
	opts    RigidContactOptions
	gravity physics3d.Vec3
	h       float64
	bodies  []rigidContactBody
	index   map[*physics3d.Body]int
	// surfaces are the surface of each sim's node.
	surfaces   map[*rigidSim]string
	events     []RigidContact
	last       map[[2]int]rigidPairState
	frameStart int
	rep        RigidContactReport
}

func newRigidContacts(b *scenemodel.Built, opts RigidContactOptions, sims []*rigidSim, ground *physics3d.Body, gravity physics3d.Vec3, h float64) *rigidContacts {
	c := &rigidContacts{opts: opts, gravity: gravity, h: h, index: map[*physics3d.Body]int{}, surfaces: map[*rigidSim]string{}, last: map[[2]int]rigidPairState{}}
	tags := rigidPartSurfaces(b)
	for _, s := range sims {
		surface := s.set.Surface
		if surface == "" {
			surface = s.rn.dominantSurface(tags)
		}
		c.surfaces[s] = surface
		if s.body == nil {
			continue
		}
		c.index[s.body] = len(c.bodies)
		c.bodies = append(c.bodies, rigidContactBody{body: s.body, name: s.rn.name, surface: surface, dynamic: s.set.Type == RigidBodyActive})
	}
	if ground != nil {
		surface := opts.GroundSurface
		if surface == "" {
			surface = rigidSurfaceDefault
		}
		c.index[ground] = len(c.bodies)
		c.bodies = append(c.bodies, rigidContactBody{body: ground, name: rigidGroundName, surface: surface})
	}
	return c
}

func (c *rigidContacts) surfaceOf(s *rigidSim) string { return c.surfaces[s] }

// rigidPartSurfaces maps each glTF part to the kiln_surface tag of its material, leaving untagged parts out.
func rigidPartSurfaces(b *scenemodel.Built) map[*scenemodel.Part]string {
	out := map[*scenemodel.Part]string{}
	scenelod.WalkGLTFPartMaterials(b, func(string) {}, func(_ string, p *scenemodel.Part, _ int, mat *gltf.Material) {
		var extras map[string]json.RawMessage
		var s string
		if json.Unmarshal(mat.Extras, &extras) == nil && json.Unmarshal(extras[scenescatter.NavSurfaceExtrasKey], &s) == nil && s != "" {
			out[p] = s
		}
	})
	return out
}

// dominantSurface is the tag covering most of the node's triangles, the first such in draw order on a tie, or default when none is tagged.
func (rn *rigidNode) dominantSurface(tags map[*scenemodel.Part]string) string {
	var order []string
	count := map[string]int{}
	for _, p := range rn.parts {
		s, ok := tags[p.part]
		if !ok {
			continue
		}
		if _, seen := count[s]; !seen {
			order = append(order, s)
		}
		count[s] += p.tris
	}
	best := rigidSurfaceDefault
	for _, s := range order {
		if best == rigidSurfaceDefault || count[s] > count[best] {
			best = s
		}
	}
	return best
}

// before records every body's velocity ahead of a substep.
func (c *rigidContacts) before() {
	for i := range c.bodies {
		b := &c.bodies[i]
		b.vel, b.angVel, b.com = b.body.Vel, b.body.AngVel, b.body.WorldCenterOfMass()
	}
}

// pointVel is b's velocity before the substep at world point p.
func (b *rigidContactBody) pointVel(p physics3d.Vec3) physics3d.Vec3 {
	return b.vel.Add(b.angVel.Cross(p.Sub(b.com)))
}

// normalImpulse is the momentum b gained along n over the substep, less what gravity gave it: NSGo Game's ContactEvent carries no impulse (https://github.com/nsgo-dev/nsgo-game/issues/4108).
func (c *rigidContacts) normalImpulse(b *rigidContactBody, n physics3d.Vec3) float64 {
	dv := float64(b.body.Vel.Sub(b.vel).Dot(n)) - float64(c.gravity.Dot(n))*c.h
	return float64(b.body.Mass) * dv
}

// after turns the contact begins of the substep that ended at t, in frame, into events.
func (c *rigidContacts) after(evs []physics3d.ContactEvent, t float64, frame int) {
	for _, ev := range evs {
		if ev.Kind != physics3d.ContactEnter || ev.IsTrigger {
			continue
		}
		ia, okA := c.index[ev.BodyA]
		ib, okB := c.index[ev.BodyB]
		if !okA || !okB {
			continue
		}
		n := ev.Normal
		a, b := &c.bodies[ia], &c.bodies[ib]
		if !a.dynamic && !b.dynamic {
			continue
		}
		if b.dynamic && (!a.dynamic || ib < ia) {
			ia, ib, a, b, n = ib, ia, b, a, n.Neg()
		}
		speed := -float64(a.pointVel(ev.Point).Sub(b.pointVel(ev.Point)).Dot(n))
		if speed < c.opts.MinSpeed || speed <= 0 {
			c.rep.Slow++
			continue
		}
		impulse := c.normalImpulse(a, n)
		if b.dynamic {
			impulse = (impulse - c.normalImpulse(b, n)) / 2
		}
		impulse = max(impulse, 0)
		key := [2]int{ia, ib}
		if st, ok := c.last[key]; ok && t-st.at <= c.opts.Window+1e-9 {
			st.at = t
			c.last[key] = st
			if st.event < 0 {
				c.rep.Dropped++
				continue
			}
			e := &c.events[st.event]
			e.Coalesced++
			e.Speed, e.Impulse = max(e.Speed, scenescatter.Round6(speed)), max(e.Impulse, scenescatter.Round6(impulse))
			c.rep.Coalesced++
			continue
		}
		c.last[key] = rigidPairState{at: t, event: len(c.events)}
		c.events = append(c.events, RigidContact{
			Time: scenescatter.Round6(t), Frame: frame, A: a.name, B: b.name, SurfaceA: a.surface, SurfaceB: b.surface,
			Point: round6v(ev.Point), Normal: round6v(n), Speed: scenescatter.Round6(speed), Impulse: scenescatter.Round6(impulse),
		})
	}
}

// endFrame keeps the fastest MaxPerFrame of the frame's new events, in their order.
func (c *rigidContacts) endFrame() {
	fresh := c.events[c.frameStart:]
	if limit := c.opts.MaxPerFrame; limit > 0 && len(fresh) > limit {
		order := make([]int, len(fresh))
		for i := range order {
			order[i] = i
		}
		slices.SortStableFunc(order, func(x, y int) int { return cmp.Compare(fresh[y].Speed, fresh[x].Speed) })
		keep := make([]bool, len(fresh))
		for _, i := range order[:limit] {
			keep[i] = true
		}
		remap := make([]int, len(fresh))
		kept := fresh[:0:0]
		for i, e := range fresh {
			if !keep[i] {
				remap[i] = -1
				c.rep.Dropped += 1 + e.Coalesced
				c.rep.Coalesced -= e.Coalesced
				continue
			}
			remap[i] = c.frameStart + len(kept)
			kept = append(kept, e)
		}
		c.events = append(c.events[:c.frameStart], kept...)
		for k, st := range c.last {
			if st.event >= c.frameStart {
				st.event = remap[st.event-c.frameStart]
				c.last[k] = st
			}
		}
	}
	c.frameStart = len(c.events)
}

func (c *rigidContacts) report() *RigidContactReport {
	r := c.rep
	r.Events = slices.Clone(c.events)
	if r.Events == nil {
		r.Events = []RigidContact{}
	}
	return &r
}

// clipEvents are the events as the baked clip carries them: the surface pair as the payload, which Unity passes as the event's string, the approach speed as its float, and the rest in data for Unreal and Godot.
func (c *rigidContacts) clipEvents() []anim3d.ClipEvent {
	out := make([]anim3d.ClipEvent, 0, len(c.events))
	for _, e := range c.events {
		out = append(out, anim3d.ClipEvent{
			Time:    float32(e.Time),
			Name:    RigidContactEventName,
			Payload: e.SurfaceA + "|" + e.SurfaceB,
			Data: map[string]any{
				"a":        e.A,
				"b":        e.B,
				"surfaceA": e.SurfaceA,
				"surfaceB": e.SurfaceB,
				"speed":    e.Speed,
				"float":    e.Speed,
				"impulse":  e.Impulse,
				"point":    slices.Clone(e.Point[:]),
				"normal":   slices.Clone(e.Normal[:]),
			},
		})
	}
	return out
}

func round6v(v physics3d.Vec3) [3]float64 {
	return [3]float64{scenescatter.Round6(float64(v.X)), scenescatter.Round6(float64(v.Y)), scenescatter.Round6(float64(v.Z))}
}
