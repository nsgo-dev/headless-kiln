package meshcan

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// mcndBalusterPreset is the -preset of gen mesh candelabra that builds the standing baluster candelabra kiln gen mesh chandelier built as -style candelabra, with the chandelier builder.
const mcndBalusterPreset = "baluster"

type mcndBalusterResult struct {
	clikit.Result
	authormeshbook.MeshChandelierReport
}

// mcndBalusterArgs are the candelabra flags the baluster preset reads.
type mcndBalusterArgs struct {
	radius, drop                       float64
	arms                               int
	lit                                bool
	frameColor, candleColor, glowColor string
	seed                               int64
	out                                string
	asJSON                             bool
}

// mcndRunBaluster builds the baluster preset with the chandelier builder's candelabra style: -arms is its -lights, and -radius, -drop, -lit, the color flags and -seed keep their names, each taking the chandelier default when unset.
func mcndRunBaluster(a *clikit.IO, set map[string]bool, v mcndBalusterArgs) error {
	for _, name := range []string{"scale", "drips", "finish"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -preset %s", name, mcndBalusterPreset)
		}
	}
	opts := authormeshbook.DefaultMeshChandelierOptions()
	opts.Style = "candelabra"
	if set["radius"] {
		opts.Radius = v.radius
	}
	if set["drop"] {
		opts.Drop = v.drop
	}
	if set["arms"] {
		opts.Lights = v.arms
	}
	if set["lit"] {
		opts.Lit = v.lit
	}
	if set["frame-color"] {
		opts.FrameColor = v.frameColor
	}
	if set["candle-color"] {
		opts.CandleColor = v.candleColor
	}
	if set["glow-color"] {
		opts.GlowColor = v.glowColor
	}
	if set["seed"] {
		opts.Seed = v.seed
	}

	rep, err := authormeshbook.WriteMeshChandelierGLB(v.out, opts)
	if err != nil {
		if msg, ok := strings.CutPrefix(err.Error(), "gen mesh chandelier: "); ok {
			return clikit.Usagef("%s with -preset %s", strings.Replace(msg, "lights", "arms", 1), mcndBalusterPreset)
		}
		return err
	}

	doc := mcndBalusterResult{
		Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshcandelabra"},
		MeshChandelierReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, r=%.3gm, drop=%.3gm, arms=%d, lit=%t, %d verts, %d tris, %d submeshes)\n",
			rep.Output, mcndBalusterPreset, rep.Radius, rep.Drop, rep.Lights,
			rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}
