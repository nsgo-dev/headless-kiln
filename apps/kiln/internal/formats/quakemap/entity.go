package quakemap

import (
	"math"
	"strconv"
	"strings"
)

// Point entity kinds, named as kiln spawns names its markers, plus light and marker for everything else.
const (
	KindSpawn     = "spawn"
	KindRespawn   = "respawn"
	KindPickup    = "pickup"
	KindObjective = "objective"
	KindLight     = "light"
	KindMarker    = "marker"
)

// PointKind classifies a point entity by its classname: the player starts of single player and co-op (info_player_start, info_player_start2, info_player_coop, info_player_teamspawn) are spawns, deathmatch starts respawns, CTF flags objectives, items, weapons and ammunition pickups, light* lights, and everything else a marker.
func PointKind(classname string) string {
	c := strings.ToLower(classname)
	switch {
	case c == "info_player_start" || c == "info_player_start2" || c == "info_player_coop" || c == "info_player_teamspawn":
		return KindSpawn
	case c == "info_player_deathmatch":
		return KindRespawn
	case strings.HasPrefix(c, "item_flag") || strings.HasPrefix(c, "team_ctf_") && strings.HasSuffix(c, "flag"):
		return KindObjective
	case strings.HasPrefix(c, "item_") || strings.HasPrefix(c, "weapon_") || strings.HasPrefix(c, "ammo_"):
		return KindPickup
	case c == "light" || strings.HasPrefix(c, "light_"):
		return KindLight
	}
	return KindMarker
}

// Vector parses a property holding three numbers, such as origin or _color.
func (e *Entity) Vector(key string) (Vec3, bool) {
	s, ok := e.Get(key)
	if !ok {
		return Vec3{}, false
	}
	f := strings.Fields(s)
	if len(f) < 3 {
		return Vec3{}, false
	}
	var v Vec3
	for i := range 3 {
		x, err := strconv.ParseFloat(f[i], 64)
		if err != nil {
			return Vec3{}, false
		}
		v[i] = x
	}
	return v, true
}

// Number parses a property holding one number, the first of several.
func (e *Entity) Number(key string) (float64, bool) {
	s, ok := e.Get(key)
	if !ok {
		return 0, false
	}
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0, false
	}
	x, err := strconv.ParseFloat(f[0], 64)
	return x, err == nil
}

// Yaw returns the entity's facing in degrees counterclockwise from +X seen from above: angle, or the yaw of angles (pitch yaw roll). The special angles -1 (up) and -2 (down) of movers face +X.
func (e *Entity) Yaw() float64 {
	if a, ok := e.Vector("angles"); ok {
		return a[1]
	}
	if a, ok := e.Number("angle"); ok && a != -1 && a != -2 {
		return a
	}
	return 0
}

// Direction returns the unit vector the entity's pitch and yaw aim along. Its pitch comes from the pitch property (Half-Life's light_spot and light_environment, positive up, -90 straight down), else from angles, whose pitch is positive down as Quake's mangles are, else from the angle -1 (up) or -2 (down).
func (e *Entity) Direction() Vec3 {
	yaw := e.Yaw()
	var pitch float64
	if p, ok := e.Number("pitch"); ok {
		pitch = p
	} else if a, ok := e.Vector("angles"); ok {
		pitch = -a[0]
	} else if a, ok := e.Number("angle"); ok && (a == -1 || a == -2) {
		pitch = 90
		if a == -2 {
			pitch = -90
		}
	}
	y, p := yaw*math.Pi/180, pitch*math.Pi/180
	return Vec3{math.Cos(p) * math.Cos(y), math.Cos(p) * math.Sin(y), math.Sin(p)}
}

// Light is a light entity in the terms of a scene light: Quake's linear falloff reaching zero Range map units away, with Intensity 1 for Quake's default brightness of 300.
type Light struct {
	// Kind is point, spot or directional.
	Kind string
	// Color is linear RGB in [0, 1].
	Color     [3]float64
	Intensity float64
	// Range is in map units; a directional light has none.
	Range float64
	// Direction is where a spot or directional light shines, in map axes.
	Direction Vec3
	// InnerCone and OuterCone are a spot light's half-angles in degrees.
	InnerCone, OuterCone float64
}

// DefaultLight is Quake's brightness of a light entity without a light property.
const DefaultLight = 300

// LightOf reads a light entity: brightness from light (or the fourth number of Half-Life's _light), colour from _color or _light (0-1 or 0-255, as sRGB), light_environment as a directional light, and light_spot, a light with _cone or a light aimed at a target as a spot. byName finds the origin of the entity a target names.
func (e *Entity) LightOf(byName func(string) (Vec3, bool)) Light {
	l := Light{Kind: "point", Color: [3]float64{1, 1, 1}, Intensity: 1}
	bright := float64(DefaultLight)
	if v, ok := e.Number("light"); ok {
		bright = v
	}
	col, hasCol := e.Vector("_color")
	if hl, ok := e.Get("_light"); ok {
		f := strings.Fields(hl)
		if len(f) >= 3 {
			if v, ok := e.Vector("_light"); ok && !hasCol {
				col, hasCol = v, true
			}
			if len(f) >= 4 {
				if v, err := strconv.ParseFloat(f[3], 64); err == nil {
					bright = v
				}
			}
		}
	}
	if hasCol {
		div := 1.0
		if col[0] > 1 || col[1] > 1 || col[2] > 1 {
			div = 255
		}
		for i := range 3 {
			c := math.Max(0, math.Min(1, col[i]/div))
			// sRGB to linear.
			if c <= 0.04045 {
				c /= 12.92
			} else {
				c = math.Pow((c+0.055)/1.055, 2.4)
			}
			l.Color[i] = c
		}
	}
	l.Intensity = math.Abs(bright) / DefaultLight
	l.Range = math.Abs(bright)
	cls := strings.ToLower(e.Classname())
	_, cone := e.Get("_cone")
	target, hasTarget := e.Get("target")
	switch {
	case cls == "light_environment":
		l.Kind, l.Range = "directional", 0
		l.Direction = e.Direction()
	case cls == "light_spot" || cone:
		l.Kind = "spot"
		l.Direction = e.Direction()
		l.InnerCone, l.OuterCone = 30, 45
		if v, ok := e.Number("_cone"); ok {
			l.InnerCone = v
		}
		if v, ok := e.Number("_cone2"); ok {
			l.OuterCone = v
		}
	case hasTarget && byName != nil:
		to, ok := byName(target)
		from, _ := e.Vector("origin")
		if d := to.Sub(from); ok && d.Len() > 0 {
			// Quake's spot: angle is the cone's full width, 20 degrees by default.
			l.Kind, l.Direction = "spot", d.Normalize()
			l.OuterCone = 10
			if v, ok := e.Number("angle"); ok && v > 0 {
				l.OuterCone = v / 2
			}
			l.InnerCone = l.OuterCone * 0.8
		}
	}
	l.InnerCone = math.Max(0, math.Min(90, l.InnerCone))
	l.OuterCone = math.Max(0.1, math.Min(90, l.OuterCone))
	if l.InnerCone > l.OuterCone {
		l.InnerCone = l.OuterCone
	}
	return l
}
