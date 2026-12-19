package clispatial

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

func init() {
	obstacle := []string{"map", "duration", "obstacle-height", "obstacle-depth"}
	ClipFlags[animbvh.GaitVault] = append(slices.Clone(obstacle), "from-navlink", "height-bucket")
	ClipFlags[animbvh.GaitMantle] = append(slices.Clone(obstacle), "from-navlink", "height-bucket")
	ClipFlags[animbvh.GaitLedgeHang] = slices.Clone(obstacle)
	ClipFlags[animbvh.GaitShimmy] = append(slices.Clone(obstacle), "side", "distance")
	ClipGenerated = append(ClipGenerated, animbvh.TraversalKinds...)
}

// traversalReport is one traversal clip generated from navigation links and the links it serves.
type TraversalReport struct {
	Clip  string `json:"clip"`
	Links []int  `json:"links"`
	animcore.GaitReport
}

// linkHeight is how far the obstacle a link crosses stands above its floor: a vault's barrier above the higher of its floors, which navlink puts NavLinkVaultApexLift below the arc's apex, and a climb-up's rise.
func LinkHeight(l scenelighting.NavLink) float64 {
	if l.Type == scenelighting.NavLinkVault {
		return l.ArcApex[1] - scenelighting.NavLinkVaultApexLift - max(l.Start[1], l.End[1])
	}
	return l.VerticalDelta
}

// traversalSummary describes a traversal's obstacle and motion for the text output.
func TraversalSummary(rep animcore.GaitReport) string {
	s := fmt.Sprintf(", %.4g m obstacle %.4g m deep, %.4g m along", rep.ObstacleHeight, rep.ObstacleDepth, rep.Distance)
	if rep.Rise != 0 {
		s += fmt.Sprintf(", %.4g m up", rep.Rise)
	}
	if rep.Variant != "" {
		s += ", " + rep.Variant
	}
	return s + fmt.Sprintf(", hand error %.2g m", rep.HandError)
}

func JoinInts(v []int) string {
	s := make([]string, len(v))
	for i, x := range v {
		s[i] = fmt.Sprint(x)
	}
	return strings.Join(s, ", ")
}
