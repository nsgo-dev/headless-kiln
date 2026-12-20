package framedata

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	nsfd "github.com/nsgo-dev/nsgo-game/pkg/framedata"
)

// Facings are the axes of glTF space a rig can face along, which NSGo's side view takes as its right.
var Facings = []string{"+z", "-z", "+x", "-x"}

// DefaultNSGoScale is the points per metre NSGo boxes are drawn at when neither -scale nor a sprite atlas sets it.
const DefaultNSGoScale = 100

// NSGoOptions place a report's boxes in NSGo Game's side view and give its hitboxes the hit properties Kiln cannot read from clips.
type NSGoOptions struct {
	// Scale is points per metre; DefaultNSGoScale when 0.
	Scale float64
	// Facing is the axis the rig faces along, one of Facings; +z when empty.
	Facing string
	// Damage, Hitstun and Blockstun (frames) and KnockbackX and KnockbackY (points per frame) go on every hitbox.
	Damage, Hitstun, Blockstun int
	KnockbackX, KnockbackY     float64
	// Animations names the sprite animation each clip plays alongside, as SpriteAnimations reads them from an atlas.
	Animations map[string]string
}

// NSGo returns the report as an NSGo Game frame data document (pkg/framedata, version 1), encoded by NSGo's own Encode after its Validate. Each move is its clip, Length frames long at the report's fps, numbered from 1. Every posed volume becomes a rectangle: the tight bounds of its shape projected along the axis across the rig onto the plane of its facing axis and up, in points from the root's ground point at frame 0, X along the facing and Y down. A hitbox is active on the frames it was posed on, its group the index of its active window, and a hurtbox (Options.Hurt) on every frame that is not invulnerable; a volume's consecutive frames with the same rectangle share one box.
func NSGo(rep *Report, o NSGoOptions) ([]byte, error) {
	doc, err := nsgoDoc(rep, o)
	if err != nil {
		return nil, err
	}
	return nsfd.Encode(doc)
}

func nsgoDoc(rep *Report, o NSGoOptions) (*nsfd.Doc, error) {
	scale := o.Scale
	if scale == 0 {
		scale = DefaultNSGoScale
	}
	if !(scale > 0) || math.IsInf(scale, 0) {
		return nil, fmt.Errorf("framedata: nsgo scale must be positive, got %g", scale)
	}
	axis, sign, err := facingAxis(o.Facing)
	if err != nil {
		return nil, err
	}
	// rect projects a box's world bounds, which are tight along the world axes the side view keeps.
	rect := func(b Box, origin [3]float64) (x, y, w, h float32) {
		lo, hi := b.Min[axis]-origin[axis], b.Max[axis]-origin[axis]
		if sign < 0 {
			lo, hi = -hi, -lo
		}
		top, bottom := -(b.Max[1] - origin[1]), -(b.Min[1] - origin[1])
		l, t := r2(lo*scale), r2(top*scale)
		return float32(l), float32(t), float32(max(r2(r2(hi*scale)-l), 0.01)), float32(max(r2(r2(bottom*scale)-t), 0.01))
	}
	doc := &nsfd.Doc{Version: nsfd.CurrentVersion}
	for _, m := range rep.Moves {
		mv := nsfd.Move{Name: m.Clip, Animation: o.Animations[m.Clip], Length: m.Frames}
		if len(m.ActiveWindows) > nsfd.MaxGroup+1 {
			return nil, fmt.Errorf("framedata: move %q has %d hits, more than the %d NSGo hit groups tell apart", m.Clip, len(m.ActiveWindows), nsfd.MaxGroup+1)
		}
		mv.Boxes = append(mv.Boxes, nsgoBoxes(m.hurt, nil, func(b Box) nsfd.Box {
			x, y, w, h := rect(b, m.origin)
			return nsfd.Box{Kind: nsfd.KindHurt, X: x, Y: y, Width: w, Height: h}
		})...)
		mv.Boxes = append(mv.Boxes, nsgoBoxes(m.Boxes, m.Volumes, func(b Box) nsfd.Box {
			g := slices.IndexFunc(m.ActiveWindows, func(w Window) bool { return b.Frame >= w.First && b.Frame <= w.Last })
			x, y, w, h := rect(b, m.origin)
			return nsfd.Box{Kind: nsfd.KindHit, X: x, Y: y, Width: w, Height: h, Group: max(g, 0), Damage: o.Damage, Hitstun: o.Hitstun, Blockstun: o.Blockstun, KnockbackX: float32(o.KnockbackX), KnockbackY: float32(o.KnockbackY)}
		})...)
		doc.Moves = append(doc.Moves, mv)
	}
	if err := nsfd.Validate(doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// nsgoBoxes converts boxes volume by volume, in the order volumes first lists them and then in order of first appearance, joining a volume's boxes on consecutive frames that convert to the same NSGo box into one; frames are numbered from 1.
func nsgoBoxes(boxes []Box, volumes []string, conv func(Box) nsfd.Box) []nsfd.Box {
	order := slices.Clone(volumes)
	for _, b := range boxes {
		if !slices.Contains(order, b.Volume) {
			order = append(order, b.Volume)
		}
	}
	var out []nsfd.Box
	for _, name := range order {
		var run *nsfd.Box
		for _, b := range boxes {
			if b.Volume != name {
				continue
			}
			nb := conv(b)
			nb.Start, nb.End = b.Frame+1, b.Frame+1
			if run != nil && run.End == b.Frame {
				cmp := nb
				cmp.Start, cmp.End = run.Start, run.End
				if cmp == *run {
					run.End = b.Frame + 1
					continue
				}
			}
			out = append(out, nb)
			run = &out[len(out)-1]
		}
	}
	return out
}

// facingAxis returns the index of the glTF axis a facing names and its sign.
func facingAxis(f string) (int, float64, error) {
	switch f {
	case "", "+z":
		return 2, 1, nil
	case "-z":
		return 2, -1, nil
	case "+x":
		return 0, 1, nil
	case "-x":
		return 0, -1, nil
	}
	return 0, 0, fmt.Errorf("framedata: facing %q is not one of %s", f, strings.Join(Facings, ", "))
}

// SpriteAnimations returns, for each move, the animation NSGo Game's sprite.LoadAtlas makes of its clip's first direction in a kiln sprite atlas: the frame tag its frames are named after. An atlas of one clip names the animation of a report of one move whatever their names, as AnnotateAtlas pairs them.
func SpriteAnimations(a *spritesheet.Atlas, rep *Report) map[string]string {
	tag := func(clip string) string {
		for _, f := range a.Frames {
			if f.Clip == clip && f.DirIndex == 0 {
				return strings.TrimSuffix(f.Name, fmt.Sprintf("_%04d", f.Frame))
			}
		}
		return ""
	}
	out := map[string]string{}
	for _, m := range rep.Moves {
		for _, c := range a.Clips {
			if c.Name == m.Clip {
				out[m.Clip] = tag(c.Name)
			}
		}
	}
	if len(out) == 0 && len(a.Clips) == 1 && len(rep.Moves) == 1 {
		out[rep.Moves[0].Clip] = tag(a.Clips[0].Name)
	}
	return out
}

// r2 rounds to two decimals, a hundredth of a point, and never gives -0.
func r2(v float64) float64 {
	r := math.Round(v*100) / 100
	if r == 0 {
		return 0
	}
	return r
}
