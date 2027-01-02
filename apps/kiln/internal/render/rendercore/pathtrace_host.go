package rendercore

import (
	"cmp"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
)

// onlyOnCPU has, for the features that NSGo Game names in a lightbake.CameraFallback, what the user wrote to get them, with {} for the name of the node or object, and what to change so that the GPU traces the picture.
var onlyOnCPU = map[string][2]string{
	"caustics":                             {"-caustics", "leave -caustics out"},
	"transmissive shadows":                 {"-transmissive-shadows through {}", "leave -transmissive-shadows out"},
	"random-walk subsurface":               {"-subsurface-walk in {}", "leave -subsurface-walk out"},
	"holdout or shadow catcher":            {"holdout or shadowCatcher, which {} has", "take it off"},
	"light linking of more than 31 layers": {"lights with a lightMask or shadowMask among more than 31 different layers", "put the objects on fewer layers"},
	"point projector cookie":               {"the projector of the point light {}", "take it out, or make it a spot light"},
	"fur":                                  {"the fur strands of {}", "leave its fur out"},
	"label or sprite":                      {"the label or sprite {}", "hide it"},
	"effect blend":                         {"the lighter, multiply or screen blend of {}", "blend it normally"},
	"shader graph":                         {"the shader graph of {}", "give it a plain material"},
	"dispersion":                           {"the dispersion of {}", "set its dispersion to 0"},
	"terrain":                              {"the terrain {}", "hide it"},
	"decals":                               {"the decal on {}", "hide the decal"},
	"emissive and hidden from some rays":   {"the glow of {}, which rayVisibility hides from some rays", "show it to all rays"},
}

// WhyOnCPU says in the user's words why the GPU path tracer does not trace a picture, and what to change so that it does.
func WhyOnCPU(why lightbake.CameraFallback) string {
	words, ok := onlyOnCPU[why.Feature]
	if !ok {
		return "the GPU path tracer left this scene to the CPU: " + why.Reason
	}
	return fmt.Sprintf("the GPU path tracer cannot trace %s; to stay on the GPU, %s", strings.ReplaceAll(words[0], "{}", cmp.Or(why.Node, why.Object, "a part of it")), words[1])
}

// Pictures that take the CPU less time than slowTrace go without a word, and the others say how far they are as often.
const slowTrace = 20 * time.Second

// HostClock says how long the CPU takes for each path-traced picture of a run, as soon as that can be told, and how far it is every slowTrace.
type HostClock struct {
	// Say hears each line, without a line feed.
	Say func(string)
	// now is time.Now, but for tests.
	now         func() time.Time
	began, said time.Time
}

// Hear is a lightbake.CameraRenderOptions.OnHost.
func (c *HostClock) Hear(p lightbake.CameraHostProgress) {
	now := time.Now
	if c.now != nil {
		now = c.now
	}
	at := now()
	if p.Done <= 0 {
		c.began, c.said = at, time.Time{}
		return
	}
	took := at.Sub(c.began)
	left := time.Duration(float64(took) * (1/p.Done - 1))
	switch {
	case p.Done >= 1:
	case c.said.IsZero():
		// The first rows are often nothing but background, which takes no time.
		if took >= slowTrace || took >= 3*time.Second && p.Done >= 0.02 && took+left >= slowTrace {
			c.said = at
			c.Say("the CPU path-traces this picture in about " + roughly(took+left))
		}
	case at.Sub(c.said) >= slowTrace:
		c.said = at
		c.Say(fmt.Sprintf("path-traced %d%% of the picture on the CPU, about %s left", int(100*p.Done), roughly(left)))
	}
}

// roughly is d as someone who waits for it reads it: in seconds below two minutes, above that in minutes.
func roughly(d time.Duration) string {
	if s := math.Round(d.Seconds()); s < 120 {
		return fmt.Sprintf("%.0f s", s)
	}
	return fmt.Sprintf("%.0f min", d.Minutes())
}
