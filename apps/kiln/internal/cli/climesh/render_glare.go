package climesh

import (
	"flag"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
)

// glareFlags holds -glare and its settings, the glare kiln render and kiln frames add to the linear HDR frame before tone mapping.
type glareFlags struct {
	kind      string
	threshold float64
	intensity float64
	size      float64
	streaks   int
	angle     float64
	// glare is the parsed setting, nil without -glare.
	glare *rendercore.Glare
}

func (g *glareFlags) define(fs *flag.FlagSet) {
	fs.StringVar(&g.kind, "glare", "", "glare `kind` added to the linear HDR frame before tone mapping, from the light above -glare-threshold: fog (a soft halo), streaks (straight rays), starburst (long and short rays) or ghosts (lens flare ghosts mirrored about the centre); renders through the 16-bit float target whatever -format")
	fs.Float64Var(&g.threshold, "glare-threshold", rendercore.DefaultGlareThreshold, "scene-linear luminance `threshold` above which pixels glare; only the excess glares (non-negative, default 1; needs -glare)")
	fs.Float64Var(&g.intensity, "glare-intensity", rendercore.DefaultGlareIntensity, "glare light `multiplier` (non-negative, default 0.5; needs -glare)")
	fs.Float64Var(&g.size, "glare-size", rendercore.DefaultGlareSize, "fog radius, streak length or ghost blur in output `px` (above 0, at most 256, default 16; needs -glare)")
	fs.IntVar(&g.streaks, "glare-streaks", rendercore.DefaultGlareStreaks, "number of rays `N` of -glare streaks, and of long and of short rays each of starburst (1-16, default 4; needs -glare)")
	fs.Float64Var(&g.angle, "glare-angle", 0, "rotation of the first streak or starburst ray in `degrees`, counterclockwise from horizontal (needs -glare)")
}

// validate parses the -glare flags; o's renderer, shading, panorama and background settings must already be normalised.
func (g *glareFlags) validate(set map[string]bool, o *OutputFlags) error {
	g.kind = strings.ToLower(strings.TrimSpace(g.kind))
	g.glare = nil
	if g.kind == "" {
		for _, name := range []string{"glare-threshold", "glare-intensity", "glare-size", "glare-streaks", "glare-angle"} {
			if set[name] {
				return clicore.Usagef("-%s needs -glare", name)
			}
		}
		return nil
	}
	gl := rendercore.Glare{Kind: g.kind, Threshold: g.threshold, Intensity: g.intensity, Size: g.size, Streaks: g.streaks, Angle: g.angle}
	if err := gl.Validate(); err != nil {
		return clicore.Usagef("-%v", err)
	}
	switch {
	case o.Fast:
		return clicore.Usagef("-glare needs the raster renderer, not -fast")
	case o.Renderer == RendererPathtrace:
		return clicore.Usagef("-glare needs the raster renderer, not -renderer pathtrace")
	case o.Panorama != "":
		return clicore.Usagef("-glare cannot be used with -panorama, whose cube faces would each glare alone")
	case o.bgColorSet:
		return clicore.Usagef("-glare cannot be used with -bg-color, which is composited after tone mapping and would cut the glare off at the scene's edges")
	case o.bgImg != nil:
		return clicore.Usagef("-glare cannot be used with -bg-image, which is composited after tone mapping and would cut the glare off at the scene's edges")
	case o.Shading != rendercore.ShadingLit && o.Shading != rendercore.ShadingClay && o.Shading != rendercore.ShadingUnlit:
		return clicore.Usagef("-glare needs -shading lit, clay or unlit, got %s", o.Shading)
	}
	g.glare = &gl
	return nil
}
