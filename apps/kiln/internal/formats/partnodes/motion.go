package partnodes

import (
	"cmp"
	"fmt"
	"path"
	"strconv"
	"strings"
)

// Motions are the clips a file gives its parts. A file with one clip may write it without a list around it.
type Motions []Motion

// OneOrList says that the file may hold one item for the list.
func (Motions) OneOrList() {}

// Motion is a clip as a file writes it.
type Motion struct {
	Name    string        `yaml:"name,omitempty"`
	Seconds *float64      `yaml:"seconds,omitempty"`
	Loop    *bool         `yaml:"loop,omitempty"`
	Tracks  []MotionTrack `yaml:"tracks"`
}

// MotionTrack is how the parts that a name or a pattern gives move. One of Spin, Swing, Bob, Turn and Slide is set, to an axis of the part such as y or -y.
type MotionTrack struct {
	Part  string      `yaml:"part"`
	Spin  string      `yaml:"spin,omitempty"`
	Swing string      `yaml:"swing,omitempty"`
	Bob   string      `yaml:"bob,omitempty"`
	Turn  string      `yaml:"turn,omitempty"`
	Slide string      `yaml:"slide,omitempty"`
	Turns *float64    `yaml:"turns,omitempty"`
	By    *float64    `yaml:"by,omitempty"`
	Times *float64    `yaml:"times,omitempty"`
	Phase string      `yaml:"phase,omitempty"`
	At    *[2]float64 `yaml:"at,omitempty"`
	Ease  string      `yaml:"ease,omitempty"`
}

// PhaseEach as a phase spreads those of several parts evenly.
const PhaseEach = "each"

// AxisOf is the direction of an axis as a file writes it, x or -x.
func AxisOf(s string) ([3]float64, bool) {
	var d [3]float64
	s = strings.ToLower(strings.TrimSpace(s))
	name, back := strings.CutPrefix(s, "-")
	a := strings.Index("xyz", name)
	if len(name) != 1 || a < 0 {
		return d, false
	}
	d[a] = 1
	if back {
		d[a] = -1
	}
	return d, true
}

// Clips turns m into clips of the parts ids, which move along and about their own axes, with lengths in metres. The errors name the key they are about.
func (m Motions) Clips(ids []string) ([]Clip, []error) {
	var out []Clip
	var errs []error
	names := map[string]bool{}
	for i := range m {
		key := "motion"
		if len(m) > 1 {
			key = fmt.Sprintf("motion[%d]", i)
		}
		c := Clip{Name: cmp.Or(m[i].Name, "play"), Seconds: 4, Loop: m[i].Loop == nil || *m[i].Loop}
		if m[i].Seconds != nil {
			c.Seconds = *m[i].Seconds
		}
		before := len(errs)
		if names[c.Name] {
			errs = append(errs, fmt.Errorf("%s.name: two motions are called %s", key, c.Name))
		}
		names[c.Name] = true
		if len(m[i].Tracks) == 0 {
			errs = append(errs, fmt.Errorf("%s needs tracks, as in tracks: [{part: wheel, spin: x, turns: 2}]", key))
		}
		for k := range m[i].Tracks {
			tracks, err := m[i].Tracks[k].of(ids)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s.tracks[%d]: %w", key, k, err))
			}
			c.Tracks = append(c.Tracks, tracks...)
		}
		if len(errs) > before {
			continue
		}
		if err := c.Check(); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", key, err))
			continue
		}
		out = append(out, c)
	}
	return out, errs
}

func (t *MotionTrack) of(ids []string) ([]Track, error) {
	base := Track{Ease: t.Ease}
	axis := ""
	for i, a := range []string{t.Spin, t.Swing, t.Bob, t.Turn, t.Slide} {
		if a == "" {
			continue
		}
		if base.Kind != "" {
			return nil, fmt.Errorf("one track has both %s and %s: write two tracks", base.Kind, Kinds[i])
		}
		base.Kind, axis = Kinds[i], a
	}
	if base.Kind == "" {
		return nil, fmt.Errorf("needs how the part moves: one of %s with an axis, as in spin: y", strings.Join(Kinds, ", "))
	}
	var ok bool
	if base.Axis, ok = AxisOf(axis); !ok {
		return nil, fmt.Errorf("%s takes an axis of the part, x, y or z, or -x, -y or -z the other way; got %q", base.Kind, axis)
	}
	switch {
	case base.Kind == Spin && t.By != nil:
		return nil, fmt.Errorf("a spin takes turns, not by")
	case base.Kind == Spin:
		base.By = 1
		if t.Turns != nil {
			base.By = *t.Turns
		}
	case t.Turns != nil:
		return nil, fmt.Errorf("only a spin takes turns: write by: in degrees")
	case t.By == nil:
		return nil, fmt.Errorf("a %s needs by: how far, in degrees or metres", base.Kind)
	default:
		base.By = *t.By
	}
	if base.Kind == Swing || base.Kind == Bob {
		if base.Times = 1; t.Times != nil {
			base.Times = *t.Times
		}
	}
	each := t.Phase == PhaseEach
	if t.Phase != "" && !each {
		var err error
		if base.Phase, err = strconv.ParseFloat(t.Phase, 64); err != nil {
			return nil, fmt.Errorf("phase is a number from 0 to 1, or each; got %q", t.Phase)
		}
	}
	if t.At != nil {
		base.From, base.To = t.At[0], t.At[1]
	}
	var out []Track
	for _, id := range ids {
		if ok, err := path.Match(t.Part, id); ok && err == nil || t.Part == id {
			track := base
			track.Node = id
			out = append(out, track)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no part is called %q; there are %s", t.Part, strings.Join(ids, ", "))
	}
	if each {
		for i := range out {
			out[i].Phase = float64(i) / float64(len(out))
		}
	}
	return out, nil
}

// Rename gives every node and part the name that f makes of its own.
func (p *Plan) Rename(f func(string) string) {
	for i := range p.Nodes {
		n := &p.Nodes[i]
		n.Name = f(n.Name)
		for k := range n.Parts {
			n.Parts[k] = f(n.Parts[k])
		}
	}
	for _, c := range p.Clips {
		for i := range c.Tracks {
			c.Tracks[i].Node = f(c.Tracks[i].Node)
		}
	}
}
