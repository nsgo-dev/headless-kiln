package scenecore7

import (
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

// ApplyStudioLightingWith replaces b.Lights with the selected studio lighting preset rotated around world Y by opts.RotateDeg degrees.
// The returned closure restores b.Lights and b.Environment verbatim.
func ApplyStudioLightingWith(b *scenemodel.Built, opts scenecore3.StudioOptions) func() {
	if b == nil {
		return func() {}
	}
	origLights := b.Lights
	origEnv := b.Environment
	// The backdrop is the rig's to choose when the scene has none or shows the one of an earlier rig.
	stage := origEnv.SkyKind == "" || StudioLit(b)

	rig := scenecore6.StudioRigFor(opts.Preset)
	yawOffset := float32(opts.RotateDeg * math.Pi / 180.0)

	makeDir := func(spec scenecore3.StudioLightSpec, scale float32) *scenemodel.Light {
		n := scene3d.NewNode(spec.Name)
		n.SetRotation(math3d.QuatFromEuler(spec.Pitch, spec.Yaw+yawOffset, 0))
		in := spec.Intensity * scale
		return &scenemodel.Light{
			Node:   n,
			Object: spec.Name,
			Doc: sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     spec.Color,
				Intensity: &in,
				Shadows:   spec.Shadows,
			},
		}
	}

	// Toon bands map N·L straight to flat colours with no energy-conserving specular to darken them, so a scene drawn all in toon shading takes the rig at about a quarter of the intensity, as kiln import -look toon lights it, and no tone mapping, so its textures keep their painted colours. Kiln's toon materials take the shadow colour's share from the key light alone, so the back rim adds nothing across the front. A scene that also draws PBR surfaces keeps the full rig, which those need.
	toon := scenecore5.AllToonShaded(b)
	scale := float32(1)
	if toon {
		scale = 0.27
	}
	softbox := opts.Softbox && !toon
	if softbox {
		// The room lights every side, so the lamps only model the shape and cast the shadows.
		scale = 1 - 0.65*rig.Softbox
	}
	// The room that leaves the modelling to the key stands only where the scene has no image-based light of its own.
	keyed := softbox && (!(origEnv.IBLIntensity > 0) || StudioLit(b))
	if keyed && rig.Fill < 1 && !stage && origEnv.SkyKind != sceneformat.SkyColor {
		// The exposure that lifts a model in this studio would lift the sky of the scene too, so the lamps burn brighter.
		scale *= mostLift
		rig.Fill *= mostLift
	}
	if keyed && rig.Fill < 1 {
		// Black keeps its form in the dark only by what the room and the lamps behind it add, and the key stays as it is.
		more := 1 + blackFill*nearBlack(b)
		rig.Fill *= more
		for i := range rig.Lights[1:] {
			rig.Lights[i+1].Intensity *= more
		}
	}
	lights := make([]*scenemodel.Light, len(rig.Lights))
	for i, spec := range rig.Lights {
		lights[i] = makeDir(spec, scale*beside(spec, keyed))
	}
	b.Lights = lights

	env := origEnv
	if !env.Present && env.ToneMap == (render3d.ToneMapOptions{}) {
		// Hand-built scenes (such as from MergeAssemblyParts or WrapSculptAsScene)
		// start with a zero Environment whose ToneMap.Exposure is 0; seed from
		// NSGo Game's default scene environment so ToneMap and future defaults
		// match a loaded *.scene.yaml.
		if def, err := scenecore3.BuildEnvironment(nil); err == nil {
			env = def
		}
	}
	env.Present = true
	if rig.FloorAmbient {
		if env.Ambient.Intensity < rig.AmbientInt {
			env.Ambient = render3d.AmbientLight{
				Color:     rig.AmbientColor,
				Intensity: rig.AmbientInt,
			}
		}
	} else {
		env.Ambient = render3d.AmbientLight{
			Color:     rig.AmbientColor,
			Intensity: rig.AmbientInt,
		}
	}
	if env.SkyKind == "" {
		env.SkyKind = sceneformat.SkyColor
		env.SkyColor = rig.SkyColor
		env.SkyClearColor = rig.SkyClear
	}
	if softbox {
		addSoftbox(&env, rig, yawOffset, stage)
	}
	if toon {
		env.ToneMap.Operator = render3d.ToneMapNone
	}
	b.Environment = env

	return func() {
		b.Lights = origLights
		b.Environment = origEnv
	}
}

