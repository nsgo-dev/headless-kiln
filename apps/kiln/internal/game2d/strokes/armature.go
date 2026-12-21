package strokes

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2d"
)

// MaxBones is the most bones an armature holds.
const MaxBones = 256

// Armature is the file's skeleton, Grease Pencil's armature object: bones in their rest pose on the canvas and the poses keyed on the file's frames. A layer's armature modifier bends its strokes with it.
type Armature struct {
	Bones []Bone `yaml:"bones"`
	Poses []Pose `yaml:"poses,omitempty"`
}

// Bone is a bone in rest pose from Head to Tail in pixels; Parent names an earlier bone, whose pose it follows.
type Bone struct {
	Name   string    `yaml:"name"`
	Parent string    `yaml:"parent,omitempty"`
	Head   []float64 `yaml:"head"`
	Tail   []float64 `yaml:"tail"`
}

// Pose keys bones at a frame of the file. Each bone eases from a key that names it to the next one that does, by the earlier key's easing, and holds before its first key and after its last.
type Pose struct {
	Frame  int                 `yaml:"frame"`
	Easing string              `yaml:"easing,omitempty"`
	Bones  map[string]BonePose `yaml:"bones"`
}

// BonePose is a bone's change from its rest pose, as NSGo Game's skeletal runtime and rig2d key it: Location moves its head in its parent's axes (the canvas's for a root bone), Rotation turns it about its head in degrees clockwise on screen, and Scale stretches it along and across its length; children follow.
type BonePose struct {
	Rotation float64   `yaml:"rotation,omitempty"`
	Location []float64 `yaml:"location,omitempty"`
	Scale    []float64 `yaml:"scale,omitempty"`
}

func vec2OK(v []float64) bool { return len(v) == 2 && finite(v[0]) && finite(v[1]) }

// validate checks the armature, reporting each problem through bad.
func (a *Armature) validate(bad func(field, format string, args ...any)) {
	if len(a.Bones) == 0 || len(a.Bones) > MaxBones {
		bad("armature.bones", "an armature needs 1 to %d bones, got %d", MaxBones, len(a.Bones))
	}
	seen := map[string]bool{}
	for bi, b := range a.Bones {
		bp := fmt.Sprintf("armature.bones[%d]", bi)
		switch {
		case b.Name == "":
			bad(bp+".name", "a bone needs a name")
		case seen[b.Name]:
			bad(bp+".name", "bone %q is named twice", b.Name)
		}
		if b.Parent != "" && !seen[b.Parent] {
			bad(bp+".parent", "parent %q must be a bone listed before %q", b.Parent, b.Name)
		}
		seen[b.Name] = true
		if !vec2OK(b.Head) || !vec2OK(b.Tail) {
			bad(bp+".head", "a bone's head and tail must be [x, y]")
		} else if b.Head[0] == b.Tail[0] && b.Head[1] == b.Tail[1] {
			bad(bp+".tail", "bone %q has its tail at its head", b.Name)
		}
	}
	for pi, p := range a.Poses {
		pp := fmt.Sprintf("armature.poses[%d]", pi)
		if p.Frame < 1 {
			bad(pp+".frame", "a pose's frame must be >= 1, got %d", p.Frame)
		} else if pi > 0 && p.Frame <= a.Poses[pi-1].Frame {
			bad(pp+".frame", "poses must be in increasing frame order, got %d after %d", p.Frame, a.Poses[pi-1].Frame)
		}
		if p.Easing != "" && !oneOf(p.Easing, easings) {
			bad(pp+".easing", "easing must be one of %s, got %q", strings.Join(easings, ", "), p.Easing)
		}
		if len(p.Bones) == 0 {
			bad(pp+".bones", "a pose needs at least one bone")
		}
		names := make([]string, 0, len(p.Bones))
		for name := range p.Bones {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			bp := p.Bones[name]
			fp := pp + ".bones." + name
			if !seen[name] {
				bad(fp, "no bone is named %q", name)
			}
			if !finite(bp.Rotation) {
				bad(fp+".rotation", "rotation must be finite")
			}
			if bp.Location != nil && !vec2OK(bp.Location) {
				bad(fp+".location", "location must be [x, y]")
			}
			if bp.Scale != nil && !vec2OK(bp.Scale) {
				bad(fp+".scale", "scale must be [x, y]")
			}
		}
	}
}

// rig is an armature ready to deform with: its bones as rig2d composes them and their rest transforms.
type rig struct {
	arm   *Armature
	bones []rig2d.Bone
	index map[string]int
	rest  []rig2d.Affine
}

// rig is the document's armature ready to deform with, nil when it has none.
func (d *Doc) rig() *rig {
	if d.Armature == nil || len(d.Armature.Bones) == 0 {
		return nil
	}
	r := &rig{arm: d.Armature, index: map[string]int{}}
	for i, b := range d.Armature.Bones {
		rb := rig2d.Bone{Name: b.Name, ParentName: b.Parent, Head: rig2d.Vec{b.Head[0], b.Head[1]}, Tail: rig2d.Vec{b.Tail[0], b.Tail[1]}, Parent: -1}
		if p, ok := r.index[b.Parent]; ok {
			rb.Parent = p
		}
		r.bones = append(r.bones, rb)
		r.index[b.Name] = i
	}
	r.rest = rig2d.Pose(r.bones, nil)
	return r
}

// layerRig is the document's armature when l bends with it, nil otherwise, so the points of other layers carry no weights.
func (d *Doc) layerRig(l *Layer) *rig {
	for _, m := range l.Modifiers {
		if m.Type == ModArmature {
			return d.rig()
		}
	}
	return nil
}

