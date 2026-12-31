package scenecore7

import (
	"math"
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
	lights := make([]*scenemodel.Light, len(rig.Lights))
	for i, spec := range rig.Lights {
		lights[i] = makeDir(spec, scale)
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

const (
	// softboxIntensity keeps a white surface under the room and the lamps short of burning out.
	softboxIntensity = 0.5
	// softboxDirection is how much of the difference between the sides of the room its diffuse light keeps. The whole of it turns level white faces plain white under the ceiling while reflections, which show bevels and facets, need the room as it is.
	softboxDirection = 0.5
	// softboxTilt and softboxTurn, in radians, move the large softbox of the ceiling behind and beside the model. Straight above it would turn every level face white in a view from the top, and dark in one from the front.
	softboxTilt, softboxTurn = -0.6, 0.5
)

// addSoftbox lights env with the softbox room, unless it already has image-based light, and with stage shows rig's stage behind the model.
func addSoftbox(env *scenemodel.Environment, rig scenecore5.StudioRigSpec, yaw float32, stage bool) {
	if stage {
		env.SkyColor, env.SkyClearColor = rig.StageColor, rig.StageClear
	}
	if env.IBLIntensity > 0 {
		return
	}
	room := softboxRoom(yaw)
	env.IBLIrradiance, env.IBLPrefilter, env.IBLIntensity = room.IBLIrradiance, room.IBLPrefilter, softboxIntensity*rig.Softbox
	for i := 1; i < len(env.IBLIrradiance.Coeff); i++ {
		for c := range env.IBLIrradiance.Coeff[i] {
			env.IBLIrradiance.Coeff[i][c] *= softboxDirection
		}
	}
	// The room already lights every side, so the flat ambient that would wash the shapes out goes.
	env.Ambient.Intensity = 0
}

// softboxRooms keeps the rooms softboxRoom built, since a command lights one model after another.
var softboxRooms sync.Map

// softboxRoom is the environment of NSGo Game's studio sky turned by yaw radians. Its baked light is shared and never written to.
func softboxRoom(yaw float32) scenemodel.Environment {
	if room, ok := softboxRooms.Load(yaw); ok {
		return room.(scenemodel.Environment)
	}
	room, err := scenecore3.BuildEnvironment(&sceneformat.EnvironmentDoc{Sky: &sceneformat.SkyDoc{Kind: sceneformat.SkyStudio, Rotation: [3]float32{softboxTilt, yaw + softboxTurn, 0}}})
	if err != nil {
		panic("kiln: build the studio room: " + err.Error())
	}
	softboxRooms.Store(yaw, room)
	return room
}

// StudioLit reports whether b's lights are a studio rig that ApplyStudioLightingWith set up, rather than lights of the scene's own.
func StudioLit(b *scenemodel.Built) bool {
	return len(b.Lights) > 0 && strings.HasPrefix(b.Lights[0].Object, "_studio_")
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
	if b.Environment.IBLPrefilter == nil || !StudioLit(b) {
		return nil
	}
	var sky *render3d.HDRCubemap
	softboxRooms.Range(func(_, v any) bool {
		if room := v.(scenemodel.Environment); room.IBLPrefilter == b.Environment.IBLPrefilter {
			sky = room.SkyCubemap
		}
		return sky == nil
	})
	return sky
}