// beside is how much brighter spec burns than the room leaves it where the room of the studio lights the model too.
func beside(spec scenecore3.StudioLightSpec, keyed bool) float32 {
	if !keyed || spec.Beside == 0 {
		return 1
	}
	return spec.Beside
}

const (
	// softboxIntensity keeps a white surface under the room and the lamps short of burning out.
	softboxIntensity = 0.45
	// softboxDirection is how much of the difference between the sides of the room its diffuse light keeps. The whole of it turns level white faces plain white under the ceiling while reflections, which show bevels and facets, need the room as it is.
	softboxDirection = 0.8
	// softboxTilt and softboxTurn, in radians, move the large softbox of the ceiling behind and beside the model. Straight above it would turn every level face white in a view from the top, and dark in one from the front.
	softboxTilt, softboxTurn = -0.6, 3.6
)

// addSoftbox lights env with the softbox room, unless it already has image-based light, and with stage shows rig's stage behind the model.
func addSoftbox(env *scenemodel.Environment, rig scenecore5.StudioRigSpec, yaw float32, stage bool) {
	if stage {
		env.SkyColor, env.SkyClearColor = rig.StageColor, rig.StageClear
	}
	if env.IBLIntensity > 0 {
		return
	}
	env.IBLIntensity = softboxIntensity * rig.Softbox * rig.Fill
	lightFromRoom(env, softboxRoom(yaw))
	// The room already lights every side, so the flat ambient that would wash the shapes out goes.
	env.Ambient.Intensity = 0
}

// lightFromRoom gives env the baked light of room.
func lightFromRoom(env *scenemodel.Environment, room scenemodel.Environment) {
	env.IBLIrradiance, env.IBLPrefilter = room.IBLIrradiance, room.IBLPrefilter
	for i := 1; i < len(env.IBLIrradiance.Coeff); i++ {
		for c := range env.IBLIrradiance.Coeff[i] {
			env.IBLIrradiance.Coeff[i][c] *= softboxDirection
		}
	}
}

// softboxRooms keeps the rooms softboxRoom and StandOnPaper built, by roomKey, since a command lights one model after another.
var softboxRooms sync.Map

// roomKey is a softbox room turned by yaw radians, with paper of this radiance below the horizon, which is the sheet of this colour where the lamps light it; a zero paper is the room's own floor. Metal and gloss mirror the softboxes panels times as bright as they are, or as they are for 0.
type roomKey struct {
	yaw          float32
	paper, sheet math3d.Vec3
	panels       float32
}

// paperGlow is the share of its light a studio's paper gives back to what stands on it, where it lies partly in shadow, and keyedGlow the share in the default studio, whose key would light the model from two sides if all of it came back.
const paperGlow, keyedGlow = 0.6, 0.35

// StandOnPaper makes the sheet the model of b stands on, of linear colour paper, the lower half of the softbox room that lights it: the sheet shows in metal and gloss and lights the model from below. It does nothing to a scene without such a room.
func StandOnPaper(b *scenemodel.Built, paper math3d.Vec3) {
	env := &b.Environment
	key, room, ok := roomOf(b)
	if !ok || key.paper != (math3d.Vec3{}) || !(env.IBLIntensity > 0) {
		return
	}
	glow := float32(paperGlow)
	if inDefaultStudio(b) {
		// The softboxes give way to the key, and what metal shows of them would pale beside the paper.
		key.panels = keyedGlow / paperGlow * softboxIntensity / env.IBLIntensity
		glow = keyedGlow
	}
	key.paper, key.sheet = paper.Scale(glow/env.IBLIntensity), paper
	if built, ok := softboxRooms.Load(key); ok {
		lightFromRoom(env, built.(scenemodel.Environment))
		return
	}
	room.SkyCubemap = paperRoom(room.SkyCubemap, key.paper)
	var err error
	if room.IBLIrradiance, err = render3d.ComputeIrradianceSHHDR(room.SkyCubemap); err == nil {
		room.IBLPrefilter, err = bakeMirrored(room.SkyCubemap, key)
	}
	if err != nil {
		panic("kiln: build the studio room: " + err.Error())
	}
	softboxRooms.Store(key, room)
	lightFromRoom(env, room)
}

