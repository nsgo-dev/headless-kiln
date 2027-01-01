package climesh

import (
	"flag"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// AddTurnFlags adds the output flags of kiln turntable, which has flags of its own for most of what AddOutputFlags adds: the renderer's and the studio floor's.
func AddTurnFlags(fs *flag.FlagSet) *OutputFlags {
	o := AddOutputFlags(flag.NewFlagSet("", flag.ContinueOnError))
	fs.StringVar(&o.Renderer, "renderer", RendererRaster, "renderer `backend`: raster, or pathtrace for soft light, real reflections and glass, on a GPU with ray queries unless -device is cpu or the scene needs something the GPU path tracer lacks, which deviceFallback then names")
	fs.IntVar(&o.Spp, "spp", 64, fmt.Sprintf("path tracer samples per pixel `N` (1-%d; needs -renderer pathtrace; %d by default for a model file under kiln's studio lights on a GPU)", lightbake.MaxCameraSamples, rendercore.StudioGPUSamples))
	fs.IntVar(&o.Bounces, "bounces", 3, fmt.Sprintf("path tracer indirect bounces `N` (0-%d; needs -renderer pathtrace)", lightbake.MaxCameraBounces))
	fs.Uint64Var(&o.Seed, "seed", 1, "path tracer deterministic random `seed` (positive; needs -renderer pathtrace)")
	fs.BoolVar(&o.denoise, "denoise", false, "denoise the path-traced frames (needs -renderer pathtrace; on by default for a model file under kiln's studio lights)")
	fs.BoolVar(&o.studioFloor, "studio-floor", true, StudioFloorHelp)
	fs.StringVar(&o.paperStr, "paper", "", PaperHelp)
	return o
}

// ValidateTurn checks the flags of AddTurnFlags once the command has filled in the format, shading, transparency and depth of field of its own; set names the flags that were given.
func (o *OutputFlags) ValidateTurn(set map[string]bool, c *clicore.Common) error {
	if err := o.validateRenderer(set, c); err != nil {
		return err
	}
	return o.validatePaper(set)
}

// TraceFrame path-traces sc as posed now through cam. SetStage comes first, once for the run.
func (o *OutputFlags) TraceFrame(sc *sceneclothedit1.Scene, c *clicore.Common, cam *scene3d.Camera) (*SampledFrame, error) {
	render, _ := sampleRenderer(sc, nil, nil, c, o)
	sf := &SampledFrame{Cam: cam}
	var err error
	sf.Img, sf.Linear, sf.Preview, sf.Stats, err = render(cam)
	return sf, err
}
