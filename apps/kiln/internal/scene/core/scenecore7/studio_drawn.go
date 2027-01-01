package scenecore7

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// panelRadiance is the radiance of the room from which a texel belongs to one of its panels, rather than to a wall or the ceiling.
	panelRadiance = 1.15
	// wallRadiance is how bright the walls are that the panels of a drawn room stand out from.
	wallRadiance = 0.12
	// flagMargin is the tangent of how far the dark flags reach past a lamp's softbox, which keep it apart from the panel beside it.
	flagMargin = 0.075
	// reflectorWidth and reflectorHeight are the size in radians of the panel that stands for a lamp too weak for a softbox.
	reflectorWidth, reflectorHeight = 0.9, 0.45
	// standingRadiance is the least light of the strip lights that stand around the paper, which show on dark paper too.
	standingRadiance = 0.35
)

// drawRoom is the room of key with the drawing polished metal needs, which shows nothing but what stands around it: panels with clean edges before dark walls, a dark horizon and paper that fades toward it and mirrors the lights and flags around it. lamps, whose light is scaled by intensity, hang in it later; those without a softbox stand in it as reflectors. It lights a matte surface as the room does, within a sixth.
func drawRoom(key roomKey, lamps []roomLamp, intensity float32) *render3d.HDRCubemap {
	turn, _ := scenemodel.SkyRotationMatrix([3]float32{softboxTilt, key.yaw + softboxTurn, 0})
	room, err := render3d.StudioEnvironmentHDRCubemapRotated(tracedRoomSize, turn)
	if err != nil {
		panic("kiln: draw the studio room: " + err.Error())
	}
	onPanel := func(c *[3]float32) float32 { return softStep((max(c[0], c[1], c[2])-panelRadiance)*2 + 0.5) }
	at := func(toward math3d.Vec3) float32 {
		c := room.Sample(toward)
		return onPanel(&c)
	}
	var flags, reflectors []func(math3d.Vec3) float32
	var reflected []roomLamp
	for i, l := range lamps {
		switch w, h := l.box(i); {
		case l.light == (math3d.Vec3{}):
		case !l.isBox(i) && l.toward.Y >= lampHorizon:
			reflectors, reflected = append(reflectors, upright(l.toward, reflectorWidth, reflectorHeight, 0)), append(reflected, l)
		case !l.isBox(i):
			reflectors, reflected = append(reflectors, nil), append(reflected, l)
		case at(l.toward) < 0.5:
			// A lamp that hangs before the middle of a panel is part of it.
			flags = append(flags, upright(l.toward, w, h, flagMargin))
		}
	}

	// panels is how much of each texel is a panel, in the order of eachTexel.
	panels := make([]float32, 0, len(room.Faces)*room.Size*room.Size)
	var before, after float32
	eachTexel(room, func(c *[3]float32, toward math3d.Vec3, solid float32) {
		if toward.Y <= 0 {
			panels = append(panels, 1)
			return
		}
		before += (c[0] + c[1] + c[2]) * solid
		panel := onPanel(c)
		for _, flag := range flags {
			panel *= 1 - flag(toward)
		}
		panels = append(panels, panel)
		wall := (1 - panel) * wallRadiance * (0.35 + 1.5*softStep(toward.Y/0.9))
		glow := panel * (0.72 + 0.4*softStep((toward.Y-0.05)/0.9))
		for k, tint := range [3]float32{0.97, 1, 1.06} {
			c[k] = c[k]*glow + wall*tint
		}
		after += (c[0] + c[1] + c[2]) * solid
	})
	paper := [3]float32{key.paper.X, key.paper.Y, key.paper.Z}
	eachTexel(room, func(c *[3]float32, toward math3d.Vec3, _ float32) {
		if toward.Y <= 0 {
			if key.paper != (math3d.Vec3{}) {
				*c = paper
			}
			share, strip := mirrored(toward, key.yaw)
			share *= 0.68 + 0.57*softStep(-toward.Y/0.8)
			for k := range c {
				c[k] = c[k]*share + max(c[k]*1.6, standingRadiance/intensity)*strip
			}
			return
		}
		horizon := 1 - softStep((toward.Y-0.06)/0.05)
		for k := range c {
			c[k] = c[k]*before/after*(1-horizon) + 0.03*horizon
		}
	})
	for i, l := range reflected {
		shape := reflectors[i]
		if shape == nil {
			addLamp(room, l, intensity, func(toward math3d.Vec3) float32 { return lobe(toward.Dot(l.toward)) })
			continue
		}
		// It stands behind the panels and on the paper.
		light := make([]float32, len(panels))
		n := 0
		eachTexel(room, func(_ *[3]float32, toward math3d.Vec3, _ float32) {
			if toward.Y > 0 && panels[n] < 1 {
				light[n] = shape(toward) * (1 - panels[n])
			}
			n++
		})
		addLampTexels(room, l, intensity, light)
	}
	return room
}

// standingLights are the strip lights that stand around the paper of a drawn room, each beside a dark flag: the heading of the edge between the two, the side of it the flag is on, and how wide the light is, in radians.
var standingLights = [...]struct{ heading, side, width float32 }{{1.13, 1, 0.35}, {3.32, 1, 0.14}, {-1.05, -1, 0.23}}

// mirrored is the share of its light the paper of a room turned by yaw keeps toward a direction below the horizon, and how much of a strip light shows in it there. An upright pipe shows nothing but this part of the room, and without the lights and flags it would be plain grey.
func mirrored(toward math3d.Vec3, yaw float32) (paper, strip float32) {
	const edge = 0.02
	paper = 1.1
	for _, l := range standingLights {
		turn := math.Remainder(float64(l.side)*(math.Atan2(float64(toward.X), float64(toward.Z))-float64(l.heading+yaw)), 2*math.Pi)
		past := float32(turn)
		flag := softStep(past/edge + 0.5)
		paper *= 1 - 0.88*flag*(1-softStep((past-0.14)/0.82))
		strip += (1 - flag) * softStep((past+l.width)/edge+0.5)
	}
	near := 1 - softStep((-toward.Y-0.08)/0.52)
	return 1 + (paper-1)*near, strip * near
}

// mixRooms moves room toward other, which has faces of the same size, by t of 0 to 1.
func mixRooms(room, other *render3d.HDRCubemap, t float32) {
	for face := range room.Faces {
		for i, c := range other.Faces[face] {
			for k := range c {
				room.Faces[face][i][k] += (c[k] - room.Faces[face][i][k]) * t
			}
		}
	}
}