// paperRoom is room with paper for everything below the horizon.
func paperRoom(room *render3d.HDRCubemap, paper math3d.Vec3) *render3d.HDRCubemap {
	out := *room
	out.Mips = nil
	n := room.Size
	for f := range room.Faces {
		out.Faces[f] = slices.Clone(room.Faces[f])
		for i := range out.Faces[f] {
			d := render3d.CubeFaceDirection(gpu.CubeFace(f), (float32(i%n)+0.5)/float32(n), (float32(i/n)+0.5)/float32(n))
			t := min(max(-d.Y/d.Len()*8, 0), 1)
			c := &out.Faces[f][i]
			for k, v := range [3]float32{paper.X, paper.Y, paper.Z} {
				c[k] += (v - c[k]) * t
			}
		}
	}
	return &out
}

// roomOf finds the softbox room that lights b.
func roomOf(b *scenemodel.Built) (key roomKey, room scenemodel.Environment, ok bool) {
	if b.Environment.IBLPrefilter == nil || !StudioLit(b) {
		return key, room, false
	}
	softboxRooms.Range(func(k, v any) bool {
		if r := v.(scenemodel.Environment); r.IBLPrefilter == b.Environment.IBLPrefilter {
			key, room, ok = k.(roomKey), r, true
		}
		return !ok
	})
	return key, room, ok
}

// softboxRoom is the environment of NSGo Game's studio sky turned by yaw radians. Its baked light is shared and never written to.
func softboxRoom(yaw float32) scenemodel.Environment {
	if room, ok := softboxRooms.Load(roomKey{yaw: yaw}); ok {
		return room.(scenemodel.Environment)
	}
	room, err := scenecore3.BuildEnvironment(&sceneformat.EnvironmentDoc{Sky: &sceneformat.SkyDoc{Kind: sceneformat.SkyStudio, Rotation: [3]float32{softboxTilt, yaw + softboxTurn, 0}}})
	if err != nil {
		panic("kiln: build the studio room: " + err.Error())
	}
	if room.IBLPrefilter, err = bakeMirrored(room.SkyCubemap, roomKey{yaw: yaw}); err != nil {
		panic("kiln: bake the studio room: " + err.Error())
	}
	softboxRooms.Store(roomKey{yaw: yaw}, room)
	return room
}

// StudioLit reports whether b's lights are a studio rig that ApplyStudioLightingWith set up, rather than lights of the scene's own.
func StudioLit(b *scenemodel.Built) bool {
	return len(b.Lights) > 0 && strings.HasPrefix(b.Lights[0].Object, "_studio_")
}

// inDefaultStudio reports whether b is lit by the rig that lights a model file unless another is asked for.
func inDefaultStudio(b *scenemodel.Built) bool {
	key := scenecore6.StudioRigFor(scenecore3.StudioPreset3Point).Lights[0]
	return StudioLit(b) && b.Lights[0].Object == key.Name && b.Lights[0].Doc.Color == key.Color
}

// studioPaper is the sheet a model stands on in the light studios, brighter than their StageClear so that a shadow reads on it.
const studioPaper = 0xd0d0d2

// StudioPaper is the colour of the seamless paper a model under the studio lights of b stands on: a light neutral grey, or the backdrop of a rig that is dark or coloured on purpose.
func StudioPaper(b *scenemodel.Built) core.Color {
	if c := b.Environment.SkyClearColor; c != scenecore6.StageClear && b.Environment.IBLPrefilter != nil {
		return c
	}
	return core.RGB(studioPaper)
}

// StudioRoom is the softbox room that lights b, as the path tracer sees it, or nil when b is not lit by one: the environment holds only its baked light, which rays cannot be traced into.
func StudioRoom(b *scenemodel.Built) *render3d.HDRCubemap {
	_, room, _ := roomOf(b)
	return room.SkyCubemap
}
