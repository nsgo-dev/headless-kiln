package climesh

import (
	"errors"
	"flag"
	"fmt"
	"image"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ErrNotOnGPU is returned for a picture that the GPU cannot path-trace.
var ErrNotOnGPU = errors.New("the GPU cannot path-trace this picture")

func notOnGPU(why string) error { return fmt.Errorf("%w: %s", ErrNotOnGPU, why) }

// Stills path-traces single pictures of models in the studio on a GPU, all with the same shaders, whatever the models are made of.
type Stills struct {
	c      clicore.Common
	closes []func()
}

// OpenStills opens the GPU. ErrNotOnGPU says that none here can trace.
func OpenStills() (*Stills, error) {
	s := &Stills{c: clicore.Common{Ss: 1, Device: rendercore.DeviceAuto, Tracer: new(rendercore.Tracer)}}
	hw, info, err := rendercore.OpenPathTracer(s.c.Device)
	if err != nil {
		return nil, err
	}
	if hw == nil {
		return nil, notOnGPU(info.Fallback)
	}
	s.c.PathDevice = hw
	s.c.PinDevice(info)
	s.closes = append(s.closes, func() { hw.Close() }, s.c.Tracer.Close)
	return s, nil
}

// Compile traces a small picture in the studio that lights the model lit, or in one of its own for nil, so that the shaders of every later picture are compiled when it returns. The driver keeps them from one run to the next; the first time they take it some ten seconds. Pictures in the same studio share its room.
func (s *Stills) Compile(lit *scenemodel.Built) error {
	o, err := stillFlags(1)
	if err != nil {
		return err
	}
	closeDenoiser, err := OpenDenoiser(&s.c, o.Denoises())
	if err != nil {
		return err
	}
	s.closes = append(s.closes, closeDenoiser)
	b := upright()
	if lit != nil {
		b.Lights, b.Environment = lit.Lights, lit.Environment
	} else {
		scenecore8.ApplyPreviewStudio(b)
	}
	bounds := math3d.AABB{Min: math3d.Vec3{X: -0.5}, Max: math3d.Vec3{X: 0.5, Y: 1}}
	_, err = s.Trace(b, scenecore8.FittedOrbitCamera(b, "", bounds, 32, 22, 38, 1), image.Pt(64, 64), 1)
	return err
}

// Close lets go of the GPU.
func (s *Stills) Close() {
	for i := len(s.closes) - 1; i >= 0; i-- {
		s.closes[i]()
	}
	s.closes = nil
}

// Trace path-traces b as posed now through cam in size, with spp samples a pixel, once Compile has run, as kiln render -renderer pathtrace shows a model before the plain background of its studio. ErrNotOnGPU says that b holds something the GPU cannot trace, which the CPU would take minutes for.
func (s *Stills) Trace(b *scenemodel.Built, cam *scene3d.Camera, size image.Point, spp int) (*image.RGBA, error) {
	o, err := stillFlags(spp)
	if err != nil {
		return nil, err
	}
	s.c.Size = clicore.Size{W: size.X, H: size.Y}
	sc := &sceneclothedit1.Scene{Built: b}
	if err := o.SetStage(sc, nil, nil, true); err != nil {
		return nil, err
	}
	o.stage.gpuOnly = true
	sf, err := o.TraceFrame(sc, &s.c, cam)
	if err != nil {
		return nil, err
	}
	return sf.Preview, nil
}

// stillFlags are the flags of a path-traced picture without a floor and without noise.
func stillFlags(spp int) (*OutputFlags, error) {
	o := AddTurnFlags(flag.NewFlagSet("", flag.ContinueOnError))
	o.Renderer, o.Spp, o.denoise, o.studioFloor = RendererPathtrace, spp, true, false
	return o, o.ValidateTurn(nil, &clicore.Common{Size: clicore.Size{W: 64, H: 64}, Ss: 1, Device: rendercore.DeviceAuto})
}

// upright is a model of one square that stands on the ground and faces +Z.
func upright() *scenemodel.Built {
	node := scene3d.NewNode("square")
	front := math3d.Vec3{Z: 1}
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": node},
		Objects: map[string]*scene3d.Node{"square": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "square", Parts: []scenemodel.Part{{
			Mesh: render3d.Mesh{
				Positions: []math3d.Vec3{{X: -0.5}, {X: 0.5}, {X: 0.5, Y: 1}, {X: -0.5, Y: 1}},
				Normals:   []math3d.Vec3{front, front, front, front},
				UVs:       []math3d.Vec2{{Y: 1}, {X: 1, Y: 1}, {X: 1}, {}},
				Indices:   []uint32{0, 1, 2, 0, 2, 3},
			},
			Material: scenemodel.Material{Name: "grey", BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, Roughness: 0.6},
		}}}},
	}
}
