package scenecore7

import (
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

const (
	// tracedRoomSize is the face size in texels of the room a path tracer sees, a third of a degree each, so that the edges of its softboxes stay straight in a glossy surface.
	tracedRoomSize = 256
	// ambienceSize and ambienceSource are the face sizes the panels of the room are spread out at and read from.
	ambienceSize, ambienceSource = 32, 16

	// keyBoxRadiance and stripBoxRadiance are how bright the softboxes of the key and of the other lamps are. Glaze, lacquer and plastic give back 4 % of what they face, so only a box this bright shows nearly white in them.
	keyBoxRadiance, stripBoxRadiance = 24, 15
	// keyBoxAspect is how many times as high as wide the softbox of the key is.
	keyBoxAspect = 1.5
	// stripBoxHeight is the height of the other lamps' softboxes, and stripBoxWidth the least width of one, in radians. A lamp too weak for that only fills the shadows: it lights the model as a reflector does, without a shape of its own in the gloss.
	stripBoxHeight, stripBoxWidth = 0.66, 0.045
	// lampHorizon is the sine of the height below which a lamp has no softbox: it would stand on the paper, or under it.
	lampHorizon = 0.12
	// flagShade is what a flag beside glass takes of the room's light, and flagFrom the cosine of the angle to the side of the picture at which it begins. The edge of a glass bends the light from there into the picture, so it draws itself dark before bright paper.
	flagShade, flagFrom = 0.9, 0.62
	// backFrom is the cosine of the angle from the middle of the picture within which glass shows the paper as bright as it is drawn beside it.
	backFrom = 0.45
)

// roomLamp is a studio lamp as the room hangs it: the direction toward it and the light it lays on a surface that faces it.
type roomLamp struct {
	toward, light math3d.Vec3
}

// tracedRoomKey tells one traced room from another: the room, its lamps, the intensity its light is scaled by and how much of the drawn room and of the card there is in it.
type tracedRoomKey struct {
	room                   *render3d.HDRCubemap
	lamps                  [4]roomLamp
	intensity, drawn, card float32
	// flags is how much of the paper behind glass and of the flags beside it there is, side the direction to the right of the picture, and behind the light of that paper.
	flags        float32
	side, behind math3d.Vec3
}

// tracedRoom keeps the last room TracedStudio built, which every frame of a turntable shares.
var tracedRoom struct {
	sync.Mutex
	key         tracedRoomKey
	room, lamps *render3d.HDRCubemap
}

// TracedStudio is b and the room around it as a path tracer should see them, and the softboxes that hang there on their own, or a nil room when b is not lit by one and nil softboxes when none hang in it. Its lamps hang in the room as softboxes, which glossy surfaces show whole, instead of shining from a point each, and the room's own panels are spread out into soft light without edges. bareLamps keeps the lamps as they are, for the photons of caustics, which start from lamps alone. look says how much of that soft room gives way to the one drawRoom draws for polished metal, and how much of the card hangs in it.
func TracedStudio(b *scenemodel.Built, bareLamps bool, look StudioLook, side math3d.Vec3) (built *scenemodel.Built, room, lamps *render3d.HDRCubemap) {
	key, lit, ok := roomOf(b)
	if !ok {
		return b, nil, nil
	}
	tkey := tracedRoomKey{room: lit.SkyCubemap, intensity: b.Environment.IBLIntensity, drawn: look.Drawn, card: look.Card}
	if side.Y = 0; look.Glass > 0 && side.Len() > 0.1 {
		tkey.flags, tkey.side = look.Glass, side.Norm()
		tkey.behind = look.Exposure.Behind(key.sheet.Scale(1 / tkey.intensity))
	}
	if bareLamps || len(b.Lights) > len(tkey.lamps) {
		return b, lit.SkyCubemap, nil
	}
	for i, l := range b.Lights {
		if tkey.lamps[i], ok = lampOf(l); !ok {
			return b, lit.SkyCubemap, nil
		}
	}
	studio := *b
	studio.Lights = nil
	tracedRoom.Lock()
	defer tracedRoom.Unlock()
	if tracedRoom.room == nil || tracedRoom.key != tkey {
		room = spreadRoom(softboxRoom(key.yaw).SkyCubemap)
		if key.paper != (math3d.Vec3{}) {
			room = paperRoom(room, key.paper)
		}
		hung := tkey.lamps[:len(b.Lights)]
		for i, l := range hung {
			if !l.isBox(i) {
				addLamp(room, l, tkey.intensity, func(toward math3d.Vec3) float32 { return lobe(toward.Dot(l.toward)) })
			}
		}
		if look.Drawn > 0 {
			mixRooms(room, drawRoom(key, hung, tkey.intensity), look.Drawn)
		}
		if look.Card > 0 {
			hangCard(room, key, look.Card)
		}
		if tkey.flags > 0 {
			away := math3d.Vec3{Y: 1}.Cross(tkey.side)
			eachTexel(room, func(c *[3]float32, toward math3d.Vec3, _ float32) {
				across := toward.Dot(tkey.side)
				paper := tkey.flags * softStep((toward.Dot(away)-backFrom)/0.2)
				dark := 1 - flagShade*tkey.flags*softStep((max(across, -across)-flagFrom)/0.15)
				for k, p := range [3]float32{tkey.behind.X, tkey.behind.Y, tkey.behind.Z} {
					c[k] = (c[k] + (p-c[k])*paper) * dark
				}
			})
		}
		lamps = hangLamps(hung, tkey.intensity)
		for face := range room.Faces {
			for i, c := range lamps.Faces[face] {
				for k := range c {
					room.Faces[face][i][k] += c[k]
				}
			}
		}
		tracedRoom.key, tracedRoom.room, tracedRoom.lamps = tkey, room, lamps
	}
	return &studio, tracedRoom.room, tracedRoom.lamps
}

// lampOf is l as a softbox lights with it, which only a directional light can be replaced by.
func lampOf(l *scenemodel.Light) (roomLamp, bool) {
	if l == nil || l.Node == nil || l.Doc.Kind != sceneformat.LightDirectional {
		return roomLamp{}, false
	}
	if !l.Node.EffectiveVisible() || !l.Node.EffectiveEnabled() {
		return roomLamp{}, true
	}
	// The lamps of every rig have a plain #rrggbb colour.
	hex, ok := strings.CutPrefix(l.Doc.Color, "#")
	rgb, err := strconv.ParseUint(hex, 16, 24)
	if !ok || err != nil || len(hex) != 6 {
		return roomLamp{}, false
	}
	linear := func(shift int) float32 {
		return float32(scenecore1.SrgbToLinear(float64(rgb>>shift&0xff) / 0xff))
	}
	color := math3d.Vec3{X: linear(16), Y: linear(8), Z: linear(0)}
	toward := l.Node.WorldMatrix().TransformDir(math3d.Vec3{Z: 1})
	return roomLamp{toward: toward.Norm(), light: color.Scale(l.Doc.EffectiveIntensity())}, toward != (math3d.Vec3{})
}

// box is the width and height in radians of the softbox of l, the lamp of a rig that comes at i.
func (l roomLamp) box(i int) (width, height float32) {
	strength := max(l.light.X, l.light.Y, l.light.Z)
	if i == 0 {
		width = float32(math.Sqrt(float64(strength / keyBoxRadiance / keyBoxAspect)))
		return width, width * keyBoxAspect
	}
	return strength / stripBoxRadiance / stripBoxHeight, stripBoxHeight
}

// isBox is whether l, the lamp of a rig that comes at i, is strong and high enough to hang as a softbox.
func (l roomLamp) isBox(i int) bool {
	width, _ := l.box(i)
	return l.toward.Y >= lampHorizon && width >= stripBoxWidth
}

// hangLamps returns a room that holds nothing but the softboxes of lamps, whose light is scaled by intensity.
func hangLamps(lamps []roomLamp, intensity float32) *render3d.HDRCubemap {
	out := newRoom(tracedRoomSize)
	for i, l := range lamps {
		if l.isBox(i) {
			w, h := l.box(i)
			addLamp(out, l, intensity, upright(l.toward, w, h, 0))
		}
	}
	return out
}

// eachTexel calls f with every texel of room, the direction toward it and the solid angle it takes.
func eachTexel(room *render3d.HDRCubemap, f func(c *[3]float32, toward math3d.Vec3, solid float32)) {
	n := room.Size
	for face := range room.Faces {
		for i := range room.Faces[face] {
			d := render3d.CubeFaceDirection(gpu.CubeFace(face), (float32(i%n)+0.5)/float32(n), (float32(i/n)+0.5)/float32(n))
			// The cosine to the axis of the face, which is a unit away.
			k := max(d.X, -d.X, d.Y, -d.Y, d.Z, -d.Z)
			f(&room.Faces[face][i], d, 4/float32(n*n)*k*k*k)
		}
	}
}

// newRoom is a dark room with faces of size texels.
func newRoom(size int) *render3d.HDRCubemap {
	room := &render3d.HDRCubemap{Size: size}
	for face := range room.Faces {
		room.Faces[face] = make([][3]float32, size*size)
	}
	return room
}

// lobe is how much of its light a panel that is an angle of cosine cos away gives a direction of a spread-out room: cos¹⁶, which leaves no edge to see in gloss and still gives metal something bright and something dark to show.
func lobe(cos float32) float32 {
	if cos <= 0 {
		return 0
	}
	for range 4 {
		cos *= cos
	}
	return cos
}

// lobeSolid is the integral of lobe over every direction.
const lobeSolid = 2 * math.Pi / 17

// coarseRoom is room with faces of ambienceSource texels.
func coarseRoom(room *render3d.HDRCubemap) *render3d.HDRCubemap {
	coarse := newRoom(ambienceSource)
	block := room.Size / ambienceSource
	for face := range coarse.Faces {
		for i := range coarse.Faces[face] {
			c := &coarse.Faces[face][i]
			for j := range block * block {
				p := room.Faces[face][(i/ambienceSource*block+j/block)*room.Size+i%ambienceSource*block+j%block]
				for k := range c {
					c[k] += p[k] / float32(block*block)
				}
			}
		}
	}
	return coarse
}

// spreadRoom is room with the light of its panels spread out by lobe, as strong above the horizon as it was.
func spreadRoom(room *render3d.HDRCubemap) *render3d.HDRCubemap {
	type panel struct {
		toward, light math3d.Vec3
	}
	coarse := coarseRoom(room)
	panels := make([]panel, 0, 6*ambienceSource*ambienceSource)
	var before, after float32
	eachTexel(coarse, func(c *[3]float32, toward math3d.Vec3, solid float32) {
		light := math3d.Vec3{X: c[0], Y: c[1], Z: c[2]}.Scale(solid)
		panels = append(panels, panel{toward: toward, light: light.Scale(1 / float32(lobeSolid))})
		if toward.Y > 0 {
			before += light.X + light.Y + light.Z
		}
	})

	// The corners of the texels, which neighbouring faces share, leave no seam between them.
	const row = ambienceSize + 1
	var corners [6][row * row]math3d.Vec3
	for face := range corners {
		for i := range corners[face] {
			toward := render3d.CubeFaceDirection(gpu.CubeFace(face), float32(i%row)/ambienceSize, float32(i/row)/ambienceSize)
			var sum math3d.Vec3
			for _, p := range panels {
				if w := lobe(p.toward.Dot(toward)); w > 0 {
					sum = sum.Add(p.light.Scale(w))
				}
			}
			corners[face][i] = sum
		}
	}
	out := newRoom(tracedRoomSize)
	const step = float32(ambienceSize) / tracedRoomSize
	for face := range out.Faces {
		for i := range out.Faces[face] {
			x, y := (float32(i%tracedRoomSize)+0.5)*step, (float32(i/tracedRoomSize)+0.5)*step
			at := int(y)*row + int(x)
			x, y = x-float32(int(x)), y-float32(int(y))
			c := &corners[face]
			v := c[at].Lerp(c[at+1], x).Lerp(c[at+row].Lerp(c[at+row+1], x), y)
			out.Faces[face][i] = [3]float32{v.X, v.Y, v.Z}
		}
	}
	eachTexel(out, func(c *[3]float32, toward math3d.Vec3, solid float32) {
		if toward.Y > 0 {
			after += (c[0] + c[1] + c[2]) * solid
		}
	})
	if after > 0 {
		for face := range out.Faces {
			for i := range out.Faces[face] {
				for k := range out.Faces[face][i] {
					out.Faces[face][i][k] *= before / after
				}
			}
		}
	}
	return out
}

// addLamp adds to room, whose light is scaled by intensity, the light of l in the directions shape gives a share of 0 to 1, as much as lays l's light on a surface that faces it.
func addLamp(room *render3d.HDRCubemap, l roomLamp, intensity float32, shape func(toward math3d.Vec3) float32) {
	shares := make([]float32, 0, len(room.Faces)*room.Size*room.Size)
	eachTexel(room, func(_ *[3]float32, toward math3d.Vec3, _ float32) { shares = append(shares, shape(toward)) })
	addLampTexels(room, l, intensity, shares)
}

// addLampTexels is addLamp with the share of each texel in the order of eachTexel.
func addLampTexels(room *render3d.HDRCubemap, l roomLamp, intensity float32, shares []float32) {
	var facing float32
	i := 0
	eachTexel(room, func(_ *[3]float32, toward math3d.Vec3, solid float32) {
		if cos := toward.Dot(l.toward); cos > 0 {
			facing += shares[i] * cos * solid
		}
		i++
	})
	if !(facing > 0) || !(intensity > 0) {
		return
	}
	light := l.light.Scale(1 / (facing * intensity))
	i = 0
	eachTexel(room, func(c *[3]float32, _ math3d.Vec3, _ float32) {
		if s := shares[i]; s > 0 {
			c[0] += light.X * s
			c[1] += light.Y * s
			c[2] += light.Z * s
		}
		i++
	})
}

// upright is the shape of a panel width by height radians large, and wider by margin on every side, that stands upright toward a direction and faces the model: 1 on it and 0 beside it.
func upright(at math3d.Vec3, width, height, margin float32) func(toward math3d.Vec3) float32 {
	right := (math3d.Vec3{Y: 1}).Cross(at).Norm()
	if right == (math3d.Vec3{}) {
		right = math3d.Vec3{X: 1}
	}
	up := at.Cross(right)
	halfW, halfH := float32(math.Tan(float64(width/2)))+margin, float32(math.Tan(float64(height/2)))+margin
	// The edge falls off over two texels: a sharper one shows the texels as steps.
	const edge = 4.0 / tracedRoomSize
	return func(toward math3d.Vec3) float32 {
		depth := toward.Dot(at)
		if depth <= 0 {
			return 0
		}
		x, y := toward.Dot(right)/depth, toward.Dot(up)/depth
		return softStep((halfW-max(x, -x))/edge+0.5) * softStep((halfH-max(y, -y))/edge+0.5)
	}
}

// softStep rises smoothly from 0 to 1 as t does.
func softStep(t float32) float32 {
	t = min(max(t, 0), 1)
	return t * t * (3 - 2*t)
}
