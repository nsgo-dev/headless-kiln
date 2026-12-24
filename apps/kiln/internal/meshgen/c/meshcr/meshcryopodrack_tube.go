package meshcr

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// mcrprTubeRackStyle is the -style value of gen mesh cryopodrack that builds the colony hibernation rack gen mesh cryotube built as its rack style before the style moved here.
const mcrprTubeRackStyle = "hibernation-rack"

// mcrprTubeArgs are the cryopodrack flags the hibernation-rack style reads.
type mcrprTubeArgs struct {
	width, depth, height, open float64
	bays                       int
	lit                        bool
	seed                       int64
	out                        string
	asJSON                     bool
}

// mcrprTubeRun builds cryotube's rack style with its own builder: -bays is its stacked berth tier count, from 1 to 3, -open takes 0 or 1, and -width, -depth, -height, -lit and -seed keep their names, each taking cryotube's default when unset and its range when set.
func mcrprTubeRun(a *clikit.IO, set map[string]bool, v mcrprTubeArgs) error {
	if set["material"] {
		return clikit.Usagef("-material does not apply to -style %s", mcrprTubeRackStyle)
	}
	defaults := mcrtbDefaultOptions()
	width, depth, height, tiers, open := defaults.Width, defaults.Depth, defaults.Height, defaults.Tiers, defaults.Open
	if set["width"] {
		width = v.width
	}
	if set["depth"] {
		depth = v.depth
	}
	if set["height"] {
		height = v.height
	}
	if set["bays"] {
		tiers = v.bays
	}
	if set["open"] {
		switch v.open {
		case 0:
			open = false
		case 1:
			open = true
		default:
			return clikit.Usagef("-open takes 0 (closed) or 1 (open) with -style %s, got %v", mcrprTubeRackStyle, v.open)
		}
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
		return clikit.Usagef("-width must be finite and >= 0, got %v", width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
		return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return clikit.Usagef("-height must be finite and >= 0, got %v", height)
	}
	if tiers < 1 || tiers > 3 {
		return clikit.Usagef("-bays must be in [1, 3] with -style %s, got %d", mcrprTubeRackStyle, tiers)
	}
	glow := defaults.Glow
	if set["lit"] {
		glow = v.lit
	}
	seed := defaults.Seed
	if set["seed"] {
		seed = v.seed
	}

	opts := mcrtbOptions{
		Style:  "rack",
		Width:  width,
		Depth:  depth,
		Height: height,
		Tiers:  tiers,
		Open:   open,
		Glow:   glow,
		Seed:   seed,
	}

	rep, err := mcrtbWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mcrtbResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcryopodrack"},
		mcrtbReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, %.3gx%.3gx%.3gm, tiers=%d, open=%v, glow=%v, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, mcrprTubeRackStyle, rep.Width, rep.Depth, rep.Height, rep.Tiers, rep.Open, rep.Glow,
			rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}
