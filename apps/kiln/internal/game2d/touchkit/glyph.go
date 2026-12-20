package touchkit

import (
	ip "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/inputprompts"
)

// Icons a button can show, as a -controls glyph names them.
const (
	IconArrowUp    = "arrowUp"
	IconArrowDown  = "arrowDown"
	IconArrowLeft  = "arrowLeft"
	IconArrowRight = "arrowRight"
	IconPause      = "pause"
	IconAttack     = "attack"
	IconDash       = "dash"
	IconFire       = "fire"
	IconShield     = "shield"
	IconInteract   = "interact"
)

// Icons lists the icons: the four arrows NSGo Game registers for touch buttons, and Kiln's own.
var Icons = []string{IconArrowUp, IconArrowDown, IconArrowLeft, IconArrowRight, IconPause, IconAttack, IconDash, IconFire, IconShield, IconInteract}

// iconFallback is the text a layout gives a button whose icon NSGo Game does not register, which TouchControls draws when the game draws the controls itself.
var iconFallback = map[string]string{
	IconPause:    "II",
	IconAttack:   "ATK",
	IconDash:     "DASH",
	IconFire:     "FIRE",
	IconShield:   "DEF",
	IconInteract: "USE",
}

// glyphOf is what a button's spec shows in the atlas: its icon, the icon whose fallback text it has (such as NSGo Game's own II for pause), or its text as letters.
func glyphOf(icon, text string) (iconName, letters string) {
	if icon != "" {
		return icon, ""
	}
	for _, name := range Icons {
		if f, ok := iconFallback[name]; ok && f == text {
			return name, ""
		}
	}
	return "", text
}

// iconShape returns an icon's marks in a unit square, y down, or nil for a name Kiln does not draw.
func iconShape(name string) ip.SDF {
	arrow := func(dir int) ip.SDF {
		// An up arrow turned dir quarter turns clockwise.
		pts := [][2]float64{{0.5, 0.2}, {0.8, 0.52}, {0.6, 0.52}, {0.6, 0.8}, {0.4, 0.8}, {0.4, 0.52}, {0.2, 0.52}}
		for i, p := range pts {
			x, y := p[0]-0.5, p[1]-0.5
			for range dir {
				x, y = -y, x
			}
			pts[i] = [2]float64{x + 0.5, y + 0.5}
		}
		return ip.Poly(pts...)
	}
	switch name {
	case IconArrowUp:
		return arrow(0)
	case IconArrowRight:
		return arrow(1)
	case IconArrowDown:
		return arrow(2)
	case IconArrowLeft:
		return arrow(3)
	case IconPause:
		return ip.Union(ip.Box(0.37, 0.5, 0.075, 0.25, 0.03), ip.Box(0.63, 0.5, 0.075, 0.25, 0.03))
	case IconAttack:
		// A sword pointing up and to the right: blade, cross guard and pommel.
		return ip.Union(
			ip.Poly([2]float64{0.75, 0.14}, [2]float64{0.86, 0.14}, [2]float64{0.86, 0.25}, [2]float64{0.43, 0.68}, [2]float64{0.32, 0.57}),
			ip.Seg(0.25, 0.52, 0.48, 0.75, 0.05),
			ip.Seg(0.37, 0.63, 0.23, 0.77, 0.045),
			ip.Circle(0.2, 0.8, 0.07),
		)
	case IconDash:
		return ip.Union(
			ip.Seg(0.24, 0.28, 0.46, 0.5, 0.055), ip.Seg(0.46, 0.5, 0.24, 0.72, 0.055),
			ip.Seg(0.52, 0.28, 0.74, 0.5, 0.055), ip.Seg(0.74, 0.5, 0.52, 0.72, 0.055),
		)
	case IconFire:
		return ip.Union(
			ip.Ring(0.5, 0.5, 0.24, 0.04),
			ip.Seg(0.5, 0.12, 0.5, 0.3, 0.035), ip.Seg(0.5, 0.7, 0.5, 0.88, 0.035),
			ip.Seg(0.12, 0.5, 0.3, 0.5, 0.035), ip.Seg(0.7, 0.5, 0.88, 0.5, 0.035),
			ip.Circle(0.5, 0.5, 0.06),
		)
	case IconShield:
		return ip.Poly([2]float64{0.5, 0.16}, [2]float64{0.79, 0.27}, [2]float64{0.75, 0.58}, [2]float64{0.5, 0.85}, [2]float64{0.25, 0.58}, [2]float64{0.21, 0.27})
	case IconInteract:
		return ip.Union(ip.Ring(0.5, 0.5, 0.27, 0.05), ip.Circle(0.5, 0.5, 0.11))
	}
	return nil
}

// dpadArrow is a d-pad arm's arrowhead pointing in the unit direction dx, dy, centred on cx, cy with half size k, in a unit square.
func dpadArrow(cx, cy, dx, dy, k float64) ip.SDF {
	// Tip ahead, base corners behind and to either side.
	px, py := -dy, dx
	return ip.Poly(
		[2]float64{cx + dx*k, cy + dy*k},
		[2]float64{cx - dx*k*0.7 + px*k, cy - dy*k*0.7 + py*k},
		[2]float64{cx - dx*k*0.7 - px*k, cy - dy*k*0.7 - py*k},
	)
}
