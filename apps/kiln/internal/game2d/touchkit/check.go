package touchkit

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/input"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo/core"
)

// Rect is a rectangle in points from the screen's top left.
type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Hit is the area a control takes touches in: a circle (X, Y the centre, R the radius) or a rectangle.
type Hit struct {
	Shape string  `json:"shape"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	R     float64 `json:"r,omitempty"`
	W     float64 `json:"w,omitempty"`
	H     float64 `json:"h,omitempty"`
}

// Placed is a control where NSGo Game's TouchControls puts it on a screen: its frame, its hit area and, for a stick, its base radius and knob travel.
type Placed struct {
	ID    string  `json:"id"`
	Kind  string  `json:"kind"`
	Label string  `json:"label,omitempty"`
	Frame Rect    `json:"frame"`
	Hit   Hit     `json:"hit"`
	Knob  float64 `json:"knobTravel,omitempty"`
	index int
}

// Placement is a layout placed on one screen; skipped holds, by index, the controls NSGo Game cannot build here and why.
type Placement struct {
	Screen   input.TouchSize `json:"screen"`
	Safe     Insets          `json:"safe"`
	Scale    float64         `json:"scale"`
	Controls []Placed        `json:"controls"`
	skipped  map[int]string
}

// Place places l on a screen of size whose edges safe covers, with NSGo Game's own input.TouchControls. Controls of a kind no package here registers are left out, and an icon NSGo Game does not register is dropped for placing, which it does not change; both are listed for Check.
func Place(l input.TouchLayout, size input.TouchSize, safe Insets) (*Placement, error) {
	p := &Placement{Screen: size, Safe: safe, skipped: map[int]string{}}
	built := input.TouchLayout{Version: l.Version, Reference: l.Reference, MaxScale: l.MaxScale, IdleAfter: l.IdleAfter, IdleAlpha: l.IdleAlpha, Mirrored: l.Mirrored}
	var index []int
	kinds := input.TouchControlKinds()
	for i, c := range l.Controls {
		if !slices.Contains(kinds, c.Kind) {
			p.skipped[i] = fmt.Sprintf("kind %q is registered by no package NSGo Game has, so kiln cannot place or draw it", c.Kind)
			continue
		}
		if c.Icon != "" {
			if _, ok := input.TouchIcon(c.Icon); !ok {
				p.skipped[i] = fmt.Sprintf("icon %q is not one NSGo Game registers; input.NewTouchControls refuses the layout unless the game registers it with input.RegisterTouchIcon", c.Icon)
				c.Icon = ""
			}
		}
		built.Controls = append(built.Controls, c)
		index = append(index, i)
	}
	tc, err := input.NewTouchControls(nil, built)
	if err != nil {
		return nil, err
	}
	tc.Resize(core.Size{Width: core.Points(size.Width), Height: core.Points(size.Height)}, core.Edges{Top: core.Points(safe.Top), Right: core.Points(safe.Right), Bottom: core.Points(safe.Bottom), Left: core.Points(safe.Left)})
	p.Scale = placeScale(l, size, safe)
	for j, info := range tc.Controls() {
		pc := Placed{ID: info.ID, Kind: info.Kind, Label: info.Label, Frame: rectOf(info.Frame), index: index[j]}
		switch info.Kind {
		case input.TouchKindButton:
			b := tc.Button(info.ID)
			if b.Radius > 0 {
				pc.Hit = Hit{Shape: "circle", X: float64(b.Center.X), Y: float64(b.Center.Y), R: float64(b.Radius)}
			} else {
				r := rectOf(b.Bounds)
				pc.Hit = Hit{Shape: "rect", X: r.X, Y: r.Y, W: r.W, H: r.H}
			}
		case input.TouchKindDPad:
			d := tc.DPad(info.ID)
			pc.Hit = Hit{Shape: "circle", X: float64(d.Center.X), Y: float64(d.Center.Y), R: float64(d.Radius)}
		case input.TouchKindStick:
			s := tc.Stick(info.ID)
			pc.Knob = float64(s.Radius)
			if s.Floating {
				r := rectOf(s.Zone)
				pc.Hit = Hit{Shape: "rect", X: r.X, Y: r.Y, W: r.W, H: r.H}
			} else {
				pc.Hit = Hit{Shape: "circle", X: float64(s.Center.X), Y: float64(s.Center.Y), R: float64(s.Radius)}
			}
		}
		p.Controls = append(p.Controls, pc)
	}
	return p, nil
}

func rectOf(b core.Bounds) Rect {
	return Rect{X: float64(b.Origin.X), Y: float64(b.Origin.Y), W: float64(b.Size.Width), H: float64(b.Size.Height)}
}

// safeArea is the screen's safe area in points, as TouchControls lays it out, in float32 as it computes.
func safeArea(size input.TouchSize, safe Insets) (x0, y0, sw, sh float32) {
	x0, y0 = float32(safe.Left), float32(safe.Top)
	sw = max(float32(size.Width)-float32(safe.Left)-float32(safe.Right), 0)
	sh = max(float32(size.Height)-float32(safe.Top)-float32(safe.Bottom), 0)
	return
}

// placeScale is the view points a reference point takes on the screen, as TouchControls scales the layout.
func placeScale(l input.TouchLayout, size input.TouchSize, safe Insets) float64 {
	_, _, sw, sh := safeArea(size, safe)
	s := min(float64(sw)/l.Reference.Width, float64(sh)/l.Reference.Height)
	if l.MaxScale > 0 {
		s = min(s, l.MaxScale)
	}
	return s
}

// unpinned is where TouchControls puts the control at its anchor and offset before it pins the control inside the safe area, following its place method.
func unpinned(l input.TouchLayout, c input.TouchControlSpec, size input.TouchSize, safe Insets) Rect {
	x0, y0, sw, sh := safeArea(size, safe)
	scale := placeScale(l, size, safe)
	w := float32(max(c.Size.Width*scale, MinTarget))
	h := float32(max(c.Size.Height*scale, MinTarget))
	ox, oy := float32(c.Offset.X*scale), float32(c.Offset.Y*scale)
	hz, vt := anchorSides(c.Anchor)
	if l.Mirrored {
		hz = -hz
		if hz == 0 {
			ox = -ox
		}
	}
	var x, y float32
	switch hz {
	case -1:
		x = x0 + ox
	case 1:
		x = x0 + sw - w - ox
	default:
		x = x0 + (sw-w)/2 + ox
	}
	switch vt {
	case -1:
		y = y0 + oy
	case 1:
		y = y0 + sh - h - oy
	default:
		y = y0 + (sh-h)/2 + oy
	}
	return Rect{X: float64(x), Y: float64(y), W: float64(w), H: float64(h)}
}

// anchorSides returns which side of the safe area an anchor sits against: -1 for left or top, 1 for right or bottom, 0 for the middle.
func anchorSides(anchor string) (int, int) {
	switch anchor {
	case input.AnchorTopLeft:
		return -1, -1
	case input.AnchorTop:
		return 0, -1
	case input.AnchorTopRight:
		return 1, -1
	case input.AnchorLeft:
		return -1, 0
	case input.AnchorRight:
		return 1, 0
	case input.AnchorBottomLeft:
		return -1, 1
	case input.AnchorBottom:
		return 0, 1
	case input.AnchorBottomRight:
		return 1, 1
	}
	return 0, 0
}

// target is the smaller side of the area a control takes touches in at the reference size: a fixed stick's circle of its radius, otherwise its size.
func target(c input.TouchControlSpec) float64 {
	if c.Kind == input.TouchKindStick && !c.Floating && c.Radius > 0 {
		return 2 * c.Radius
	}
	return min(c.Size.Width, c.Size.Height)
}

// hitSide is the smaller side of a placed hit area.
func hitSide(h Hit) float64 {
	if h.Shape == "circle" {
		return 2 * h.R
	}
	return min(h.W, h.H)
}

// overlap is how deep two hit areas cut into each other, 0 when they do not.
func overlap(a, b Hit) float64 {
	switch {
	case a.Shape == "circle" && b.Shape == "circle":
		return max(0, a.R+b.R-math.Hypot(a.X-b.X, a.Y-b.Y))
	case a.Shape == "rect" && b.Shape == "rect":
		w := min(a.X+a.W, b.X+b.W) - max(a.X, b.X)
		h := min(a.Y+a.H, b.Y+b.H) - max(a.Y, b.Y)
		return max(0, min(w, h))
	case a.Shape == "rect":
		a, b = b, a
	}
	// a is a circle, b a rectangle.
	nx := min(max(a.X, b.X), b.X+b.W)
	ny := min(max(a.Y, b.Y), b.Y+b.H)
	if a.X >= b.X && a.X <= b.X+b.W && a.Y >= b.Y && a.Y <= b.Y+b.H {
		return a.R
	}
	return max(0, a.R-math.Hypot(a.X-nx, a.Y-ny))
}

// eps absorbs TouchControls' float32 arithmetic.
const eps = 0.01

// Check places l on its reference screen inside the safe insets and reports what NSGo Game would make of it: a touch target under 44 points at the reference size or as placed (touchkit-small-target, an error), one that the inset screen shrinks under 44 points so TouchControls grows it past its drawn size (touchkit-small-target, a warning), hit areas that cut into each other (touchkit-overlap), a control written outside the safe area that TouchControls pins inside it (touchkit-outside-safe) and a kind or icon NSGo Game does not register (touchkit-unregistered).
func Check(l input.TouchLayout, safe Insets) (*Placement, []diag.Diagnostic, error) {
	p, err := Place(l, l.Reference, safe)
	if err != nil {
		return nil, nil, err
	}
	var ds []diag.Diagnostic
	add := func(sev, code string, i int, field, msg, fix string) {
		ds = append(ds, diag.Diagnostic{Severity: sev, Code: code, Stage: diag.StageInspect, Field: loaderr.Path("controls", i) + field, Object: l.Controls[i].ID, Message: msg, Fix: fix})
	}
	for i := range l.Controls {
		if why, ok := p.skipped[i]; ok {
			add(diag.Warning, diag.CodeTouchkitUnregistered, i, "", fmt.Sprintf("%s %q: %s", l.Controls[i].Kind, l.Controls[i].ID, why), "use a kind and icon NSGo Game registers, or register them in the game before input.NewTouchControls")
		}
	}
	x0, y0, sw, sh := safeArea(l.Reference, safe)
	for _, pc := range p.Controls {
		i := pc.index
		c := l.Controls[i]
		t := target(c)
		field := ".size"
		if c.Kind == input.TouchKindStick && !c.Floating && c.Radius > 0 {
			field = ".radius"
		}
		switch placed := hitSide(pc.Hit); {
		case t < MinTarget:
			add(diag.Error, diag.CodeTouchkitSmallTarget, i, field, fmt.Sprintf("%s %q takes touches %g points across at the reference size, under the %d-point minimum", c.Kind, c.ID, t, MinTarget), fmt.Sprintf("make it at least %d points across", MinTarget))
		case placed < MinTarget-eps:
			add(diag.Error, diag.CodeTouchkitSmallTarget, i, field, fmt.Sprintf("%s %q takes touches %.1f points across inside the safe area, under the %d-point minimum", c.Kind, c.ID, placed, MinTarget), fmt.Sprintf("make its radius at least %.1f points", math.Ceil(MinTarget/2/p.Scale*10)/10))
		case t*p.Scale < MinTarget-eps:
			add(diag.Warning, diag.CodeTouchkitSmallTarget, i, field, fmt.Sprintf("%s %q shrinks to %.1f points across inside the safe area, so NSGo Game grows it to %d points, past the size it is drawn at", c.Kind, c.ID, t*p.Scale, MinTarget), fmt.Sprintf("make it at least %.0f points across", math.Ceil(MinTarget/p.Scale)))
		}
		r := unpinned(l, c, l.Reference, safe)
		out := max(float64(x0)-r.X, r.X+r.W-float64(x0+sw), float64(y0)-r.Y, r.Y+r.H-float64(y0+sh))
		if out > eps {
			msg := fmt.Sprintf("%s %q reaches %.1f points past the safe area at its anchor and offset, so NSGo Game pins it inside, away from where it is written", c.Kind, c.ID, out)
			if r.W > float64(sw)+eps || r.H > float64(sh)+eps {
				msg = fmt.Sprintf("%s %q is %.0fx%.0f points inside a %.0fx%.0f safe area, so it cannot fit and NSGo Game pins it to the top left", c.Kind, c.ID, r.W, r.H, sw, sh)
			}
			add(diag.Warning, diag.CodeTouchkitOutsideSafe, i, ".offset", msg, "move it toward its anchor or make it smaller, so it fits inside the safe insets")
		}
	}
	for a := range p.Controls {
		for b := a + 1; b < len(p.Controls); b++ {
			pa, pb := p.Controls[a], p.Controls[b]
			if d := overlap(pa.Hit, pb.Hit); d > eps {
				add(diag.Warning, diag.CodeTouchkitOverlap, pb.index, "", fmt.Sprintf("%s %q takes touches %.1f points deep into %s %q's, so a finger there reaches only one of them", pb.Kind, pb.ID, d, pa.Kind, pa.ID), "move them apart or make them smaller")
			}
		}
	}
	diag.Sort(ds)
	return p, ds, nil
}