func offsetOf(p BonePose) rig2d.Offset {
	o := rig2d.NoOffset
	o.Rotation = p.Rotation * math.Pi / 180
	if p.Location != nil {
		o.X, o.Y = p.Location[0], p.Location[1]
	}
	if p.Scale != nil {
		o.ScaleX, o.ScaleY = p.Scale[0], p.Scale[1]
	}
	return o
}

func lerpOffset(a, b rig2d.Offset, t float64) rig2d.Offset {
	return rig2d.Offset{X: lerp(a.X, b.X, t), Y: lerp(a.Y, b.Y, t), Rotation: lerp(a.Rotation, b.Rotation, t), ScaleX: lerp(a.ScaleX, b.ScaleX, t), ScaleY: lerp(a.ScaleY, b.ScaleY, t)}
}

// offsets is each bone's pose at frame t of the file.
func (r *rig) offsets(t float64) []rig2d.Offset {
	out := make([]rig2d.Offset, len(r.bones))
	for i, b := range r.bones {
		out[i] = rig2d.NoOffset
		var prev, next *Pose
		for k := range r.arm.Poses {
			p := &r.arm.Poses[k]
			if _, ok := p.Bones[b.Name]; !ok {
				continue
			}
			if float64(p.Frame) <= t {
				prev = p
			} else if next == nil {
				next = p
			}
		}
		switch {
		case prev == nil && next == nil:
		case prev == nil:
			out[i] = offsetOf(next.Bones[b.Name])
		case next == nil:
			out[i] = offsetOf(prev.Bones[b.Name])
		default:
			u := ease(prev.Easing, (t-float64(prev.Frame))/float64(next.Frame-prev.Frame))
			out[i] = lerpOffset(offsetOf(prev.Bones[b.Name]), offsetOf(next.Bones[b.Name]), u)
		}
	}
	return out
}

// moves reports whether any bone's pose changes over the file's frames.
func (r *rig) moves() bool {
	for _, b := range r.bones {
		var first *rig2d.Offset
		for _, p := range r.arm.Poses {
			bp, ok := p.Bones[b.Name]
			if !ok {
				continue
			}
			o := offsetOf(bp)
			if first == nil {
				first = &o
			} else if o != *first {
				return true
			}
		}
	}
	return false
}

// posed reports whether any pose moves a bone from its rest pose.
func (r *rig) posed() bool {
	for _, p := range r.arm.Poses {
		for _, bp := range p.Bones {
			if offsetOf(bp) != rig2d.NoOffset {
				return true
			}
		}
	}
	return false
}

// weights is a stroke point's weight on each bone, summing to 1, or all 0 for a point no bone moves: its own weights, else all on the stroke's bone, else automatic, each bone weighted by 1 / (1 + d²)² for the point's distance d in pixels from the bone in rest pose, which blends bones within a few pixels of a joint and leaves a point well inside one bone's reach moved by that bone alone.
func (r *rig) weights(s *Stroke, p *Point) []float64 {
	w := make([]float64, len(r.bones))
	switch {
	case p.Weights != nil:
		for name, v := range p.Weights {
			if i, ok := r.index[name]; ok {
				w[i] = v
			}
		}
	case s.Bone != "":
		if i, ok := r.index[s.Bone]; ok {
			w[i] = 1
		}
	default:
		for i, b := range r.bones {
			d := segDist(p.X, p.Y, b.Head, b.Tail)
			k := 1 + d*d
			w[i] = 1 / (k * k)
		}
	}
	sum := 0.0
	for _, v := range w {
		sum += v
	}
	if sum > 0 {
		for i := range w {
			w[i] /= sum
		}
	}
	return w
}

// segDist is the distance from (x, y) to the segment from a to b.
func segDist(x, y float64, a, b rig2d.Vec) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	u := 0.0
	if l2 := dx*dx + dy*dy; l2 > 0 {
		u = math.Max(0, math.Min(1, ((x-a[0])*dx+(y-a[1])*dy)/l2))
	}
	return math.Hypot(x-a[0]-u*dx, y-a[1]-u*dy)
}

// deform is the Armature modifier: it moves each point by its bones posed at frame of the file, blending their moves by its weights (linear blend skinning from the rest pose), leaving points without weights where they are. A bone in its rest pose, its parents too, moves nothing, so a point only such bones weigh stays exactly where it was drawn.
func (r *rig) deform(ss []estroke, frame float64) {
	offs := r.offsets(frame)
	world := rig2d.Pose(r.bones, offs)
	moved := make([]bool, len(r.bones))
	for b, rb := range r.bones {
		moved[b] = offs[b] != rig2d.NoOffset || rb.Parent >= 0 && moved[rb.Parent]
	}
	for si := range ss {
		pts := ss[si].pts
		for i := range pts {
			p := &pts[i]
			var dx, dy, sum float64
			for b, w := range p.w {
				if w == 0 {
					continue
				}
				sum += w
				if !moved[b] {
					continue
				}
				rb := r.rest[b]
				s, c := math.Sincos(-rb.Rotation)
				lx, ly := p.x-rb.X, p.y-rb.Y
				q := world[b].Apply(rig2d.Vec{lx*c - ly*s, lx*s + ly*c})
				dx, dy = dx+w*(q[0]-p.x), dy+w*(q[1]-p.y)
			}
			if sum > 0 {
				p.x, p.y = p.x+dx/sum, p.y+dy/sum
			}
		}
	}
}
